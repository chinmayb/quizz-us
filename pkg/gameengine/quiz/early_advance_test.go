package quiz

import (
	"testing"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
)

func addPlayer(g *Game, id string, status pb.PlayerStatus) {
	g.players[id] = &PlayerObj{
		Player:            &pb.Player{Id: id, Name: id, Status: status},
		QuestionForPlayer: make(chan *data.QuizData, 10),
		Result:            make(chan *pb.GamePlay, 50),
	}
}

// questionsSent is how many questions p1 has been sent so far.
func questionsSent(g *Game) int { return len(g.players["p1"].QuestionForPlayer) }

func waitForQuestions(g *Game, n int, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		if questionsSent(g) >= n {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func fastReveal(t *testing.T) {
	old := revealPause
	revealPause = 50 * time.Millisecond
	t.Cleanup(func() { revealPause = old })
}

func TestPlay_AdvancesEarlyWhenEveryoneHasAnswered(t *testing.T) {
	tests := []struct {
		name        string
		tune        func(*Game)
		answers     [][2]string // player, answer
		wantAdvance bool
	}{
		{"single player, wrong in multiple choice", func(g *Game) { g.Settings.MultipleChoice = true },
			[][2]string{{"p1", "no"}}, true},
		{"single player, correct", nil, [][2]string{{"p1", "yes"}}, true},
		{"single player, one wrong in free text can retry", nil, [][2]string{{"p1", "no"}}, false},
		{"two players, only one has answered", func(g *Game) {
			g.Settings.MultipleChoice = true
			addPlayer(g, "p2", pb.PlayerStatus_PLAYING)
		}, [][2]string{{"p1", "no"}}, false},
		{"two players, both answered (one wrong, one right)", func(g *Game) {
			g.Settings.MultipleChoice = true
			addPlayer(g, "p2", pb.PlayerStatus_PLAYING)
		}, [][2]string{{"p1", "no"}, {"p2", "yes"}}, true},
		{"a disconnected player does not block", func(g *Game) {
			addPlayer(g, "p2", pb.PlayerStatus_DISCONNECTED)
		}, [][2]string{{"p1", "yes"}}, true},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fastReveal(t)
			g, cancel, done := startAntiCheatGame(t, "EARLY-"+string(rune('A'+i)), tc.tune)
			defer func() { cancel(); <-done }()

			if !waitForQuestions(g, 1, 3*time.Second) {
				t.Fatal("first question never arrived")
			}
			for _, a := range tc.answers {
				answerFrom(g, a[0], a[1])
			}
			// The default window is 30s, so a second question within 2s means
			// the game moved on early.
			got := waitForQuestions(g, 2, 2*time.Second)
			if got != tc.wantAdvance {
				t.Fatalf("advanced early = %v, want %v", got, tc.wantAdvance)
			}
		})
	}
}
