package main

import "errors"

var ErrEmptyInput = errors.New("invalid input")
var ErrNotFound = errors.New("task is not found")
var ErrInvalidTransition = errors.New("invalid transition")
var ErrQueueFull = errors.New("task queue is full")
var ErrNotRunning = errors.New("processing is not running")
var ErrShutdown = errors.New("processing is stopped")
var ErrAlreadyRunning = errors.New("processing is already running")
var ErrInvalidWorkers = errors.New("invalid number of workers")
var ErrInvalidQueue = errors.New("invalid queue capacity")
