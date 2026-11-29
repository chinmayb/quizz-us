package play

import (
	"context"
	"log/slog"
	"testing"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"github.com/chinmayb/quizz-us/pkg/data"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// loadQuestions installs a question set and restores the globals afterwards.
func loadQuestions(t *testing.T, qs []data.QuizData) {
	t.Helper()
	refined, byTag := data.QuizDataRefined, data.QuizDataByTag
	t.Cleanup(func() { data.QuizDataRefined, data.QuizDataByTag = refined, byTag })
	data.PopulateRefinedData(qs)
}

func TestBuildGameSettings_MultipleChoice(t *testing.T) {
	if !buildGameSettings(&pb.CreateGameRequest{MultipleChoice: true}).MultipleChoice {
		t.Error("multiple_choice=true was not carried into settings")
	}
	if buildGameSettings(&pb.CreateGameRequest{}).MultipleChoice {
		t.Error("multiple choice should default to off (free text)")
	}
}

func TestCreateGame_MultipleChoice(t *testing.T) {
	loadQuestions(t, []data.QuizData{
		{Question: "q1", Answer: "a", Options: []string{"a", "b"}, Tags: []string{"history"}},
		{Question: "q2", Answer: "a", Tags: []string{"sports"}}, // free text only
	})
	srv := &PlayServer{log: slog.Default()}

	t.Run("categories with options are accepted", func(t *testing.T) {
		_, err := srv.CreateGame(context.Background(), &pb.CreateGameRequest{
			HostId: "mc-ok", HostName: "A", Categories: []string{"history"}, MultipleChoice: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("categories without options are rejected", func(t *testing.T) {
		_, err := srv.CreateGame(context.Background(), &pb.CreateGameRequest{
			HostId: "mc-bad", HostName: "A", Categories: []string{"sports"}, MultipleChoice: true,
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("want InvalidArgument, got %v", err)
		}
	})

	t.Run("free text is not restricted", func(t *testing.T) {
		_, err := srv.CreateGame(context.Background(), &pb.CreateGameRequest{
			HostId: "ft-ok", HostName: "A", Categories: []string{"sports"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
