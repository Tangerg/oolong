package kit

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

var (
	ErrAnswerTooLong = errors.New("kit: answer exceeds byte limit")
	ErrPromptActive  = errors.New("kit: a form is already being answered")
)

type PrompterConfig struct {
	Input  io.Reader
	Output io.Writer
	// MaxAnswerBytes limits an answer without its line ending. Zero means no limit.
	MaxAnswerBytes int
}

// Prompter asks the questions of forms in words over one input and output. Use the same one
// for all forms, because it may have read ahead, and for one form at a time. It does not
// close its input or output. A Prompter must not be copied after first use.
type Prompter struct {
	_              identity.NoCopy
	input          *bufio.Reader
	output         io.Writer
	maxAnswerBytes int
	asking         bool
}

func NewPrompter(cfg PrompterConfig) (*Prompter, error) {
	if identity.IsNil(cfg.Input) || identity.IsNil(cfg.Output) {
		return nil, errors.New("kit: prompting requires input and output")
	}
	if cfg.MaxAnswerBytes < 0 {
		return nil, errors.New("kit: negative answer byte limit")
	}
	return &Prompter{input: bufio.NewReader(cfg.Input), output: cfg.Output, maxAnswerBytes: cfg.MaxAnswerBytes}, nil
}

// Ask asks for every field and submits the form. An answer that cannot be parsed or fails
// its check is asked for again. Any other error ends the form without submitting it. An
// answer that is too long is skipped up to its end and returns [ErrAnswerTooLong]. Only a
// bare [io.EOF] completes an answer without a line ending.
func (p *Prompter) Ask(form *base.Form) (scene.ActionResult[base.SubmissionID], error) {
	if p.input == nil {
		return scene.ActionResult[base.SubmissionID]{}, errors.New("kit: uninitialized prompter")
	}
	if p.asking {
		return scene.ActionResult[base.SubmissionID]{}, ErrPromptActive
	}
	if form == nil {
		return scene.ActionResult[base.SubmissionID]{}, errors.New("kit: Ask requires a form")
	}
	p.asking = true
	defer func() { p.asking = false }()
	return form.SubmitWith(p.ask)
}

const answerPrompt = "> "

func (p *Prompter) ask(field *base.Field) error {
	for {
		question, spoken := field.Ask()
		if !spoken {
			return fmt.Errorf("kit: %q cannot be answered in words", field.Label())
		}
		if err := writeAnswerLines(p.output, question); err != nil {
			return err
		}
		if err := writePromptText(p.output, answerPrompt); err != nil {
			return err
		}
		answer, err := p.readAnswer()
		if err == io.EOF { //nolint:errorlint // Only bare EOF means an absent answer; wrapped and joined read failures must survive.
			return fmt.Errorf("kit: %q was left unanswered: %w", field.Label(), io.ErrUnexpectedEOF)
		}
		if err != nil {
			return err
		}
		if err := field.Reply(answer); err == nil {
			return nil
		} else if errors.Is(err, base.ErrReplyUnavailable) || errors.Is(err, base.ErrValidationSuperseded) {
			return err
		} else if printed := writeAnswerLines(p.output, err.Error()); printed != nil {
			return printed
		}
	}
}

func (p *Prompter) readAnswer() (string, error) {
	line := answerLine{limit: p.maxAnswerBytes}
	// ReadSlice can also return an ErrBufferFull of the reader itself. ReadByte keeps the
	// two apart.
	for {
		value, err := p.input.ReadByte()
		if err == io.EOF {
			if !line.empty() {
				return line.result()
			}
			return "", err
		}
		if err != nil {
			_, limitErr := line.result()
			return "", errors.Join(err, limitErr)
		}
		if value == '\n' {
			return line.result()
		}
		line.append(value)
	}
}

type answerLine struct {
	text           strings.Builder
	limit          int
	tooLong        bool
	carriageReturn bool
}

func (l *answerLine) empty() bool {
	return l.text.Len() == 0 && !l.carriageReturn && !l.tooLong
}

func (l *answerLine) append(value byte) {
	if l.carriageReturn {
		l.write('\r')
	}
	// Hold a carriage return back until the next byte shows whether it belongs to the line
	// ending.
	l.carriageReturn = value == '\r'
	if !l.carriageReturn {
		l.write(value)
	}
}

func (l *answerLine) write(value byte) {
	if l.tooLong {
		return
	}
	if l.limit > 0 && l.text.Len() == l.limit {
		l.tooLong = true
		l.text.Reset()
		return
	}
	l.text.WriteByte(value)
}

func (l *answerLine) result() (string, error) {
	if l.tooLong {
		return "", ErrAnswerTooLong
	}
	return l.text.String(), nil
}

// writeAnswerLines removes control characters, because the text of a field can come from
// outside.
func writeAnswerLines(out io.Writer, message string) error {
	for line := range text.LogicalLines(message) {
		if err := writePromptText(out, text.Printable(line)+"\n"); err != nil {
			return err
		}
	}
	return nil
}

// writePromptText fails on a short write, so that no answer is read for half a question.
func writePromptText(out io.Writer, message string) error {
	_, err := io.Copy(out, strings.NewReader(message))
	return err
}
