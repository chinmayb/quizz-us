package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestShippedQuizData guards the quiz-data/ directory that gets deployed: it must
// parse, be non-trivial in size, and contain no empty or HTML-escaped text.
func TestShippedQuizData(t *testing.T) {
	if err := ParseQuizData("../../quiz-data"); err != nil {
		t.Fatalf("ParseQuizData: %v", err)
	}
	if len(QuizDataRefined) < 100 {
		t.Fatalf("expected at least 100 questions, got %d", len(QuizDataRefined))
	}
	for id, q := range QuizDataRefined {
		if strings.TrimSpace(q.Question) == "" || strings.TrimSpace(q.Answer) == "" {
			t.Errorf("question %s has empty question or answer: %+v", id, q)
		}
		for _, s := range []string{q.Question, q.Answer} {
			if strings.Contains(s, "&quot;") || strings.Contains(s, "&#039;") || strings.Contains(s, "&amp;") {
				t.Errorf("question %s contains an HTML entity: %q", id, s)
			}
		}
		if q.ImageSrc != nil && strings.Contains(q.ImageSrc.Host, "example.com") {
			t.Errorf("question %s still has a placeholder image: %s", id, q.ImageSrc)
		}
	}
}

// TestPopulateRefinedData_TagIndexHoldsRealIDs guards the tag index used to
// filter questions by category: it must list question IDs, not empty strings.
func TestPopulateRefinedData_TagIndexHoldsRealIDs(t *testing.T) {
	restoreQuizGlobals(t)
	PopulateRefinedData([]QuizData{
		{Question: "a", Answer: "1", Tags: []string{"history", "easy"}},
		{Question: "b", Answer: "2", Tags: []string{"sports", "easy"}},
		{Question: "c", Answer: "3", Tags: []string{"history"}},
	})

	if got := QuizDataByTag["history"]; len(got) != 2 || got[0] != "1" || got[1] != "3" {
		t.Fatalf("history ids = %v, want [1 3]", got)
	}
	if got := QuizDataByTag["sports"]; len(got) != 1 || got[0] != "2" {
		t.Fatalf("sports ids = %v, want [2]", got)
	}
	for _, id := range QuizDataByTag["easy"] {
		if q, ok := QuizDataRefined[id]; !ok || q.Id != id {
			t.Fatalf("tag index id %q does not resolve to a question: %+v", id, q)
		}
	}
}

// TestShippedQuizData_HasHostCategories makes sure each category offered in the
// host form has questions behind it.
func TestShippedQuizData_HasHostCategories(t *testing.T) {
	restoreQuizGlobals(t)
	if err := ParseQuizData("../../quiz-data"); err != nil {
		t.Fatalf("ParseQuizData: %v", err)
	}
	for _, tag := range []string{"computers", "history", "sports", "technology"} {
		if n := len(QuizDataByTag[tag]); n < 10 {
			t.Errorf("category %q has %d questions, want at least 10", tag, n)
		}
	}
}

// TestPopulateRefinedData_TagsAreCaseInsensitive: a tag written as "Europe"
// in the YAML must be found by a lower-case category lookup.
func TestPopulateRefinedData_TagsAreCaseInsensitive(t *testing.T) {
	restoreQuizGlobals(t)
	PopulateRefinedData([]QuizData{{Question: "a", Answer: "1", Tags: []string{"Europe", " History "}}})

	if got := QuizDataByTag["europe"]; len(got) != 1 || got[0] != "1" {
		t.Fatalf("europe ids = %v, want [1]", got)
	}
	if got := QuizDataByTag["history"]; len(got) != 1 {
		t.Fatalf("history ids = %v, want one entry", got)
	}
}

// restoreQuizGlobals puts the package-level question data back after a test.
func restoreQuizGlobals(t *testing.T) {
	t.Helper()
	refined, byTag := QuizDataRefined, QuizDataByTag
	t.Cleanup(func() { QuizDataRefined, QuizDataByTag = refined, byTag })
}

// writeYAML writes content to dir/name, creating dir.
func writeYAML(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestParseQuizData_ShardsAndCustom: questions from every file are loaded,
// IDs are stable per file, and custom tags join the category index.
func TestParseQuizData_ShardsAndCustom(t *testing.T) {
	restoreQuizGlobals(t)
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "opentdb"), "science-nature.yaml", "- question: a\n  answer: \"1\"\n  tags: [science & nature]\n")
	writeYAML(t, filepath.Join(root, "custom"), "office.yml", "- question: b\n  answer: \"2\"\n  tags: [Office]\n- question: c\n  answer: x\n  options: [X, y]\n  tags: [office]\n")
	writeYAML(t, filepath.Join(root, "custom"), "README.md", "ignored")

	if err := ParseQuizData(root); err != nil {
		t.Fatalf("ParseQuizData: %v", err)
	}
	for _, id := range []string{"opentdb-science-nature-1", "custom-office-1", "custom-office-2"} {
		if _, ok := QuizDataRefined[id]; !ok {
			t.Errorf("missing question id %q; have %v", id, QuizDataRefined)
		}
	}
	if got := QuizDataByTag["office"]; len(got) != 2 {
		t.Errorf("office ids = %v, want 2", got)
	}
}

