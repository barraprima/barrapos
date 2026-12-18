// Package bizday computes an outlet's business day: the local date after
// subtracting the outlet's cut-off time (PRD FR-34). With a 04:00 cut-off,
// a payment at 01:30 local time belongs to the previous day.
package bizday

import (
	"fmt"
	"time"
	_ "time/tzdata" // the container image has no zoneinfo files
)

// Of returns the business day of t as a date at midnight UTC.
func Of(t time.Time, tz, cutoff string) (time.Time, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("time zone %q: %w", tz, err)
	}
	var h, m int
	if _, err := fmt.Sscanf(cutoff, "%d:%d", &h, &m); err != nil {
		return time.Time{}, fmt.Errorf("cut-off %q: %w", cutoff, err)
	}
	local := t.In(loc).Add(-time.Duration(h)*time.Hour - time.Duration(m)*time.Minute)
	y, mo, d := local.Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC), nil
}

// Today returns the current business day.
func Today(now time.Time, tz, cutoff string) (time.Time, error) { return Of(now, tz, cutoff) }
