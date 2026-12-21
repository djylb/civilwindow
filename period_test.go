package civilwindow

import (
	"errors"
	"math"
	"testing"
	"time"
)

const utcName = "UTC"
const anchorField = "anchor"

func TestPeriods(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		cycle                Cycle
		zone, at, start, end string
	}{
		{"default", Cycle{}, utcName, "2024-02-29T23:59:59Z", "2024-02-29T00:00:00Z", "2024-03-01T00:00:00Z"},
		{"Monday", Cycle{Unit: Week}, utcName, "2026-03-01T21:00:00Z", "2026-02-23T00:00:00Z", "2026-03-02T00:00:00Z"},
		{"before anchor", Cycle{Week, "2026-03-11 09:30", 2}, utcName, "2026-03-11T09:29:00Z", "2026-02-25T09:30:00Z", "2026-03-11T09:30:00Z"},
		{"leap February", Cycle{Month, "2024-01-31 09:30", 1}, utcName, "2024-03-04T10:00:00Z", "2024-02-29T09:30:00Z", "2024-03-31T09:30:00Z"},
		{"two months", Cycle{Month, "2025-10-31 11:20", 2}, utcName, "2026-03-01T01:00:00Z", "2026-02-28T11:20:00Z", "2026-04-30T11:20:00Z"},
		{"gap", Cycle{Day, "2026-03-07 02:30", 1}, newYork, "2026-03-08T07:00:00Z", "2026-03-08T07:00:00Z", "2026-03-09T06:30:00Z"},
		{"fold", Cycle{Day, "2026-10-31 01:30", 1}, newYork, "2026-11-01T06:15:00Z", "2026-11-01T05:30:00Z", "2026-11-02T06:30:00Z"},
		{"skipped date", Cycle{}, apia, "2011-12-30T10:00:00Z", "2011-12-30T10:00:00Z", "2011-12-31T10:00:00Z"},
		{"missing midnight", Cycle{}, "America/Sao_Paulo", "2018-11-04T07:00:00Z", "2018-11-04T03:00:00Z", "2018-11-05T02:00:00Z"},
		{"first year", Cycle{Day, "0001-01-01 00:00", 2}, utcName, "0001-01-02T03:00:00Z", "0001-01-01T00:00:00Z", "0001-01-03T00:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc := zone(t, tc.zone)
			r, err := NewRecurrence(tc.cycle, loc)
			if err != nil {
				t.Fatal(err)
			}
			a, b := r.Bounds(stamp(t, tc.at))
			if !a.Equal(stamp(t, tc.start)) || !b.Equal(stamp(t, tc.end)) {
				t.Fatalf("[%s, %s)", a, b)
			}
			_, prev := r.Bounds(a.Add(-time.Nanosecond))
			next, _ := r.Bounds(b)
			if !prev.Equal(a) || !next.Equal(b) {
				t.Fatalf("nonadjacent %s %s", prev, next)
			}
		})
	}
}

func TestLargeCycle(t *testing.T) {
	for _, unit := range []Unit{Day, Week, Month} {
		r, err := NewRecurrence(Cycle{unit, "1970-01-01 00:00", math.MaxUint32}, nil)
		if err != nil {
			t.Fatal(err)
		}
		epoch := time.Unix(0, 0)
		a, b := r.Bounds(epoch)
		if !a.Equal(epoch) {
			t.Fatal(a)
		}
		switch unit {
		case Day, Week:
			days := int64(math.MaxUint32)
			if unit == Week {
				days *= 7
			}
			if b.Unix() != days*daySeconds {
				t.Fatal(b)
			}
		case Month:
			if months := (int64(b.Year())-1970)*12 + int64(b.Month()-1); months != math.MaxUint32 {
				t.Fatal(b)
			}
		}
	}
}

func TestPeriodValidation(t *testing.T) {
	for _, tc := range []struct {
		c    Cycle
		path string
	}{
		{Cycle{Unit: "year"}, "unit"}, {Cycle{Every: 2}, anchorField},
		{Cycle{Anchor: "0000-01-01 00:00"}, anchorField}, {Cycle{Anchor: "2023-02-29 00:00"}, anchorField},
		{Cycle{Anchor: "2024-02-29 9:00"}, anchorField},
	} {
		_, err := NewRecurrence(tc.c, nil)
		fields, ok := errors.AsType[Errors](err)
		if !ok || fields[0].Path != tc.path {
			t.Fatalf("%+v: %v", tc.c, err)
		}
	}
	var zero Recurrence
	r, err := NewRecurrence(Cycle{}, nil)
	if err != nil || !r.WallAnchor().Equal(zero.WallAnchor()) {
		t.Fatal(r, err)
	}
	a, b := zero.Bounds(time.Time{})
	if !a.IsZero() || !b.Equal(a.Add(day)) {
		t.Fatal(a, b)
	}
}

func TestCivilDay(t *testing.T) {
	loc := zone(t, "America/Sao_Paulo")
	a := CivilDay(2018, time.November, 4, loc)
	b := AddDays(a, 1)
	if a.Hour() != 1 || b.Hour() != 0 || b.Sub(a) != 23*time.Hour {
		t.Fatal(a, b)
	}
	ny := zone(t, newYork)
	wall := stamp(t, "2041-01-01T12:00:59Z")
	if got := ResolveMinute(wall, ny); !got.Equal(stamp(t, "2041-01-01T17:00:00Z")) {
		t.Fatal(got)
	}
	// A fixed location may use an offset outside the IANA range.
	fixed := time.FixedZone("custom", int(3*daySeconds))
	if got := ResolveMinute(wall, fixed); got.Hour() != 12 || got.Day() != 1 || got.Second() != 0 {
		t.Fatal(got)
	}
}

func TestAddDaysBeyondInt32DayField(t *testing.T) {
	start := time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC)
	want := start.Unix() + int64(math.MaxInt32)*daySeconds
	if got := AddDays(start, math.MaxInt32); got.Unix() != want {
		t.Fatalf("got %s (Unix %d), want Unix %d", got, got.Unix(), want)
	}
}
