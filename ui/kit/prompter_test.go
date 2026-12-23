package kit_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

func newPrompter(t *testing.T, cfg kit.PrompterConfig) *kit.Prompter {
	t.Helper()
	prompter, err := kit.NewPrompter(cfg)
	testcheck.NoError(t, err)
	return prompter
}

func TestPrompterPrintsLogicalLinesOfAField(t *testing.T) {
	var output strings.Builder
	p := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("yes\n"), Output: &output})
	field, _ := lineField("one\rtwo\r\nthree", "", nil)
	if _, err := p.Ask(formOf(field)); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); !strings.Contains(got, "one\ntwo\nthree") {
		t.Fatalf("printed question = %q", got)
	}
}

func TestPrompterStopsAfterAnOwnersPartialFailure(t *testing.T) {
	problem := errors.New("accepted change has a later failure")
	for _, outcome := range []scene.ActionState{scene.Applied, scene.Started} {
		requests := 0
		answer := base.NewValue(base.ValueConfig[bool]{Change: func(context.Context, bool) (scene.ActionState, error) {
			requests++
			return outcome, problem
		}})
		field := base.NewField(base.FieldConfig{Control: yesOrNo(answer)})
		prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("yes\nnext\n"), Output: io.Discard})
		form := base.NewForm(base.FormConfig{Fields: []*base.Field{field}, Submit: func(base.SubmissionID) (scene.ActionState, error) {
			t.Error("a partial failure submitted the form")
			return scene.Applied, nil
		}})
		if _, err := prompter.Ask(form); !errors.Is(err, base.ErrReplyUnavailable) || !errors.Is(err, problem) || requests != 1 {
			t.Fatalf("%v: the owner's failure was retried or lost: %v, requests=%d", outcome, err, requests)
		}
		if answer.Get() != (outcome == scene.Applied) {
			t.Fatalf("%v: failed collection rolled back what its owner accepted: %v", outcome, answer.Get())
		}
		next, line := lineField("", "", nil)
		if _, err := prompter.Ask(formOf(next)); err != nil || line.Text() != "next" {
			t.Fatalf("%v: the failure consumed the next answer: text=%q, error=%v", outcome, line.Text(), err)
		}
	}
}

// Numbers name a row of the scene. A question that has to be answered in words prints
// each option it can be answered with, and says so when it cannot be asked at all.
func TestPrompterAsksEveryKindOfFieldInWords(t *testing.T) {
	size := base.NewSelect(base.SelectConfig[string]{Items: base.Options("small", "large")})
	extras := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("soy", "cream", "syrup")})
	shots := base.NewSlider(base.SliderConfig{Minimum: 1, Maximum: 4})
	hot := yesOrNo(nil)
	fieldFor := func(label string, control base.Control) *base.Field {
		return base.NewField(base.FieldConfig{Label: label, Control: control})
	}
	name, line := lineField("Name", "", nil)
	var output strings.Builder
	prompter := newPrompter(t, kit.PrompterConfig{
		Input: strings.NewReader("Ada\nlarge\n1,3\n9\n3\nyes\n"), Output: &output,
	})
	_, err := prompter.Ask(formOf(name, fieldFor("Size", size), fieldFor("Extras", extras), fieldFor("Shots", shots), fieldFor("Hot", hot)))
	testcheck.NoError(t, err)
	if line.Text() != "Ada" || size.Value() != "large" || !slices.Equal(extras.Taken(), []string{"soy", "syrup"}) || shots.Value() != 3 || !hot.Value() {
		t.Fatalf("answers = %q %q %q %d %v", line.Text(), size.Value(), extras.Taken(), shots.Value(), hot.Value())
	}
	want := "Name\n> Size: 1) small 2) large\n> Extras: 1) soy 2) cream 3) syrup — several, separated by commas\n> " +
		"Shots (1 to 4)\n> 9 is not between 1 and 4\nShots (1 to 4)\n> Hot (yes/no)\n> "
	if got := output.String(); got != want {
		t.Fatalf("asked %q, want %q", got, want)
	}
}

