package play

import (
	"context"
	"io"
	"log/slog"
	"testing"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// scriptedStream replays a fixed list of inbound messages, then EOF.
type scriptedStream struct {
	*fakePlayStream
	in []*pb.GamePlay
}

func (s *scriptedStream) Recv() (*pb.GamePlay, error) {
	if len(s.in) == 0 {
		return nil, io.EOF
	}
	m := s.in[0]
	s.in = s.in[1:]
	return m, nil
}

func TestPlay_RequestToMissingGameIsNotFound(t *testing.T) {
	for _, action := range []pb.GamePlayAction{pb.GamePlayAction_BEGIN, pb.GamePlayAction_HEARTBEAT} {
		t.Run(action.String(), func(t *testing.T) {
			stream := &scriptedStream{
				fakePlayStream: newFakePlayStream(context.Background()),
				in:             []*pb.GamePlay{{Id: "p1", Code: "GONE00", Cmd: &pb.GamePlay_Action{Action: action}}},
			}
			err := (&PlayServer{log: slog.Default()}).Play(stream)
			if status.Code(err) != codes.NotFound {
				t.Fatalf("got %v, want a NotFound status the client can show", err)
			}
		})
	}
}
