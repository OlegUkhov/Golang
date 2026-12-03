package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func httpPostTask(t *testing.T, ts *httptest.Server, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(ts.URL+"/tasks", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	return resp
}

func httpGetTask(t *testing.T, ts *httptest.Server, id int) *http.Response {
	t.Helper()
	resp, err := http.Get(ts.URL + "/tasks/" + strconv.Itoa(id))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	return resp
}

func newTestServer(t *testing.T) (*httptest.Server, *Store) {
	store := NewStore(TextAnalyzer{})
	if err := store.Start(2, 10); err != nil {
		t.Fatalf("start: %v", err)
	}
	srv := NewServer(store, "")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		store.Stop()
		ts.Close()
	})
	return ts, store
}

func TestHTTP_Create_OK(t *testing.T) {
	ts, _ := newTestServer(t)
	resp := httpPostTask(t, ts, `{"text":"hello world"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	var got taskResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()
	if got.ID <= 0 {
		t.Errorf("id = %d, want > 0", got.ID)
	}
	if got.Status != StatusQueued.String() && got.Status != StatusProcessing.String() {
		t.Errorf("status = %q, want queued or processing", got.Status)
	}
}

func TestHTTP_Create_Invalid(t *testing.T) {
	ts, _ := newTestServer(t)
	cases := []string{
		`{"text":""}`,
		`{"text":"   "}`,
		`not json`,
		`{}`,
		`{"text":"hello"} extra`,
	}
	for _, c := range cases {
		resp := httpPostTask(t, ts, c)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %q: status = %d, want 400", c, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestHTTP_Get_OK(t *testing.T) {
	ts, store := newTestServer(t)
	resp := httpPostTask(t, ts, `{"text":"hello world"}`)
	var created taskResponse
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()

	store.Stop()

	resp2 := httpGetTask(t, ts, created.ID)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp2.StatusCode)
	}
	var got taskResponse
	if err := json.NewDecoder(resp2.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp2.Body.Close()
	if got.Status != StatusCompleted.String() {
		t.Errorf("status = %q, want completed", got.Status)
	}
	if got.Result == nil || got.Result.Words != 2 || got.Result.Runes != 11 || got.Result.Lines != 1 {
		t.Errorf("result = %+v, want words=2 runes=11 lines=1", got.Result)
	}
}

func TestHTTP_Get_NotFound(t *testing.T) {
	ts, _ := newTestServer(t)
	resp := httpGetTask(t, ts, 99999)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestHTTP_Get_InvalidID(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/tasks/not-a-number")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestHTTP_ConcurrentRequests(t *testing.T) {
	ts, store := newTestServer(t)
	const n = 20
	var wg sync.WaitGroup
	ids := make([]int, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := `{"text":"task number ` + strconv.Itoa(i) + `"}`
			resp := httpPostTask(t, ts, body)
			var got taskResponse
			errs[i] = json.NewDecoder(resp.Body).Decode(&got)
			ids[i] = got.ID
			resp.Body.Close()
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("decode %d: %v", i, errs[i])
		}
		if ids[i] <= 0 {
			t.Fatalf("id %d = %d, want > 0", i, ids[i])
		}
	}
	seen := make(map[int]bool)
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id %d", id)
		}
		seen[id] = true
	}

	store.Stop()

	for _, id := range ids {
		resp := httpGetTask(t, ts, id)
		var got taskResponse
		json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
		if got.Status != StatusCompleted.String() {
			t.Errorf("task %d status = %q, want completed", id, got.Status)
		}
		if got.Result == nil || got.Result.Words != 3 {
			t.Errorf("task %d result = %+v, want words=3", id, got.Result)
		}
	}
}

func TestHTTP_QueueFull(t *testing.T) {
	gp := gateProcessor{entered: make(chan struct{}, 8), gate: make(chan struct{})}
	store := NewStore(gp)
	if err := store.Start(2, 2); err != nil {
		t.Fatalf("start: %v", err)
	}
	srv := NewServer(store, "")
	ts := httptest.NewServer(srv.Handler())
	defer func() {
		close(gp.gate)
		store.Stop()
		ts.Close()
	}()

	var ids []int
	for i := 0; i < 2; i++ {
		task, err := store.Create("text")
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := store.Submit(task.ID); err != nil {
			t.Fatalf("submit: %v", err)
		}
		ids = append(ids, task.ID)
	}
	for i := 0; i < 2; i++ {
		<-gp.entered
	}
	for i := 0; i < 2; i++ {
		task, err := store.Create("text")
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := store.Submit(task.ID); err != nil {
			t.Fatalf("submit full: %v", err)
		}
		ids = append(ids, task.ID)
	}

	resp := httpPostTask(t, ts, `{"text":"blocked"}`)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("queue full status = %d, want 503", resp.StatusCode)
	}
	resp.Body.Close()

	queued, _ := store.Get(ids[2])
	if queued.Status != StatusQueued {
		t.Errorf("queued task status = %q, want queued", queued.Status)
	}

	rejected, _ := store.Get(5)
	if rejected.Status != StatusPending {
		t.Errorf("rejected task status = %q, want pending", rejected.Status)
	}
}

func TestHTTP_RequestCanceled(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 10)
	srv := NewServer(store, "")
	defer store.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{"text":"hello"}`))
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusRequestTimeout {
		t.Errorf("code = %d, want 408", w.Code)
	}
	if _, err := store.Get(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("task must not be created on canceled request, get err = %v", err)
	}
}

