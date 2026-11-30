package ws

import (
	"errors"
	"io"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestClientFacingStreamError(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantMsg string
		wantOK  bool
	}{
		{"nil", nil, "", false},
		{"eof", io.EOF, "", false},
		{"plain error", errors.New("boom"), "", false},
		{"not found is forwarded", status.Error(codes.NotFound, "Game X not found"), "Game X not found", true},
		{"internal is hidden", status.Error(codes.Internal, "db password leaked"), "", false},
		{"canceled is hidden", status.Error(codes.Canceled, "context canceled"), "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msg, ok := clientFacingStreamError(tc.err)
			if msg != tc.wantMsg || ok != tc.wantOK {
				t.Fatalf("got (%q, %v), want (%q, %v)", msg, ok, tc.wantMsg, tc.wantOK)
			}
		})
	}
}
