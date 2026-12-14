package webhook

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/koliader/booking-api/internal/domain"
)

const (
	// RequestTimeout bounds one request, the reading of the response included.
	// Generous: a receiver may call several slow services before it answers.
	RequestTimeout = 30 * time.Second

	// leaseDuration is how long a claimed event is hidden from other
	// dispatchers. It must outlast an attempt (RequestTimeout and then
	// recordTimeout), or a slow one is delivered twice.
	leaseDuration = time.Minute
	recordTimeout = 5 * time.Second

	pollInterval = time.Second

	// With these, an event is given up after about 3 days of failures, so one
	// recorded on a Friday evening outlives a receiver that is down until Monday.
	maxAttempts  = 200
	backoffFirst = 10 * time.Second
	backoffMax   = 30 * time.Minute

	// Delivered events hold clients' details, so they are not kept for good.
	retention       = 7 * 24 * time.Hour
	cleanupInterval = time.Hour
)

// Outbox is the slice of event storage the dispatcher uses.
type Outbox interface {
	Claim(ctx context.Context, lease time.Duration) (event domain.Event, ok bool, err error)
	MarkDelivered(ctx context.Context, id uuid.UUID) error
	Retry(ctx context.Context, event domain.Event, delay time.Duration, reason string) error
	Fail(ctx context.Context, event domain.Event, reason string) error
}

// Dispatcher delivers recorded events at least once. Several may run at the
// same time, in one process or many, over the same outbox.
type Dispatcher struct {
	outbox Outbox
	sender *Sender

	// Constants in the service; tests shorten them.
	maxAttempts int32
	lease       time.Duration
	backoff     func(attempt int32) time.Duration
}

func NewDispatcher(outbox Outbox, sender *Sender) *Dispatcher {
	return &Dispatcher{
		outbox:      outbox,
		sender:      sender,
		maxAttempts: maxAttempts,
		lease:       leaseDuration,
		backoff:     backoff,
	}
}

// Run delivers events until ctx is cancelled. It then takes no new ones and
// returns once the request in flight, if any, has ended and been recorded.
func (d *Dispatcher) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		d.deliverDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// deliverDue attempts every event that is due, one after another. A failed one
// is due again only later, so it does not hold up the rest.
func (d *Dispatcher) deliverDue(ctx context.Context) {
	for ctx.Err() == nil {
		event, ok, err := d.outbox.Claim(ctx, d.lease)
		if err != nil {
			if ctx.Err() == nil {
				log.Error().Err(err).Msg("webhook: cannot claim an event")
			}
			return
		}
		if !ok {
			return
		}
		d.deliver(ctx, event)
	}
}

// deliver makes one attempt and records how it ended. If that cannot be
// recorded, the lease runs out and the event is delivered again.
func (d *Dispatcher) deliver(ctx context.Context, event domain.Event) {
	// A shutdown does not abort the attempt: the receiver may already be acting
	// on it. It is bounded by the timeouts instead.
	ctx = context.WithoutCancel(ctx)
	sendErr := d.sender.Send(ctx, event)

	ctx, cancel := context.WithTimeout(ctx, recordTimeout)
	defer cancel()

	logger := log.With().Stringer("event_id", event.ID).Str("event_type", event.Type).
		Int32("attempt", event.Attempt).Logger()

	var recordErr error
	switch {
	case sendErr == nil:
		recordErr = d.outbox.MarkDelivered(ctx, event.ID)
		logger.Info().Msg("webhook: event delivered")
	case event.Attempt >= d.maxAttempts:
		recordErr = d.outbox.Fail(ctx, event, sendErr.Error())
		logger.Error().Err(sendErr).Msg("webhook: event failed, no attempts left")
	default:
		delay := d.backoff(event.Attempt)
		recordErr = d.outbox.Retry(ctx, event, delay, sendErr.Error())
		logger.Warn().Err(sendErr).Dur("retry_in", delay).Msg("webhook: event not delivered, will retry")
	}
	if recordErr != nil {
		logger.Error().Err(recordErr).Msg("webhook: cannot record the attempt")
	}
}

// backoff is the delay after the given failed attempt: it doubles up to
// backoffMax, and a random part of up to half of it keeps events that failed
// together from coming back together.
func backoff(attempt int32) time.Duration {
	delay := backoffFirst
	for i := int32(1); i < attempt && delay < backoffMax; i++ {
		delay *= 2
	}
	delay = min(delay, backoffMax)
	return delay - rand.N(delay/2+1)
}

// Cleaner deletes what was delivered long enough ago.
type Cleaner interface {
	DeleteDelivered(ctx context.Context, age time.Duration) (int64, error)
}

// Cleanup deletes delivered events after the retention period, until ctx is
// cancelled. It runs with the webhook turned off too, or the clients' details
// in events delivered before that would stay.
func Cleanup(ctx context.Context, outbox Cleaner) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		deleted, err := outbox.DeleteDelivered(ctx, retention)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error().Err(err).Msg("webhook: cannot delete old events")
		case deleted > 0:
			log.Info().Int64("deleted", deleted).Msg("webhook: old events deleted")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
