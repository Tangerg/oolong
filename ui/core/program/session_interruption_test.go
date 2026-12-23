package program_test

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// context.WithCancel calls AfterFunc of such a parent, and its stop function when the child
// is canceled.
type sessionParent struct {
	done chan struct{}
	stop func()
}

func (sessionParent) Deadline() (time.Time, bool) { return time.Time{}, false }
func (sessionParent) Err() error                  { return nil }
func (sessionParent) Value(any) any               { return nil }
func (c sessionParent) Done() <-chan struct{}     { return c.done }
func (c sessionParent) AfterFunc(func()) func() bool {
	return func() bool { c.stop(); return true }
}

func TestSessionJoinsAcceptedDisposalWhenParentStopInterrupts(t *testing.T) {
	for _, exit := range []string{"panic", "Goexit"} {
		t.Run(exit, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var dispatcher program.Dispatcher
				var receipt publication.Receipt
				stopped := make(chan struct{})
				disposing, release := make(chan struct{}), make(chan struct{})
				done := make(chan struct{})
				const cause = "interrupted parent stop"
				parent := sessionParent{done: make(chan struct{}), stop: func() {
					close(stopped)
					if err := dispatcher.Post(func() {}); !errors.Is(err, program.ErrStopped) {
						t.Errorf("parent stop could still admit work: %v", err)
					}
					if exit == "Goexit" {
						runtime.Goexit()
					}
					panic(cause)
				}}
				h := newHost(t)
				go func() {
					defer close(done)
					defer func() {
						got := recover()
						if exit == "panic" && got != cause || exit == "Goexit" && got != nil {
							t.Errorf("parent stop exit = %v", got)
						}
					}()
					err := (program.InlineConfig{Host: h, Build: func(rt *program.InlineRuntime) (scene.Element, error) {
						dispatcher = rt.Dispatcher()
						scope, err := rt.NewScope(program.ScopeConfig{})
						if err != nil {
							return scene.Element{}, err
						}
						receipt, err = rt.Publisher().TryPublish(measurer{
							measure: func(int) int { return 1 },
							draw:    func(v grid.View) { v.Text(0, 0, "saved", grid.Style{}) },
						})
						if err != nil {
							return scene.Element{}, err
						}
						task, err := scope.Start(program.Work[int]{
							Run: func(context.Context) (int, error) { return 1, nil },
							Discard: func(int, error) error {
								close(disposing)
								<-release
								return nil
							},
							Apply: func(int, error) { t.Error("revoked result applied") },
						})
						if err != nil {
							return scene.Element{}, err
						}
						<-task.Done()
						rt.Quit()
						return scene.NewElement(scene.ElementConfig{}), nil
					}}).Run(parent)
					t.Errorf("parent interruption returned from Run: %v", err)
				}()
				<-stopped
				<-disposing
				synctest.Wait()
				select {
				case <-done:
					t.Error("session ended before its disposal returned")
				default:
				}
				close(release)
				<-done
				if status := receipt.Snapshot(); status.State != publication.Written {
					t.Errorf("previously accepted output was not written: %+v", status)
				}
				if err := dispatcher.Post(func() {}); !errors.Is(err, program.ErrStopped) {
					t.Errorf("detached dispatcher admitted work: %v", err)
				}
			})
		})
	}
}
