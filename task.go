package main

import "sync" //task model, states, transitions, mutex and snapshot

type Status int

const (
	StatusPending    Status = 1
	StatusQueued     Status = 2
	StatusProcessing Status = 3
	StatusCompleted  Status = 4
	StatusFailed     Status = 5
)

func (s Status) String() string {
	switch s {
	case StatusPending:
		return "pending"
	case StatusQueued:
		return "queued"
	case StatusProcessing:
		return "processing"
	case StatusCompleted:
		return "completed"
	case StatusFailed:
		return "failed"
	default:
		return "unknown"
	}
}

type Result struct {
	Words int
	Runes int
	Lines int
}

type Task struct {
	mu     sync.Mutex
	ID     int
	Input  string
	Status Status
	Result *Result
}

var allowedTransitions = map[Status][]Status{
	StatusPending:    {StatusQueued, StatusProcessing},
	StatusQueued:     {StatusProcessing},
	StatusProcessing: {StatusCompleted, StatusFailed},
}

func (t *Task) transition(to Status) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, allowed := range allowedTransitions[t.Status] {
		if allowed == to {
			t.Status = to
			return nil
		}
	}
	return ErrInvalidTransition
}


func (t *Task) snapshot() *Task { //for create and get
	//real tasks stays inside map, copy goes outside
	t.mu.Lock()
	defer t.mu.Unlock()
	cp := &Task{ID: t.ID, Input: t.Input, Status: t.Status}
	if t.Result != nil {
		result := *t.Result
		cp.Result = &result
	}
	return cp
}