func TestPrompterReportsAFieldThatCannotBeAnsweredInWords(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"one"}, Key: func(item string) string { return item }})
	input := strings.NewReader("one\n")
	form := formOf(base.NewField(base.FieldConfig{Label: "Pick", Control: list}))
	_, err := newPrompter(t, kit.PrompterConfig{Input: input, Output: io.Discard}).Ask(form)
	if err == nil || !strings.Contains(err.Error(), `"Pick" cannot be answered in words`) {
		t.Fatalf("error = %v", err)
	}
	if input.Len() != len("one\n") {
		t.Fatal("a question that was never asked consumed an answer")
	}
}

func TestPrompterRetainsInputAcrossForms(t *testing.T) {
	prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("first\nsecond\n"), Output: io.Discard})
	for _, want := range []string{"first", "second"} {
		field, line := lineField("", "", nil)
		form := formOf(field)
		result, err := prompter.Ask(form)
		if err != nil || result.State != scene.Applied || line.Text() != want {
			t.Fatalf("answer=%q result=%v err=%v, want %q", line.Text(), result, err, want)
		}
	}
}

func TestPrompterHasNoImplicitScannerBudget(t *testing.T) {
	answer := strings.Repeat("x", 64<<10)
	field, line := lineField("", "", nil)
	prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader(answer + "\n"), Output: io.Discard})
	result, err := prompter.Ask(formOf(field))
	if err != nil || result.State != scene.Applied || line.Text() != answer {
		t.Fatalf("length=%d state=%v err=%v", len(line.Text()), result.State, err)
	}
}

func TestPrompterCountsAnswersWithoutLineEndings(t *testing.T) {
	bufferBytes := bufio.NewReader(strings.NewReader("")).Size()
	for _, size := range []int{0, 1, bufferBytes - 1, bufferBytes, bufferBytes + 1} {
		for _, ending := range []string{"\n", "\r\n", "", "\r"} {
			if size == 0 && ending == "" {
				continue
			}
			answer := strings.Repeat("x", size)
			field, line := lineField("", "", nil)
			prompter := newPrompter(t, kit.PrompterConfig{
				Input: strings.NewReader(answer + ending), Output: io.Discard, MaxAnswerBytes: max(1, size),
			})
			result, err := prompter.Ask(formOf(field))
			if err != nil || result.State != scene.Applied || line.Text() != answer {
				t.Errorf("size=%d ending=%q: length=%d state=%v err=%v", size, ending, len(line.Text()), result.State, err)
			}
		}
	}
}

func TestPrompterDiscardsOneOversizedAnswerAndPreservesTheNext(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n"} {
		input := strings.Repeat("x", 64<<10) + ending + "next\n"
		prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader(input), Output: io.Discard, MaxAnswerBytes: 4})
		field, line := lineField("", "untouched", nil)
		form := formOf(field)
		if _, err := prompter.Ask(form); !errors.Is(err, kit.ErrAnswerTooLong) {
			t.Fatalf("oversized answer err=%v", err)
		}
		if line.Text() != "untouched" {
			t.Fatal("oversized answer reached the field")
		}
		result, err := prompter.Ask(form)
		if err != nil || result.State != scene.Applied || line.Text() != "next" {
			t.Fatalf("following answer=%q state=%v err=%v", line.Text(), result.State, err)
		}
	}
}

func TestPrompterLimitsBytesBeforeFieldNormalization(t *testing.T) {
	for _, test := range []struct {
		name   string
		answer string
		limit  int
		fits   bool
	}{
		{"exact UTF-8 bytes", "界", 3, true},
		{"split UTF-8 budget", "界", 2, false},
		{"combining cluster", "a\u0301", 2, false},
		{"internal carriage return", "a\rb", 2, false},
		{"discarded control", "a\x00b", 2, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, ending := range []string{"\n", "\r\n", ""} {
				field, line := lineField("", "untouched", nil)
				prompter := newPrompter(t, kit.PrompterConfig{
					Input: iotest.OneByteReader(strings.NewReader(test.answer + ending)), Output: io.Discard, MaxAnswerBytes: test.limit,
				})
				result, err := prompter.Ask(formOf(field))
				if test.fits {
					if err != nil || result.State != scene.Applied || line.Text() != test.answer {
						t.Fatalf("ending=%q answer=%q state=%v err=%v", ending, line.Text(), result.State, err)
					}
				} else if !errors.Is(err, kit.ErrAnswerTooLong) || line.Text() != "untouched" {
					t.Fatalf("ending=%q answer=%q err=%v", ending, line.Text(), err)
				}
			}
		})
	}
}

