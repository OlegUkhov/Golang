package main

import (
	"context"
	"sync"
	"time"
)

type Pool struct { // object that manages group of workers and common queue
	mu             sync.Mutex
	store          *Store
	processor      Processor
	queue          chan int // bypasses task ids
	workers        int
	wg             sync.WaitGroup
	closed         bool
	processTimeout time.Duration
}

// newpool to create Pool object for work
func NewPool(store *Store, processor Processor, workers, queueCap int) *Pool {
	return &Pool{
		store:          store,
		processor:      processor,
		queue:          make(chan int, queueCap),
		workers:        workers,
		processTimeout: 3 * time.Second,
	}
}

func (p *Pool) Start() { // just start goroutines here
	p.wg.Add(p.workers) // wg counts workers
	for i := 0; i < p.workers; i++ {
		go p.worker()
	}
}

func (p *Pool) worker() { // async tasks execution
	defer p.wg.Done()
	for id := range p.queue { // loop until closing or emptiness
		p.process(id)
	}
}

func (p *Pool) process(id int) {
	// processed in working goroutine
	t := p.store.getTask(id)
	if t == nil {
		return
	}
	if err := t.transition(StatusProcessing); err != nil {
		return
	}
	t.mu.Lock()
	input := t.Input
	t.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), p.processTimeout)
	defer cancel()

	var res Result
	var err error
	if cp, ok := p.processor.(ContextProcessor); ok {
		res, err = cp.ProcessCtx(ctx, input)
	} else {
		res, err = p.processor.Process(input)
	}

	t.mu.Lock()
	if ctx.Err() != nil {
		t.Status = StatusFailed
		t.mu.Unlock()
		return
	}
	if err != nil {
		t.Status = StatusFailed
		t.mu.Unlock()
		return
	}
	t.Result = &res
	t.Status = StatusCompleted
	t.mu.Unlock()
}

// to safely accept task to queue of pool
func (p *Pool) submit(id int) error {
	t := p.store.getTask(id)
	if t == nil {
		return ErrNotFound
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return ErrShutdown
	}
	t.mu.Lock()
	if t.Status != StatusPending {
		t.mu.Unlock()
		p.mu.Unlock()
		return ErrInvalidTransition
	}
	select {
	case p.queue <- id: // sending
		t.Status = StatusQueued
		t.mu.Unlock()
		p.mu.Unlock()
		return nil
	default:
		t.mu.Unlock()
		p.mu.Unlock()
		return ErrQueueFull
	}
}

func (p *Pool) Stop() { // stops queue
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.queue)
	}
	p.mu.Unlock()
	p.wg.Wait()
}
