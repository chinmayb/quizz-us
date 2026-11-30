package quiz

import (
	"errors"
	"regexp"
	"testing"
)

func TestGenerateGameCode(t *testing.T) {
	t.Cleanup(resetRegistry)
	re := regexp.MustCompile("^[A-Z0-9]{6}$")
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		code, err := GenerateGameCode()
		if err != nil {
			t.Fatal(err)
		}
		if !re.MatchString(code) {
			t.Fatalf("want a 6-char uppercase alphanumeric code, got %q", code)
		}
		seen[code] = true
	}
	if len(seen) < 2 {
		t.Fatalf("expected distinct codes across runs, got %d", len(seen))
	}
}

func TestGenerateUniqueGameCode(t *testing.T) {
	entropy := errors.New("entropy unavailable")
	tests := []struct {
		name         string
		taken        []string
		candidates   []string // returned in order; "ERR" yields an error
		maxAttempts  int
		want         string
		wantErr      error
		wantAttempts int
	}{
		{"retries past a collision", []string{"ABC123"}, []string{"ABC123", "XYZ789"}, 3, "XYZ789", nil, 2},
		{"gives up after maxAttempts", []string{"AAAAAA"}, []string{"AAAAAA", "AAAAAA"}, 2, "", errCodeGenExhausted, 2},
		{"no attempts allowed", nil, []string{"ABC123"}, 0, "", errCodeGenExhausted, 0},
		{"a candidate error is wrapped", nil, []string{"ERR"}, 2, "", entropy, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resetRegistry()
			t.Cleanup(resetRegistry)
			for _, c := range tc.taken {
				AddGame(c, &Game{players: PlayersMap{}})
			}
			calls := 0
			next := func() (string, error) {
				c := tc.candidates[calls]
				calls++
				if c == "ERR" {
					return "", entropy
				}
				return c, nil
			}

			got, err := generateUniqueGameCode(tc.maxAttempts, next)
			if !errors.Is(err, tc.wantErr) || got != tc.want || calls != tc.wantAttempts {
				t.Fatalf("got (%q, %v) after %d attempts, want (%q, %v) after %d",
					got, err, calls, tc.want, tc.wantErr, tc.wantAttempts)
			}
		})
	}
}
