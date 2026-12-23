package process_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/process"
)

const stageEnv = "OOLONG_RELAUNCH_STAGE"

// TestRelaunchHelper is the program that the other tests start, because Relaunch replaces
// the process that calls it.
func TestRelaunchHelper(t *testing.T) {
	stage := os.Getenv(stageEnv)
	if stage == "" {
		t.Skip("not the helper: run by TestRelaunch")
	}
	if stage == "invalid" {
		_, err := process.Relaunch([]string{os.Args[0], "-test.run=^$"}, []string{"SETTING=a\x00b"})
		if err != nil {
			fmt.Println("refused invalid environment")
		}
		return
	}
	fmt.Printf("stage=%s pid=%d\n", stage, os.Getpid())
	if stage != "1" {
		return
	}

	env := append(os.Environ(), stageEnv+"=2")
	code, err := process.Relaunch(os.Args, env)
	if err != nil {
		fmt.Printf("relaunch failed: %v\n", err)
		os.Exit(1)
	}
	// Only Windows gets here, with the exit code of the second run.
	os.Exit(code)
}

func relaunchFixture(t *testing.T, stage string) string {
	t.Helper()
	//nolint:gosec // G204: the test executable runs only its relaunch fixture.
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRelaunchHelper$")
	cmd.Env = append(os.Environ(), stageEnv+"="+stage)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("relaunch fixture: %v\n%s", err, out)
	}
	return string(out)
}

func TestRelaunchStartsTheProgramAgain(t *testing.T) {
	out := relaunchFixture(t, "1")
	var stages, pids []string
	for line := range strings.SplitSeq(out, "\n") {
		rest, ok := strings.CutPrefix(line, "stage=")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) != 2 {
			t.Fatalf("unreadable line %q in:\n%s", line, out)
		}
		stages = append(stages, fields[0])
		pids = append(pids, strings.TrimPrefix(fields[1], "pid="))
	}
	if len(pids) != 2 {
		t.Fatalf("the program ran %d times, want 2:\n%s", len(pids), out)
	}
	// The environment of the second run has the name twice, and the last value must win.
	if stages[0] != "1" || stages[1] != "2" {
		t.Fatalf("the runs saw stages %v, want [1 2]:\n%s", stages, out)
	}
	if runtime.GOOS == "windows" {
		return // Windows cannot replace a process.
	}
	if pids[0] != pids[1] {
		t.Errorf("%s then %s: the process was not replaced, it was spawned", pids[0], pids[1])
	}
}

func TestRelaunchPreservesLaunchErrors(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		want error
	}{
		{nil, os.ErrInvalid},
		{[]string{""}, os.ErrInvalid},
		{[]string{"oolong-no-such-program-anywhere"}, exec.ErrNotFound},
	} {
		if _, err := process.Relaunch(tc.argv, nil); !errors.Is(err, tc.want) {
			t.Errorf("Relaunch(%q) error = %v, want %v", tc.argv, err, tc.want)
		}
	}
}

func TestRelaunchRejectsANulEnvironment(t *testing.T) {
	if out := relaunchFixture(t, "invalid"); !strings.Contains(out, "refused invalid environment") {
		t.Fatalf("invalid environment started a program: %q", out)
	}
}
