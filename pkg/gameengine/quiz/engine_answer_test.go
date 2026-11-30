package quiz

import "testing"

func TestAnswerMatches(t *testing.T) {
	tests := []struct {
		want, guess string
		ok          bool
	}{
		{"Sunil Gavaskar", "sunil gavaskar", true},
		{"Sunil Gavaskar", "Gavaskar", true},
		{"Sunil Gavaskar", "Sunil", false},
		{"a-b", "a b", true},
		{"a-b", "a-b", true},
		{"a-b", "b", false}, // single letter is too weak a partial
		{"Spider-Man", "spider man", true},
		{"United States of America", "of America", true},
		{"United States of America", "of", false},
		{"Paris", "Pari", false},
		{"Paris", "", false},
		{"Paris", "  ", false},
		{"1998", "1998", true},
		{"Sunil Gavaskar", "Rahul Sunil Gavaskar", false},
	}
	for _, tc := range tests {
		if got := answerMatches(tc.want, tc.guess); got != tc.ok {
			t.Errorf("answerMatches(%q, %q) = %v, want %v", tc.want, tc.guess, got, tc.ok)
		}
	}
}
