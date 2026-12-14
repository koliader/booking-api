package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/koliader/booking-api/internal/domain"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

// PostgresOutboxRepository hands recorded events to the dispatcher and keeps
// the outcome of each attempt. Events are recorded by the repository whose
// change they describe, in that change's transaction.
type PostgresOutboxRepository struct {
	store *sqlc.Store
}

func NewPostgresOutboxRepository(store *sqlc.Store) *PostgresOutboxRepository {
	return &PostgresOutboxRepository{store: store}
}

// Claim takes the next due event for one attempt; ok is false when none is
// due. No other dispatcher gets the event until lease has passed, and then
// only if this attempt recorded no outcome: that is how an event survives a
// crash in the middle of its delivery.
func (r *PostgresOutboxRepository) Claim(ctx context.Context, lease time.Duration) (event domain.Event, ok bool, err error) {
	row, err := r.store.ClaimOutboxEvent(ctx, lease.Seconds())
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Event{}, false, nil
	}
	if err != nil {
		return domain.Event{}, false, fmt.Errorf("claim outbox event: %w", err)
	}
	return domain.Event{ID: row.ID, Type: row.EventType, Payload: row.Payload, Attempt: row.Attempts}, true, nil
}

func (r *PostgresOutboxRepository) MarkDelivered(ctx context.Context, id uuid.UUID) error {
	if err := r.store.MarkOutboxEventDelivered(ctx, id); err != nil {
		return fmt.Errorf("mark outbox event delivered: %w", err)
	}
	return nil
}

// Retry makes the event due again after delay. It changes nothing when the
// event has been claimed again since.
func (r *PostgresOutboxRepository) Retry(ctx context.Context, event domain.Event, delay time.Duration, reason string) error {
	err := r.store.RetryOutboxEvent(ctx, sqlc.RetryOutboxEventParams{
		ID:           event.ID,
		Attempts:     event.Attempt,
		DelaySeconds: delay.Seconds(),
		LastError:    reason,
	})
	if err != nil {
		return fmt.Errorf("retry outbox event: %w", err)
	}
	return nil
}

// Fail gives up on the event and keeps it for a person to look at. It changes
// nothing when the event has been claimed again since.
func (r *PostgresOutboxRepository) Fail(ctx context.Context, event domain.Event, reason string) error {
	err := r.store.MarkOutboxEventFailed(ctx, sqlc.MarkOutboxEventFailedParams{
		ID:        event.ID,
		Attempts:  event.Attempt,
		LastError: reason,
	})
	if err != nil {
		return fmt.Errorf("mark outbox event failed: %w", err)
	}
	return nil
}

// DeleteDelivered removes events delivered longer than age ago and returns how
// many there were.
func (r *PostgresOutboxRepository) DeleteDelivered(ctx context.Context, age time.Duration) (int64, error) {
	deleted, err := r.store.DeleteDeliveredOutboxEvents(ctx, age.Seconds())
	if err != nil {
		return 0, fmt.Errorf("delete delivered outbox events: %w", err)
	}
	return deleted, nil
}

// Backlog counts the events that have not been delivered.
func (r *PostgresOutboxRepository) Backlog(ctx context.Context) (domain.EventBacklog, error) {
	rows, err := r.store.CountUndeliveredOutboxEvents(ctx)
	if err != nil {
		return domain.EventBacklog{}, fmt.Errorf("count undelivered outbox events: %w", err)
	}
	var backlog domain.EventBacklog
	for _, row := range rows {
		switch row.Status {
		case "pending":
			backlog.Pending = row.Events
			backlog.OldestPendingAt = row.OldestCreatedAt
		case "failed":
			backlog.Failed = row.Events
		}
	}
	return backlog, nil
}

// RequeueFailed makes every failed event due now, with all its attempts ahead,
// and returns how many there were.
func (r *PostgresOutboxRepository) RequeueFailed(ctx context.Context) (int64, error) {
	requeued, err := r.store.RequeueFailedOutboxEvents(ctx)
	if err != nil {
		return 0, fmt.Errorf("requeue failed outbox events: %w", err)
	}
	return requeued, nil
}

// insertEvent records an event in the transaction q belongs to.
func insertEvent(ctx context.Context, q *sqlc.Queries, event domain.Event) error {
	err := q.InsertOutboxEvent(ctx, sqlc.InsertOutboxEventParams{
		ID:        event.ID,
		EventType: event.Type,
		Payload:   event.Payload,
	})
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}
