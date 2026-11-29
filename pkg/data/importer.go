package data

import (
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v2"
)

type QuizData struct {
	Id       string
	Question string   `yaml:question`
	Answer   string   `yaml:answer`
	ImageSrc *url.URL `yaml:imageSrc`
	Tags     []string `yaml:tags`
	// Options are optional multiple-choice choices; one must equal Answer.
	// Empty means the question is answered as free text.
	Options []string `yaml:"options"`
	Hints   []string `yaml:hints`
}

// RefinedQUizdata groups by tags and serial
//
//			"1": {
//					"question":  "",
//		            "answer": "",
//						},
//	        "2": {"question": "",
//						}
//			   	}
//
// &
// {"political": [1,100,12], "sports": [2,5,100]}
var QuizDataByTag map[string][]string
var QuizDataRefined map[string]QuizData

func PopulateRefinedData(quizData []QuizData) {
	// populate by tags
	QuizDataByTag = make(map[string][]string)
	QuizDataRefined = make(map[string]QuizData)

	// Convert imageSrc strings to URL and assign IDs first, so the tag index
	// below records real IDs rather than empty strings.
	for i, quiz := range quizData {
		quizData[i].Id = strconv.Itoa(i + 1)
		if quiz.ImageSrc != nil {
			if parsedURL, err := url.Parse(quiz.ImageSrc.String()); err == nil {
				quizData[i].ImageSrc = parsedURL
			}
		}
	}

	for _, quiz := range quizData {
		for _, tag := range quiz.Tags {
			// Lower-cased so category lookups are case-insensitive.
			key := strings.ToLower(strings.TrimSpace(tag))
			QuizDataByTag[key] = append(QuizDataByTag[key], quiz.Id)
		}
		QuizDataRefined[quiz.Id] = quiz
	}
}

// ParseQuizData parses the YAML file into a slice of QuizData
func ParseQuizData(filename string) error {
	var quizData []QuizData

	// Read the YAML file
	f, err := os.OpenFile(filename, os.O_RDWR, 0666)
	if err != nil {
		return err
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}

	// Unmarshal the YAML data
	err = yaml.Unmarshal(data, &quizData)
	if err != nil {
		return err
	}
	PopulateRefinedData(quizData)
	return nil
}
