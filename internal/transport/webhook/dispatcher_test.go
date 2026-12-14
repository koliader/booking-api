package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/domain"
	"github.com/koliader/booking-api/internal/store/db"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

const testSecret = "test-only-webhook-secret-0123456789"

type request struct {
	id, timestamp, signature string
	body                     []byte
}

// receiver is the other end of the webhook: it checks the signature of every
// request, records it, and lets handle choose the answer.
type receiver struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
}

func newReceiver(t *testing.T, handle http.HandlerFunc) *receiver {
	t.Helper()
	r := &receiver{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
		}
		got := request{
			id:        req.Header.Get("X-Webhook-Id"),
			timestamp: req.Header.Get("X-Webhook-Timestamp"),
			signature: req.Header.Get("X-Webhook-Signature"),
			body:      body,
		}
		if want := sign([]byte(testSecret), got.timestamp, body); got.signature != want {
			t.Errorf("signature %q, want %q", got.signature, want)
		}
		if req.Method != http.MethodPost || req.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request: %s, %s", req.Method, req.Header.Get("Content-Type"))
		}
		r.mu.Lock()
		r.requests = append(r.requests, got)
		r.mu.Unlock()
		handle(w, req)
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *receiver) received() []request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]request(nil), r.requests...)
}

func answer(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
}

// newTestDispatcher sends to url and, unless the test changes it, retries no
// sooner than in an hour, so deliverDue makes one attempt per event.
func newTestDispatcher(outbox Outbox, url string) *Dispatcher {
	d := NewDispatcher(outbox, NewSender(url, testSecret, 500*time.Millisecond))
	d.backoff = func(int32) time.Duration { return time.Hour }
	return d
}

func insertEvent(t *testing.T, payload string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	err := sqlc.New(testPool).InsertOutboxEvent(context.Background(), sqlc.InsertOutboxEventParams{
		ID: id, EventType: bookingCreated, Payload: []byte(payload),
	})
	require.NoError(t, err)
	return id
}

type outboxRow struct {
	status    string
	attempts  int
	lastError string
	dueIn     time.Duration
}

func readEvent(t *testing.T, id uuid.UUID) outboxRow {
	t.Helper()
	var row outboxRow
	var dueIn float64
	err := testPool.QueryRow(context.Background(),
		`SELECT status, attempts, last_error, extract(epoch FROM next_attempt_at - now())::float8 FROM outbox WHERE id = $1`, id).
		Scan(&row.status, &row.attempts, &row.lastError, &dueIn)
	require.NoError(t, err)
	row.dueIn = time.Duration(dueIn * float64(time.Second))
	return row
}

func TestDeliver(t *testing.T) {
	outbox := newOutbox(t)
	// Key order and spacing that re-encoding would lose.
	const payload = `{"z": 1,  "a": "Иванка <b>"}`
	id := insertEvent(t, payload)
	r := newReceiver(t, answer(http.StatusNoContent))
	d := newTestDispatcher(outbox, r.URL)

	d.deliverDue(context.Background())
	d.deliverDue(context.Background())

	got := r.received()
	require.Len(t, got, 1, "a delivered event is not sent again")
	require.Equal(t, id.String(), got[0].id)
	require.Equal(t, payload, string(got[0].body))
	sentAt, err := strconv.ParseInt(got[0].timestamp, 10, 64)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now(), time.Unix(sentAt, 0), 5*time.Second)
	require.Equal(t, "delivered", readEvent(t, id).status)
}

// A vector computed outside this package, as a receiver would:
//
//	printf '1700000000.{"id":"1"}' | openssl dgst -sha256 -hmac test-only-webhook-secret-0123456789
func TestSignature(t *testing.T) {
	require.Equal(t,
		"b56b7c5a7a211a205513645ef60b8a31d0e5c998c2918e85e621ff7afa1c3567",
		sign([]byte(testSecret), "1700000000", []byte(`{"id":"1"}`)))
}

