package quiz

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
)

// stubQuizEngine serves one fixed question and accepts every answer.
type stubQuizEngine struct {
	question *data.QuizData
	err      error
}

func (s *stubQuizEngine) NextQuestion() (*data.QuizData, error) { return s.question, s.err }

func (s *stubQuizEngine) ValidateAnswer(context.Context, *data.QuizData) bool { return true }

func resetRegistry() {
	GameRegistry.mu.Lock()
	defer GameRegistry.mu.Unlock()
	GameRegistry.games = make(map[string]*Game)
}

func newPlayer(id string, status pb.PlayerStatus) *PlayerObj {
	return &PlayerObj{
		Player:            &pb.Player{Id: id, Name: id, Status: status},
		QuestionForPlayer: make(chan *data.QuizData, 10),
		Result:            make(chan *pb.GamePlay, 50),
	}
}

// registerGame registers a game holding the given players; the registry is
// cleared when the test ends.
func registerGame(t *testing.T, code string, players ...*PlayerObj) *Game {
	t.Helper()
	resetRegistry()
	t.Cleanup(resetRegistry)
	g := &Game{Code: code, players: PlayersMap{}}
	for _, p := range players {
		g.players[p.Player.Id] = p
	}
	GameRegistry.mu.Lock()
	GameRegistry.games[code] = g
	GameRegistry.mu.Unlock()
	return g
}

func TestBroadCastQuestion(t *testing.T) {
	question := &data.QuizData{Id: "42", Question: "Life?", Answer: "Yes"}
	tests := []struct {
		name    string
		players []*PlayerObj
		engine  *stubQuizEngine
		want    []string // player ids that must receive the question
		wantErr bool
	}{
		{"every connected player gets the same question",
			[]*PlayerObj{newPlayer("p1", pb.PlayerStatus_PLAYING), newPlayer("p2", pb.PlayerStatus_PLAYING), newPlayer("p3", pb.PlayerStatus_PLAYING)},
			&stubQuizEngine{question: question}, []string{"p1", "p2", "p3"}, false},
		{"disconnected players are skipped",
			[]*PlayerObj{newPlayer("on", pb.PlayerStatus_PLAYING), newPlayer("off", pb.PlayerStatus_DISCONNECTED)},
			&stubQuizEngine{question: question}, []string{"on"}, false},
		{"an engine error is returned",
			[]*PlayerObj{newPlayer("p1", pb.PlayerStatus_PLAYING)},
			&stubQuizEngine{err: errors.New("no questions available")}, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			registerGame(t, "BQ", tc.players...)

			got, err := broadCastQuestion("BQ", tc.engine)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got != question || GetLastQuestion("BQ") != question {
				t.Fatal("the broadcast question must be returned and remembered as the last question")
			}

			wantSet := map[string]bool{}
			for _, id := range tc.want {
				wantSet[id] = true
			}
			for _, p := range tc.players {
				select {
				case q := <-p.QuestionForPlayer:
					if !wantSet[p.Player.Id] || q != question {
						t.Fatalf("player %s got an unexpected question %v", p.Player.Id, q)
					}
				case <-time.After(150 * time.Millisecond):
					if wantSet[p.Player.Id] {
						t.Fatalf("player %s did not receive the question", p.Player.Id)
					}
				}
			}
		})
	}
}

func TestMissingGameOrPlayerIsNoop(t *testing.T) {
	registerGame(t, "EXISTS")
	tests := map[string]func(){
		"remove player from unknown game": func() { RemovePlayerFromRegistry("nope", "p1") },
		"disconnect in unknown game":      func() { DisconnectPlayer("nope", "p1") },
		"disconnect unknown player":       func() { DisconnectPlayer("EXISTS", "ghost") },
	}
	for name, fn := range tests {
		t.Run(name, func(t *testing.T) { fn() }) // must not panic
	}
	if GetLastQuestion("nope") != nil {
		t.Fatal("unknown game has no last question")
	}
}

func TestDisconnectPlayer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := newPlayer("p1", pb.PlayerStatus_PLAYING)
	p.cancelCtx = cancel
	registerGame(t, "DC", p)

	DisconnectPlayer("DC", "p1")

	if p.Player.Status != pb.PlayerStatus_DISCONNECTED {
		t.Fatalf("status = %v, want DISCONNECTED", p.Player.Status)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("the player's context was not cancelled")
	}
}

