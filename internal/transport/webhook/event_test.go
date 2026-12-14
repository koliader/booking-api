package webhook

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/domain"
)

// What the receiver gets for every kind of change.
func TestBookingEvent(t *testing.T) {
	sofia := time.FixedZone("", 2*60*60)
	startsAt := time.Date(2030, 1, 15, 10, 0, 0, 0, sofia)
	before := domain.Booking{
		ID: uuid.MustParse("22222222-2222-2222-2222-222222222222"), ServiceName: "Педикюр", MasterName: "Мария",
		ClientName: "Измислена Клиентка", Phone: "+359880000001", Comment: "коментар",
		StartsAt: startsAt, EndsAt: startsAt.Add(time.Hour),
		Status: domain.BookingNew, CreatedAt: startsAt.AddDate(0, 0, -7), Version: 3,
	}
	changedAt := startsAt.AddDate(0, 0, -1)
	with := func(change func(b *domain.Booking)) domain.Booking {
		b := before
		b.Version++
		change(&b)
		return b
	}
	status := func(s domain.BookingStatus) domain.Booking {
		return with(func(b *domain.Booking) { b.Status = s })
	}
	cancelled := status(domain.BookingCancelled)

	tests := []struct {
		eventType string
		previous  *domain.Booking
		after     domain.Booking
		// What differs from the booking above, as the receiver sees it.
		times, master, rest string
	}{
		{"booking.created", nil, before,
			`"starts_at": "2030-01-15T08:00:00Z", "ends_at": "2030-01-15T09:00:00Z"`, "Мария", `"status": "new", "version": 3`},
		{"booking.confirmed", &before, status(domain.BookingConfirmed),
			`"starts_at": "2030-01-15T08:00:00Z", "ends_at": "2030-01-15T09:00:00Z"`, "Мария", `"status": "confirmed", "version": 4`},
		{"booking.cancelled", &before, cancelled,
			`"starts_at": "2030-01-15T08:00:00Z", "ends_at": "2030-01-15T09:00:00Z"`, "Мария", `"status": "cancelled", "version": 4`},
		{"booking.reopened", &cancelled, status(domain.BookingNew),
			`"starts_at": "2030-01-15T08:00:00Z", "ends_at": "2030-01-15T09:00:00Z"`, "Мария",
			`"status": "new", "version": 4, "previous": {"status": "cancelled"}`},
		{"booking.rescheduled", &before, with(func(b *domain.Booking) {
			b.StartsAt, b.EndsAt, b.MasterName = startsAt.Add(2*time.Hour), startsAt.Add(3*time.Hour), "Елена"
		}),
			`"starts_at": "2030-01-15T10:00:00Z", "ends_at": "2030-01-15T11:00:00Z"`, "Елена",
			`"status": "new", "version": 4, "previous": {
				"starts_at": "2030-01-15T08:00:00Z", "ends_at": "2030-01-15T09:00:00Z", "master": "Мария"}`},
	}

	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			event, err := BookingEvent(domain.BookingChange{Booking: tt.after, Previous: tt.previous, At: changedAt}, "Europe/Sofia")
			require.NoError(t, err)
			require.Equal(t, tt.eventType, event.Type)
			require.JSONEq(t, `{
				"id": "`+event.ID.String()+`",
				"type": "`+tt.eventType+`",
				"occurred_at": "2030-01-14T08:00:00Z",
				"data": {
					"booking_id": "22222222-2222-2222-2222-222222222222",
					"client_name": "Измислена Клиентка", "phone": "+359880000001", "comment": "коментар",
					"service": "Педикюр", "master": "`+tt.master+`", "timezone": "Europe/Sofia",
					`+tt.times+`, `+tt.rest+`
				}
			}`, string(event.Payload))
		})
	}
}
