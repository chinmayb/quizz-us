package quiz

import (
	"context"
	"testing"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
)

// strictEngine is a stub engine that really checks answers against "yes".
type strictEngine struct{ stubQuizEngine }

func (strictEngine) ValidateAnswer(_ context.Context, a *data.QuizData) bool {
	return a.Answer == "yes"
}

// startAntiCheatGame registers a game with player p1 and runs its loop. The
// tune func runs before the loop starts so settings are race-free.
func startAntiCheatGame(t *testing.T, code string, tune func(*Game)) (*Game, context.CancelFunc, chan error) {
	t.Helper()
	t.Cleanup(func() {
		GameRegistry.mu.Lock()
		GameRegistry.games = make(map[string]*Game)
		GameRegistry.mu.Unlock()
	})

	g := NewGameProcessor(make(chan GamePro, 1), make(chan PlayerObj, 20))
	g.Code = code
	g.Status = GameStatusInProgress
	g.players = PlayersMap{
		"p1": {
			Player:            &pb.Player{Id: "p1", Name: "Alice", Status: pb.PlayerStatus_PLAYING},
			QuestionForPlayer: make(chan *data.QuizData, 10),
			Result:            make(chan *pb.GamePlay, 50),
		},
	}
	if tune != nil {
		tune(g)
	}
	if exists := AddGame(code, g); exists {
		t.Fatalf("game %s already registered", code)
	}

	engine := &strictEngine{stubQuizEngine{question: &data.QuizData{Id: "q1", Question: "Q?", Answer: "yes"}}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- g.play(ctx, code, engine) }()
	return g, cancel, done
}

func answerFrom(g *Game, pid, answer string) {
	g.GamePro.AnswerChan <- PlayerObj{
		Player:           &pb.Player{Id: pid},
		AnswerFromPlayer: &data.QuizData{Id: "q1", Answer: answer},
	}
}

// score reads p1's score once the loop has had time to drain the answers.
func scoreAfter(g *Game, d time.Duration) int32 {
	time.Sleep(d)
	GameRegistry.mu.RLock()
	defer GameRegistry.mu.RUnlock()
	return g.players["p1"].Player.Score
}

func TestPlay_FreeTextCapsWrongAttempts(t *testing.T) {
	g, cancel, done := startAntiCheatGame(t, "AC-CAP", nil)
	defer func() { cancel(); <-done }()

	for i := 0; i < maxFreeTextAttempts; i++ {
		answerFrom(g, "p1", "nope")
	}
	// Attempts are exhausted, so even the right answer is not scored.
	answerFrom(g, "p1", "yes")

	if got := scoreAfter(g, 1800*time.Millisecond); got != 0 {
		t.Fatalf("expected score 0 after exhausting attempts, got %d", got)
	}
}

func TestPlay_FreeTextAllowsRetryWithinCap(t *testing.T) {
	g, cancel, done := startAntiCheatGame(t, "AC-RETRY", nil)
	defer func() { cancel(); <-done }()

	for i := 0; i < maxFreeTextAttempts-1; i++ {
		answerFrom(g, "p1", "nope")
	}
	answerFrom(g, "p1", "yes")

	if got := scoreAfter(g, 1800*time.Millisecond); got != 1 {
		t.Fatalf("expected score 1 for a correct answer within the cap, got %d", got)
	}
}

func TestPlay_RejectsUnregisteredPlayer(t *testing.T) {
	g, cancel, done := startAntiCheatGame(t, "AC-GHOST", nil)
	defer func() { cancel(); <-done }()

	answerFrom(g, "ghost", "yes")
	// Positive control: the registered player still scores.
	answerFrom(g, "p1", "yes")

	if got := scoreAfter(g, 1800*time.Millisecond); got != 1 {
		t.Fatalf("expected only the registered player to score (1), got %d", got)
	}
	if _, err := GetPlayer("AC-GHOST", "ghost"); err == nil {
		t.Fatal("unregistered player must not be added by answering")
	}
}

func TestPlay_RejectsAnswersAfterWindowCloses(t *testing.T) {
	old := revealPause
	revealPause = 10 * time.Second // keep the loop in the reveal so a late answer can't hit a fresh window
	t.Cleanup(func() { revealPause = old })

	g, cancel, done := startAntiCheatGame(t, "AC-LATE", func(g *Game) {
		g.Settings.QuestionDuration = 300 * time.Millisecond
	})
	defer func() { cancel(); <-done }()

	// play waits 1s before the first question; the 300ms window then closes.
	time.Sleep(1700 * time.Millisecond)
	answerFrom(g, "p1", "yes")

	if got := scoreAfter(g, 500*time.Millisecond); got != 0 {
		t.Fatalf("expected a late answer not to score, got %d", got)
	}
}

func TestPlay_QuestionDurationDefaultsWhenUnset(t *testing.T) {
	g := NewGameProcessor(make(chan GamePro, 1), make(chan PlayerObj, 1))
	g.Settings.QuestionDuration = 0
	if got := g.questionDuration(); got != 30*time.Second {
		t.Fatalf("expected default 30s, got %v", got)
	}
	g.Settings.QuestionDuration = 5 * time.Second
	if got := g.questionDuration(); got != 5*time.Second {
		t.Fatalf("expected configured 5s, got %v", got)
	}
}