type promptWriteFunc func([]byte) (int, error)

func (f promptWriteFunc) Write(p []byte) (int, error) { return f(p) }

func TestPrompterDoesNotReadAnAnswerAfterPromptOutputFails(t *testing.T) {
	for _, failedText := range []string{"Name", "Required", "> "} {
		t.Run(failedText, func(t *testing.T) {
			failure := errors.New("output failed")
			fail := true
			output := promptWriteFunc(func(p []byte) (int, error) {
				if fail && strings.Contains(string(p), failedText) {
					return 0, failure
				}
				return len(p), nil
			})
			input := strings.NewReader("answer\n")
			prompter := newPrompter(t, kit.PrompterConfig{Input: input, Output: output})
			field, line := lineField("Name\nRequired", "untouched", nil)
			form := formOf(field)
			if _, err := prompter.Ask(form); !errors.Is(err, failure) {
				t.Fatalf("output error=%v", err)
			}
			if line.Text() != "untouched" || input.Len() != len("answer\n") {
				t.Fatalf("failed prompt consumed input: field=%q remaining=%d", line.Text(), input.Len())
			}
			fail = false
			result, err := prompter.Ask(form)
			if err != nil || result.State != scene.Applied || line.Text() != "answer" {
				t.Fatalf("recovered output: answer=%q state=%v err=%v", line.Text(), result.State, err)
			}
		})
	}
}

func TestPrompterRefusesShortPromptWritesBeforeReadingAnAnswer(t *testing.T) {
	for _, shortText := range []string{"Name", "Required", "> "} {
		t.Run(shortText, func(t *testing.T) {
			output := promptWriteFunc(func(p []byte) (int, error) {
				if strings.Contains(string(p), shortText) {
					return len(p) - 1, nil
				}
				return len(p), nil
			})
			input := strings.NewReader("answer\n")
			prompter := newPrompter(t, kit.PrompterConfig{Input: input, Output: output})
			field, line := lineField("Name\nRequired", "untouched", nil)
			form := formOf(field)
			if _, err := prompter.Ask(form); !errors.Is(err, io.ErrShortWrite) {
				t.Fatalf("short prompt write = %v, want io.ErrShortWrite", err)
			}
			if line.Text() != "untouched" || input.Len() != len("answer\n") {
				t.Fatalf("incomplete prompt consumed input: field=%q remaining=%d", line.Text(), input.Len())
			}
		})
	}
}

func TestPrompterDoesNotRetryAfterShortValidationOutput(t *testing.T) {
	output := promptWriteFunc(func(p []byte) (int, error) {
		if strings.Contains(string(p), "invalid") {
			return 0, nil
		}
		return len(p), nil
	})
	field, line := lineField("", "", func(answer string) error {
		if answer == "bad" {
			return errors.New("invalid answer")
		}
		return nil
	})
	form := formOf(field)
	prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("bad\ngood\n"), Output: output})
	if _, err := prompter.Ask(form); !errors.Is(err, io.ErrShortWrite) || line.Text() != "bad" {
		t.Fatalf("short validation output: answer=%q err=%v", line.Text(), err)
	}
	result, err := prompter.Ask(form)
	if err != nil || result.State != scene.Applied || line.Text() != "good" {
		t.Fatalf("following answer=%q state=%v err=%v", line.Text(), result.State, err)
	}
}

func TestPrompterPreservesTheNextAnswerWhenValidationOutputFails(t *testing.T) {
	failure := errors.New("output failed")
	output := promptWriteFunc(func(p []byte) (int, error) {
		if strings.Contains(string(p), "invalid") {
			return 0, failure
		}
		return len(p), nil
	})
	field, line := lineField("", "", func(answer string) error {
		if answer == "bad" {
			return errors.New("invalid answer")
		}
		return nil
	})
	form := formOf(field)
	prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("bad\ngood\n"), Output: output})
	if _, err := prompter.Ask(form); !errors.Is(err, failure) || line.Text() != "bad" {
		t.Fatalf("rejected answer=%q err=%v", line.Text(), err)
	}
	result, err := prompter.Ask(form)
	if err != nil || result.State != scene.Applied || line.Text() != "good" {
		t.Fatalf("following answer=%q state=%v err=%v", line.Text(), result.State, err)
	}
}

