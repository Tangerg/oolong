//go:build windows

package process

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	jobMessageNewProcess        = 6
	jobMessageActiveProcessZero = 4
	processHandleWaitTimeout    = time.Second
	jobWaitTimeout              = 2 * time.Second
	jobStopKey                  = 0
	jobEventKey                 = 1
	jobTerminatedExitCode       = 1
)

var isProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

var errJobObservationStopped = errors.New("process: job observation stopped before completion")

// Job contains one launcher and every process it creates, in nested jobs as well. A
// process created by an unrelated broker is outside of it. The caller must reap the
// launcher.
//
// Methods may run concurrently. Start admits one launcher. A Job must not be copied, and
// its zero value is not usable.
type Job struct {
	mu       sync.Mutex
	handle   windows.Handle
	port     windows.Handle
	started  bool
	closed   bool
	closeErr error
	done     chan struct{}
	err      error
}

// NewJob creates an empty job. Close it even if Start fails. It requires Windows 10 or
// Windows Server 2016.
func NewJob() (_ *Job, err error) {
	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, windows.CloseHandle(handle))
		}
	}()
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	//nolint:gosec // G103: documented native structure, exact size and lifetime.
	_, err = windows.SetInformationJobObject(
		handle, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)),
	)
	if err != nil {
		return nil, err
	}
	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	if err != nil {
		return nil, err
	}
	association := struct {
		Key  uintptr
		Port windows.Handle
	}{jobEventKey, port}
	//nolint:gosec // G103: exact native structure for this synchronous call.
	_, err = windows.SetInformationJobObject(
		handle, windows.JobObjectAssociateCompletionPortInformation,
		uintptr(unsafe.Pointer(&association)), uint32(unsafe.Sizeof(association)),
	)
	if err != nil {
		return nil, errors.Join(err, windows.CloseHandle(port))
	}
	job := &Job{handle: handle, port: port, done: make(chan struct{})}
	go func() {
		job.err = job.observe()
		close(job.done)
	}()
	return job, nil
}

// Terminate asks every process in the job to end with exitCode. [Job.Wait] observes that
// they did.
func (j *Job) Terminate(exitCode uint32) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := j.usableLocked(); err != nil {
		return err
	}
	return windows.TerminateJobObject(j.handle, exitCode)
}

// Wait waits until every process in the job has ended. It fails after two seconds, and
// for a job without a launcher. It neither ends a process nor reaps the launcher.
func (j *Job) Wait() error {
	j.mu.Lock()
	err := j.usableLocked()
	started := j.started
	j.mu.Unlock()
	if err != nil {
		return err
	}
	if !started {
		return fmt.Errorf("process: wait for an unstarted job: %w", os.ErrInvalid)
	}
	return j.wait()
}

// Close ends what is still running, waits for it and releases the job. It may be called
// before Start and more than once, with the same result. The caller must still reap the
// launcher.
func (j *Job) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return j.closeErr
	}
	if err := j.usableLocked(); err != nil {
		return err
	}
	if j.started {
		j.closeErr = errors.Join(windows.TerminateJobObject(j.handle, jobTerminatedExitCode), j.wait())
	}
	j.closeErr = errors.Join(j.closeErr, j.closeObserverLocked(), windows.CloseHandle(j.handle))
	j.closed = true
	return j.closeErr
}

func (j *Job) usableLocked() error {
	if j.closed {
		return os.ErrClosed
	}
	if j.handle == 0 {
		return os.ErrInvalid
	}
	return nil
}

func (j *Job) observe() (err error) {
	var handles []windows.Handle
	var observed uint32
	defer func() {
		for _, handle := range handles {
			err = errors.Join(err, windows.CloseHandle(handle))
		}
	}()
	for {
		var message uint32
		var key, processID uintptr
		// Job notifications carry a PID where other completions carry a pointer.
		payload := (**windows.Overlapped)(unsafe.Pointer(&processID)) //nolint:gosec // G103: API-sized integer storage for the documented job-message payload.
		if err = windows.GetQueuedCompletionStatus(j.port, &message, &key, payload, windows.INFINITE); err != nil {
			return err
		}
		if key == jobStopKey {
			return errJobObservationStopped
		}
		if handles, err = activeProcesses(handles); err != nil {
			return err
		}
		switch message {
		case jobMessageNewProcess:
			observed++
			handle, owned, observeErr := j.observeProcess(uint32(processID))
			if observeErr != nil {
				return observeErr
			}
			if owned {
				handles = append(handles, handle)
			}
		case jobMessageActiveProcessZero:
			if err := j.verifyObserved(observed); err != nil {
				return err
			}
			return waitProcesses(handles)
		}
	}
}

