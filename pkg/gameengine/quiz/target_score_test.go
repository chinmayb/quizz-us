package quiz

import (
	"context"
	"testing"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
)

func TestReachedTargetScore(t *testing.T) {
	tests := []struct {
		name   string
		score  int32
		target int32
		want   bool
	}{
		{"below target", 4, 5, false},
		{"exactly at target", 5, 5, true},
		{"above target", 6, 5, true},
		{"zero target never ends", 3, 0, false},
		{"negative target never ends", 3, -1, false},
		{"zero score zero target never ends", 0, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := reachedTargetScore(tc.score, tc.target); got != tc.want {
				t.Fatalf("reachedTargetScore(%d, %d) = %v, want %v", tc.score, tc.target, got, tc.want)
			}
		})
	}
}

// startTargetScoreGame registers a game with one player and runs its question
// loop in the background. It returns the game, the player's result channel,
// a cancel func and the channel that receives play's return value.
func startTargetScoreGame(t *testing.T, code string, target int32) (*Game, chan *pb.GamePlay, context.CancelFunc, chan error) {
	t.Helper()
	t.Cleanup(func() {
		GameRegistry.mu.Lock()
		GameRegistry.games = make(map[string]*Game)
		GameRegistry.mu.Unlock()
	})

	result := make(chan *pb.GamePlay, 20)
	g := NewGameProcessor(make(chan GamePro, 1), make(chan PlayerObj, 10))
	g.Code = code
	g.Status = GameStatusInProgress
	g.Settings.TargetScore = target
	g.players = PlayersMap{
		"p1": {
			Player:            &pb.Player{Id: "p1", Name: "Alice", Status: pb.PlayerStatus_PLAYING},
			QuestionForPlayer: make(chan *data.QuizData, 10),
			Result:            result,
		},
	}
	if exists := AddGame(code, g); exists {
		t.Fatalf("game %s already registered", code)
	}

	engine := &stubQuizEngine{question: &data.QuizData{Id: "q1", Question: "Q?", Answer: "yes"}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	done := make(chan error, 1)
	go func() {
		done <- g.play(ctx, code, engine)
	}()
	return g, result, cancel, done
}

// answerCorrectly sends a correct answer for the current question from p1.
func answerCorrectly(g *Game) {
	g.GamePro.AnswerChan <- PlayerObj{
		Player:           &pb.Player{Id: "p1"},
		AnswerFromPlayer: &data.QuizData{Id: "q1", Answer: "yes"},
	}
}

// waitForGameOver reads results until a GAME_OVER summary arrives or the
// timeout passes. Other messages (answer feedback, scoreboards) are skipped.
func waitForGameOver(result <-chan *pb.GamePlay, timeout time.Duration) (*pb.GameSummary, bool) {
	deadline := time.After(timeout)
	for {
		select {
		case msg := <-result:
			if s := msg.GetSummary(); s != nil && s.GetStatus() == pb.GamePlayStatus_GAME_OVER {
				return s, true
			}
		case <-deadline:
			return nil, false
		}
	}
}

func TestPlay_EndsGameWhenTargetScoreReached(t *testing.T) {
	const code = "TARGET-HIT"
	g, result, _, done := startTargetScoreGame(t, code, 1)

	answerCorrectly(g)

	summary, ok := waitForGameOver(result, 3*time.Second)
	if !ok {
		t.Fatal("expected GAME_OVER after reaching the target score, got none")
	}
	if len(summary.GetPlayers()) != 1 || summary.GetPlayers()[0].GetScore() != 1 {
		t.Fatalf("expected final scoreboard with p1 at 1, got %v", summary.GetPlayers())
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("play returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("play did not return after the game ended")
	}

	if g.Status != GameStatusFinished {
		t.Fatalf("expected game FINISHED, got %v", g.Status)
	}
}

func TestPlay_ContinuesBelowTargetScore(t *testing.T) {
	const code = "TARGET-LOW"
	g, result, cancel, done := startTargetScoreGame(t, code, 2)

	answerCorrectly(g)

	if _, ok := waitForGameOver(result, 1500*time.Millisecond); ok {
		t.Fatal("game ended after 1 point with a target of 2")
	}
	if g.Status != GameStatusInProgress {
		t.Fatalf("expected game IN_PROGRESS below target, got %v", g.Status)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("play did not return after context cancel")
	}
}

func TestPlay_StaleAnswerDoesNotCountTowardTarget(t *testing.T) {
	const code = "TARGET-STALE"
	g, result, cancel, done := startTargetScoreGame(t, code, 1)

	// play ignores answers whose question id is not the current one, so this
	// must not score and must not end the game.
	g.GamePro.AnswerChan <- PlayerObj{
		Player:           &pb.Player{Id: "p1"},
		AnswerFromPlayer: &data.QuizData{Id: "stale", Answer: "yes"},
	}

	if _, ok := waitForGameOver(result, 1500*time.Millisecond); ok {
		t.Fatal("answer to a stale question ended the game")
	}
	if p := g.players["p1"]; p.Player.Score != 0 {
		t.Fatalf("expected score 0 after stale answer, got %d", p.Player.Score)
	}

	cancel()
	<-done
}

// startMultipleChoiceGame is like startTargetScoreGame but with the game set to
// multiple choice, so wrong answers lock the player out of that question.
func startMultipleChoiceGame(t *testing.T, code string) (*Game, chan *pb.GamePlay, context.CancelFunc, chan error) {
	t.Helper()
	g, result, cancel, done := startTargetScoreGame(t, code, 0)
	g.Settings.MultipleChoice = true
	return g, result, cancel, done
}

func TestPlay_MultipleChoiceAllowsOneWrongAttempt(t *testing.T) {
	const code = "MC-ONE-TRY"
	g, result, cancel, done := startMultipleChoiceGame(t, code)
	defer cancel()

	wrong := func() {
		g.GamePro.AnswerChan <- PlayerObj{
			Player:           &pb.Player{Id: "p1"},
			AnswerFromPlayer: &data.QuizData{Id: "q1", Answer: "no"},
		}
	}
	wrong()
	// The second attempt, even a correct one, must not be scored.
	answerCorrectly(g)

	if _, ok := waitForGameOver(result, 300*time.Millisecond); ok {
		t.Fatal("unexpected GAME_OVER")
	}
	if p := g.players["p1"]; p.Player.Score != 0 {
		t.Fatalf("expected score 0 after a wrong multiple-choice answer, got %d", p.Player.Score)
	}

	cancel()
	<-done
}
