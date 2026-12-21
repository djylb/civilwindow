package civilwindow

import (
	"fmt"
	"testing"
	"time"
)

func FuzzBoundary(f *testing.F) {
	names := []string{"America/St_Johns", apia, "Australia/Lord_Howe", newYork}
	dates := []string{"2006-10-29", "2011-12-30", "2024-04-07", "2026-11-01"}
	locations := make([]*time.Location, len(names))
	starts := make([]time.Time, len(names))
	for i, name := range names {
		locations[i] = zone(f, name)
		starts[i] = stamp(f, dates[i]+"T00:00:00Z").Add(-day)
		f.Add(uint8(i), uint16(1), uint16(1440), uint16(0), true)
		f.Add(uint8(i), uint16(0), uint16(1440), uint16(1440), false)
	}
	const minutesPerDay = 24 * minutesPerHour
	f.Fuzz(func(t *testing.T, fixture uint8, begin, end, query uint16, exception bool) {
		i := int(fixture) % len(names)
		format := func(n int) string { return fmt.Sprintf("%02d:%02d", n/minutesPerHour, n%minutesPerHour) }
		a := int(begin) % minutesPerDay
		b := a + 1 + int(end)%(minutesPerDay-a)
		window := TimeWindow{From: format(a), To: format(b)}
		s := Schedule{Weekly: []TimeWindow{window}}
		if exception {
			s.Exceptions = []DateException{{Date: dates[i]}}
		}
		c := calendar(t, s, locations[i])
		at := starts[i].Add(time.Duration(int(query)%(2*minutesPerDay)) * time.Minute)
		through := starts[i].Add(3 * day)
		active := c.Contains(at)
		got, ok := NextChange(at, ChangeQuery{Calendars: []Calendar{c}, Through: through, Changed: func(t time.Time) bool {
			return c.Contains(t) != active
		}})
		for minute := at.Add(time.Minute); !minute.After(through); minute = minute.Add(time.Minute) {
			if c.Contains(minute) != active {
				if !ok || !got.Equal(minute) {
					t.Fatalf("got %v, %t after %v, want %v", got, ok, at, minute)
				}
				return
			}
		}
		if ok {
			t.Fatalf("unexpected boundary %v after %v", got, at)
		}
	})
}
