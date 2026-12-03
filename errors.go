package main

import "errors"

var ErrEmptyInput = errors.New("invalid input")
var ErrNotFound = errors.New("task is not found")
var ErrInvalidTransition = errors.New("invalid transition")

// new checkpoint2 errors
var ErrQueueFull = errors.New("task queue is full")
var ErrNotRunning = errors.New("processing is not running")         //pool not created
var ErrShutdown = errors.New("processing is stopped")               //pool closed
var ErrAlreadyRunning = errors.New("processing is already running") //start when started
var ErrInvalidWorkers = errors.New("invalid number of workers")     // less than 2 workers
var ErrInvalidQueue = errors.New("invalid queue capacity")          //capacity is less than 1
