package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	maxBodyBytes    = 1 << 20
	requestTimeout  = 5 * time.Second
	shutdownTimeout = 10 * time.Second
	defaultHTTPAddr = ":8080"
)

type createRequest struct {
	Text string `json:"text"`
}

type taskResponse struct {
	ID     int     `json:"id"`
	Status string  `json:"status"`
	Result *Result `json:"result,omitempty"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type Server struct {
	store *Store
	mux   *http.ServeMux
	http  *http.Server
}

func NewServer(store *Store, addr string) *Server {
	s := &Server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("/tasks", s.handleTasks)
	mux.HandleFunc("/tasks/", s.handleTask)
	s.mux = mux
	s.http = &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) Start() error {
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot read request body")
		return
	}
	if ctx.Err() != nil {
		writeError(w, http.StatusRequestTimeout, "request canceled or timed out")
		return
	}

	var req createRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := validate(req.Text); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	task, err := s.store.Create(req.Text)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.Submit(task.ID); err != nil {
		switch {
		case errors.Is(err, ErrQueueFull):
			writeError(w, http.StatusServiceUnavailable, "task queue is full")
		case errors.Is(err, ErrShutdown), errors.Is(err, ErrNotRunning):
			writeError(w, http.StatusServiceUnavailable, "server is shutting down")
		default:
			writeError(w, http.StatusConflict, err.Error())
		}
		return
	}

	submitted, _ := s.store.Get(task.ID)
	writeJSON(w, http.StatusAccepted, taskResponse{ID: task.ID, Status: submitted.Status.String()})
}

func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	idStr := strings.TrimPrefix(r.URL.Path, "/tasks/")
	id, err := strconv.Atoi(idStr)
	if err != nil || idStr == "" {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	task, err := s.store.Get(id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "task not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if ctx.Err() != nil {
		writeError(w, http.StatusRequestTimeout, "request canceled or timed out")
		return
	}

	writeJSON(w, http.StatusOK, taskResponse{ID: task.ID, Status: task.Status.String(), Result: task.Result})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}
