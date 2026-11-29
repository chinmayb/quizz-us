package quiz

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/chinmayb/quizz-us/pkg/data"
)

func loadMixedQuestions(t *testing.T) {
	t.Helper()
	refined, byTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = refined, byTag })
	data.PopulateRefinedData([]data.QuizData{
		{Question: "q1", Answer: "a", Options: []string{"a", "b"}, Tags: []string{"history"}}, // 1 MC
		{Question: "q2", Answer: "a", Tags: []string{"history"}},                              // 2 free
		{Question: "q3", Answer: "a", Options: []string{"a", "c"}, Tags: []string{"sports"}},  // 3 MC
		{Question: "q4", Answer: "a", Tags: []string{"sports"}},                               // 4 free
	})
}

func TestCandidateQuestionIDs_MultipleChoice(t *testing.T) {
	loadMixedQuestions(t)
	tests := []struct {
		name       string
		categories []string
		mc         bool
		want       []string
	}{
		{"free text uses every question in the category", []string{"history"}, false, []string{"1", "2"}},
		{"multiple choice keeps only questions with options", []string{"history"}, true, []string{"1"}},
		{"multiple choice across categories", []string{"history", "sports"}, true, []string{"1", "3"}},
		{"multiple choice with no categories", nil, true, []string{"1", "3"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CandidateQuestionIDs(tc.categories, tc.mc)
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

func TestCandidateQuestionIDs_MultipleChoiceNoneAvailable(t *testing.T) {
	loadSampleQuestions(t) // no options anywhere
	if got := CandidateQuestionIDs(nil, true); len(got) != 0 {
		t.Fatalf("want empty pool, got %v", got)
	}
}

// A question that has options is asked as free text unless the game is
// multiple choice, and stripping must not alter the stored question.
func TestProduceQuestions_OptionsOnlyInMultipleChoice(t *testing.T) {
	refined, byTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = refined, byTag })
	data.PopulateRefinedData([]data.QuizData{
		{Question: "q1", Answer: "a", Options: []string{"a", "b"}, Tags: []string{"history"}},
	})

	for _, tc := range []struct {
		mc       bool
		wantOpts int
	}{{false, 0}, {true, 2}} {
		qs, errs := newQuizEnginerFor(nil, tc.mc).ProduceQuestions(context.Background(), nil)
		if errs != nil {
			t.Fatalf("mc=%v: unexpected error channel", tc.mc)
		}
		select {
		case q := <-qs:
			if len(q.Options) != tc.wantOpts {
				t.Errorf("mc=%v: got %d options, want %d", tc.mc, len(q.Options), tc.wantOpts)
			}
		case <-time.After(time.Second):
			t.Fatalf("mc=%v: no question produced", tc.mc)
		}
	}
	if got := len(data.QuizDataRefined["1"].Options); got != 2 {
		t.Errorf("stored question lost its options: %d", got)
	}
}
