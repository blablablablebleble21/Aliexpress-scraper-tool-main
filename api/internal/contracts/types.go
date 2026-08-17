//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.5.0 -generate types -package contracts -o openapi.gen.go ../../../contracts/openapi.yaml

package contracts

import "time"

// Stable domain names keep orchestration code readable while the wire DTOs are
// generated in openapi.gen.go.
const (
	StatusQueued         JobStatus = Queued
	StatusPlanning       JobStatus = Planning
	StatusAwaitingReview JobStatus = AwaitingReview
	StatusAwaitingInput  JobStatus = AwaitingInput
	StatusSearching      JobStatus = Searching
	StatusCompleted      JobStatus = Completed
	StatusFailed         JobStatus = Failed
	StatusCancelled      JobStatus = Cancelled

	PlanModeAuto   PlanMode = Auto
	PlanModeReview PlanMode = Review

	ErrorCodeProvider       WishlistItemErrorCode = ProviderError
	ErrorCodeExternalAction WishlistItemErrorCode = ExternalActionRequired
	ErrorCodeNoResults      WishlistItemErrorCode = NoResults
)

// Event is governed by contracts/events.schema.json because OpenAPI does not
// describe the WebSocket stream.
type Event struct {
	Version   int       `json:"version"`
	JobID     string    `json:"job_id"`
	Sequence  int64     `json:"sequence"`
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Payload   any       `json:"payload"`
}
