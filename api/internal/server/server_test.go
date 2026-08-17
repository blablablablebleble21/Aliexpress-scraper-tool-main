package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/example/aliexpress-wishlist/api/internal/contracts"
	"github.com/example/aliexpress-wishlist/api/internal/jobs"
	"github.com/example/aliexpress-wishlist/api/internal/orchestrator"
)

type plannerStub struct{}

func (plannerStub) Plan(_ context.Context, topics []string, _ int) ([]contracts.TopicPlan, error) {
	return []contracts.TopicPlan{{Topic: topics[0], Essentials: []contracts.EssentialItem{{Name: "Item", SearchQuery: "item", Reason: "Needed", Priority: 1}}}}, nil
}
func (plannerStub) Probe(context.Context) error { return nil }

type providerStub struct{}

func (providerStub) Name() string { return "stub" }
func (providerStub) Search(context.Context, string) ([]contracts.Product, error) {
	return []contracts.Product{{Title: "Product", URL: "https://example.test/1", Price: 1, Currency: "USD"}}, nil
}
func (providerStub) SearchURL(string) string     { return "https://example.test/search" }
func (providerStub) Probe(context.Context) error { return nil }

func TestCreateAndReadJob(t *testing.T) {
	ctx := context.Background()
	manager := jobs.NewManager(10, time.Minute)
	workflow := orchestrator.New(manager, plannerStub{}, providerStub{}, 2)
	handler := New(ctx, manager, workflow, plannerStub{}, providerStub{}).Handler()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", bytes.NewBufferString(`{"topics":["camping"],"plan_mode":"review"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", response.Code, response.Body.String())
	}
}

func TestRejectsInvalidJob(t *testing.T) {
	ctx := context.Background()
	manager := jobs.NewManager(10, time.Minute)
	handler := New(ctx, manager, orchestrator.New(manager, plannerStub{}, providerStub{}, 1), plannerStub{}, providerStub{}).Handler()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", bytes.NewBufferString(`{"topics":[]}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.Code)
	}
}

func TestWebsocketOrderingAndReconnectSnapshot(t *testing.T) {
	ctx := context.Background()
	manager := jobs.NewManager(10, time.Minute)
	snapshot, _ := manager.Create(ctx, contracts.CreateJobRequest{Topics: []string{"camping"}, EssentialsPerTopic: 1, ProductsPerItem: 1, PlanMode: contracts.PlanModeReview})
	handler := New(ctx, manager, orchestrator.New(manager, plannerStub{}, providerStub{}, 1), plannerStub{}, providerStub{}).Handler()
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	websocketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/ws/v1/jobs/" + snapshot.ID

	connection, _, err := websocket.Dial(ctx, websocketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	var event contracts.Event
	if err := wsjson.Read(ctx, connection, &event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "job.snapshot" || event.Sequence != 0 {
		t.Fatalf("unexpected initial event: %#v", event)
	}
	if err := manager.SetStatus(snapshot.ID, contracts.StatusPlanning, "planning.started", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if err := wsjson.Read(ctx, connection, &event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "planning.started" || event.Sequence != 2 {
		t.Fatalf("unexpected ordered event: %#v", event)
	}
	_ = connection.Close(websocket.StatusNormalClosure, "reconnect")

	reconnected, _, err := websocket.Dial(ctx, websocketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.CloseNow()
	if err := wsjson.Read(ctx, reconnected, &event); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(event.Payload)
	var current contracts.JobSnapshot
	if err := json.Unmarshal(data, &current); err != nil {
		t.Fatal(err)
	}
	if event.Type != "job.snapshot" || current.Status != contracts.StatusPlanning {
		t.Fatalf("bad reconnect snapshot: %#v / %#v", event, current)
	}
}
