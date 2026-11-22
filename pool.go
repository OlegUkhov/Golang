package main

import "sync"

type Pool struct {
	mu        sync.Mutex
	store     *Store
	processor Processor
	queue     chan int
	workers   int
	wg        sync.WaitGroup
	closed    bool
}

func NewPool(store *Store, processor Processor, workers, queueCap int) *Pool {
	return &Pool{
		store:     store,
		processor: processor,
		queue:     make(chan int, queueCap),
		workers:   workers,
	}
}

func (p *Pool) Start() {
	p.wg.Add(p.workers)
	for i := 0; i < p.workers; i++ {
		go p.worker()
	}
}

func (p *Pool) worker() {
	defer p.wg.Done()
	for id := range p.queue {
		p.process(id)
	}
}

func (p *Pool) process(id int) {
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

	res, err := p.processor.Process(input)

	t.mu.Lock()
	if err != nil {
		t.mu.Unlock()
		t.transition(StatusFailed)
		return
	}
	t.Result = &res
	t.mu.Unlock()
	t.transition(StatusCompleted)
}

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
	case p.queue <- id:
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

func (p *Pool) Stop() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	close(p.queue)
	p.mu.Unlock()
	p.wg.Wait()
}