func TestIncrementPlayerScore(t *testing.T) {
	tests := []struct {
		name, code, player string
		wantScore          int32
		wantOK             bool
	}{
		{"adds a point", "INC", "p1", 3, true},
		{"unknown game", "NOPE", "p1", 0, false},
		{"unknown player", "INC", "ghost", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlayer("p1", pb.PlayerStatus_PLAYING)
			p.Player.Score = 2
			registerGame(t, "INC", p)

			score, ok := incrementPlayerScore(tc.code, tc.player)
			if score != tc.wantScore || ok != tc.wantOK {
				t.Fatalf("got (%d, %v), want (%d, %v)", score, ok, tc.wantScore, tc.wantOK)
			}
		})
	}
}

func TestRejoinPlayer(t *testing.T) {
	lastQ := &data.QuizData{Id: "q1", Question: "What?", Answer: "That"}
	tests := []struct {
		name          string
		code, player  string
		status        pb.PlayerStatus
		score         int32
		wantOK        bool
		wantLastQ     *data.QuizData
		wantScoreKept bool
	}{
		{"a disconnected player resumes with score and last question", "RJ", "p1", pb.PlayerStatus_DISCONNECTED, 5, true, lastQ, true},
		{"a playing player replaces their old stream", "RJ", "p1", pb.PlayerStatus_PLAYING, 0, true, lastQ, true},
		{"unknown game", "NOPE", "p1", pb.PlayerStatus_PLAYING, 0, false, nil, false},
		{"unknown player", "RJ", "ghost", pb.PlayerStatus_PLAYING, 0, false, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			oldCtx, oldCancel := context.WithCancel(context.Background())
			p := newPlayer("p1", tc.status)
			p.Player.Score = tc.score
			p.cancelCtx = oldCancel
			g := registerGame(t, "RJ", p)
			g.lastQuestion = lastQ

			newQ, newResult := make(chan *data.QuizData, 1), make(chan *pb.GamePlay, 1)
			_, newCancel := context.WithCancel(context.Background())
			gotQ, ok := RejoinPlayer(tc.code, tc.player, newQ, newResult, newCancel)

			if ok != tc.wantOK || gotQ != tc.wantLastQ {
				t.Fatalf("got (%v, %v), want (%v, %v)", gotQ, ok, tc.wantLastQ, tc.wantOK)
			}
			if !tc.wantOK {
				return
			}
			if p.Player.Status != pb.PlayerStatus_PLAYING || p.Player.Score != tc.score {
				t.Fatalf("status %v score %d, want PLAYING and score %d kept", p.Player.Status, p.Player.Score, tc.score)
			}
			if p.QuestionForPlayer != newQ || p.Result != newResult {
				t.Fatal("channels were not replaced")
			}
			select {
			case <-oldCtx.Done():
			case <-time.After(time.Second):
				t.Fatal("the old stream's context was not cancelled")
			}
		})
	}
}

// Joins during a broadcast must not crash the server with Go's fatal
// "concurrent map iteration and map write".
func TestGetAllPlayers_SafeAgainstConcurrentJoins(t *testing.T) {
	registerGame(t, "RACE")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				AddPlayerToRegistry("RACE", newPlayer(fmt.Sprintf("p%d", i%50), pb.PlayerStatus_PLAYING))
			}
		}
	}()
	for i := 0; i < 5000; i++ {
		players, _ := GetAllPlayers("RACE")
		for range players {
		}
	}
	close(stop)
	wg.Wait()
}

func TestRemoveGameIfAbandoned(t *testing.T) {
	old := AbandonedGameGrace
	AbandonedGameGrace = 60 * time.Millisecond
	t.Cleanup(func() { AbandonedGameGrace = old })

	tests := []struct {
		name     string
		act      func(p *PlayerObj) // what happens during the grace period
		wantGone bool
	}{
		{"nobody returns", func(*PlayerObj) {}, true},
		{"the player rejoins in time", func(p *PlayerObj) {
			RejoinPlayer("AB", "p1", p.QuestionForPlayer, p.Result, func() {})
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlayer("p1", pb.PlayerStatus_DISCONNECTED)
			registerGame(t, "AB", p)

			RemoveGameIfAbandoned("AB")
			tc.act(p)
			time.Sleep(200 * time.Millisecond)

			if _, ok := GetGame("AB"); ok == tc.wantGone {
				t.Fatalf("game present = %v, want %v", ok, !tc.wantGone)
			}
		})
	}
}

func TestProcess_IgnoresBeginOnceStarted(t *testing.T) {
	resetRegistry()
	t.Cleanup(resetRegistry)
	g := NewGameProcessor(make(chan GamePro, 1), nil)
	g.Code = "DUP"
	g.Status = GameStatusFinished // the game already ran
	AddGame("DUP", g)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- g.Process(ctx) }()
	g.GamePro.BeginGame <- GamePro{Code: "DUP"}
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done

	if g.Status != GameStatusFinished {
		t.Fatalf("a late BEGIN restarted the game: status %v", g.Status)
	}
}
