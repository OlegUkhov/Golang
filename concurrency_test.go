package main

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStart_OK(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	if err := store.Start(3, 4); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := store.Start(3, 4); !errors.Is(err, ErrAlreadyRunning) {
		t.Errorf("second start err = %v, want ErrAlreadyRunning", err)
	}
	store.Stop()
}

func TestStart_Invalid(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	if err := store.Start(1, 4); !errors.Is(err, ErrInvalidWorkers) {
		t.Errorf("err = %v, want ErrInvalidWorkers", err)
	}
	if err := store.Start(0, 4); !errors.Is(err, ErrInvalidWorkers) {
		t.Errorf("err = %v, want ErrInvalidWorkers", err)
	}
	if err := store.Start(2, 0); !errors.Is(err, ErrInvalidQueue) {
		t.Errorf("err = %v, want ErrInvalidQueue", err)
	}
}

func TestSubmit_NotRunning(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	task, _ := store.Create("hello")
	if err := store.Submit(task.ID); !errors.Is(err, ErrNotRunning) {
		t.Errorf("err = %v, want ErrNotRunning", err)
	}
}

func TestSubmit_NotFound(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 4)
	defer store.Stop()
	if err := store.Submit(999); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestSubmit_Async(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 4)
	defer store.Stop()

	task, err := store.Create("hello world")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := store.Submit(task.ID); err != nil {
		t.Fatalf("submit: %v", err)
	}
	got, _ := store.Get(task.ID)
	if got.Status == StatusPending {
		t.Errorf("status must not be pending right after submit")
	}
	store.Stop()
	got, _ = store.Get(task.ID)
	if got.Status != StatusCompleted {
		t.Errorf("status = %v, want completed after stop", got.Status)
	}
	if got.Result == nil || got.Result.Words != 2 || got.Result.Runes != 11 {
		t.Errorf("wrong result: %+v", got.Result)
	}
}

func TestProcess_MultipleTasks(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(3, 5)
	defer store.Stop()

	cases := []struct {
		text  string
		words int
		runes int
		lines int
	}{
		{"hello world", 2, 11, 1},
		{"one two three", 3, 13, 1},
		{"a\nb\nc", 3, 5, 3},
		{"Привет мир", 2, 10, 1},
		{"go", 1, 2, 1},
	}

	ids := make([]int, 0, len(cases))
	for _, c := range cases {
		task, err := store.Create(c.text)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := store.Submit(task.ID); err != nil {
			t.Fatalf("submit: %v", err)
		}
		ids = append(ids, task.ID)
	}
	store.Stop()

	for i, c := range cases {
		got, err := store.Get(ids[i])
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.Status != StatusCompleted {
			t.Errorf("task %d status = %v, want completed", ids[i], got.Status)
		}
		if got.Result == nil || got.Result.Words != c.words || got.Result.Runes != c.runes || got.Result.Lines != c.lines {
			t.Errorf("task %d result = %+v, want %+v", ids[i], got.Result, c)
		}
	}
}

func TestSubmit_DuplicateAndInvalid(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 4)
	defer store.Stop()

	task, _ := store.Create("hello world")
	if err := store.Submit(task.ID); err != nil {
		t.Fatalf("first submit: %v", err)
	}
	if err := store.Submit(task.ID); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("duplicate submit err = %v, want ErrInvalidTransition", err)
	}
	if err := store.Submit(999); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown submit err = %v, want ErrNotFound", err)
	}
}

func TestSubmit_AfterStop(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 4)
	task, _ := store.Create("hello world")
	if err := store.Submit(task.ID); err != nil {
		t.Fatalf("submit: %v", err)
	}
	store.Stop()
	if err := store.Submit(task.ID); !errors.Is(err, ErrShutdown) {
		t.Errorf("submit after stop err = %v, want ErrShutdown", err)
	}
	got, _ := store.Get(task.ID)
	if got.Status != StatusCompleted {
		t.Errorf("status = %v, want completed", got.Status)
	}
}

func TestStop_Idempotent(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 4)
	task, _ := store.Create("hello world")
	store.Submit(task.ID)
	store.Stop()
	store.Stop()
	got, _ := store.Get(task.ID)
	if got.Status != StatusCompleted {
		t.Errorf("status = %v, want completed", got.Status)
	}
}

func TestProcess_FailedPool(t *testing.T) {
	store := NewStore(failingProcessor{})
	store.Start(2, 4)
	task, _ := store.Create("hello")
	if err := store.Submit(task.ID); err != nil {
		t.Fatalf("submit: %v", err)
	}
	store.Stop()
	got, err := store.Get(task.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != StatusFailed {
		t.Errorf("status = %v, want failed", got.Status)
	}
	if got.Result != nil {
		t.Errorf("result must be nil after failure")
	}
}

func TestSubmit_ConcurrentDuplicate(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 4)
	defer store.Stop()

	task, _ := store.Create("hello world")
	var okCount int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := store.Submit(task.ID); err == nil {
				atomic.AddInt32(&okCount, 1)
			}
		}()
	}
	wg.Wait()
	if okCount != 1 {
		t.Errorf("exactly one concurrent submit should succeed, got %d", okCount)
	}
	got, _ := store.Get(task.ID)
	if got.Status == StatusPending {
		t.Errorf("task must not stay pending after a successful submit")
	}
}

