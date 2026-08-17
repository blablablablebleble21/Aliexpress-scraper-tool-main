package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/example/aliexpress-wishlist/api/internal/contracts"
	"github.com/example/aliexpress-wishlist/api/internal/jobs"
	"github.com/example/aliexpress-wishlist/api/internal/orchestrator"
	"github.com/example/aliexpress-wishlist/api/internal/planner"
	"github.com/example/aliexpress-wishlist/api/internal/search"
)

type Server struct {
	appContext context.Context
	jobs       *jobs.Manager
	workflow   *orchestrator.Service
	planner    planner.Client
	provider   search.Provider
}

func New(appContext context.Context, manager *jobs.Manager, workflow *orchestrator.Service, plannerClient planner.Client, provider search.Provider) *Server {
	return &Server{appContext: appContext, jobs: manager, workflow: workflow, planner: plannerClient, provider: provider}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/jobs", s.createJob)
	mux.HandleFunc("GET /api/v1/jobs/{jobId}", s.getJob)
	mux.HandleFunc("DELETE /api/v1/jobs/{jobId}", s.cancelJob)
	mux.HandleFunc("PUT /api/v1/jobs/{jobId}/plan", s.submitPlan)
	mux.HandleFunc("GET /api/v1/providers/status", s.providerStatus)
	mux.HandleFunc("GET /ws/v1/jobs/{jobId}", s.websocket)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ready": true})
	})
	return securityHeaders(mux)
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var request contracts.CreateJobRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	applyDefaults(&request)
	if err := validateCreateRequest(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	snapshot, err := s.jobs.Create(s.appContext, request)
	if err != nil {
		status := http.StatusServiceUnavailable
		if !errors.Is(err, jobs.ErrCapacity) {
			status = http.StatusInternalServerError
		}
		writeError(w, status, "job_create_failed", err.Error())
		return
	}
	s.workflow.Start(snapshot.ID)
	writeJSON(w, http.StatusAccepted, contracts.CreateJobResponse{JobID: snapshot.ID, Status: snapshot.Status, WebsocketURL: "/ws/v1/jobs/" + snapshot.ID})
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	snapshot, ok := s.jobs.Snapshot(r.PathValue("jobId"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	if err := s.jobs.Cancel(r.PathValue("jobId")); err != nil {
		if errors.Is(err, jobs.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "cancel_failed", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) submitPlan(w http.ResponseWriter, r *http.Request) {
	var request contracts.SubmitPlanRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	err := s.workflow.SubmitPlan(r.PathValue("jobId"), request.Plans)
	if err != nil {
		switch {
		case errors.Is(err, jobs.ErrNotFound):
			writeError(w, http.StatusNotFound, "not_found", err.Error())
		case errors.Is(err, jobs.ErrInvalidState):
			writeError(w, http.StatusConflict, "invalid_state", err.Error())
		default:
			writeError(w, http.StatusBadRequest, "invalid_plan", err.Error())
		}
		return
	}
	snapshot, _ := s.jobs.Snapshot(r.PathValue("jobId"))
	writeJSON(w, http.StatusAccepted, snapshot)
}

func (s *Server) providerStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	type result struct {
		name string
		err  error
	}
	results := make(chan result, 2)
	go func() { results <- result{"planner", s.planner.Probe(ctx)} }()
	go func() { results <- result{"aliexpress", s.provider.Probe(ctx)} }()
	status := map[string]any{}
	for range 2 {
		item := <-results
		entry := map[string]any{"ready": item.err == nil}
		if item.name == "aliexpress" {
			entry["provider"] = s.provider.Name()
		}
		if item.err != nil {
			entry["message"] = item.err.Error()
		}
		status[item.name] = entry
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) websocket(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobId")
	events, unsubscribe, ok := s.jobs.Subscribe(jobID)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	defer unsubscribe()
	connection, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer connection.CloseNow()
	snapshot, _ := s.jobs.Snapshot(jobID)
	if err := wsjson.Write(r.Context(), connection, contracts.Event{Version: 1, JobID: jobID, Sequence: 0, Type: "job.snapshot", Timestamp: time.Now().UTC(), Payload: snapshot}); err != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-events:
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			err := wsjson.Write(ctx, connection, event)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func applyDefaults(request *contracts.CreateJobRequest) {
	if request.EssentialsPerTopic == 0 {
		request.EssentialsPerTopic = 5
	}
	if request.ProductsPerItem == 0 {
		request.ProductsPerItem = 3
	}
	if request.PlanMode == "" {
		request.PlanMode = contracts.PlanModeAuto
	}
}

func validateCreateRequest(request *contracts.CreateJobRequest) error {
	if len(request.Topics) < 1 || len(request.Topics) > 8 {
		return fmt.Errorf("topics must contain 1 to 8 values")
	}
	seen := make(map[string]bool)
	for index := range request.Topics {
		request.Topics[index] = strings.Join(strings.Fields(request.Topics[index]), " ")
		topic := request.Topics[index]
		key := strings.ToLower(topic)
		if topic == "" || len(topic) > 120 {
			return fmt.Errorf("each topic must contain 1 to 120 characters")
		}
		if seen[key] {
			return fmt.Errorf("topics must be unique")
		}
		seen[key] = true
	}
	if request.MaxPrice != nil && *request.MaxPrice <= 0 {
		return fmt.Errorf("max_price must be greater than zero")
	}
	if request.EssentialsPerTopic < 1 || request.EssentialsPerTopic > 8 {
		return fmt.Errorf("essentials_per_topic must be from 1 to 8")
	}
	if request.ProductsPerItem < 1 || request.ProductsPerItem > 5 {
		return fmt.Errorf("products_per_item must be from 1 to 5")
	}
	if request.PlanMode != contracts.PlanModeAuto && request.PlanMode != contracts.PlanModeReview {
		return fmt.Errorf("plan_mode must be auto or review")
	}
	return nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("request body must contain one JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, contracts.APIError{Code: code, Message: message})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
