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
