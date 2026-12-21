package civilwindow

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	_ "time/tzdata" // Supply IANA rules on hosts without a zone database.
)

const (
	apia       = "Pacific/Apia"
	tenPM      = "22:00"
	newYork    = "America/New_York"
	twoFifteen = "02:15"
	onePM      = "13:00"
	noon       = "12:00"
	monday     = "mon"
	sunday     = "sun"
	midnight   = "00:00"
	endOfDay   = "24:00"
	leapDate   = "2024-02-29"
)

func stamp(tb testing.TB, s string) time.Time {
	tb.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		tb.Fatal(err)
	}
	return at
}

func zone(tb testing.TB, s string) *time.Location {
	tb.Helper()
	loc, err := time.LoadLocation(s)
	if err != nil {
		tb.Fatal(err)
	}
	return loc
}

func calendar(tb testing.TB, s Schedule, loc *time.Location) Calendar {
	tb.Helper()
	c, err := Compile(s, loc)
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

func cuts(t *testing.T, c Calendar, start string, wants ...string) {
	t.Helper()
	at := stamp(t, start)
	for _, want := range wants {
		got, ok := c.NextBoundary(at)
		if !ok || !got.Equal(stamp(t, want)) || c.Contains(got) == c.Contains(got.Add(-time.Nanosecond)) {
			t.Fatalf("after %s got (%s,%t), want change at %s", at, got, ok, want)
		}
		at = got
	}
}

func TestDateRangeAndReplacements(t *testing.T) {
	s := Schedule{Dates: &CalendarDates{From: "2424-02-29", To: "2424-03-02"}, Weekly: []TimeWindow{
		{From: midnight, To: onePM}, {From: noon, To: tenPM}, {From: tenPM, To: endOfDay},
	}, Exceptions: []DateException{{Date: "2424-03-01"}, {Date: "2424-03-02", Windows: []TimeWindow{{From: "11:00", To: noon}}},
		{Date: "2424-03-03", Windows: []TimeWindow{{From: midnight, To: endOfDay}}}}}
	c := calendar(t, s, nil)
	cuts(t, c, "0001-01-01T00:00:00Z", "2424-02-29T00:00:00Z", "2424-03-01T00:00:00Z", "2424-03-02T11:00:00Z", "2424-03-02T12:00:00Z")
	if cut, ok := c.NextBoundary(stamp(t, "2424-03-02T12:00:00Z")); ok {
		t.Fatal(cut)
	}
	for _, s := range []Schedule{{}, {Weekly: []TimeWindow{{From: midnight, To: endOfDay}}}} {
		if cut, ok := calendar(t, s, zone(t, newYork)).NextBoundary(stamp(t, "2040-12-31T00:00:00Z")); ok {
			t.Fatal(cut)
		}
	}
}

func TestDSTWindows(t *testing.T) {
	weekly := func(from, to string) Schedule {
		return Schedule{Weekly: []TimeWindow{{Days: []Weekday{sunday}, From: from, To: to}}}
	}
	ny := zone(t, newYork)
	cuts(t, calendar(t, weekly("01:30", "01:45"), ny), "2026-11-01T05:00:00Z", "2026-11-01T05:30:00Z", "2026-11-01T05:45:00Z", "2026-11-01T06:30:00Z", "2026-11-01T06:45:00Z")
	cuts(t, calendar(t, weekly(twoFifteen, "02:45"), ny), "2026-03-01T07:45:00Z", "2026-03-15T06:15:00Z")
	cuts(t, calendar(t, weekly(twoFifteen, "04:00"), ny), "2026-03-08T06:59:59Z", "2026-03-08T07:00:00Z", "2026-03-08T08:00:00Z")
	cuts(t, calendar(t, weekly("01:40", "01:50"), zone(t, lordHowe)), "2024-04-06T14:00:00Z", "2024-04-06T14:40:00Z", "2024-04-06T14:50:00Z", "2024-04-06T15:10:00Z")
	// Historical IANA offsets can include seconds.
	cuts(t, calendar(t, Schedule{Weekly: []TimeWindow{{From: "09:00", To: "10:00"}}}, zone(t, "Asia/Kathmandu")), "1900-01-01T00:00:00Z", "1900-01-01T03:18:44Z")
}

func TestConfigurationErrors(t *testing.T) {
	s := Schedule{Dates: &CalendarDates{"2024-02-30", leapDate}, Weekly: []TimeWindow{{From: "+1:00", To: endOfDay}, {Days: []Weekday{monday, monday}, From: midnight, To: endOfDay}},
		Exceptions: []DateException{{Date: leapDate}, {Date: leapDate, Windows: []TimeWindow{{Days: []Weekday{sunday}, From: tenPM, To: "06:00"}}}}}
	c, err := Compile(s, nil)
	fields, ok := errors.AsType[Errors](err)
	if !ok || c.Contains(time.Time{}) {
		t.Fatal(c, err)
	}
	paths := make([]string, 0, len(fields))
	for _, f := range fields {
		if f.Message == "" {
			t.Fatal(f)
		}
		paths = append(paths, f.Path)
	}
	want := []string{"weekly[0]", "weekly[1]", "dates.from", "exceptions[1].date", "exceptions[1].windows[0]", "exceptions[1].windows[0].days"}
	if !slices.Equal(paths, want) || err.Error() == "" {
		t.Fatal(err)
	}
	if _, err = Compile(Schedule{Dates: &CalendarDates{"2024-03-01", leapDate}}, nil); err == nil {
		t.Fatal("inverted range")
	}
	for _, s := range []string{"2:03", "+1:00", "00:-0", "00:60", "24:01", "25:00", "00:0a"} {
		if _, perr := ParseClock(s); !errors.Is(perr, ErrInvalid) {
			t.Fatal(s, perr)
		}
	}
	if d, perr := ParseClock("24:00"); perr != nil || d != 24*time.Hour {
		t.Fatal(d, perr)
	}
	if !errors.Is(err, ErrInvalid) || !strings.HasPrefix(err.Error(), "civilwindow: ") {
		t.Fatal(err)
	}
	b, err := TimeWindow{Days: []Weekday{"tue", sunday}, From: "09:30", To: "24:00"}.Bounds()
	if err != nil || b != (WindowBounds{Days: 1<<1 | 1<<6, From: 9*time.Hour + 30*time.Minute, To: 24 * time.Hour}) {
		t.Fatal(b, err)
	}
	if _, err := (TimeWindow{From: "10:00", To: "09:00"}).Bounds(); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	} else if f, ok := errors.AsType[FieldError](err); !ok || f.Path != "to" {
		t.Fatal(err)
	}
	if d, err := unmarshalWeekday("", monday); err != nil || d != monday {
		t.Fatal(d, err)
	}
	// A rejected name leaves the previous value in place.
	if d, err := unmarshalWeekday(monday, "bad"); err == nil || d != monday {
		t.Fatal(d, err)
	}
}

