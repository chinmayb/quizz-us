package quiz

import (
	"context"
	"fmt"
	log "log/slog"
	"math/rand"
	"strings"
	"unicode"

	"github.com/chinmayb/quizz-us/pkg/data"
)

// QuizEngine is the actual implementation of producing questions
// & validating answers
type QuizEnginer interface {

	// NextQuestion returns a random question from the pool.
	NextQuestion() (*data.QuizData, error)

	// Validates the answer that is present in answer channel
	ValidateAnswer(ctx context.Context, ans *data.QuizData) bool
}

type quizengine struct {
	// ids is the pool of question IDs this engine draws from. It is shuffled
	// and walked in order, so a question repeats only after the whole pool
	// has been asked. Only the game's loop calls NextQuestion, so no lock.
	ids  []string
	next int
	// multipleChoice keeps each question's options; otherwise they are
	// stripped so the question is answered as free text.
	multipleChoice bool
}

// newQuizEnginerFor returns an engine that only draws questions tagged with
// one of the given categories; with none, it draws from every question. With
// multipleChoice it further keeps only questions that have options.
func newQuizEnginerFor(categories []string, multipleChoice bool) QuizEnginer {
	return &quizengine{ids: CandidateQuestionIDs(categories, multipleChoice), multipleChoice: multipleChoice}
}

// CandidateQuestionIDs is the pool of question IDs a game with these settings
// draws from. Callers use it to reject a game that would have no questions.
func CandidateQuestionIDs(categories []string, multipleChoice bool) []string {
	ids := candidateQuestionIDs(categories)
	if !multipleChoice {
		return ids
	}
	withOptions := ids[:0:0]
	for _, id := range ids {
		if len(data.QuizDataRefined[id].Options) > 0 {
			withOptions = append(withOptions, id)
		}
	}
	return withOptions
}

// candidateQuestionIDs returns the IDs of questions tagged with any of the
// categories (case-insensitive). With no categories, or none that match, it
// returns every question ID so a game can still start.
func candidateQuestionIDs(categories []string) []string {
	var ids []string
	seen := make(map[string]bool)
	for _, c := range categories {
		for _, id := range data.QuizDataByTag[strings.ToLower(strings.TrimSpace(c))] {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) > 0 {
		return ids
	}
	if len(categories) > 0 {
		log.Warn("no questions match the requested categories, using all questions", "categories", categories)
	}
	all := make([]string, 0, len(data.QuizDataRefined))
	for id := range data.QuizDataRefined {
		all = append(all, id)
	}
	return all
}

// NextQuestion returns the next question of a shuffled pass over the pool
// (reshuffled once it is used up). Options are stripped unless the game is
// multiple choice; the stored question keeps them.
func (q *quizengine) NextQuestion() (*data.QuizData, error) {
	if len(q.ids) == 0 {
		return nil, fmt.Errorf("no questions available")
	}
	if q.next == 0 {
		rand.Shuffle(len(q.ids), func(i, j int) { q.ids[i], q.ids[j] = q.ids[j], q.ids[i] })
	}
	quizD := data.QuizDataRefined[q.ids[q.next]]
	q.next = (q.next + 1) % len(q.ids)
	if !q.multipleChoice {
		quizD.Options = nil // a copy
	}
	return &quizD, nil
}

func (q *quizengine) ValidateAnswer(ctx context.Context, qui *data.QuizData) bool {
	want, ok := data.QuizDataRefined[qui.Id]
	if !ok {
		return false
	}
	if q.multipleChoice {
		// Options are exact strings; a partial match would blur them.
		return strings.EqualFold(strings.TrimSpace(want.Answer), strings.TrimSpace(qui.Answer))
	}
	return answerMatches(want.Answer, qui.Answer)
}

// answerTokens lowercases s and splits it into alphanumeric words, so "a-b",
// "A B" and "a, b" all become [a b].
func answerTokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

// answerMatches reports whether guess is an acceptable answer for want. It is
// correct when the words match ignoring case and punctuation ("a-b" ~ "a b"),
// or when the guess is the tail of a multi-word answer that includes its last
// word, so "Gavaskar" and "Sunil Gavaskar" both match "Sunil Gavaskar" while a
// first name alone does not.
func answerMatches(want, guess string) bool {
	w, g := answerTokens(want), answerTokens(guess)
	if len(g) == 0 || len(w) == 0 {
		return strings.EqualFold(strings.TrimSpace(want), strings.TrimSpace(guess)) && strings.TrimSpace(want) != ""
	}
	if len(g) > len(w) {
		return false
	}
	tail := w[len(w)-len(g):]
	for i := range g {
		if g[i] != tail[i] {
			return false
		}
	}
	// A partial guess must be a real word, not a stray letter or "of".
	return len(g) == len(w) || len(strings.Join(g, "")) >= 3
}