func (j *Job) observeProcess(pid uint32) (windows.Handle, bool, error) {
	access := uint32(windows.PROCESS_QUERY_LIMITED_INFORMATION)
	for {
		handle, err := windows.OpenProcess(windows.SYNCHRONIZE|access, false, pid)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, fmt.Errorf("process: observe job process %d: %w", pid, err)
		}
		// A queued PID may have been reused, so the opened process must prove that it
		// belongs to the job.
		var member int32
		//nolint:gosec // G103: exact Win32 BOOL output retained until the synchronous call returns.
		result, _, queryErr := isProcessInJob.Call(uintptr(handle), uintptr(j.handle), uintptr(unsafe.Pointer(&member)))
		if result != 0 && member != 0 {
			return handle, true, nil
		}
		closeErr := windows.CloseHandle(handle)
		if result != 0 {
			return 0, false, closeErr
		}
		// Windows accepts limited query access. Wine 11 requires the other documented right
		// even after OpenProcess grants the limited one.
		if access == windows.PROCESS_QUERY_LIMITED_INFORMATION && errors.Is(queryErr, windows.ERROR_ACCESS_DENIED) && closeErr == nil {
			access = windows.PROCESS_QUERY_INFORMATION
			continue
		}
		return 0, false, errors.Join(fmt.Errorf("process: query job membership of %d: %w", pid, queryErr), closeErr)
	}
}

func activeProcesses(handles []windows.Handle) ([]windows.Handle, error) {
	active := handles[:0]
	for index, handle := range handles {
		status, err := windows.WaitForSingleObject(handle, 0)
		if err == nil && status == windows.WAIT_OBJECT_0 {
			if err = windows.CloseHandle(handle); err == nil {
				continue
			}
		} else if err == nil && status != uint32(windows.WAIT_TIMEOUT) {
			err = fmt.Errorf("process: job process observation status %d", status)
		}
		if err != nil {
			return append(active, handles[index:]...), err
		}
		active = append(active, handle)
	}
	clear(handles[len(active):])
	return active, nil
}

func (j *Job) verifyObserved(observed uint32) error {
	var accounting struct {
		User, Kernel, PeriodUser, PeriodKernel int64
		Faults, Total, Active, Terminated      uint32
	}
	// Windows may drop notifications when resources run short, so an empty queue proves
	// nothing.
	//nolint:gosec // G103: documented accounting structure, exact size and lifetime.
	err := windows.QueryInformationJobObject(
		j.handle, windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&accounting)), uint32(unsafe.Sizeof(accounting)), nil,
	)
	if err != nil {
		return err
	}
	if accounting.Total != observed || accounting.Active != 0 {
		return fmt.Errorf("process: incomplete job notifications: observed %d of %d, active %d", observed, accounting.Total, accounting.Active)
	}
	return nil
}

func waitProcesses(handles []windows.Handle) error {
	// The job can count zero processes before the last process object is signaled.
	deadline := time.Now().Add(processHandleWaitTimeout)
	for _, handle := range handles {
		remaining := max(0, time.Until(deadline).Milliseconds())
		status, err := windows.WaitForSingleObject(handle, uint32(remaining)) //nolint:gosec // G115: remaining is bounded by the one-second deadline.
		if err != nil {
			return err
		}
		if status != windows.WAIT_OBJECT_0 {
			return fmt.Errorf("process: job process wait status %d", status)
		}
	}
	return nil
}

func (j *Job) wait() error {
	timer := time.NewTimer(jobWaitTimeout)
	defer timer.Stop()
	select {
	case <-j.done:
		return j.err
	case <-timer.C:
		return errors.New("process: job did not finish shutdown")
	}
}

func (j *Job) closeObserverLocked() error {
	err := windows.PostQueuedCompletionStatus(j.port, 0, jobStopKey, nil)
	if err != nil {
		// Closing the port wakes its observer even when posting the stop failed.
		err = errors.Join(err, windows.CloseHandle(j.port))
		<-j.done
	} else {
		<-j.done
		err = windows.CloseHandle(j.port)
	}
	// wait already reported the observation of a started job.
	if j.started || errors.Is(j.err, errJobObservationStopped) {
		return err
	}
	return errors.Join(err, j.err)
}
