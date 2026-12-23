package preparation_test

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/preparation"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// A source streams into a document, the queue renders it in the background, and the
// transcript is painted once everything in it has a layout. Validate only checks the
// configuration, where an application calls Run.
func Example() {
	var render content.Renderer // such as the one a markdown.Look returns

	app := program.InlineConfig{Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		scope, err := runtime.NewScope(program.ScopeConfig{})
		if err != nil {
			return scene.Element{}, err
		}
		queue := preparation.New(preparation.Config{Runtime: runtime.Runtime, Scope: scope})
		transcript := base.NewTranscript(base.TranscriptConfig{Publisher: runtime.Publisher()})
		document, err := content.NewStreamDocument(content.StreamConfig{})
		if err != nil {
			return scene.Element{}, err
		}
		if _, err = transcript.AddDocument(document); err != nil {
			return scene.Element{}, err
		}
		if _, err = scope.StartStream(program.StreamWork{
			Produce: func(_ context.Context, out io.Writer) error {
				_, writeErr := io.WriteString(out, "# A title\n\nSome text.\n")
				return writeErr
			},
			Consume: func(batch program.ByteBatch) {
				cause := errors.Join(batch.Err, document.Append(batch.Data))
				if batch.Final || cause != nil {
					_ = document.End(cause)
				}
				queue.Prepare(document, render)
			},
		}); err != nil {
			return scene.Element{}, err
		}
		return transcript.Element(), runtime.SetFramePreparation(func(width, _ int) (bool, error) {
			return queue.Ready(width, transcript)
		})
	}}
	fmt.Println(app.Validate())
	// Output: <nil>
}