// unmarshalWeekday decodes text into a copy of start and returns the result.
func unmarshalWeekday(start Weekday, text string) (Weekday, error) {
	d := start
	err := d.UnmarshalText([]byte(text))
	return d, err
}

func TestSnapshotAndConcurrentReads(t *testing.T) {
	days := []Weekday{"thu"}
	ws := []TimeWindow{{Days: days, From: "01:00", To: "02:00"}}
	ex := []DateException{{Date: "1970-01-02", Windows: []TimeWindow{{From: noon, To: onePM}}}}
	r := CalendarDates{To: "1970-01-31"}
	c := calendar(t, Schedule{Weekly: ws, Dates: &r, Exceptions: ex}, nil)
	at := stamp(t, "1970-01-01T01:00:00Z")
	exAt := stamp(t, "1970-01-02T12:00:00Z")
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			for range 20 {
				next, ok := c.NextBoundary(at)
				if !ok || !next.Equal(at.Add(time.Hour)) || !c.Contains(at) || !c.Contains(exAt) {
					t.Error("snapshot changed")
					return
				}
			}
		})
	}
	days[0] = "fri"
	ws[0].From = midnight
	ex[0].Windows[0].To = noon
	ex[0].Date = "bad"
	r.To = ""
	readers.Wait()
	if c.In(time.FixedZone("caller", 7200)).Contains(at) || !c.In(nil).Contains(at.In(time.FixedZone("input", -3600))) {
		t.Fatal("wrong evaluation location")
	}
	var zero Calendar
	if cut, ok := zero.NextBoundary(at); ok || zero.Contains(at) {
		t.Fatal(cut)
	}
}

