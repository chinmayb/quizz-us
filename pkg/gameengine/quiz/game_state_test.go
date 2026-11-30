package quiz

import (
	"fmt"
	"testing"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
)

func TestNewGameProcessor_DefaultState(t *testing.T) {
	g := NewGameProcessor(nil, nil)
	tests := []struct {
		name      string
		got, want any
	}{
		{"status", g.Status, GameStatusNotStarted},
		{"start time unset", g.StartTime.IsZero(), true},
		{"question duration", g.Settings.QuestionDuration, 30 * time.Second},
		{"target score", g.Settings.TargetScore, int32(10)},
		{"categories", len(g.Settings.Categories), 0},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

func TestMarkStarted(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	tests := []struct {
		name     string
		arg      time.Time
		wantFrom time.Time // StartTime must be within [wantFrom, wantTo]
		wantTo   time.Time
	}{
		{"uses the given time", at, at, at},
		{"zero time means now", time.Time{}, time.Now(), time.Now().Add(time.Minute)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGameProcessor(nil, nil)
			g.markStarted(tc.arg)
			if g.Status != GameStatusInProgress {
				t.Fatalf("status = %v, want IN_PROGRESS", g.Status)
			}
			if g.StartTime.Before(tc.wantFrom) || g.StartTime.After(tc.wantTo) {
				t.Fatalf("StartTime %v outside [%v, %v]", g.StartTime, tc.wantFrom, tc.wantTo)
			}
		})
	}
}

func TestBroadCastResult_MarksFinishedAndBroadcastsSummary(t *testing.T) {
	p1, p2 := newPlayer("p1", pb.PlayerStatus_PLAYING), newPlayer("p2", pb.PlayerStatus_PLAYING)
	p1.Player.Score, p2.Player.Score = 3, 5
	g := registerGame(t, "RESULT", p1, p2)
	g.Status = GameStatusInProgress

	broadCastResult("RESULT")

	if g.Status != GameStatusFinished {
		t.Fatalf("status = %v, want FINISHED", g.Status)
	}
	for _, p := range []*PlayerObj{p1, p2} {
		select {
		case msg := <-p.Result:
			s := msg.GetSummary()
			if s.GetStatus() != pb.GamePlayStatus_GAME_OVER || len(s.GetPlayers()) != 2 {
				t.Fatalf("%s got %v, want a GAME_OVER summary of 2 players", p.Player.Id, s)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s got no summary", p.Player.Id)
		}
	}
}

func TestAddPlayerIfRoom_CapsPlayers(t *testing.T) {
	registerGame(t, "CAP")
	for i := 0; i < MaxPlayers; i++ {
		if err := AddPlayerIfRoom("CAP", newPlayer(fmt.Sprintf("p%d", i), pb.PlayerStatus_PLAYING)); err != nil {
			t.Fatalf("player %d should fit: %v", i, err)
		}
	}
	extra := newPlayer("extra", pb.PlayerStatus_PLAYING)
	if err := AddPlayerIfRoom("CAP", extra); err != ErrGameFull {
		t.Fatalf("got %v, want ErrGameFull", err)
	}
	if _, err := GetPlayer("CAP", "extra"); err == nil {
		t.Fatal("a rejected player must not be registered")
	}
	if err := AddPlayerIfRoom("NOPE", extra); err == nil {
		t.Fatal("an unknown game should error")
	}
}
