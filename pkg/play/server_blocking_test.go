package play

import (
	"context"
	"log/slog"
	"testing"
	"time"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
	"github.com/chinmayb/quizz-us/pkg/gameengine/quiz"
)

// playReturns runs Play over the scripted messages and reports whether it
// returned (rather than blocking on the game loop) within d.
func playReturns(in []*pb.GamePlay, d time.Duration) bool {
	stream := &scriptedStream{fakePlayStream: newFakePlayStream(context.Background()), in: in}
	done := make(chan struct{})
	go func() { _ = (&PlayServer{log: slog.Default()}).Play(stream); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

func action(id, code string, a pb.GamePlayAction) *pb.GamePlay {
	return &pb.GamePlay{Id: id, Code: code, Cmd: &pb.GamePlay_Action{Action: a}}
}

// A second BEGIN (e.g. a double-click on Start) used to block the host's whole
// stream until the game ended.
func TestPlay_DuplicateBeginDoesNotBlock(t *testing.T) {
	refined, byTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = refined, byTag })
	data.PopulateRefinedData([]data.QuizData{{Question: "q", Answer: "a", Tags: []string{"t"}}})

	const code = "DUPBEGIN"
	if _, err := initGame(context.Background(), code, "host", nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { quiz.RemoveGame(code) })
	hostQuestions := make(chan *data.QuizData, 1)
	quiz.AddPlayerToRegistry(code, &quiz.PlayerObj{
		Player:            &pb.Player{Id: "host"},
		QuestionForPlayer: hostQuestions,
		Result:            make(chan *pb.GamePlay, 1),
	})

	begin := action("host", code, pb.GamePlayAction_BEGIN)
	if !playReturns([]*pb.GamePlay{begin, begin, begin}, 3*time.Second) {
		t.Fatal("the stream blocked on a duplicate BEGIN")
	}
	// The first BEGIN still starts the game. Receiving the question also orders
	// the game goroutine's reads of the question data before this test restores it.
	select {
	case <-hostQuestions:
	case <-time.After(3 * time.Second):
		t.Fatal("the game never started")
	}
}

// An answer sent while the game loop isn't reading (e.g. during the reveal
// pause) used to block that player's stream, heartbeats included.
func TestPlay_AnswerToBusyGameDoesNotBlock(t *testing.T) {
	old := answerSendTimeout
	answerSendTimeout = 50 * time.Millisecond
	t.Cleanup(func() { answerSendTimeout = old })

	const code = "BUSY"
	game := quiz.NewGameProcessor(make(chan quiz.GamePro, 1), make(chan quiz.PlayerObj)) // nobody reads AnswerChan
	game.Code = code
	quiz.AddGame(code, game)
	t.Cleanup(func() { quiz.RemoveGame(code) })

	answer := &pb.GamePlay{Id: "p1", Code: code, Cmd: &pb.GamePlay_Command{Command: &pb.GamePlayCommand{Id: "q1", PlayerAnswer: "x"}}}
	if !playReturns([]*pb.GamePlay{answer, answer}, 3*time.Second) {
		t.Fatal("the stream blocked on a busy game loop")
	}
}
