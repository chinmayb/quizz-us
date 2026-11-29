package quiz

import (
	"context"
	"fmt"
	log "log/slog"
	"math/rand"
	"strings"

	"github.com/chinmayb/quizz-us/pkg/data"
)

// QuizEngine is the actual implementation of producing questions
// & validating answers
type QuizEnginer interface {

	// Retuns a channel of unique questions to the given request
	ProduceQuestions(ctx context.Context, req any) (chan *data.QuizData, chan error)

	// Validates the answer that is present in answer channel
	ValidateAnswer(ctx context.Context, ans *data.QuizData) bool
}

type quizengine struct {
	// ids is the pool of question IDs this engine draws from.
	ids []string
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

// ProduceQuestions produce unique question
func (q *quizengine) ProduceQuestions(ctx context.Context, req any) (chan *data.QuizData, chan error) {
	questn := make(chan *data.QuizData)
	ids := q.ids
	if len(ids) == 0 {
		errs := make(chan error, 1)
		errs <- fmt.Errorf("no questions available")
		return questn, errs
	}
	go func() {
		quizD := data.QuizDataRefined[ids[rand.Intn(len(ids))]]
		if !q.multipleChoice {
			quizD.Options = nil // a copy; the stored question keeps its options
		}
		questn <- &quizD
	}()
	return questn, nil
}

func (q *quizengine) ValidateAnswer(ctx context.Context, qui *data.QuizData) bool {
	// TODO enhance the input to regex the answer
	// such as gavaskar can be considered as right answer
	// instead of sunil gavaskar
	return strings.EqualFold(strings.ToLower(data.QuizDataRefined[qui.Id].Answer), strings.ToLower(qui.Answer))
}
