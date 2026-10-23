package main

import "errors"

var ErrEmptyInput = errors.New("invalid input") // if the string is empty or only of spaces
// returned by validate()
var ErrNotFound = errors.New("task is not found") // if the task is not found with function Get

var ErrInvalidTransition = errors.New("invalid transition") // if the transition through process stages is not valid
//returned by transition()

// and they are used in task_test.go to check if the error is
//     correct in intentionally incorrect test
