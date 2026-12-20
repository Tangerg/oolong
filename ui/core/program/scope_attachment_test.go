package program_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestScopeAdmissionReportsTheCancellationCause(t *testing.T) {
	screen := program.ScreenConfig{
		Host: newHost(t),
		Build: func(runtime *program.Runtime) (scene.Element, error) {
			parent, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			scope, err := runtime.NewScope(program.ScopeConfig{Context: parent})
			if err != nil {
				return scene.Element{}, err
			}
			defer scope.Close()
			cause := errors.New("session ended")
			cancel(cause)
			<-scope.Context().Done()
			task, err := scope.Start(program.Work[int]{Run: func(context.Context) (int, error) { return 1, nil }})
			if task != nil || !errors.Is(err, program.ErrScopeClosed) || !errors.Is(err, cause) {
				return scene.Element{}, fmt.Errorf("start after cancellation lost the closed scope or session cause: %w", err)
			}
			timer, err := scope.After(0, func() { t.Error("cancelled timer ran") })
			if timer != nil || !errors.Is(err, cause) {
				return scene.Element{}, fmt.Errorf("timer after cancellation lost the session cause: %w", err)
			}
			runtime.Quit()
			return scene.NewElement(scene.ElementConfig{}), nil
		},
	}
	testcheck.NoError(t, screen.Run(t.Context()))
}

func TestScopeRejectsAnAttachmentDuringBuild(t *testing.T) {
	screen := program.ScreenConfig{
		Host: newHost(t), Resources: 1,
		Build: func(runtime *program.Runtime) (scene.Element, error) {
			element := scene.NewElement(scene.ElementConfig{})
			lease := element.Attachment()
			if invalid, scopeErr := runtime.NewScope(program.ScopeConfig{Attachment: &lease}); invalid != nil || !errors.Is(scopeErr, program.ErrScopeClosed) {
				return scene.Element{}, fmt.Errorf("scope for an unattached element: %v, %w", invalid, scopeErr)
			}
			scope, scopeErr := runtime.NewScope(program.ScopeConfig{})
			if scopeErr != nil {
				return scene.Element{}, scopeErr
			}
			scope.Close()
			runtime.Quit()
			return element, nil
		},
	}
	testcheck.NoError(t, screen.Run(t.Context()))
}

func TestScopeAttachmentSeparatesTheSessionFromAnExplicitMount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		child := scene.NewElement(scene.ElementConfig{})
		group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: child}}})
		ready := make(chan *program.Runtime, 1)
		startOn(t, newHost(t), func(runtime *program.Runtime) (scene.Element, error) {
			ready <- runtime
			return group.Element(), nil
		})
		runtime := <-ready
		var mountedTask, sessionTask *program.Task
		var mountedApplied, sessionApplied bool
		runErr := runtime.Dispatcher().Invoke(t.Context(), func() error {
			empty := scene.Attachment{}
			invalid, err := runtime.NewScope(program.ScopeConfig{Attachment: &empty})
			if invalid != nil {
				invalid.Close()
				return errors.New("an explicit empty attachment acquired a scope")
			}
			if !errors.Is(err, program.ErrScopeClosed) {
				return errors.Join(errors.New("empty attachment must return ErrScopeClosed"), err)
			}
			session, err := runtime.NewScope(program.ScopeConfig{})
			if err != nil {
				return err
			}
			lease := child.Attachment()
			mounted, err := runtime.NewScope(program.ScopeConfig{Attachment: &lease})
			if err != nil {
				return err
			}
			lease = scene.Attachment{}
			mountedTask, err = mounted.Start(program.Work[bool]{
				Run:   func(context.Context) (bool, error) { return true, nil },
				Apply: func(bool, error) { mountedApplied = true },
			})
			if err != nil {
				return fmt.Errorf("changing the caller's lease copy revoked the mount: %w", err)
			}
			if err = group.Set(); err != nil {
				return err
			}
			_, err = mounted.Start(program.Work[bool]{Run: func(context.Context) (bool, error) { return true, nil }})
			if !errors.Is(err, program.ErrScopeClosed) {
				return errors.Join(errors.New("start after detachment must return ErrScopeClosed"), err)
			}
			sessionTask, err = session.Start(program.Work[bool]{
				Run:   func(context.Context) (bool, error) { return true, nil },
				Apply: func(value bool, workErr error) { sessionApplied = value && workErr == nil },
			})
			return err
		})
		testcheck.NoError(t, runErr)
		<-mountedTask.Done()
		<-mountedTask.Settled()
		<-sessionTask.Settled()
		if status := mountedTask.Snapshot(); mountedApplied || status.State != program.TaskSucceeded || status.Delivery != program.DeliveryRevoked {
			t.Fatalf("detached task = %+v, applied = %v", status, mountedApplied)
		}
		if status := sessionTask.Snapshot(); !sessionApplied || status.Delivery != program.DeliveryDelivered {
			t.Fatalf("session task = %+v, applied = %v", status, sessionApplied)
		}
	})
}