func TestCombinedState(t *testing.T) {
	one := func(h string, loc *time.Location) Calendar {
		return calendar(t, Schedule{Weekly: []TimeWindow{{From: h, To: noon}}}, loc)
	}
	// Equal location names can have different rules.
	a := one("11:00", time.FixedZone(newYork, 0))
	b := calendar(t, Schedule{Weekly: []TimeWindow{{From: "07:30", To: "08:00"}}}, zone(t, newYork))
	both := func(at time.Time) bool { return a.Contains(at) && b.Contains(at) }
	start := stamp(t, "2026-01-01T00:00:00Z")
	want := stamp(t, "2026-03-08T11:30:00Z")
	cs := []Calendar{a, b}
	if t0, ok := NextChange(start, ChangeQuery{Calendars: cs, Through: want.Add(-1), Changed: both}); ok {
		t.Fatal(t0)
	}
	if t0, ok := NextChange(start, ChangeQuery{Calendars: cs, Through: want, Changed: both}); !ok || !t0.Equal(want) {
		t.Fatal(t0)
	}
	if t0, ok := NextChange(start, ChangeQuery{Calendars: cs, Changed: both}); !ok || !t0.Equal(want) {
		t.Fatal(t0)
	}
	if t0, ok := NextChange(start, ChangeQuery{Instants: []time.Time{want}, Changed: func(at time.Time) bool { return !at.Before(want) }}); !ok || !t0.Equal(want) {
		t.Fatal(t0)
	}
}

func TestRepeatedMidnight(t *testing.T) {
	c := calendar(t, Schedule{Exceptions: []DateException{
		{Date: "2006-10-29", Windows: []TimeWindow{{From: midnight, To: endOfDay}}},
		{Date: "2010-02-03", Windows: []TimeWindow{{From: noon, To: onePM}}},
	}}, zone(t, "America/St_Johns"))
	cuts(t, c, "2006-10-29T02:29:00Z", "2006-10-29T02:30:00Z", "2006-10-29T02:31:00Z", "2006-10-29T03:30:00Z", "2006-10-30T03:30:00Z", "2010-02-03T15:30:00Z")
}

// Compare the jumping search with minute-by-minute wall-clock evaluation at
// a date-line jump and a half-hour transition. Every cut in these fixtures
// falls on a UTC minute.
func TestBoundaryAgainstMinuteScan(t *testing.T) {
	for _, tc := range []struct{ name, zone, start, date string }{
		{"date line", apia, "2011-12-29T00:00:00Z", "2011-12-30"},
		{"half hour", lordHowe, "2024-04-05T12:00:00Z", "2024-04-07"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc := zone(t, tc.zone)
			c := calendar(t, Schedule{Weekly: []TimeWindow{{From: "00:20", To: twoFifteen}, {From: "23:10", To: endOfDay}},
				Exceptions: []DateException{{Date: tc.date, Windows: []TimeWindow{{From: "01:40", To: "03:00"}}}}}, loc)
			allowed := func(t time.Time) bool {
				local := t.In(loc)
				m := local.Hour()*minutesPerHour + local.Minute()
				if local.Format(time.DateOnly) == tc.date {
					return m >= 100 && m < 180
				}
				return m >= 20 && m < 135 || m >= 1390
			}
			start := stamp(t, tc.start)
			checkMinuteScan(t, c, start, allowed)
		})
	}
}

// Each transition in these fixtures lies on a UTC minute. TestDSTWindows
// covers historical offsets that include seconds.
func checkMinuteScan(t *testing.T, c Calendar, start time.Time, allowed func(time.Time) bool) {
	t.Helper()
	cursor, active := start, allowed(start)
	if c.Contains(start) != active {
		t.Fatalf("wrong initial membership at %s", start)
	}
	end := start.Add(3 * day)
	for at := start.Add(time.Minute); !at.After(end); at = at.Add(time.Minute) {
		want := allowed(at)
		if got := c.Contains(at); got != want {
			t.Fatalf("at %s: contains=%v want=%v", at, got, want)
		}
		if want == active {
			continue
		}
		cut, ok := c.NextBoundary(cursor)
		if !ok || !cut.Equal(at) || cut.Location() != time.UTC {
			t.Fatalf("after %s got %s, ok=%v, want %s", cursor, cut, ok, at)
		}
		if c.Contains(cut.Add(-time.Nanosecond)) != active {
			t.Fatalf("membership changed before %s", cut)
		}
		cursor, active = cut, want
	}
	if cut, ok := c.NextBoundary(cursor); ok && !cut.After(end) {
		t.Fatalf("extra cut %s after %s", cut, cursor)
	}
}

func TestZeroTimeBoundary(t *testing.T) {
	c := calendar(t, Schedule{Dates: &CalendarDates{From: "0001-01-01"}, Weekly: []TimeWindow{{From: midnight, To: endOfDay}}}, nil)
	zero := time.Time{}
	if cut, ok := c.NextBoundary(zero.Add(-1)); !ok || !cut.IsZero() {
		t.Fatal(cut, ok)
	}
}
