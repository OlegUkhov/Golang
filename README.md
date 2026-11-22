SIS Project checkpoint 2

Text analyzer with concurrent task processing

A Go application that analyzes text. A task takes a text as input and stores the result: number of words, runes and lines. Checkpoint 2 extends Checkpoint 1 by processing tasks concurrently with a worker pool.

Run:
```
go run .
go test ./...
go test -race ./...
```

Files
- errors.go - application errors
- task.go - task, Status, state transitions, per-task mutex
- processor.go - processor interface, text analyzer, input validation
- store.go - in-memory store, map of tasks, pool control (Start/Submit/Stop)
- pool.go - bounded queue and worker pool
- main.go - demo
- task_test.go - Checkpoint 1 unit tests (still passing)
- concurrency_test.go - Checkpoint 2 concurrency tests

Purpose and processing logic
Each task holds a text. The TextAnalyzer counts words (strings.Fields), runes (utf8.RuneCountInString) and lines (newline count + 1). The result is stored in the task.

Task creation and submission
- Create validates the input (empty or whitespace-only text is rejected with ErrEmptyInput) and stores the task with a unique auto-incremented id. New tasks start in the Pending state.
- Submit sends an existing task for asynchronous processing. The caller returns immediately; it does not wait for processing to finish.

Worker pool
- The pool is started with Start(workers, queueCap). It launches a fixed number of worker goroutines. Start requires at least 2 workers; asking for fewer returns ErrInvalidWorkers.
- Workers loop over a shared channel-based queue, take a task id, process the task, and stay ready for the next id. They are reused; they do not terminate after a single task.
- The number of workers is controlled by the workers argument.
- In the provided main.go the pool is started as Start(3, 10): 3 workers and a queue capacity of 10.

Bounded task queue
- The queue is a buffered channel of task ids with a clearly defined finite capacity (queueCap).
- Tasks enter the queue (Submit) before a worker processes them.
- What happens when the queue is full: Submit uses a non-blocking send (select with default). If the queue is full, Submit returns ErrQueueFull. The task stays in the Pending state (it is never marked as processing), so the rejected submission is safe and can be retried later. The chosen behavior (reject on full) is documented here and implemented in pool.go.

Task lifecycle and states
pending -> queued -> processing -> completed
                                -> failed

Allowed transitions:
- pending -> queued (on Submit)
- pending -> processing (on direct synchronous Process)
- queued -> processing (worker starts)
- processing -> completed (success)
- processing -> failed (processing error)

Submitting a task that is not Pending (already queued, processing, completed or failed) returns ErrInvalidTransition. This prevents the same task from being processed twice and prevents duplicate concurrent processing.

Synchronization and shared state
- The task map in Store is protected by sync.RWMutex (Create, Get, lookup).
- Each Task has its own sync.Mutex protecting its mutable fields (Status, Result). This matters because, while a worker writes a task, another goroutine may read it through Get; the mutex keeps those accesses consistent. Protecting the map does not by itself protect the fields of the tasks inside it.
- Locks are not held during the actual text analysis. The worker takes the task id from the queue, performs the (cheap) analysis without holding any lock, then locks the task only to write the result and change the state. This avoids long critical sections.
- Submit holds the task mutex while checking the state and enqueuing, so two concurrent submissions of the same task cannot both enter the queue.

Worker startup and shutdown
- Start launches the workers and the pool becomes active.
- Stop sets a closed flag, closes the queue channel, and waits for all workers with sync.WaitGroup. Closing the queue is the pool's responsibility; workers never send on a closed channel, so shutdown cannot panic.
- Because the queue is drained by the ranging workers, tasks that were already accepted are processed to completion; they are not silently lost.
- Calling Stop more than once is safe (idempotent no-op after the first call).
- After Stop, Submit returns ErrShutdown; new tasks are not accepted.

Running the application and tests
```
go run .
go test ./...
go test -race ./...
gofmt -l .
go vet ./...
```

Concurrency architecture (text)

                 Create -> Store (map of tasks, RWMutex)
                                  |
                              Submit(id)
                                  |
                                  v
                          +------------------+
                          | bounded channel |  (capacity = queueCap)
                          |   task ids      |
                          +------------------+
                                  |
                +-----------------+----+-----------------+
                |                      |                  |
                v                      v                  v
           Worker 1               Worker 2           Worker 3
        (range queue)          (range queue)       (range queue)
                |                      |                  |
                v                      v                  v
          process(task)          process(task)      process(task)
          - transition           - transition        - transition
            queued->processing     ...                 ...
          - analyze text         - analyze text      - analyze text
          - write result         - write result      - write result
          - transition           - transition        - transition
            processing->completed  ...                ...
                |                      |                  |
                +-----------------+----+------------------+
                                  v
                          Tasks updated in Store

Shutdown: Stop() -> closed=true -> close(queue) -> workers finish accepted tasks -> wg.Wait() returns.
