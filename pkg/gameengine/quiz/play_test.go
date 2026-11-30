package quiz

import (
	"context"
	"testing"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
)

// strictEngine really checks answers against "yes".
type strictEngine struct{ stubQuizEngine }

func (strictEngine) ValidateAnswer(_ context.Context, a *data.QuizData) bool {
	return a.Answer == "yes"
}

// startGame registers a game with player p1 and runs its question loop. tune
// runs before the loop starts so settings are race-free. Every question is "q1".
func startGame(t *testing.T, code string, tune func(*Game)) (*Game, context.CancelFunc, chan error) {
	t.Helper()
	resetRegistry()
	t.Cleanup(resetRegistry)

	g := NewGameProcessor(make(chan GamePro, 1), make(chan PlayerObj, 20))
	g.Code = code
	g.Status = GameStatusInProgress
	g.players = PlayersMap{"p1": newPlayer("p1", pb.PlayerStatus_PLAYING)}
	if tune != nil {
		tune(g)
	}
	AddGame(code, g)

	engine := &strictEngine{stubQuizEngine{question: &data.QuizData{Id: "q1", Question: "Q?", Answer: "yes"}}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- g.play(ctx, code, engine) }()
	return g, cancel, done
}

func answerQ(g *Game, pid, qid, text string) {
	g.GamePro.AnswerChan <- PlayerObj{
		Player:           &pb.Player{Id: pid},
		AnswerFromPlayer: &data.QuizData{Id: qid, Answer: text},
	}
}

func answerFrom(g *Game, pid, text string) { answerQ(g, pid, "q1", text) }

func scoreOf(g *Game) int32 {
	GameRegistry.mu.RLock()
	defer GameRegistry.mu.RUnlock()
	return g.players["p1"].Player.Score
}

func addPlayer(g *Game, id string, status pb.PlayerStatus) { g.players[id] = newPlayer(id, status) }

func fastReveal(t *testing.T) {
	old := revealPause
	revealPause = 50 * time.Millisecond
	t.Cleanup(func() { revealPause = old })
}

