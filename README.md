# SIS Project — Checkpoint 3

Text analyzer with concurrent task processing and an HTTP API.

A Go application that analyzes text. A task takes a text as input and stores the
result: number of words, runes and lines. Checkpoint 3 integrates the concurrent
application from Checkpoint 2 with a minimal HTTP API (`net/http`), context-based
cancellation and timeouts, graceful shutdown, and HTTP-level automated tests.

## Build and run

```bash
go build ./...
go run .
```

The server listens on `:8080`. It starts the worker pool, serves the API, and shuts
down gracefully on `SIGINT` / `SIGTERM`.

## HTTP endpoints

### Create task

```http
POST /tasks
Content-Type: application/json

{"text":"Hello Go world"}
```

Response (HTTP 202 Accepted):

```json
{"id":1,"status":"queued"}
```

Invalid or empty text, or malformed JSON, returns HTTP 400. A full queue returns
HTTP 503. The call returns immediately; the task is processed asynchronously by the
worker pool.

### Retrieve task

```http
GET /tasks/1
```

Response (HTTP 200 OK):

```json
{"id":1,"status":"completed","result":{"words":3,"runes":14,"lines":1}}
```

A task that is still pending/queued/processing has no `result` field. A missing task
returns HTTP 404.

## How the HTTP API interacts with the worker pool

`POST /tasks` validates the JSON, calls `Store.Create` to build a task in the
`Pending` state, then `Store.Submit`. `Submit` enqueues the task id into the pool's
bounded channel and marks the task `Queued`. It returns at once — it never waits for
processing. A worker later takes the id, marks the task `Processing`, runs the
`TextAnalyzer`, and marks it `Completed` (or `Failed`). `GET /tasks/{id}` only reads
the current snapshot; it never processes anything. Handlers therefore never bypass the
worker pool.

## Cancellation and timeouts

Contexts are used in three places:

1. **Request lifetime.** Each handler derives
   `context.WithTimeout(r.Context(), 5s)`. If the client disconnects
   (`r.Context()` is canceled) or the deadline passes while reading the request,
   the handler stops and returns HTTP 408. This context is *not* passed to task
   processing, so an abandoned HTTP request does not cancel an already accepted task.
2. **Task processing.** Each worker runs `ProcessCtx` under
   `context.WithTimeout(context.Background(), ProcessTimeout)` (default 3s). If the
   deadline expires, the task is marked `Failed`, never `Completed`, and the worker
   goroutine returns cleanly (no leak).
3. **Graceful shutdown.** `server.Shutdown(ctx)` is called with a 10s timeout
   context. If the deadline expires, the error is reported and shutdown continues.

`TextAnalyzer` implements both the base `Processor` (used by Checkpoint 1/2 tests) and
the `ContextProcessor` interface. Processors that do not implement `ContextProcessor`
are still supported; the worker simply calls the non-context `Process`.

## Graceful shutdown

On `SIGINT`/`SIGTERM`:

1. `server.Shutdown(ctx)` stops the HTTP listener and waits for in-flight requests
   (bounded by the context timeout).
2. `store.Stop()` sets the pool's closed flag, closes the queue channel, and waits for
   the worker goroutines with `sync.WaitGroup`. Workers drain already-accepted tasks
   before terminating, so accepted tasks are not silently lost.

Because every worker's processing is itself bounded by `ProcessTimeout`, `Stop` cannot
block indefinitely. Calling `Stop` more than once is safe.

## Files

- `errors.go` — application errors
- `task.go` — task, `Status`, state transitions, per-task mutex
- `processor.go` — `Processor` / `ContextProcessor`, `TextAnalyzer`, input validation
- `store.go` — in-memory store, pool control (`Start` / `Submit` / `Stop`)
- `pool.go` — bounded queue and worker pool with per-task processing timeout
- `server.go` — HTTP API, context propagation, graceful shutdown
- `main.go` — wiring and signal handling
- `task_test.go` — Checkpoint 1 unit tests
- `concurrency_test.go` — Checkpoint 2 concurrency tests
- `http_test.go` — Checkpoint 3 HTTP, context, timeout and shutdown tests

## Task lifecycle

```
pending -> queued -> processing -> completed
                                -> failed
```

## Run tests

```bash
go test ./...
go test -race ./...
gofmt -l .
go vet ./...
```

All four commands must complete with no output / no failures.
