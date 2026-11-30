package quiz

import (
	"slices"
	"testing"

	"github.com/chinmayb/quizz-us/pkg/data"
)

// loadQuestions installs a small question set (ids "1".."5") and restores the
// previous global data when the test ends.
func loadQuestions(t *testing.T, qs []data.QuizData) {
	t.Helper()
	refined, byTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = refined, byTag })
	data.PopulateRefinedData(qs)
}

func sampleQuestions() []data.QuizData {
	return []data.QuizData{
		{Question: "q1", Answer: "a", Options: []string{"a", "b"}, Tags: []string{"history"}},
		{Question: "q2", Answer: "a", Tags: []string{"film", "history"}}, // in two categories
		{Question: "q3", Answer: "a", Options: []string{"a", "c"}, Tags: []string{"sports"}},
		{Question: "q4", Answer: "a", Tags: []string{"film"}},
		{Question: "q5", Answer: "a", Tags: []string{"computers"}},
	}
}

func TestCandidateQuestionIDs(t *testing.T) {
	loadQuestions(t, sampleQuestions())
	all := []string{"1", "2", "3", "4", "5"}
	tests := []struct {
		name       string
		categories []string
		mc         bool
		want       []string
	}{
		{"single category", []string{"history"}, false, []string{"1", "2"}},
		{"several categories are a union", []string{"history", "sports"}, false, []string{"1", "2", "3"}},
		{"a question in two categories is listed once", []string{"film", "history"}, false, []string{"1", "2", "4"}},
		{"a multi-category question is in each of its categories", []string{"film"}, false, []string{"2", "4"}},
		{"case and whitespace are ignored", []string{"  HISTORY "}, false, []string{"1", "2"}},
		{"duplicate categories do not repeat ids", []string{"sports", "sports"}, false, []string{"3"}},
		{"no categories means all questions", nil, false, all},
		{"unknown category falls back to all", []string{"nope"}, false, all},
		{"known plus unknown uses the known one", []string{"nope", "computers"}, false, []string{"5"}},
		{"multiple choice keeps only questions with options", []string{"history"}, true, []string{"1"}},
		{"multiple choice with no categories", nil, true, []string{"1", "3"}},
		{"multiple choice can leave nothing", []string{"computers"}, true, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CandidateQuestionIDs(tc.categories, tc.mc)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNextQuestion(t *testing.T) {
	tests := []struct {
		name       string
		categories []string
		mc         bool
		wantIDs    []string // every draw must be one of these
		wantOpts   int      // options on each drawn question
	}{
		{"stays within the selected category", []string{"history"}, false, []string{"1", "2"}, -1},
		{"options are stripped for free text", []string{"sports"}, false, []string{"3"}, 0},
		{"options are kept for multiple choice", []string{"sports"}, true, []string{"3"}, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loadQuestions(t, sampleQuestions())
			engine := newQuizEnginerFor(tc.categories, tc.mc)

			seen := map[string]bool{}
			for i := 0; i < 60; i++ {
				q, err := engine.NextQuestion()
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(tc.wantIDs, q.Id) {
					t.Fatalf("drew %s, want one of %v", q.Id, tc.wantIDs)
				}
				if tc.wantOpts >= 0 && len(q.Options) != tc.wantOpts {
					t.Fatalf("got %d options, want %d", len(q.Options), tc.wantOpts)
				}
				seen[q.Id] = true
			}
			if len(seen) != len(tc.wantIDs) {
				t.Fatalf("over 60 draws expected every candidate %v, saw %v", tc.wantIDs, seen)
			}
			// Stripping options must not touch the stored question.
			if got := len(data.QuizDataRefined["3"].Options); got != 2 {
				t.Fatalf("stored question lost its options: %d", got)
			}
		})
	}
}

func TestNextQuestion_NoQuestionsIsAnError(t *testing.T) {
	loadQuestions(t, nil)
	if _, err := newQuizEnginerFor(nil, false).NextQuestion(); err == nil {
		t.Fatal("expected an error when there are no questions")
	}
	if _, err := broadCastQuestion("NO-SUCH-GAME", newQuizEnginerFor(nil, false)); err == nil {
		t.Fatal("broadCastQuestion must surface the error")
	}
}

func TestNextQuestion_NoRepeatsUntilPoolIsUsedUp(t *testing.T) {
	loadQuestions(t, sampleQuestions())
	pool := CandidateQuestionIDs(nil, false)
	engine := newQuizEnginerFor(nil, false)

	for pass := 1; pass <= 3; pass++ {
		seen := map[string]bool{}
		for range pool {
			q, err := engine.NextQuestion()
			if err != nil {
				t.Fatal(err)
			}
			if seen[q.Id] {
				t.Fatalf("pass %d repeated question %s before the pool was used up", pass, q.Id)
			}
			seen[q.Id] = true
		}
		if len(seen) != len(pool) {
			t.Fatalf("pass %d covered %d of %d questions", pass, len(seen), len(pool))
		}
	}
}
