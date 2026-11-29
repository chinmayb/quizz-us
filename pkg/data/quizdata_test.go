package data

import (
	"strings"
	"testing"
)

// TestShippedQuizData guards the quiz-data.yaml that gets deployed: it must
// parse, be non-trivial in size, and contain no empty or HTML-escaped text.
func TestShippedQuizData(t *testing.T) {
	if err := ParseQuizData("../../quiz-data.yaml"); err != nil {
		t.Fatalf("ParseQuizData: %v", err)
	}
	if len(QuizDataRefined) < 100 {
		t.Fatalf("expected at least 100 questions, got %d", len(QuizDataRefined))
	}
	for id, q := range QuizDataRefined {
		if strings.TrimSpace(q.Question) == "" || strings.TrimSpace(q.Answer) == "" {
			t.Errorf("question %s has empty question or answer: %+v", id, q)
		}
		for _, s := range []string{q.Question, q.Answer} {
			if strings.Contains(s, "&quot;") || strings.Contains(s, "&#039;") || strings.Contains(s, "&amp;") {
				t.Errorf("question %s contains an HTML entity: %q", id, s)
			}
		}
		if q.ImageSrc != nil && strings.Contains(q.ImageSrc.Host, "example.com") {
			t.Errorf("question %s still has a placeholder image: %s", id, q.ImageSrc)
		}
	}
}

// TestPopulateRefinedData_TagIndexHoldsRealIDs guards the tag index used to
// filter questions by category: it must list question IDs, not empty strings.
func TestPopulateRefinedData_TagIndexHoldsRealIDs(t *testing.T) {
	restoreQuizGlobals(t)
	PopulateRefinedData([]QuizData{
		{Question: "a", Answer: "1", Tags: []string{"history", "easy"}},
		{Question: "b", Answer: "2", Tags: []string{"sports", "easy"}},
		{Question: "c", Answer: "3", Tags: []string{"history"}},
	})

	if got := QuizDataByTag["history"]; len(got) != 2 || got[0] != "1" || got[1] != "3" {
		t.Fatalf("history ids = %v, want [1 3]", got)
	}
	if got := QuizDataByTag["sports"]; len(got) != 1 || got[0] != "2" {
		t.Fatalf("sports ids = %v, want [2]", got)
	}
	for _, id := range QuizDataByTag["easy"] {
		if q, ok := QuizDataRefined[id]; !ok || q.Id != id {
			t.Fatalf("tag index id %q does not resolve to a question: %+v", id, q)
		}
	}
}

// TestShippedQuizData_HasHostCategories makes sure each category offered in the
// host form has questions behind it.
func TestShippedQuizData_HasHostCategories(t *testing.T) {
	restoreQuizGlobals(t)
	if err := ParseQuizData("../../quiz-data.yaml"); err != nil {
		t.Fatalf("ParseQuizData: %v", err)
	}
	for _, tag := range []string{"computers", "history", "sports"} {
		if n := len(QuizDataByTag[tag]); n < 10 {
			t.Errorf("category %q has %d questions, want at least 10", tag, n)
		}
	}
}

// TestPopulateRefinedData_TagsAreCaseInsensitive: a tag written as "Europe"
// in the YAML must be found by a lower-case category lookup.
func TestPopulateRefinedData_TagsAreCaseInsensitive(t *testing.T) {
	restoreQuizGlobals(t)
	PopulateRefinedData([]QuizData{{Question: "a", Answer: "1", Tags: []string{"Europe", " History "}}})

	if got := QuizDataByTag["europe"]; len(got) != 1 || got[0] != "1" {
		t.Fatalf("europe ids = %v, want [1]", got)
	}
	if got := QuizDataByTag["history"]; len(got) != 1 {
		t.Fatalf("history ids = %v, want one entry", got)
	}
}

// restoreQuizGlobals puts the package-level question data back after a test.
func restoreQuizGlobals(t *testing.T) {
	t.Helper()
	refined, byTag := QuizDataRefined, QuizDataByTag
	t.Cleanup(func() { QuizDataRefined, QuizDataByTag = refined, byTag })
}
