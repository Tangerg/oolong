//go:build windows

package process

import (
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestJobObservationRejectsAnUnrelatedProcess(t *testing.T) {
	job, err := NewJob()
	testcheck.NoError(t, err)
	t.Cleanup(func() {
		if closeErr := job.Close(); closeErr != nil {
			t.Errorf("job.Close: %v", closeErr)
		}
	})
	handle, owned, err := job.observeProcess(windows.GetCurrentProcessId())
	if handle != 0 {
		t.Cleanup(func() {
			if closeErr := windows.CloseHandle(handle); closeErr != nil {
				t.Errorf("windows.CloseHandle: %v", closeErr)
			}
		})
	}
	if err != nil || owned || handle != 0 {
		t.Fatalf("unrelated process acquired job wait ownership: handle=%v owned=%v err=%v", handle, owned, err)
	}
}

func TestJobObservationRefusesIncompleteNotifications(t *testing.T) {
	job, err := NewJob()
	testcheck.NoError(t, err)
	t.Cleanup(func() {
		if closeErr := job.Close(); closeErr != nil {
			t.Errorf("job.Close: %v", closeErr)
		}
	})
	if err := job.verifyObserved(1); err == nil {
		t.Fatal("a notification count different from job accounting proved completion")
	}
}