func TestParseQuizData_RejectsBadCustomQuestions(t *testing.T) {
	restoreQuizGlobals(t)
	for name, content := range map[string]string{
		"empty answer":          "- question: a\n  answer: \"\"\n",
		"answer not in options": "- question: a\n  answer: z\n  options: [x, y]\n",
		"bad yaml":              "- question: [\n",
		"unknown difficulty":    "- question: a\n  answer: z\n  difficulty: impossible\n",
	} {
		root := t.TempDir()
		writeYAML(t, filepath.Join(root, "custom"), "bad.yaml", content)
		if err := ParseQuizData(root); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// TestShippedQuizData_NoDuplicateQuestions catches a custom question that
// repeats one already shipped (or another custom one).
func TestShippedQuizData_NoDuplicateQuestions(t *testing.T) {
	restoreQuizGlobals(t)
	if err := ParseQuizData("../../quiz-data"); err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for id, q := range QuizDataRefined {
		key := strings.ToLower(strings.TrimSpace(q.Question))
		if prev, ok := seen[key]; ok {
			t.Errorf("duplicate question %q in %s and %s", q.Question, prev, id)
		}
		seen[key] = id
	}
}

// A question with several tags is stored once (one ID, one file) but is
// indexed under every tag, so it is found from each category.
func TestParseQuizData_MultiTagQuestionIndexedUnderEveryTag(t *testing.T) {
	restoreQuizGlobals(t)
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "custom"), "misc.yaml",
		"- question: Which 1997 film won 11 Oscars?\n  answer: Titanic\n  tags: [film, history]\n")

	if err := ParseQuizData(root); err != nil {
		t.Fatal(err)
	}
	if len(QuizDataRefined) != 1 {
		t.Fatalf("want 1 stored question, got %d", len(QuizDataRefined))
	}
	for _, tag := range []string{"film", "history"} {
		if got := QuizDataByTag[tag]; len(got) != 1 || got[0] != "custom-misc-1" {
			t.Errorf("%s ids = %v, want [custom-misc-1]", tag, got)
		}
	}
}

// TestShippedQuizData_HostCategoriesHaveMultipleChoice: multiple-choice games
// only use questions with options, so each host category needs enough of them.
func TestShippedQuizData_HostCategoriesHaveMultipleChoice(t *testing.T) {
	restoreQuizGlobals(t)
	if err := ParseQuizData("../../quiz-data"); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"computers", "history", "sports", "technology"} {
		n := 0
		for _, id := range QuizDataByTag[tag] {
			if len(QuizDataRefined[id].Options) > 0 {
				n++
			}
		}
		if n < 10 {
			t.Errorf("category %q has %d multiple-choice questions, want at least 10", tag, n)
		}
	}
}

// Difficulty is a field, not a pseudo-category: no question may still carry it
// as a tag, or "easy" would show up as a category.
func TestShippedQuizData_DifficultyIsNotATag(t *testing.T) {
	restoreQuizGlobals(t)
	if err := ParseQuizData("../../quiz-data"); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"easy", "medium", "hard"} {
		if ids := QuizDataByTag[d]; len(ids) > 0 {
			t.Errorf("difficulty %q is still a tag on %d questions", d, len(ids))
		}
	}
	withDifficulty := 0
	for _, q := range QuizDataRefined {
		if q.Difficulty != "" {
			withDifficulty++
		}
	}
	if withDifficulty < 1000 {
		t.Errorf("only %d questions have a difficulty; the migration lost some", withDifficulty)
	}
}

func TestParseQuizData_ReadsDifficulty(t *testing.T) {
	restoreQuizGlobals(t)
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "custom"), "d.yaml", "- question: a\n  answer: x\n  difficulty: hard\n- question: b\n  answer: y\n")
	if err := ParseQuizData(root); err != nil {
		t.Fatal(err)
	}
	if got := QuizDataRefined["custom-d-1"].Difficulty; got != "hard" {
		t.Errorf("difficulty = %q, want hard", got)
	}
	if got := QuizDataRefined["custom-d-2"].Difficulty; got != "" {
		t.Errorf("an unset difficulty should stay empty, got %q", got)
	}
}
