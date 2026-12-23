package program_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestStreamDeliversTheProducerOutcomeAfterItsBytes(t *testing.T) {
	cause := errors.New("producer failed")
	wrapped := fmt.Errorf("truncated: %w", io.EOF)
	for _, tc := range []struct {
		name  string
		exit  func() error
		want  error
		state program.TaskState
	}{
		{"EOF", func() error { return io.EOF }, nil, program.TaskSucceeded},
		{"wrapped EOF", func() error { return wrapped }, wrapped, program.TaskFailed},
		{"cancelled", func() error { return context.Canceled }, context.Canceled, program.TaskCancelled},
		{"panic", func() error { panic(cause) }, cause, program.TaskFailed},
		{"Goexit", func() error { runtime.Goexit(); return nil }, program.ErrTaskAborted, program.TaskFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var task *program.Task
				var text strings.Builder
				finals := 0
				err := (program.ScreenConfig{Host: newHost(t), Build: func(rt *program.Runtime) (scene.Element, error) {
					scope, err := rt.NewScope(program.ScopeConfig{})
					if err != nil {
						return scene.Element{}, err
					}
					task, err = scope.StartStream(program.StreamWork{
						Limit: 3,
						Produce: func(_ context.Context, dst io.Writer) error {
							if _, ok := dst.(io.Closer); ok {
								t.Error("producer can close the stream before returning its outcome")
							}
							if _, writeErr := io.WriteString(dst, "ordered"); writeErr != nil {
								return writeErr
							}
							return tc.exit()
						},
						Consume: func(batch program.ByteBatch) {
							text.Write(batch.Data)
							if !batch.Final {
								return
							}
							finals++
							status := task.Snapshot()
							if !errors.Is(batch.Err, tc.want) || !errors.Is(status.Err, batch.Err) || status.State != tc.state || status.Delivery != program.DeliveryDelivered {
								t.Errorf("final batch %v, task %+v", batch.Err, status)
							}
							select {
							case <-task.Settled():
								t.Error("stream settled before its final consumer returned")
							default:
							}
							rt.Quit()
						},
					})
					return scene.NewElement(scene.ElementConfig{}), err
				}}).Run(t.Context())
				testcheck.NoError(t, err)
				<-task.Settled()
				if finals != 1 || text.String() != "ordered" {
					t.Fatalf("received %q with %d final batches", text.String(), finals)
				}
			})
		})
	}
}

func TestStreamScopeCloseReleasesBlockedWritesAndRevokesDelivery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		filled, release := make(chan struct{}), make(chan struct{})
		writeResult := make(chan error, 1)
		var task *program.Task
		err := (program.ScreenConfig{Host: newHost(t), Build: func(rt *program.Runtime) (scene.Element, error) {
			scope, err := rt.NewScope(program.ScopeConfig{})
			if err != nil {
				return scene.Element{}, err
			}
			task, err = scope.StartStream(program.StreamWork{Limit: 1, Produce: func(_ context.Context, dst io.Writer) error {
				_, writeErr := io.WriteString(dst, "a")
				close(filled)
				if writeErr == nil {
					_, writeErr = io.WriteString(dst, "b")
				}
				writeResult <- writeErr
				<-release
				return writeErr
			}, Consume: func(program.ByteBatch) { t.Error("closed scope delivered bytes") }})
			if err != nil {
				return scene.Element{}, err
			}
			<-filled
			scope.Close()
			if writeErr := <-writeResult; !errors.Is(writeErr, program.ErrStopped) {
				t.Errorf("blocked write = %v", writeErr)
			}
			rt.Quit()
			return scene.NewElement(scene.ElementConfig{}), nil
		}}).Run(t.Context())
		testcheck.NoError(t, err)
		<-task.Settled()
		if s := task.Snapshot(); s.State != program.TaskRunning || s.Delivery != program.DeliveryRevoked {
			t.Errorf("noncooperative producer after shutdown = %+v", s)
		}
		close(release)
		<-task.Done()
	})
}

func TestStreamRefusalLeavesCapacityForOrdinaryWork(t *testing.T) {
	err := (program.ScreenConfig{Host: newHost(t), Resources: 2, Build: func(rt *program.Runtime) (scene.Element, error) {
		scope, err := rt.NewScope(program.ScopeConfig{})
		if err != nil {
			return scene.Element{}, err
		}
		task, err := scope.StartStream(program.StreamWork{Limit: 8, Produce: func(context.Context, io.Writer) error {
			t.Error("refused producer started")
			return nil
		}, Consume: func(program.ByteBatch) { t.Error("refused stream delivered") }})
		if task != nil || !errors.Is(err, program.ErrCapacity) {
			t.Errorf("stream admission = %v, %v", task, err)
		}
		_, err = scope.After(0, rt.Quit)
		return scene.NewElement(scene.ElementConfig{}), err
	}}).Run(t.Context())
	testcheck.NoError(t, err)
}

func TestStreamCancellationInterruptsWriteAndDeliversAcceptedPrefix(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var task *program.Task
		var accepted int
		var received strings.Builder
		var finals int
		err := (program.ScreenConfig{Host: newHost(t), Build: func(rt *program.Runtime) (scene.Element, error) {
			scope, err := rt.NewScope(program.ScopeConfig{})
			if err != nil {
				return scene.Element{}, err
			}
			task, err = scope.StartStream(program.StreamWork{
				Limit: 3,
				Produce: func(_ context.Context, dst io.Writer) error {
					n, firstErr := io.WriteString(dst, "abcdef")
					accepted = n
					if next, writeErr := io.WriteString(dst, "more"); next != 0 || !errors.Is(writeErr, context.Canceled) {
						t.Errorf("write after cancellation = (%d, %v)", next, writeErr)
					}
					return firstErr
				},
				Consume: func(batch program.ByteBatch) {
					received.Write(batch.Data)
					if batch.Final {
						finals++
						if !errors.Is(batch.Err, context.Canceled) {
							t.Errorf("final batch error = %v", batch.Err)
						}
						rt.Quit()
					}
				},
			})
			if err != nil {
				return scene.Element{}, err
			}
			// The UI goroutine stays in Build, so only the cancellation can end Write.
			synctest.Wait()
			if !task.Cancel() {
				t.Error("producer did not block at the byte limit")
			}
			synctest.Wait()
			select {
			case <-task.Done():
			default:
				t.Error("writer still needs an owner turn after cancellation")
			}
			return scene.NewElement(scene.ElementConfig{}), nil
		}}).Run(t.Context())
		testcheck.NoError(t, err)
		<-task.Settled()
		status := task.Snapshot()
		if accepted != 3 || received.String() != "abc" || finals != 1 ||
			status.State != program.TaskCancelled || status.Delivery != program.DeliveryDelivered {
			t.Fatalf("accepted %d, delivered %q, finals %d, task %+v", accepted, received.String(), finals, status)
		}
	})
}
