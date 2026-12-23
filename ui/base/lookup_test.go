package base_test

import (
	"context"
	"runtime"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
)

// inquiries is a source that lets a test answer each question when it wants to.
type inquiries[Q, R any] []inquiry[Q, R]

// inquiry is one question. Its ended is the Err of the context the question came with.
type inquiry[Q, R any] struct {
	query   Q
	ended   func() error
	deliver func(R)
}

func (i *inquiries[Q, R]) source(ctx context.Context, query Q, deliver func(R)) {
	*i = append(*i, inquiry[Q, R]{query, ctx.Err, deliver})
}

func (i inquiries[Q, R]) last() inquiry[Q, R] { return i[len(i)-1] }

func (i inquiries[Q, R]) queries() []Q {
	queries := make([]Q, len(i))
	for at, asked := range i {
		queries[at] = asked.query
	}
	return queries
}

func TestOnlyTheLatestQuestionIsAnsweredAndOnce(t *testing.T) {
	var asked inquiries[string, string]
	var answers []string
	lookup := base.NewLookup(base.LookupConfig[string, string]{
		Source: asked.source, Answered: func(query, answer string) { answers = append(answers, query+"="+answer) },
	})
	if _, waiting := lookup.Pending(); waiting {
		t.Fatal("waiting before anything was asked")
	}
	// The same question twice: only the second one may have an answer.
	for range 2 {
		if !lookup.Ask("a") {
			t.Fatal("a question without an answer is not waiting")
		}
	}
	if asked[0].ended() == nil || asked[1].ended() != nil {
		t.Fatalf("contexts = %v, %v; want only the older one ended", asked[0].ended(), asked[1].ended())
	}
	asked[0].deliver("late")
	if query, waiting := lookup.Pending(); !waiting || query != "a" || len(answers) != 0 {
		t.Fatalf("a late answer settled the newer question: %q, %t, answers %q", query, waiting, answers)
	}
	asked[1].deliver("first")
	asked[1].deliver("second")
	if _, waiting := lookup.Pending(); waiting || !slices.Equal(answers, []string{"a=first"}) || asked[1].ended() == nil {
		t.Fatalf("answers = %q, waiting = %t, context = %v", answers, waiting, asked[1].ended())
	}

	lookup.Ask("b")
	lookup.Stop()
	asked[2].deliver("late")
	if _, waiting := lookup.Pending(); waiting || asked[2].ended() == nil || len(answers) != 1 {
		t.Fatalf("a stopped question was answered: %q", answers)
	}
}

func TestAskReportsWhetherItsOwnQuestionIsStillWaiting(t *testing.T) {
	var lookup *base.Lookup[string, string]
	var answers []string
	lookup = base.NewLookup(base.LookupConfig[string, string]{
		Source: func(_ context.Context, query string, deliver func(string)) {
			switch query {
			case "known":
				deliver("at once")
			case "revised":
				lookup.Ask("newer") //nolint:contextcheck // A question does not end with the one it replaces.
				deliver("late")
			}
		},
		Answered: func(query, answer string) {
			answers = append(answers, query+"="+answer)
			if _, waiting := lookup.Pending(); waiting {
				t.Errorf("%q still waits for the answer it brought", query)
			}
			if query == "known" {
				lookup.Ask("next")
			}
		},
	})
	if lookup.Ask("known") {
		t.Fatal("a question answered before its source returned is still waiting")
	}
	if query, _ := lookup.Pending(); query != "next" || !slices.Equal(answers, []string{"known=at once"}) {
		t.Fatalf("the answer could not ask on: waiting for %q, answers %q", query, answers)
	}
	if lookup.Ask("revised") {
		t.Fatal("a question replaced by its own source is still waiting")
	}
	if query, _ := lookup.Pending(); query != "newer" || len(answers) != 1 {
		t.Fatalf("waiting for %q, answers %q", query, answers)
	}
}

func TestASourceThatDoesNotReturnLeavesNothingWaiting(t *testing.T) {
	for name, interrupt := range map[string]func(){"panic": func() { panic("interrupted") }, "exit": runtime.Goexit} {
		t.Run(name, func(t *testing.T) {
			var asked inquiries[string, string]
			answered := false
			lookup := base.NewLookup(base.LookupConfig[string, string]{
				Source: func(ctx context.Context, query string, deliver func(string)) {
					asked.source(ctx, query, deliver)
					interrupt()
				},
				Answered: func(string, string) { answered = true },
			})
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() { _ = recover() }()
				lookup.Ask("a")
			}()
			<-done
			asked.last().deliver("late")
			if _, waiting := lookup.Pending(); waiting || answered || asked.last().ended() == nil {
				t.Fatalf("waiting = %t, answered = %t, context = %v", waiting, answered, asked.last().ended())
			}
		})
	}
}
