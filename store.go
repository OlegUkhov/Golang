package main

import (
	"sync"
	"time"
)

type Store struct {
	mu             sync.RWMutex // secures the access to data of store
	lifecycleMu    sync.Mutex   // start and stop
	tasks          map[int]*Task
	nextID         int
	processor      Processor
	pool           *Pool
	started        bool
	ProcessTimeout time.Duration
}

func NewStore(p Processor) *Store {
	return &Store{
		tasks:          make(map[int]*Task),
		processor:      p,
		ProcessTimeout: 3 * time.Second,
	}
}

func (s *Store) getTask(id int) *Task {
	s.mu.RLock()
	t := s.tasks[id]
	s.mu.RUnlock()
	return t
}

func (s *Store) Create(input string) (*Task, error) {
	err := validate(input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.nextID = s.nextID + 1
	t := &Task{ID: s.nextID, Input: input, Status: StatusPending}
	s.tasks[t.ID] = t
	s.mu.Unlock()
	return t.snapshot(), nil // we return copy
}

func (s *Store) Get(id int) (*Task, error) {
	s.mu.RLock()
	t, ok := s.tasks[id]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrNotFound
	}
	return t.snapshot(), nil
}

func (s *Store) Process(id int) error {
	// to process by direct request, and Pool.process for worker
	// processed in calling goroutine
	t := s.getTask(id)
	if t == nil {
		return ErrNotFound
	}
	if err := t.transition(StatusProcessing); err != nil {
		return err
	}
	t.mu.Lock()
	input := t.Input
	t.mu.Unlock()

	res, err := s.processor.Process(input)

	t.mu.Lock()
	if err != nil {
		t.Status = StatusFailed
		t.mu.Unlock()
		return err
	}
	t.Result = &res
	t.Status = StatusCompleted
	t.mu.Unlock()
	return nil
}

func (s *Store) Start(workers, queueCap int) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return ErrAlreadyRunning
	}
	if workers < 2 {
		return ErrInvalidWorkers
	}
	if queueCap < 1 {
		return ErrInvalidQueue
	}
	s.pool = NewPool(s, s.processor, workers, queueCap)
	s.pool.processTimeout = s.ProcessTimeout
	s.pool.Start()
	s.started = true
	return nil
}

func (s *Store) Submit(id int) error { // find pool and give his request
	s.mu.RLock()
	p := s.pool
	s.mu.RUnlock()
	if p == nil {
		return ErrNotRunning
	}
	return p.submit(id)
}

// Stop accepting new tasks to pool
func (s *Store) Stop() {
	s.lifecycleMu.Lock() // not to stop before start
	defer s.lifecycleMu.Unlock()
	s.mu.Lock()
	p := s.pool
	s.started = false
	s.mu.Unlock()
	if p != nil {
		p.Stop() // Pool.Stop()
	}
}