func TestFailedAttemptIsRetried(t *testing.T) {
	redirected := newReceiver(t, answer(http.StatusOK))
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	tests := map[string]struct {
		url       string
		lastError string
	}{
		"500": {
			url:       newReceiver(t, answer(http.StatusInternalServerError)).URL,
			lastError: "status 500",
		},
		"redirect": {
			url: newReceiver(t, func(w http.ResponseWriter, req *http.Request) {
				http.Redirect(w, req, redirected.URL, http.StatusTemporaryRedirect)
			}).URL,
			lastError: "status 307",
		},
		"timeout": {
			url: newReceiver(t, func(_ http.ResponseWriter, req *http.Request) {
				select {
				case <-req.Context().Done():
				case <-time.After(5 * time.Second):
				}
			}).URL,
			lastError: "timeout",
		},
		"unreachable": {
			url:       closed.URL + "/secret-path",
			lastError: "connection refused",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			outbox := newOutbox(t)
			id := insertEvent(t, `{}`)

			newTestDispatcher(outbox, tt.url).deliverDue(context.Background())

			row := readEvent(t, id)
			require.Equal(t, "pending", row.status)
			require.Equal(t, 1, row.attempts)
			require.Contains(t, row.lastError, tt.lastError)
			require.NotContains(t, row.lastError, "secret-path")
			require.InDelta(t, time.Hour, row.dueIn, float64(time.Minute))
		})
	}
	require.Empty(t, redirected.received(), "redirects are not followed")
}

func TestRetryRepeatsTheEventWithANewSignature(t *testing.T) {
	outbox := newOutbox(t)
	id := insertEvent(t, `{"z":1,"a":2}`)
	var calls int
	r := newReceiver(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls++; calls == 1 {
			w.WriteHeader(http.StatusBadGateway)
		}
	})
	d := newTestDispatcher(outbox, r.URL)
	// Long enough for the timestamp, in whole seconds, to change.
	d.backoff = func(int32) time.Duration { return 1100 * time.Millisecond }

	d.deliverDue(context.Background())
	require.Equal(t, "pending", readEvent(t, id).status)
	time.Sleep(1200 * time.Millisecond)
	d.deliverDue(context.Background())

	got := r.received()
	require.Len(t, got, 2)
	require.Equal(t, got[0].id, got[1].id)
	require.Equal(t, got[0].body, got[1].body)
	require.NotEqual(t, got[0].timestamp, got[1].timestamp)
	require.NotEqual(t, got[0].signature, got[1].signature)
	require.Equal(t, outboxRow{status: "delivered", attempts: 2}, withoutDue(readEvent(t, id)))
}

func withoutDue(row outboxRow) outboxRow {
	row.dueIn = 0
	return row
}

func TestEventFailsWhenAttemptsRunOut(t *testing.T) {
	outbox := newOutbox(t)
	id := insertEvent(t, `{}`)
	r := newReceiver(t, answer(http.StatusInternalServerError))
	logs := captureLogs(t)
	d := newTestDispatcher(outbox, r.URL)
	d.maxAttempts = 3
	d.backoff = func(int32) time.Duration { return 0 }

	d.deliverDue(context.Background())
	d.deliverDue(context.Background())

	require.Len(t, r.received(), 3)
	require.Equal(t, outboxRow{status: "failed", attempts: 3, lastError: "status 500"}, withoutDue(readEvent(t, id)))
	require.Contains(t, logs.String(), `"level":"error"`)
	require.Contains(t, logs.String(), id.String())
}

func TestBrokenEventDoesNotBlockTheNext(t *testing.T) {
	outbox := newOutbox(t)
	broken := insertEvent(t, `broken`)
	healthy := insertEvent(t, `healthy`)
	var r *receiver
	r = newReceiver(t, func(w http.ResponseWriter, _ *http.Request) {
		if got := r.received(); string(got[len(got)-1].body) == "broken" {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	newTestDispatcher(outbox, r.URL).deliverDue(context.Background())

	require.Len(t, r.received(), 2)
	require.Equal(t, broken.String(), r.received()[0].id)
	require.Equal(t, "pending", readEvent(t, broken).status)
	require.Equal(t, "delivered", readEvent(t, healthy).status)
}

func TestConcurrentDispatchersSendEachEventOnce(t *testing.T) {
	outbox := newOutbox(t)
	const events = 30
	for range events {
		insertEvent(t, `{}`)
	}
	// Slow enough for the dispatchers to overlap on every event.
	r := newReceiver(t, func(http.ResponseWriter, *http.Request) { time.Sleep(10 * time.Millisecond) })

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { newTestDispatcher(outbox, r.URL).deliverDue(context.Background()) })
	}
	wg.Wait()

	ids := map[string]bool{}
	for _, req := range r.received() {
		ids[req.id] = true
	}
	require.Len(t, ids, events)
	require.Len(t, r.received(), events, "no event is sent twice")
}

// A dispatcher that dies after claiming an event records nothing: the lease
// runs out and another one takes over.
func TestAbandonedEventIsClaimedAgain(t *testing.T) {
	outbox := newOutbox(t)
	ctx := context.Background()
	id := insertEvent(t, `{}`)

	lost, ok, err := outbox.Claim(ctx, 300*time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok)
	_, ok, err = outbox.Claim(ctx, time.Minute)
	require.NoError(t, err)
	require.False(t, ok, "hidden during the lease")

	time.Sleep(350 * time.Millisecond)
	taken, ok, err := outbox.Claim(ctx, time.Minute)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, id, taken.ID)
	require.Equal(t, int32(2), taken.Attempt)

	// The first one turns out to be alive after all; its outcome is stale.
	require.NoError(t, outbox.Fail(ctx, lost, "late"))
	require.NoError(t, outbox.Retry(ctx, lost, 0, "late"))
	row := readEvent(t, id)
	require.Equal(t, "pending", row.status)
	require.Empty(t, row.lastError)
	require.Greater(t, row.dueIn, 30*time.Second, "the new lease holds")
}

