package cmd

import "testing"

func TestDefaultHTTPPort(t *testing.T) {
	tests := []struct {
		env  string
		want int
	}{
		{"", 8080},
		{"10000", 10000},
		{"notanumber", 8080},
		{"0", 8080},
		{"70000", 8080},
	}
	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			t.Setenv("PORT", tt.env)
			if got := defaultHTTPPort(); got != tt.want {
				t.Fatalf("PORT=%q: got %d, want %d", tt.env, got, tt.want)
			}
		})
	}
}

func TestServeFlagsParse(t *testing.T) {
	if err := serveCmd.ParseFlags([]string{"--port", "1234", "--grpc-port", "5678"}); err != nil {
		t.Fatalf("ParseFlags: %v", err)
	}
	if *port != 1234 || *grpcPort != 5678 {
		t.Fatalf("got port=%d grpcPort=%d, want 1234/5678", *port, *grpcPort)
	}
}
