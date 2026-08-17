package orchestrator

import (
	"errors"
	"fmt"
	"sync"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
	"github.com/example/aliexpress-wishlist/api/internal/jobs"
	"github.com/example/aliexpress-wishlist/api/internal/planner"
	"github.com/example/aliexpress-wishlist/api/internal/ranking"
	"github.com/example/aliexpress-wishlist/api/internal/search"
)

type Service struct {
	jobs    *jobs.Manager
	planner planner.Client
	search  search.Provider
	workers chan struct{}
}

func New(manager *jobs.Manager, plannerClient planner.Client, provider search.Provider, workerCount int) *Service {
	return &Service{jobs: manager, planner: plannerClient, search: provider, workers: make(chan struct{}, workerCount)}
}

func (s *Service) Start(jobID string) { go s.plan(jobID) }

func (s *Service) SubmitPlan(jobID string, plans []contracts.TopicPlan) error {
	if err := validatePlans(plans); err != nil {
		return err
	}
	snapshot, ok := s.jobs.Snapshot(jobID)
	if !ok {
		return jobs.ErrNotFound
	}
	if len(snapshot.Topics) != len(plans) {
		return fmt.Errorf("the plan must preserve every original topic")
	}
	for index, topic := range snapshot.Topics {
		if plans[index].Topic != topic {
			return fmt.Errorf("the plan must preserve every original topic in order")
		}
	}
	ensureIDs(plans)
	if err := s.jobs.SubmitPlan(jobID, plans); err != nil {
		return err
	}
	total := countEssentials(plans)
	if err := s.jobs.PrepareSearch(jobID, total); err != nil {
		return err
	}
	go s.runSearches(jobID, plans)
	return nil
}

func (s *Service) plan(jobID string) {
	runtime, ok := s.jobs.Runtime(jobID)
	if !ok {
		return
	}
	snapshot, ok := s.jobs.Snapshot(jobID)
	if !ok {
		return
	}
	if err := s.jobs.SetStatus(jobID, contracts.StatusPlanning, "planning.started", map[string]any{}); err != nil {
		return
	}
	plans, err := s.planner.Plan(runtime.ContextValue(), snapshot.Topics, runtime.EssentialsPerTopic)
	if err != nil {
		_ = s.jobs.AddError(jobID, err.Error(), contracts.StatusAwaitingInput, "plan.required")
		return
	}
	ensureIDs(plans)
	status := contracts.StatusSearching
	if snapshot.PlanMode == contracts.PlanModeReview {
		status = contracts.StatusAwaitingReview
	}
	if err := s.jobs.SetPlans(jobID, plans, status); err != nil {
		return
	}
	if status == contracts.StatusSearching {
		s.searchPlans(jobID, plans)
	}
}

func (s *Service) searchPlans(jobID string, plans []contracts.TopicPlan) {
	total := countEssentials(plans)
	if total == 0 {
		_ = s.jobs.AddError(jobID, "The plan contains no essential items.", contracts.StatusFailed, "job.failed")
		return
	}
	if err := s.jobs.PrepareSearch(jobID, total); err != nil {
		return
	}
	s.runSearches(jobID, plans)
}

func (s *Service) runSearches(jobID string, plans []contracts.TopicPlan) {
	runtime, ok := s.jobs.Runtime(jobID)
	if !ok {
		return
	}
	var wait sync.WaitGroup
	for _, plan := range plans {
		for _, essential := range plan.Essentials {
			plan, essential := plan, essential
			wait.Add(1)
			go func() {
				defer wait.Done()
				select {
				case s.workers <- struct{}{}:
					defer func() { <-s.workers }()
				case <-runtime.ContextValue().Done():
					return
				}
				_ = s.jobs.Publish(jobID, "item.started", map[string]any{"topic": plan.Topic, "essential": essential})
				products, err := s.search.Search(runtime.ContextValue(), essential.SearchQuery)
				item := contracts.WishlistItem{Topic: plan.Topic, Essential: essential, Products: []contracts.Product{}}
				failed := false
				if err != nil {
					failed = true
					message := err.Error()
					code := contracts.ErrorCodeProvider
					item.Error = &message
					item.ErrorCode = &code
					item.SearchURL = pointer(s.search.SearchURL(essential.SearchQuery))
					var external *search.ExternalActionError
					if errors.As(err, &external) {
						code = contracts.ErrorCodeExternalAction
						item.ErrorCode = &code
						item.SearchURL = &external.SearchURL
					}
				} else {
					item.Products = ranking.Rank(products, runtime.ProductsPerItem, runtime.MaxPrice)
					if len(item.Products) == 0 {
						failed = true
						message := "No products matched the price limit."
						code := contracts.ErrorCodeNoResults
						item.Error = &message
						item.ErrorCode = &code
						item.SearchURL = pointer(s.search.SearchURL(essential.SearchQuery))
					}
				}
				_ = s.jobs.AddResult(jobID, item, failed)
			}()
		}
	}
	wait.Wait()
	current, ok := s.jobs.Snapshot(jobID)
	if !ok || current.Status == contracts.StatusCancelled {
		return
	}
	if current.Progress.Failed == current.Progress.Total {
		_ = s.jobs.SetStatus(jobID, contracts.StatusFailed, "job.failed", map[string]any{"message": "All product searches failed."})
		return
	}
	_ = s.jobs.SetStatus(jobID, contracts.StatusCompleted, "job.completed", map[string]any{"progress": current.Progress})
}

func countEssentials(plans []contracts.TopicPlan) int {
	total := 0
	for _, plan := range plans {
		total += len(plan.Essentials)
	}
	return total
}

func validatePlans(plans []contracts.TopicPlan) error {
	if len(plans) < 1 || len(plans) > 8 {
		return fmt.Errorf("plans must contain 1 to 8 topics")
	}
	for _, plan := range plans {
		if plan.Topic == "" || len(plan.Essentials) < 1 || len(plan.Essentials) > 8 {
			return fmt.Errorf("each topic must contain 1 to 8 essentials")
		}
		for _, item := range plan.Essentials {
			if item.Name == "" || item.SearchQuery == "" || item.Priority < 1 || item.Priority > 5 {
				return fmt.Errorf("every essential needs a name, search query, and priority from 1 to 5")
			}
		}
	}
	return nil
}

func ensureIDs(plans []contracts.TopicPlan) {
	for topicIndex := range plans {
		for itemIndex := range plans[topicIndex].Essentials {
			if plans[topicIndex].Essentials[itemIndex].ID == "" {
				plans[topicIndex].Essentials[itemIndex].ID = fmt.Sprintf("t%d-e%d", topicIndex+1, itemIndex+1)
			}
		}
	}
}

func pointer(value string) *string { return &value }