func TestHTTP_RequestTimeout(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 10)
	srv := NewServer(store, "")
	defer store.Stop()

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Millisecond))
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{"text":"hello"}`))
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusRequestTimeout {
		t.Errorf("code = %d, want 408", w.Code)
	}
}

type slowProcessor struct {
	d time.Duration
}

func (s slowProcessor) Process(input string) (Result, error) {
	return Result{}, nil
}

func (s slowProcessor) ProcessCtx(ctx context.Context, input string) (Result, error) {
	select {
	case <-time.After(s.d):
		return Result{}, nil
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
}

func TestProcess_Timeout(t *testing.T) {
	store := NewStore(slowProcessor{d: 200 * time.Millisecond})
	store.ProcessTimeout = 30 * time.Millisecond
	store.Start(2, 4)
	task, _ := store.Create("hello")
	if err := store.Submit(task.ID); err != nil {
		t.Fatalf("submit: %v", err)
	}
	store.Stop()

	got, _ := store.Get(task.ID)
	if got.Status != StatusFailed {
		t.Errorf("status = %v, want failed", got.Status)
	}
	if got.Result != nil {
		t.Errorf("result must be nil after timeout")
	}
}

func TestServer_GracefulShutdown(t *testing.T) {
	gp := gateProcessor{entered: make(chan struct{}, 8), gate: make(chan struct{})}
	store := NewStore(gp)
	if err := store.Start(2, 4); err != nil {
		t.Fatalf("start: %v", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	l.Close()
	srv := NewServer(store, addr)
	go func() {
		if err := srv.Start(); err != nil && err != http.ErrServerClosed {
			t.Logf("server: %v", err)
		}
	}()

	client := &http.Client{}
	var resp *http.Response
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err = client.Post("http://"+addr+"/tasks", "application/json", strings.NewReader(`{"text":"hello"}`))
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	var created taskResponse
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	resp.Body.Close()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	shutErr := srv.Shutdown(shutdownCtx)
	cancel()
	if shutErr != nil {
		t.Errorf("shutdown: %v", shutErr)
	}

	close(gp.gate)
	store.Stop()

	got, err := store.Get(created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != StatusCompleted {
		t.Errorf("status = %v, want completed after drain", got.Status)
	}
}

func TestHTTP_SubmitAfterShutdown(t *testing.T) {
	store := NewStore(TextAnalyzer{})
	store.Start(2, 10)
	srv := NewServer(store, "")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	store.Stop()

	resp := httpPostTask(t, ts, `{"text":"hello"}`)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503 after shutdown", resp.StatusCode)
	}
	resp.Body.Close()
}