func TestSubmitStop_Concurrent(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 4)

	ids := make([]int, 0, 10)
	for i := 0; i < 10; i++ {
		task, _ := store.Create("hello world")
		ids = append(ids, task.ID)
	}

	var wg sync.WaitGroup
	type subResult struct {
		id  int
		err error
	}
	results := make([]subResult, 0, 10)
	var mu sync.Mutex
	for _, id := range ids {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			err := store.Submit(id)
			mu.Lock()
			results = append(results, subResult{id, err})
			mu.Unlock()
		}(id)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		store.Stop()
	}()
	wg.Wait()

	for _, r := range results {
		got, err := store.Get(r.id)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		switch r.err {
		case nil:
			if got.Status != StatusCompleted {
				t.Errorf("id %d submitted ok but status = %v", r.id, got.Status)
			}
		case ErrShutdown, ErrQueueFull:
			if got.Status != StatusPending {
				t.Errorf("id %d rejected (%v) but status = %v", r.id, r.err, got.Status)
			}
		default:
			t.Errorf("id %d unexpected submit err %v", r.id, r.err)
		}
	}
}

type gateProcessor struct {
	entered chan struct{}
	gate    chan struct{}
}

func (g gateProcessor) Process(input string) (Result, error) {
	if g.entered != nil {
		g.entered <- struct{}{}
	}
	<-g.gate
	return Result{}, nil
}

func TestQueueFull(t *testing.T) {
	gp := gateProcessor{entered: make(chan struct{}, 8), gate: make(chan struct{})}
	store := NewStore(gp)
	defer store.Stop()
	defer close(gp.gate)
	store.Start(2, 2)

	ids := make([]int, 0, 6)
	for i := 0; i < 6; i++ {
		task, err := store.Create("text")
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		ids = append(ids, task.ID)
	}

	if err := store.Submit(ids[0]); err != nil {
		t.Fatalf("submit ids[0]: %v", err)
	}
	if err := store.Submit(ids[1]); err != nil {
		t.Fatalf("submit ids[1]: %v", err)
	}
	for i := 0; i < 2; i++ {
		<-gp.entered
	}

	if err := store.Submit(ids[2]); err != nil {
		t.Fatalf("submit ids[2]: %v", err)
	}
	if err := store.Submit(ids[3]); err != nil {
		t.Fatalf("submit ids[3]: %v", err)
	}
	if err := store.Submit(ids[4]); !errors.Is(err, ErrQueueFull) {
		t.Errorf("submit ids[4] err = %v, want ErrQueueFull", err)
	}
	got, _ := store.Get(ids[4])
	if got.Status != StatusPending {
		t.Errorf("ids[4] status = %v, want pending after rejected submission", got.Status)
	}
}

type concurrentProcessor struct {
	inFlight *int32
	maxSeen  *int32
	gate     chan struct{}
}

func (c concurrentProcessor) Process(input string) (Result, error) {
	n := atomic.AddInt32(c.inFlight, 1)
	for {
		m := atomic.LoadInt32(c.maxSeen)
		if n <= m {
			break
		}
		if atomic.CompareAndSwapInt32(c.maxSeen, m, n) {
			break
		}
	}
	<-c.gate
	atomic.AddInt32(c.inFlight, -1)
	return Result{}, nil
}

func TestConcurrentProcessing(t *testing.T) {
	var inFlight, maxSeen int32
	cp := concurrentProcessor{inFlight: &inFlight, maxSeen: &maxSeen, gate: make(chan struct{})}
	store := NewStore(cp)
	store.Start(3, 10)
	defer store.Stop()
	defer close(cp.gate)

	for i := 0; i < 6; i++ {
		task, err := store.Create("text")
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := store.Submit(task.ID); err != nil {
			t.Fatalf("submit: %v", err)
		}
	}

	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&maxSeen) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("tasks were not processed concurrently")
		}
		time.Sleep(5 * time.Millisecond)
	}

	if v := atomic.LoadInt32(&maxSeen); v < 2 {
		t.Errorf("max concurrent tasks = %d, want >= 2", v)
	}
}

func TestConcurrentGet(t *testing.T) {
	bp := gateProcessor{entered: make(chan struct{}, 16), gate: make(chan struct{})}
	store := NewStore(bp)
	store.Start(2, 20)

	ids := make([]int, 0, 10)
	for i := 0; i < 10; i++ {
		task, err := store.Create("hello world")
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := store.Submit(task.ID); err != nil {
			t.Fatalf("submit: %v", err)
		}
		ids = append(ids, task.ID)
	}

	for i := 0; i < 2; i++ {
		<-bp.entered
	}

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := 0; round < 50; round++ {
				for _, id := range ids {
					store.Get(id)
				}
			}
		}()
	}
	wg.Wait()
	close(bp.gate)
	store.Stop()

	for _, id := range ids {
		got, err := store.Get(id)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.Status != StatusCompleted {
			t.Errorf("id %d status = %v, want completed", id, got.Status)
		}
	}
}