func TestReachedTargetScore(t *testing.T) {
	tests := []struct {
		name          string
		score, target int32
		want          bool
	}{
		{"below target", 4, 5, false},
		{"exactly at target", 5, 5, true},
		{"above target", 6, 5, true},
		{"zero target never ends", 3, 0, false},
		{"negative target never ends", 3, -1, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := reachedTargetScore(tc.score, tc.target); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestQuestionDuration(t *testing.T) {
	tests := []struct {
		name string
		set  time.Duration
		want time.Duration
	}{
		{"defaults when unset", 0, 30 * time.Second},
		{"uses the configured value", 5 * time.Second, 5 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGameProcessor(nil, nil)
			g.Settings.QuestionDuration = tc.set
			if got := g.questionDuration(); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

type answer struct{ player, text string }

func repeat(n int, a answer) []answer {
	out := make([]answer, n)
	for i := range out {
		out[i] = a
	}
	return out
}

func TestPlay_AnswerRules(t *testing.T) {
	wrong := answer{"p1", "nope"}
	right := answer{"p1", "yes"}
	tests := []struct {
		name    string
		answers []answer
		want    int32 // p1's score
	}{
		{"wrong attempts are capped, so a later right answer is ignored", append(repeat(maxFreeTextAttempts, wrong), right), 0},
		{"a right answer within the cap scores", append(repeat(maxFreeTextAttempts-1, wrong), right), 1},
		{"unregistered players are ignored", []answer{{"ghost", "yes"}, right}, 1},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code := "RULES-" + string(rune('A'+i))
			g, cancel, done := startGame(t, code, nil)
			defer func() { cancel(); <-done }()

			for _, a := range tc.answers {
				answerFrom(g, a.player, a.text)
			}
			time.Sleep(1800 * time.Millisecond) // the loop starts 1s in; let it drain the answers

			if got := scoreOf(g); got != tc.want {
				t.Fatalf("score = %d, want %d", got, tc.want)
			}
			if _, err := GetPlayer(code, "ghost"); err == nil {
				t.Fatal("answering must not register a player")
			}
		})
	}
}

func TestPlay_RejectsAnswersAfterWindowCloses(t *testing.T) {
	old := revealPause
	revealPause = 10 * time.Second // stay in the reveal so a late answer can't hit a fresh window
	t.Cleanup(func() { revealPause = old })

	g, cancel, done := startGame(t, "LATE", func(g *Game) { g.Settings.QuestionDuration = 300 * time.Millisecond })
	defer func() { cancel(); <-done }()

	time.Sleep(1700 * time.Millisecond) // 1s start + the 300ms window
	answerFrom(g, "p1", "yes")
	time.Sleep(500 * time.Millisecond)

	if got := scoreOf(g); got != 0 {
		t.Fatalf("a late answer scored %d", got)
	}
}

// gameOver reports whether p1 received a GAME_OVER summary within d.
func gameOver(g *Game, d time.Duration) (*pb.GameSummary, bool) {
	deadline := time.After(d)
	for {
		select {
		case msg := <-g.players["p1"].Result:
			if s := msg.GetSummary(); s.GetStatus() == pb.GamePlayStatus_GAME_OVER {
				return s, true
			}
		case <-deadline:
			return nil, false
		}
	}
}

func TestPlay_TargetScore(t *testing.T) {
	tests := []struct {
		name       string
		target     int32
		questionID string
		wantOver   bool
		wantScore  int32
	}{
		{"reaching the target ends the game", 1, "q1", true, 1},
		{"below the target the game continues", 2, "q1", false, 1},
		{"an answer to a stale question doesn't count", 1, "stale", false, 0},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, cancel, done := startGame(t, "TARGET-"+string(rune('A'+i)), func(g *Game) { g.Settings.TargetScore = tc.target })
			answerQ(g, "p1", tc.questionID, "yes")

			wait := 1500 * time.Millisecond
			if tc.wantOver {
				wait = 3 * time.Second
			}
			summary, over := gameOver(g, wait)
			if over != tc.wantOver {
				t.Fatalf("game over = %v, want %v", over, tc.wantOver)
			}
			if over {
				if err := <-done; err != nil {
					t.Fatalf("play returned %v", err)
				}
				if g.Status != GameStatusFinished || summary.GetPlayers()[0].GetScore() != tc.wantScore {
					t.Fatalf("status %v, final summary %v", g.Status, summary.GetPlayers())
				}
				return
			}
			if g.Status != GameStatusInProgress || scoreOf(g) != tc.wantScore {
				t.Fatalf("status %v score %d, want IN_PROGRESS and %d", g.Status, scoreOf(g), tc.wantScore)
			}
			cancel()
			<-done
		})
	}
}

func TestPlay_AdvancesEarlyWhenEveryoneHasAnswered(t *testing.T) {
	multipleChoice := func(g *Game) { g.Settings.MultipleChoice = true }
	tests := []struct {
		name        string
		tune        func(*Game)
		answers     []answer
		wantAdvance bool
	}{
		{"single player, wrong in multiple choice", multipleChoice, []answer{{"p1", "no"}}, true},
		{"single player, correct", nil, []answer{{"p1", "yes"}}, true},
		{"free text can retry, so a wrong answer doesn't end the turn", nil, []answer{{"p1", "no"}}, false},
		{"two players, only one has answered", func(g *Game) {
			multipleChoice(g)
			addPlayer(g, "p2", pb.PlayerStatus_PLAYING)
		}, []answer{{"p1", "no"}}, false},
		{"two players, both answered", func(g *Game) {
			multipleChoice(g)
			addPlayer(g, "p2", pb.PlayerStatus_PLAYING)
		}, []answer{{"p1", "no"}, {"p2", "yes"}}, true},
		{"a disconnected player does not block", func(g *Game) {
			addPlayer(g, "p2", pb.PlayerStatus_DISCONNECTED)
		}, []answer{{"p1", "yes"}}, true},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fastReveal(t)
			g, cancel, done := startGame(t, "EARLY-"+string(rune('A'+i)), tc.tune)
			defer func() { cancel(); <-done }()

			questionsSent := func() int { return len(g.players["p1"].QuestionForPlayer) }
			waitFor := func(n int, d time.Duration) bool {
				for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
					if questionsSent() >= n {
						return true
					}
				}
				return false
			}

			if !waitFor(1, 3*time.Second) {
				t.Fatal("first question never arrived")
			}
			for _, a := range tc.answers {
				answerFrom(g, a.player, a.text)
			}
			// The default window is 30s, so a 2nd question within 2s means it moved on early.
			if got := waitFor(2, 2*time.Second); got != tc.wantAdvance {
				t.Fatalf("advanced early = %v, want %v", got, tc.wantAdvance)
			}
		})
	}
}
