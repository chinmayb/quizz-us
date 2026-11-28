package ws

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckOrigin(t *testing.T) {
	allowed := allowedOrigins("https://quiz.chinmaya.fyi/, https://other.example")

	tests := []struct {
		name   string
		origin string
		host   string
		want   bool
	}{
		{"configured origin", "https://quiz.chinmaya.fyi", "api.chinmaya.fyi", true},
		{"second configured origin", "https://other.example", "api.chinmaya.fyi", true},
		{"default production origin", "https://quizz.us", "api.chinmaya.fyi", true},
		{"local frontend dev server", "http://localhost:3001", "api.chinmaya.fyi", true},
		{"no origin header", "", "api.chinmaya.fyi", true},
		{"unknown origin rejected", "https://evil.example", "api.chinmaya.fyi", false},
		{"lookalike origin rejected", "https://quiz.chinmaya.fyi.evil.example", "api.chinmaya.fyi", false},
		{"http variant of configured origin rejected", "http://quiz.chinmaya.fyi", "api.chinmaya.fyi", false},
		{"direct local access", "http://example.com", "localhost:8080", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/playws", nil)
			r.Host = tt.host
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			if got := checkOrigin(allowed, r); got != tt.want {
				t.Fatalf("checkOrigin(origin=%q host=%q) = %v, want %v", tt.origin, tt.host, got, tt.want)
			}
		})
	}
}

func TestAllowedOrigins_EmptyExtra(t *testing.T) {
	if got := allowedOrigins(""); len(got) != len(defaultAllowedOrigins) {
		t.Fatalf("expected only defaults, got %d entries", len(got))
	}
}
