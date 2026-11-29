package quiz

import (
	"sort"
	"testing"

	"github.com/chinmayb/quizz-us/pkg/data"
)

// loadMultiTagQuestions installs a set where id 2 belongs to two categories.
func loadMultiTagQuestions(t *testing.T) {
	t.Helper()
	prevRefined, prevByTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = prevRefined, prevByTag })

	data.PopulateRefinedData([]data.QuizData{
		{Question: "q1", Answer: "a", Tags: []string{"history"}},         // id 1
		{Question: "q2", Answer: "a", Tags: []string{"film", "history"}}, // id 2: both
		{Question: "q3", Answer: "a", Tags: []string{"film"}},            // id 3
	})
}

// A question tagged with two categories is served from either one.
func TestCandidateQuestionIDs_MultiTagQuestionInEveryCategory(t *testing.T) {
	loadMultiTagQuestions(t)

	for cat, want := range map[string][]string{
		"film":    {"2", "3"},
		"history": {"1", "2"},
	} {
		got := candidateQuestionIDs([]string{cat})
		sort.Strings(got)
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("%s: got %v, want %v", cat, got, want)
		}
	}
}

// Selecting both categories must list the shared question once, otherwise it
// would be twice as likely to be asked.
func TestCandidateQuestionIDs_MultiTagQuestionNotDoubleCounted(t *testing.T) {
	loadMultiTagQuestions(t)

	got := candidateQuestionIDs([]string{"film", "history"})
	sort.Strings(got)
	want := []string{"1", "2", "3"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
