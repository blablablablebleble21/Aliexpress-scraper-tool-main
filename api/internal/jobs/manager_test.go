package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
)

func TestLifecycleAndEvents(t *testing.T) {
	manager := NewManager(10, time.Minute)
	snapshot, err := manager.Create(context.Background(), contracts.CreateJobRequest{
		Topics: []string{"camping"}, EssentialsPerTopic: 3, ProductsPerItem: 2, PlanMode: contracts.PlanModeReview,
	})
	if err != nil {
		t.Fatal(err)
	}
	events, unsubscribe, ok := manager.Subscribe(snapshot.ID)
	if !ok {
		t.Fatal("subscribe failed")
	}
	defer unsubscribe()
	if err := manager.SetStatus(snapshot.ID, contracts.StatusPlanning, "planning.started", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	event := <-events
	if event.Type != "planning.started" || event.Sequence != 2 {
		t.Fatalf("bad event: %#v", event)
	}
	if err := manager.Cancel(snapshot.ID); err != nil {
		t.Fatal(err)
	}
	updated, _ := manager.Snapshot(snapshot.ID)
	if updated.Status != contracts.StatusCancelled {
		t.Fatalf("expected cancelled, got %s", updated.Status)
	}
}

func TestCapacityEvictsOldestCompletedJob(t *testing.T) {
	manager := NewManager(2, time.Hour)
	request := contracts.CreateJobRequest{Topics: []string{"one"}, EssentialsPerTopic: 1, ProductsPerItem: 1, PlanMode: contracts.PlanModeAuto}
	first, _ := manager.Create(context.Background(), request)
	if err := manager.SetStatus(first.ID, contracts.StatusCompleted, "job.completed", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	request.Topics = []string{"two"}
	if _, err := manager.Create(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	request.Topics = []string{"three"}
	if _, err := manager.Create(context.Background(), request); err != nil {
		t.Fatalf("expected completed job eviction: %v", err)
	}
	if _, exists := manager.Snapshot(first.ID); exists {
		t.Fatal("oldest completed job was not evicted")
	}
}