func TestRunFinishesTheRequestInFlight(t *testing.T) {
	outbox := newOutbox(t)
	first := insertEvent(t, `{}`)
	second := insertEvent(t, `{}`)
	started := make(chan struct{})
	r := newReceiver(t, func(http.ResponseWriter, *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
	})
	d := NewDispatcher(outbox, NewSender(r.URL, testSecret, 5*time.Second))

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		d.Run(ctx)
		close(stopped)
	}()
	<-started
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}

	require.Equal(t, "delivered", readEvent(t, first).status)
	require.Equal(t, outboxRow{status: "pending"}, withoutDue(readEvent(t, second)), "not started")
}

func TestBackoff(t *testing.T) {
	tests := map[int32]time.Duration{
		1:    10 * time.Second,
		2:    20 * time.Second,
		5:    160 * time.Second,
		8:    1280 * time.Second,
		9:    30 * time.Minute,
		1000: 30 * time.Minute,
	}
	for attempt, full := range tests {
		for range 100 {
			delay := backoff(attempt)
			require.GreaterOrEqual(t, delay, full/2)
			require.LessOrEqual(t, delay, full)
		}
	}
}

// An event has to outlive a weekend without the receiver, but not stay forever.
func TestRetriesLastAboutThreeDays(t *testing.T) {
	var total time.Duration
	for attempt := int32(1); attempt < maxAttempts; attempt++ {
		total += backoff(attempt)
	}
	require.Greater(t, total, 64*time.Hour)
	require.Less(t, total, 80*time.Hour)
}

// Otherwise a second dispatcher would send an event that is still being sent.
func TestLeaseOutlastsAnAttempt(t *testing.T) {
	require.Greater(t, leaseDuration, RequestTimeout+recordTimeout)
}

