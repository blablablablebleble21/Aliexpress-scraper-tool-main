package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
	"github.com/example/aliexpress-wishlist/api/internal/jobs"
	"github.com/example/aliexpress-wishlist/api/internal/search"
)

type stubPlanner struct{ err error }

func (p stubPlanner) Plan(_ context.Context, topics []string, _ int) ([]contracts.TopicPlan, error) {
	if p.err != nil {
		return nil, p.err
	}
	return []contracts.TopicPlan{{Topic: topics[0], Essentials: []contracts.EssentialItem{{ID: "one", Name: "Tent", SearchQuery: "tent", Reason: "Shelter", Priority: 1}}}}, nil
}
func (p stubPlanner) Probe(context.Context) error { return p.err }

type stubSearch struct{}

func (stubSearch) Name() string { return "stub" }
func (stubSearch) Search(context.Context, string) ([]contracts.Product, error) {
	rating := 4.8
	return []contracts.Product{{Title: "Value tent", URL: "https://example.test/1", Price: 10, Currency: "USD", SoldCount: 2000, Rating: &rating}}, nil
}
func (stubSearch) SearchURL(string) string     { return "https://example.test/search" }
func (stubSearch) Probe(context.Context) error { return nil }

func TestAutoJobCompletes(t *testing.T) {
	manager := jobs.NewManager(10, time.Minute)
	snapshot, _ := manager.Create(context.Background(), contracts.CreateJobRequest{Topics: []string{"camping"}, EssentialsPerTopic: 3, ProductsPerItem: 2, PlanMode: contracts.PlanModeAuto})
	service := New(manager, stubPlanner{}, stubSearch{}, 2)
	service.Start(snapshot.ID)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		current, _ := manager.Snapshot(snapshot.ID)
		if current.Status == contracts.StatusCompleted {
			if len(current.Results) != 1 || current.Results[0].Products[0].Title != "Value tent" {
				t.Fatalf("bad results: %#v", current.Results)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job did not complete")
}

func TestPlannerFailureAwaitsManualInput(t *testing.T) {
	manager := jobs.NewManager(10, time.Minute)
	snapshot, _ := manager.Create(context.Background(), contracts.CreateJobRequest{Topics: []string{"camping"}, EssentialsPerTopic: 3, ProductsPerItem: 2, PlanMode: contracts.PlanModeAuto})
	service := New(manager, stubPlanner{err: errors.New("provider down")}, stubSearch{}, 1)
	service.Start(snapshot.ID)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		current, _ := manager.Snapshot(snapshot.ID)
		if current.Status == contracts.StatusAwaitingInput {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job did not request manual input")
}

func TestManualPlanStartsSearchingBeforeReturning(t *testing.T) {
	manager := jobs.NewManager(10, time.Minute)
	snapshot, _ := manager.Create(context.Background(), contracts.CreateJobRequest{Topics: []string{"camping"}, EssentialsPerTopic: 3, ProductsPerItem: 2, PlanMode: contracts.PlanModeAuto})
	_ = manager.AddError(snapshot.ID, "provider down", contracts.StatusAwaitingInput, "plan.required")
	service := New(manager, stubPlanner{}, stubSearch{}, 1)
	err := service.SubmitPlan(snapshot.ID, []contracts.TopicPlan{{Topic: "camping", Essentials: []contracts.EssentialItem{{Name: "Tent", SearchQuery: "tent", Reason: "Shelter", Priority: 1}}}})
	if err != nil {
		t.Fatal(err)
	}
	current, _ := manager.Snapshot(snapshot.ID)
	if current.Status != contracts.StatusSearching && current.Status != contracts.StatusCompleted {
		t.Fatalf("expected searching or completed, got %s", current.Status)
	}
}

type trackingSearch struct {
	active atomic.Int32
	max    atomic.Int32
}

func (p *trackingSearch) Name() string { return "tracking" }
func (p *trackingSearch) SearchURL(query string) string {
	return "https://example.test/search?q=" + query
}
func (p *trackingSearch) Probe(context.Context) error { return nil }
func (p *trackingSearch) Search(ctx context.Context, query string) ([]contracts.Product, error) {
	current := p.active.Add(1)
	defer p.active.Add(-1)
	for {
		maximum := p.max.Load()
		if current <= maximum || p.max.CompareAndSwap(maximum, current) {
			break
		}
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(25 * time.Millisecond):
	}
	if query == "bad" {
		return nil, fmt.Errorf("upstream failed")
	}
	if query == "traffic" {
		return nil, &search.ExternalActionError{Message: "traffic check", SearchURL: "https://example.test/official"}
	}
	return []contracts.Product{{Title: query, URL: "https://example.test/" + query, Price: 5, Currency: "USD", SoldCount: 100}}, nil
}

func TestGlobalWorkerLimitAndPartialResults(t *testing.T) {
	manager := jobs.NewManager(10, time.Minute)
	snapshot, _ := manager.Create(context.Background(), contracts.CreateJobRequest{Topics: []string{"setup"}, EssentialsPerTopic: 8, ProductsPerItem: 1, PlanMode: contracts.PlanModeReview})
	_ = manager.SetPlans(snapshot.ID, []contracts.TopicPlan{}, contracts.StatusAwaitingReview)
	provider := &trackingSearch{}
	service := New(manager, stubPlanner{}, provider, 4)
	items := make([]contracts.EssentialItem, 0, 8)
	for index := 0; index < 8; index++ {
		query := fmt.Sprintf("item-%d", index)
		if index == 0 {
			query = "bad"
		}
		if index == 1 {
			query = "traffic"
		}
		items = append(items, contracts.EssentialItem{Name: query, SearchQuery: query, Reason: "Needed", Priority: 1})
	}
	if err := service.SubmitPlan(snapshot.ID, []contracts.TopicPlan{{Topic: "setup", Essentials: items}}); err != nil {
		t.Fatal(err)
	}
	current := waitForStatus(t, manager, snapshot.ID, contracts.StatusCompleted)
	if provider.max.Load() > 4 {
		t.Fatalf("worker limit exceeded: %d", provider.max.Load())
	}
	if len(current.Results) != 8 || current.Progress.Failed != 2 {
		t.Fatalf("expected partial results, got %#v", current.Progress)
	}
	foundExternal := false
	for _, item := range current.Results {
		if item.ErrorCode != nil && *item.ErrorCode == contracts.ErrorCodeExternalAction {
			foundExternal = item.SearchURL != nil && *item.SearchURL == "https://example.test/official"
		}
	}
	if !foundExternal {
		t.Fatal("expected typed external-action error with official URL")
	}
}

type blockingSearch struct {
	started chan struct{}
	once    sync.Once
}

func (p *blockingSearch) Name() string                { return "blocking" }
func (p *blockingSearch) SearchURL(string) string     { return "https://example.test/search" }
func (p *blockingSearch) Probe(context.Context) error { return nil }
func (p *blockingSearch) Search(ctx context.Context, _ string) ([]contracts.Product, error) {
	p.once.Do(func() { close(p.started) })
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCancellationStopsActiveSearch(t *testing.T) {
	manager := jobs.NewManager(10, time.Minute)
	snapshot, _ := manager.Create(context.Background(), contracts.CreateJobRequest{Topics: []string{"camping"}, EssentialsPerTopic: 1, ProductsPerItem: 1, PlanMode: contracts.PlanModeAuto})
	provider := &blockingSearch{started: make(chan struct{})}
	service := New(manager, stubPlanner{}, provider, 1)
	service.Start(snapshot.ID)
	select {
	case <-provider.started:
	case <-time.After(time.Second):
		t.Fatal("search did not start")
	}
	if err := manager.Cancel(snapshot.ID); err != nil {
		t.Fatal(err)
	}
	current := waitForStatus(t, manager, snapshot.ID, contracts.StatusCancelled)
	if current.Progress.Completed != 0 {
		t.Fatalf("cancelled result should not be recorded: %#v", current.Progress)
	}
}

func waitForStatus(t *testing.T, manager *jobs.Manager, id string, status contracts.JobStatus) contracts.JobSnapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		current, _ := manager.Snapshot(id)
		if current.Status == status {
			return current
		}
		time.Sleep(5 * time.Millisecond)
	}
	current, _ := manager.Snapshot(id)
	t.Fatalf("job did not reach %s; got %s", status, current.Status)
	return contracts.JobSnapshot{}
}
