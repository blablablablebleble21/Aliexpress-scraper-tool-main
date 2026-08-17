package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("job not found")
	ErrCapacity     = errors.New("job capacity reached")
	ErrInvalidState = errors.New("job is not waiting for a plan")
)

type Runtime struct {
	MaxPrice           *float64
	EssentialsPerTopic int
	ProductsPerItem    int
	ctx                context.Context
	cancel             context.CancelFunc
}

func (r Runtime) ContextValue() context.Context { return r.ctx }

type record struct {
	snapshot    contracts.JobSnapshot
	runtime     Runtime
	sequence    int64
	subscribers map[chan contracts.Event]struct{}
}

type Manager struct {
	mu        sync.RWMutex
	jobs      map[string]*record
	maxJobs   int
	retention time.Duration
}

func NewManager(maxJobs int, retention time.Duration) *Manager {
	return &Manager{jobs: make(map[string]*record), maxJobs: maxJobs, retention: retention}
}

func (m *Manager) Create(parent context.Context, request contracts.CreateJobRequest) (contracts.JobSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(time.Now())
	if len(m.jobs) >= m.maxJobs {
		return contracts.JobSnapshot{}, ErrCapacity
	}
	now := time.Now().UTC()
	id := uuid.NewString()
	ctx, cancel := context.WithCancel(parent)
	rec := &record{
		snapshot: contracts.JobSnapshot{
			ID: id, Status: contracts.StatusQueued, Topics: append([]string(nil), request.Topics...),
			PlanMode: request.PlanMode, Plans: []contracts.TopicPlan{}, Results: []contracts.WishlistItem{},
			Errors: []string{}, CreatedAt: now, UpdatedAt: now,
		},
		runtime:     Runtime{MaxPrice: request.MaxPrice, EssentialsPerTopic: request.EssentialsPerTopic, ProductsPerItem: request.ProductsPerItem, ctx: ctx, cancel: cancel},
		subscribers: make(map[chan contracts.Event]struct{}),
	}
	m.jobs[id] = rec
	m.publishLocked(rec, "job.created", map[string]any{"status": rec.snapshot.Status})
	return cloneSnapshot(rec.snapshot), nil
}

func (m *Manager) Snapshot(id string) (contracts.JobSnapshot, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.jobs[id]
	if !ok {
		return contracts.JobSnapshot{}, false
	}
	return cloneSnapshot(rec.snapshot), true
}

func (m *Manager) Runtime(id string) (Runtime, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.jobs[id]
	if !ok {
		return Runtime{}, false
	}
	return rec.runtime, true
}

func (m *Manager) SetStatus(id string, status contracts.JobStatus, eventType string, payload any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if rec.snapshot.Status == contracts.StatusCancelled {
		return context.Canceled
	}
	rec.snapshot.Status = status
	rec.snapshot.UpdatedAt = time.Now().UTC()
	m.publishLocked(rec, eventType, payload)
	return nil
}

func (m *Manager) SetPlans(id string, plans []contracts.TopicPlan, status contracts.JobStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if rec.snapshot.Status == contracts.StatusCancelled {
		return context.Canceled
	}
	rec.snapshot.Plans = clonePlans(plans)
	rec.snapshot.Status = status
	rec.snapshot.UpdatedAt = time.Now().UTC()
	m.publishLocked(rec, "plan.ready", map[string]any{"plans": plans, "status": status})
	return nil
}

func (m *Manager) SubmitPlan(id string, plans []contracts.TopicPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if rec.snapshot.Status != contracts.StatusAwaitingReview && rec.snapshot.Status != contracts.StatusAwaitingInput {
		return ErrInvalidState
	}
	rec.snapshot.Plans = clonePlans(plans)
	rec.snapshot.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *Manager) PrepareSearch(id string, total int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if rec.snapshot.Status == contracts.StatusCancelled {
		return context.Canceled
	}
	rec.snapshot.Status = contracts.StatusSearching
	rec.snapshot.Progress = contracts.JobProgress{Total: total}
	rec.snapshot.Results = []contracts.WishlistItem{}
	rec.snapshot.UpdatedAt = time.Now().UTC()
	m.publishLocked(rec, "search.started", map[string]any{"total": total})
	return nil
}