func TestBacklogAndRequeue(t *testing.T) {
	ctx := context.Background()
	outbox := newOutbox(t)

	backlog, err := outbox.Backlog(ctx)
	require.NoError(t, err)
	require.Zero(t, backlog)

	oldest := time.Now().Add(-2 * time.Hour).Truncate(time.Microsecond)
	rows := []struct {
		status    string
		createdAt time.Time
	}{
		{"pending", oldest},
		{"pending", oldest.Add(time.Hour)},
		{"failed", oldest.Add(-time.Hour)},
		{"delivered", oldest.Add(-2 * time.Hour)},
	}
	for _, row := range rows {
		_, err := testPool.Exec(ctx, `
			INSERT INTO outbox (id, event_type, payload, status, attempts, next_attempt_at, created_at, delivered_at)
			VALUES (gen_random_uuid(), 'test', '{}', $1, 7, now() + interval '1 hour', $2,
			        CASE WHEN $1 = 'delivered' THEN now() END)`, row.status, row.createdAt)
		require.NoError(t, err)
	}

	backlog, err = outbox.Backlog(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 2, backlog.Pending)
	require.EqualValues(t, 1, backlog.Failed)
	require.True(t, oldest.Equal(backlog.OldestPendingAt), "the failed one is older, but not pending")

	requeued, err := outbox.RequeueFailed(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, requeued)

	// Only the failed event is due, from its first attempt.
	var due, untouched int
	require.NoError(t, testPool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'pending' AND attempts = 0 AND next_attempt_at <= now()),
		       count(*) FILTER (WHERE attempts = 7 AND next_attempt_at > now())
		FROM outbox`).Scan(&due, &untouched))
	require.Equal(t, 1, due)
	require.Equal(t, 3, untouched)

	requeued, err = outbox.RequeueFailed(ctx)
	require.NoError(t, err)
	require.Zero(t, requeued)
}

func TestCleanupDeletesOnlyOldDeliveredEvents(t *testing.T) {
	outbox := newOutbox(t)
	ctx := context.Background()
	old, recent := insertEvent(t, `{}`), insertEvent(t, `{}`)
	failed, pending := insertEvent(t, `{}`), insertEvent(t, `{}`)
	exec := func(sql string, id uuid.UUID) {
		_, err := testPool.Exec(ctx, sql, id)
		require.NoError(t, err)
	}
	exec(`UPDATE outbox SET status = 'delivered', delivered_at = now() - interval '7 days 1 minute' WHERE id = $1`, old)
	exec(`UPDATE outbox SET status = 'delivered', delivered_at = now() - interval '6 days 23 hours' WHERE id = $1`, recent)
	exec(`UPDATE outbox SET status = 'failed', created_at = now() - interval '30 days' WHERE id = $1`, failed)
	exec(`UPDATE outbox SET created_at = now() - interval '30 days' WHERE id = $1`, pending)

	deleted, err := outbox.DeleteDelivered(ctx, retention)
	require.NoError(t, err)
	require.Equal(t, int64(1), deleted)
	for _, id := range []uuid.UUID{recent, failed, pending} {
		readEvent(t, id)
	}
}

// syncBuffer is written by the dispatcher and read by the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureLogs redirects the global logger, every level on, for one test.
func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	logs := &syncBuffer{}
	previous := log.Logger
	log.Logger = zerolog.New(logs)
	t.Cleanup(func() { log.Logger = previous })
	return logs
}

// From the booking to the receiver: what it gets, and that neither success,
// retry nor failure puts the client's details or the secret into the logs.
func TestBookingReachesTheReceiverButNotTheLogs(t *testing.T) {
	outbox := newOutbox(t)
	logs := captureLogs(t)
	ctx := context.Background()
	store := sqlc.NewStore(testPool)
	service, err := db.NewPostgresServiceRepository(store).Create(ctx, domain.Service{
		Name: "Service " + uuid.NewString()[:8], DurationMin: 60, PriceCents: 2000,
	})
	require.NoError(t, err)
	master, err := db.NewPostgresMasterRepository(store).Create(ctx, domain.Master{
		Name: "Master " + uuid.NewString()[:8], ServiceIDs: []uuid.UUID{service.ID},
	})
	require.NoError(t, err)
	bookings := db.NewPostgresBookingRepository(store, func(change domain.BookingChange) (domain.Event, error) {
		return BookingEvent(change, "Europe/Sofia")
	})
	startsAt := time.Date(2030, 1, 15, 10, 0, 0, 0, time.FixedZone("", 2*60*60))
	booking, err := bookings.Create(ctx, domain.NewBooking{
		ServiceID: service.ID, MasterID: master.ID,
		ClientName: "Измислена Клиентка", Phone: "+359880000001", Comment: "таен коментар",
		StartsAt: startsAt, EndsAt: startsAt.Add(time.Hour),
	})
	require.NoError(t, err)

	statuses := []int{http.StatusInternalServerError, http.StatusOK}
	r := newReceiver(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(statuses[0])
		statuses = statuses[1:]
		_, _ = w.Write([]byte("таен коментар +359880000001")) // a receiver that echoes
	})
	d := newTestDispatcher(outbox, r.URL+"/secret-path")
	d.backoff = func(int32) time.Duration { return 0 }
	d.deliverDue(ctx)

	got := r.received()
	require.Len(t, got, 2)
	var body map[string]any
	require.NoError(t, json.Unmarshal(got[1].body, &body))
	require.Equal(t, map[string]any{
		"id":          got[1].id,
		"type":        "booking.created",
		"occurred_at": booking.CreatedAt.UTC().Format(time.RFC3339Nano),
		"data": map[string]any{
			"booking_id":  booking.ID.String(),
			"client_name": "Измислена Клиентка",
			"phone":       "+359880000001",
			"comment":     "таен коментар",
			"service":     service.Name,
			"master":      master.Name,
			"starts_at":   "2030-01-15T08:00:00Z",
			"ends_at":     "2030-01-15T09:00:00Z",
			"timezone":    "Europe/Sofia",
			"status":      "new",
			"version":     float64(1),
		},
	}, body)

	// Once more, down to failed.
	d.maxAttempts = 1
	statuses = []int{http.StatusInternalServerError}
	event, err := BookingEvent(domain.BookingChange{Booking: booking, At: booking.CreatedAt}, "Europe/Sofia")
	require.NoError(t, err)
	insertEvent(t, string(event.Payload))
	d.deliverDue(ctx)

	written := logs.String()
	require.Contains(t, written, "event delivered")
	require.Contains(t, written, "will retry")
	require.Contains(t, written, "no attempts left")
	for _, private := range []string{
		"Измислена", "880000001", "таен", testSecret, "secret-path", "client_name", booking.ID.String(),
	} {
		require.NotContains(t, written, private)
	}
}
