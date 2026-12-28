//go:build windows

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	jobCreationAttributeCount = 2
	jobListAttribute          = 0x0002000d
)

// JobStartConfig describes a launcher. Path is resolved by exec.LookPath in the caller's
// directory; Dir is the directory of the child. Empty Args means Path. All three files are
// required. Args and the files must stay unchanged until Start returns.
type JobStartConfig struct {
	Path   string
	Args   []string
	Dir    string
	Stdin  *os.File
	Stdout *os.File
	Stderr *os.File
}

// Start creates the launcher inside the job and gives it no other handle than the three
// files. The caller must reap the process and close the job. If Start fails, it has ended
// and reaped any process it created; a failure before that can be retried on the same job.
func (j *Job) Start(cfg JobStartConfig) (*os.Process, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := j.usableLocked(); err != nil {
		return nil, err
	}
	if j.started {
		return nil, fmt.Errorf("process: job already admitted a launcher: %w", os.ErrInvalid)
	}
	if cfg.Path == "" || cfg.Stdin == nil || cfg.Stdout == nil || cfg.Stderr == nil {
		return nil, fmt.Errorf("process: incomplete job launch: %w", os.ErrInvalid)
	}
	child, err := j.startLocked(cfg)
	if err == nil || !j.started {
		return child, err
	}
	stopErr := windows.TerminateJobObject(j.handle, jobTerminatedExitCode)
	var waitErr error
	if child != nil {
		_, waitErr = child.Wait()
	}
	return nil, errors.Join(err, stopErr, waitErr, j.wait())
}

func (j *Job) startLocked(cfg JobStartConfig) (_ *os.Process, err error) {
	command, err := newLaunchCommand(cfg)
	if err != nil {
		return nil, err
	}
	var handles []windows.Handle
	defer func() {
		for _, handle := range handles {
			err = errors.Join(err, windows.CloseHandle(handle))
		}
	}()
	for _, file := range []*os.File{cfg.Stdin, cfg.Stdout, cfg.Stderr} {
		var handle windows.Handle
		current := windows.CurrentProcess()
		err = windows.DuplicateHandle(current, windows.Handle(file.Fd()), current, &handle, 0, true, windows.DUPLICATE_SAME_ACCESS)
		runtime.KeepAlive(file)
		if err != nil {
			return nil, err
		}
		handles = append(handles, handle)
	}
	attributes, err := windows.NewProcThreadAttributeList(jobCreationAttributeCount)
	if err != nil {
		return nil, err
	}
	defer attributes.Delete()
	if err = j.confineLocked(attributes, handles); err != nil {
		return nil, err
	}
	startup := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput, startup.StdOutput, startup.StdErr = handles[0], handles[1], handles[2]
	const flags = windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_NO_WINDOW
	var info windows.ProcessInformation
	err = windows.CreateProcess(command.executable, command.line, nil, nil, true, flags, nil, command.directory, &startup.StartupInfo, &info)
	if err != nil {
		return nil, err
	}
	j.started = true
	defer func() { err = errors.Join(err, windows.CloseHandle(info.Thread), windows.CloseHandle(info.Process)) }()
	return os.FindProcess(int(info.ProcessId))
}

// confineLocked lets the child inherit only handles and creates it inside the job. Assigning
// the job later would let the launcher create a process outside it.
func (j *Job) confineLocked(attributes *windows.ProcThreadAttributeListContainer, handles []windows.Handle) error {
	size := uintptr(len(handles)) * unsafe.Sizeof(handles[0])
	//nolint:gosec // G103: the attribute container retains the inherited handles until CreateProcess returns.
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), size); err != nil {
		return err
	}
	//nolint:gosec // G103: a live job handle retained by the attribute container.
	return attributes.Update(jobListAttribute, unsafe.Pointer(&j.handle), unsafe.Sizeof(j.handle))
}

// launchCommand is the text of a JobStartConfig as CreateProcess takes it. A nil directory
// is that of the caller.
type launchCommand struct {
	executable, line, directory *uint16
}

func newLaunchCommand(cfg JobStartConfig) (launchCommand, error) {
	path, err := exec.LookPath(cfg.Path)
	if err != nil {
		return launchCommand{}, err
	}
	if path, err = filepath.Abs(path); err != nil {
		return launchCommand{}, err
	}
	var command launchCommand
	if command.executable, err = windows.UTF16PtrFromString(path); err != nil {
		return launchCommand{}, err
	}
	args := cfg.Args
	if len(args) == 0 {
		args = []string{cfg.Path}
	}
	if command.line, err = windows.UTF16PtrFromString(windows.ComposeCommandLine(args)); err != nil {
		return launchCommand{}, err
	}
	if cfg.Dir != "" {
		if command.directory, err = windows.UTF16PtrFromString(cfg.Dir); err != nil {
			return launchCommand{}, err
		}
	}
	return command, nil
}
