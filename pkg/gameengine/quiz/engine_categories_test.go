package quiz

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/chinmayb/quizz-us/pkg/data"
)

// loadSampleQuestions installs a small question set and restores the previous
// global data when the test ends.
func loadSampleQuestions(t *testing.T) {
	t.Helper()
	prevRefined, prevByTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = prevRefined, prevByTag })

	data.PopulateRefinedData([]data.QuizData{
		{Question: "q1", Answer: "a", Tags: []string{"history"}},   // id 1
		{Question: "q2", Answer: "a", Tags: []string{"sports"}},    // id 2
		{Question: "q3", Answer: "a", Tags: []string{"computers"}}, // id 3
		{Question: "q4", Answer: "a", Tags: []string{"history"}},   // id 4
	})
}

func TestCandidateQuestionIDs(t *testing.T) {
	loadSampleQuestions(t)

	tests := []struct {
		name       string
		categories []string
		want       []string
	}{
		{"single category", []string{"history"}, []string{"1", "4"}},
		{"several categories are a union", []string{"history", "sports"}, []string{"1", "2", "4"}},
		{"case and whitespace are ignored", []string{"  HISTORY "}, []string{"1", "4"}},
		{"no categories means all questions", nil, []string{"1", "2", "3", "4"}},
		{"unknown category falls back to all", []string{"nope"}, []string{"1", "2", "3", "4"}},
		{"known plus unknown uses the known one", []string{"nope", "computers"}, []string{"3"}},
		{"duplicate categories do not repeat ids", []string{"sports", "sports"}, []string{"2"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := candidateQuestionIDs(tc.categories)
			sort.Strings(got)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestProduceQuestions_OnlyReturnsSelectedCategories(t *testing.T) {
	loadSampleQuestions(t)
	engine := newQuizEnginerFor([]string{"history"}, false)

	seen := map[string]bool{}
	for i := 0; i < 60; i++ {
		qs, errs := engine.ProduceQuestions(context.Background(), nil)
		select {
		case q := <-qs:
			if q.Id != "1" && q.Id != "4" {
				t.Fatalf("got question %s outside the history category", q.Id)
			}
			seen[q.Id] = true
		case err := <-errs:
			t.Fatalf("unexpected error: %v", err)
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for a question")
		}
	}
	if len(seen) != 2 {
		t.Fatalf("expected both history questions to come up over 60 draws, saw %v", seen)
	}
}

func TestProduceQuestions_NoQuestionsReturnsError(t *testing.T) {
	prevRefined, prevByTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = prevRefined, prevByTag })
	data.PopulateRefinedData(nil)

	_, errs := newQuizEnginerFor(nil, false).ProduceQuestions(context.Background(), nil)
	select {
	case err := <-errs:
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
	case <-time.After(time.Second):
		t.Fatal("expected an error when there are no questions")
	}

	// broadCastQuestion must surface the error instead of blocking forever.
	done := make(chan error, 1)
	go func() {
		_, err := broadCastQuestion(context.Background(), "NO-SUCH-GAME", newQuizEnginerFor(nil, false))
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected broadCastQuestion to return an error")
		}
	case <-time.After(time.Second):
		t.Fatal("broadCastQuestion blocked with no questions available")
	}
}
