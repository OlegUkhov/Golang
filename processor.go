package main

import (
	"strings"
	"unicode/utf8"
)

// this file checks the strings,
// it is the main process of the project

type Processor interface {
	Process(input string) (Result, error)
}

// store calls it on a task's input, textanalyzer implements it

func validate(input string) error {
	if strings.TrimSpace(input) == "" {
		return ErrEmptyInput
	}
	return nil
}

// checks if the string gotten from the Process method is not empty and
//  doesnt consists of only spaces

type TextAnalyzer struct{}

// Empty struct just for having the Process method

func (TextAnalyzer) Process(input string) (Result, error) {
	err := validate(input)
	if err != nil {
		return Result{}, err
	}
	words := len(strings.Fields(input))
	runes := utf8.RuneCountInString(input)
	lines := strings.Count(input, "\n") + 1
	return Result{Words: words, Runes: runes, Lines: lines}, nil
}