func (m *Manager) Publish(id, eventType string, payload any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	m.publishLocked(rec, eventType, payload)
	return nil
}

func (m *Manager) AddResult(id string, result contracts.WishlistItem, failed bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if rec.snapshot.Status == contracts.StatusCancelled {
		return context.Canceled
	}
	rec.snapshot.Results = append(rec.snapshot.Results, result)
	rec.snapshot.Progress.Completed++
	if failed {
		rec.snapshot.Progress.Failed++
	}
	rec.snapshot.UpdatedAt = time.Now().UTC()
	eventType := "item.completed"
	if failed {
		eventType = "item.failed"
	}
	m.publishLocked(rec, eventType, result)
	return nil
}

func (m *Manager) AddError(id, message string, status contracts.JobStatus, eventType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if rec.snapshot.Status == contracts.StatusCancelled {
		return context.Canceled
	}
	rec.snapshot.Errors = append(rec.snapshot.Errors, message)
	rec.snapshot.Status = status
	rec.snapshot.UpdatedAt = time.Now().UTC()
	m.publishLocked(rec, eventType, map[string]any{"message": message, "status": status})
	return nil
}

func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if isTerminal(rec.snapshot.Status) {
		return nil
	}
	rec.runtime.cancel()
	rec.snapshot.Status = contracts.StatusCancelled
	rec.snapshot.UpdatedAt = time.Now().UTC()
	m.publishLocked(rec, "job.cancelled", map[string]any{"status": contracts.StatusCancelled})
	return nil
}

func (m *Manager) Subscribe(id string) (<-chan contracts.Event, func(), bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.jobs[id]
	if !ok {
		return nil, nil, false
	}
	channel := make(chan contracts.Event, 32)
	rec.subscribers[channel] = struct{}{}
	return channel, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if current, exists := m.jobs[id]; exists {
			delete(current.subscribers, channel)
		}
	}, true
}

func (m *Manager) StartCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			m.mu.Lock()
			m.cleanupLocked(now)
			m.mu.Unlock()
		}
	}
}

func (m *Manager) cleanupLocked(now time.Time) {
	for id, rec := range m.jobs {
		if isTerminal(rec.snapshot.Status) && now.Sub(rec.snapshot.UpdatedAt) >= m.retention {
			delete(m.jobs, id)
		}
	}
	if len(m.jobs) < m.maxJobs {
		return
	}
	type pair struct {
		id      string
		updated time.Time
	}
	terminal := make([]pair, 0)
	for id, rec := range m.jobs {
		if isTerminal(rec.snapshot.Status) {
			terminal = append(terminal, pair{id, rec.snapshot.UpdatedAt})
		}
	}
	sort.Slice(terminal, func(i, j int) bool { return terminal[i].updated.Before(terminal[j].updated) })
	for len(m.jobs) >= m.maxJobs && len(terminal) > 0 {
		delete(m.jobs, terminal[0].id)
		terminal = terminal[1:]
	}
}

func (m *Manager) publishLocked(rec *record, eventType string, payload any) {
	rec.sequence++
	event := contracts.Event{Version: 1, JobID: rec.snapshot.ID, Sequence: rec.sequence, Type: eventType, Timestamp: time.Now().UTC(), Payload: payload}
	for subscriber := range rec.subscribers {
		select {
		case subscriber <- event:
		default:
		}
	}
}

func isTerminal(status contracts.JobStatus) bool {
	return status == contracts.StatusCompleted || status == contracts.StatusFailed || status == contracts.StatusCancelled
}

func cloneSnapshot(snapshot contracts.JobSnapshot) contracts.JobSnapshot {
	data, _ := json.Marshal(snapshot)
	var result contracts.JobSnapshot
	_ = json.Unmarshal(data, &result)
	return result
}

func clonePlans(plans []contracts.TopicPlan) []contracts.TopicPlan {
	data, _ := json.Marshal(plans)
	var result []contracts.TopicPlan
	_ = json.Unmarshal(data, &result)
	return result
}
