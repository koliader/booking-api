package bookings_service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewWorkingHours(t *testing.T) {
	h, err := NewWorkingHours("Europe/Sofia", "09:00", "19:30")
	require.NoError(t, err)
	require.Equal(t, 9*time.Hour, h.Opens)
	require.Equal(t, 19*time.Hour+30*time.Minute, h.Closes)

	for name, args := range map[string][3]string{
		"unknown zone":       {"Mars/Olympus", "09:00", "19:00"},
		"bad opening time":   {"Europe/Sofia", "9am", "19:00"},
		"bad closing time":   {"Europe/Sofia", "09:00", "25:00"},
		"closes before open": {"Europe/Sofia", "19:00", "09:00"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewWorkingHours(args[0], args[1], args[2])
			require.Error(t, err)
		})
	}
}

func TestWorkingHoursFits(t *testing.T) {
	h, err := NewWorkingHours("Europe/Sofia", "09:00", "19:00")
	require.NoError(t, err)

	// 07:00 UTC is 09:00 in Sofia in winter (UTC+2).
	opening := time.Date(2026, 12, 11, 7, 0, 0, 0, time.UTC)
	require.True(t, h.Fits(opening, opening.Add(time.Hour)), "starts at opening, given in UTC")
	require.False(t, h.Fits(opening.Add(-time.Minute), opening.Add(time.Hour)))
	require.True(t, h.Fits(opening.Add(9*time.Hour), opening.Add(10*time.Hour)), "ends exactly at closing")
	require.False(t, h.Fits(opening.Add(9*time.Hour), opening.Add(10*time.Hour+time.Minute)))
}

func TestDayOnDSTChange(t *testing.T) {
	h, err := NewWorkingHours("Europe/Sofia", "09:00", "19:00")
	require.NoError(t, err)
	for _, date := range []time.Time{
		time.Date(2027, 3, 28, 12, 0, 0, 0, time.UTC),  // clocks go forward
		time.Date(2027, 10, 31, 12, 0, 0, 0, time.UTC), // clocks go back
	} {
		opens, closes := h.Day(date)
		require.Equal(t, 9, opens.In(h.Location).Hour(), date)
		require.Equal(t, 19, closes.In(h.Location).Hour(), date)
	}
}
