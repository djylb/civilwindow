package civilwindow

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	minutesPerDay = 24 * minutesPerHour
	lordHowe      = "Australia/Lord_Howe"
)

func clockMinute(n int) string {
	return fmt.Sprintf("%02d:%02d", n/minutesPerHour, n%minutesPerHour)
}

type boundaryFixture struct {
	loc   *time.Location
	start time.Time
	date  string
}

func boundaryFixtures(f *testing.F) []boundaryFixture {
	f.Helper()
	return []boundaryFixture{
		{zone(f, "America/St_Johns"), stamp(f, "2006-10-28T00:00:00Z"), "2006-10-29"},
		{zone(f, apia), stamp(f, "2011-12-29T00:00:00Z"), "2011-12-30"},
		{zone(f, lordHowe), stamp(f, "2024-04-05T12:00:00Z"), "2024-04-07"},
		{zone(f, newYork), stamp(f, "2026-10-31T00:00:00Z"), "2026-11-01"},
		{time.UTC, stamp(f, "1969-12-30T00:00:00Z"), "1969-12-31"},
		{zone(f, newYork), stamp(f, "2026-03-07T00:00:00Z"), "2026-03-08"},
		{zone(f, lordHowe), stamp(f, "2024-10-04T12:00:00Z"), "2024-10-06"},
		{zone(f, "Asia/Kathmandu"), stamp(f, "1985-12-31T00:00:00Z"), "1986-01-01"},
		{zone(f, "America/Sao_Paulo"), stamp(f, "2018-11-03T00:00:00Z"), "2018-11-04"},
	}
}

func FuzzBoundary(f *testing.F) {
	fixtures := boundaryFixtures(f)
	for i := range fixtures {
		f.Add(uint8(i), uint16(1), uint16(1440), uint16(0), true)
		f.Add(uint8(i), uint16(0), uint16(1440), uint16(1440), false)
	}
	f.Fuzz(func(t *testing.T, fixture uint8, begin, end, query uint16, exception bool) {
		tc := fixtures[int(fixture)%len(fixtures)]
		a := int(begin) % minutesPerDay
		b := a + 1 + int(end)%(minutesPerDay-a)
		window := TimeWindow{From: clockMinute(a), To: clockMinute(b)}
		s := Schedule{Weekly: []TimeWindow{window}}
		if exception {
			s.Exceptions = []DateException{{Date: tc.date}}
		}
		c := calendar(t, s, tc.loc)
		at := tc.start.Add(time.Duration(int(query)%(2*minutesPerDay)) * time.Minute)
		through := tc.start.Add(3 * day)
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

// Evaluate the original schedule using fixed-width date and clock strings.
// This needs neither the compiled weekday mask nor any boundary search.
func wallMembership(s Schedule, local time.Time) bool {
	date := local.Format(time.DateOnly)
	if d := s.Dates; d != nil && (date < d.From || d.To != "" && date > d.To) {
		return false
	}
	windows := s.Weekly
	for _, e := range s.Exceptions {
		if date == e.Date {
			windows = e.Windows
			break
		}
	}
	clock := local.Format("15:04")
	weekday := Weekday(strings.ToLower(local.Format("Mon")))
	for _, w := range windows {
		if clock >= w.From && clock < w.To && (len(w.Days) == 0 || slices.Contains(w.Days, weekday)) {
			return true
		}
	}
	return false
}

func fuzzSchedule(date string, start, width int, mask, mode, bounds uint8) Schedule {
	const (
		allDays          = 1<<daysPerWeek - 1
		secondWindow     = 4
		secondShift      = 37
		secondWidths     = 241
		exceptionModes   = 3
		replacementShift = 61
		replacementWidth = 90
	)
	window := func(from, to int, days uint8) TimeWindow {
		w := TimeWindow{From: clockMinute(from), To: clockMinute(min(to, minutesPerDay))}
		for i, name := range [...]Weekday{sunday, monday, "tue", "wed", "thu", "fri", "sat"} {
			if days&(1<<i) != 0 {
				w.Days = append(w.Days, name)
			}
		}
		return w
	}
	end := start + 1 + width%(minutesPerDay-start)
	s := Schedule{Weekly: []TimeWindow{window(start, end, mask)}}
	if mode&secondWindow != 0 {
		from := (start + secondShift) % minutesPerDay
		s.Weekly = append(s.Weekly, window(from, from+1+width%secondWidths, mask^allDays))
	}
	if mode%exceptionModes != 0 {
		e := DateException{Date: date}
		if mode%exceptionModes == 2 {
			from := (start + replacementShift) % minutesPerDay
			e.Windows = []TimeWindow{window(from, from+replacementWidth, 0)}
		}
		s.Exceptions = []DateException{e}
	}
	if bounds&3 != 0 {
		s.Dates = &CalendarDates{}
		if bounds&1 != 0 {
			s.Dates.From = date
		}
		if bounds&2 != 0 {
			s.Dates.To = date
		}
	}
	return s
}

func FuzzCalendarBoundaries(f *testing.F) {
	fixtures := boundaryFixtures(f)
	for i := range fixtures {
		f.Add(uint8(i), uint16(90), uint16(15), uint8(0), uint8(0), uint8(0))
		f.Add(uint8(i), uint16(20), uint16(140), uint8(127), uint8(6), uint8(3))
		f.Add(uint8(i), uint16(0), uint16(1439), uint8(0), uint8(1), uint8(1))
		f.Add(uint8(i), uint16(10), uint16(80), uint8(1), uint8(2), uint8(2))
	}
	f.Fuzz(func(t *testing.T, index uint8, start, width uint16, mask, mode, bounds uint8) {
		tc := fixtures[int(index)%len(fixtures)]
		s := fuzzSchedule(tc.date, int(start)%minutesPerDay, int(width), mask, mode, bounds)
		c := calendar(t, s, tc.loc)
		checkMinuteScan(t, c, tc.start, func(at time.Time) bool { return wallMembership(s, at.In(tc.loc)) })
	})
}