func TestPrompterCanContinueAfterAValidationPanic(t *testing.T) {
	const failure = "validation panicked"
	first, _ := lineField("", "", func(string) error { panic(failure) })
	second, two := lineField("", "", nil)
	prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("first\nsecond\n"), Output: io.Discard})
	func() {
		defer func() {
			if got := recover(); got != failure {
				t.Fatalf("panic=%v, want %v", got, failure)
			}
		}()
		_, _ = prompter.Ask(formOf(first))
	}()
	result, err := prompter.Ask(formOf(second))
	if err != nil || result.State != scene.Applied || two.Text() != "second" {
		t.Fatalf("following answer=%q state=%v err=%v", two.Text(), result.State, err)
	}
}

type promptReadFailure struct{ err error }

func (r promptReadFailure) Read([]byte) (int, error) { return 0, r.err }

func TestPrompterPreservesInputFailureWithoutSubmittingPartialAnswers(t *testing.T) {
	failure := errors.New("input failed")
	for _, limit := range []int{0, 2} {
		field, line := lineField("", "untouched", nil)
		prompter := newPrompter(t, kit.PrompterConfig{
			Input: io.MultiReader(strings.NewReader("partial"), promptReadFailure{failure}), Output: io.Discard, MaxAnswerBytes: limit,
		})
		_, err := prompter.Ask(formOf(field))
		if !errors.Is(err, failure) || line.Text() != "untouched" {
			t.Fatalf("limit=%d err=%v answer=%q", limit, err, line.Text())
		}
		if limit != 0 && !errors.Is(err, kit.ErrAnswerTooLong) {
			t.Fatalf("input failure hid the exceeded budget: %v", err)
		}
	}
}

func TestPrompterRejectsReentrantQuestionCollection(t *testing.T) {
	prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("first\nsecond\n"), Output: io.Discard})
	second, two := lineField("", "", nil)
	secondForm := formOf(second)
	first, _ := lineField("", "", func(string) error {
		_, err := prompter.Ask(secondForm)
		if !errors.Is(err, kit.ErrPromptActive) {
			t.Errorf("nested collection err=%v", err)
		}
		return nil
	})
	if _, err := prompter.Ask(formOf(first)); err != nil {
		t.Fatal(err)
	}
	if two.Text() != "" {
		t.Fatal("reentrant call consumed another form's answer")
	}
	if _, err := prompter.Ask(secondForm); err != nil || two.Text() != "second" {
		t.Fatalf("following collection answer=%q err=%v", two.Text(), err)
	}
}

func TestPrompterValidatesItsInputBoundary(t *testing.T) {
	var absent *strings.Reader
	var absentOutput *strings.Builder
	for _, cfg := range []kit.PrompterConfig{
		{Output: io.Discard},
		{Input: strings.NewReader("")},
		{Input: absent, Output: io.Discard},
		{Input: strings.NewReader(""), Output: absentOutput},
		{Input: strings.NewReader(""), Output: io.Discard, MaxAnswerBytes: -1},
	} {
		if prompter, err := kit.NewPrompter(cfg); err == nil || prompter != nil {
			t.Fatalf("invalid construction returned %v, %v", prompter, err)
		}
	}
	for _, prompter := range []*kit.Prompter{{}} {
		if _, err := prompter.Ask(nil); err == nil {
			t.Fatal("uninitialized prompter accepted a call")
		}
	}
	field, _ := lineField("", "", nil)
	prompter := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader(""), Output: io.Discard})
	if _, err := prompter.Ask(nil); err == nil {
		t.Fatal("a missing form was reported as an unchanged submission")
	}
	if _, err := prompter.Ask(formOf(field)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("unanswered field err=%v", err)
	}
}
