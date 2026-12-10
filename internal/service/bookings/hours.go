package bookings_service

import (
	"fmt"
	"time"
)

// WorkingHours is when the salon takes clients: every day from Opens to
// Closes, as offsets from local midnight in Location.
type WorkingHours struct {
	Location *time.Location
	Opens    time.Duration
	Closes   time.Duration
}

// NewWorkingHours parses an IANA time zone and two HH:MM times.
func NewWorkingHours(timezone, opens, closes string) (WorkingHours, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return WorkingHours{}, fmt.Errorf("time zone %q: %w", timezone, err)
	}
	o, err := parseClock(opens)
	if err != nil {
		return WorkingHours{}, fmt.Errorf("opening time: %w", err)
	}
	c, err := parseClock(closes)
	if err != nil {
		return WorkingHours{}, fmt.Errorf("closing time: %w", err)
	}
	if c <= o {
		return WorkingHours{}, fmt.Errorf("closing time %s is not after opening time %s", closes, opens)
	}
	return WorkingHours{Location: loc, Opens: o, Closes: c}, nil
}

func parseClock(s string) (time.Duration, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, fmt.Errorf("%q is not HH:MM", s)
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}

// Day returns the salon's opening and closing instants on the local date of t.
func (h WorkingHours) Day(t time.Time) (opens, closes time.Time) {
	local := t.In(h.Location)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, h.Location)
	return midnight.Add(h.Opens), midnight.Add(h.Closes)
}

// Fits reports whether [start, end) lies inside one working day.
func (h WorkingHours) Fits(start, end time.Time) bool {
	opens, closes := h.Day(start)
	return !start.Before(opens) && !end.After(closes)
}
