package main

import (
	"context"
	"strings"
	"unicode/utf8"
)

type Processor interface {
	Process(input string) (Result, error)
}

type ContextProcessor interface {
	ProcessCtx(ctx context.Context, input string) (Result, error)
}

func validate(input string) error {
	if strings.TrimSpace(input) == "" {
		return ErrEmptyInput
	}
	return nil
}

type TextAnalyzer struct{}

func (TextAnalyzer) Process(input string) (Result, error) {
	return TextAnalyzer{}.ProcessCtx(context.Background(), input)
}

func (TextAnalyzer) ProcessCtx(ctx context.Context, input string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := validate(input); err != nil {
		return Result{}, err
	}
	words := len(strings.Fields(input))
	runes := utf8.RuneCountInString(input)
	lines := strings.Count(input, "\n") + 1
	return Result{Words: words, Runes: runes, Lines: lines}, nil
}
