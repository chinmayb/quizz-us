package play

import (
	"sort"
	"testing"

	"github.com/chinmayb/quizz-us/pkg/data"
)

func TestShuffledOptions(t *testing.T) {
	if got := shuffledOptions(&data.QuizData{}); got != nil {
		t.Fatalf("expected nil for free-text question, got %v", got)
	}
	q := &data.QuizData{Options: []string{"a", "b", "c", "d"}}
	got := shuffledOptions(q)
	sort.Strings(got)
	if len(got) != 4 || got[0] != "a" || got[3] != "d" {
		t.Fatalf("options changed: %v", got)
	}
	if q.Options[0] != "a" || q.Options[3] != "d" {
		t.Fatalf("source options mutated: %v", q.Options)
	}
}

func TestBuildQuestionGamePlayOptions(t *testing.T) {
	q := &data.QuizData{Id: "1", Question: "q", Answer: "a", Options: []string{"a", "b"}}
	cmd := buildQuestionGamePlay("p", "c", q).GetCommand()
	if len(cmd.GetOptions()) != 2 || cmd.GetCorrectAnswer() != "" {
		t.Fatalf("unexpected command: %v", cmd)
	}
}
