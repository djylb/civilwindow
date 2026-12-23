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
		index                int64
	}{
		{"default", Cycle{}, utcName, "2024-02-29T23:59:59Z", "2024-02-29T00:00:00Z", "2024-03-01T00:00:00Z", 19782},
		{"Monday", Cycle{Unit: Week}, utcName, "2026-03-01T21:00:00Z", "2026-02-23T00:00:00Z", "2026-03-02T00:00:00Z", 2929},
		{"before anchor", Cycle{Week, "2026-03-11 09:30", 2}, utcName, "2026-03-11T09:29:00Z", "2026-02-25T09:30:00Z", "2026-03-11T09:30:00Z", -1},
		{"leap February", Cycle{Month, "2024-01-31 09:30", 1}, utcName, "2024-03-04T10:00:00Z", "2024-02-29T09:30:00Z", "2024-03-31T09:30:00Z", 1},
		{"two months", Cycle{Month, "2025-10-31 11:20", 2}, utcName, "2026-03-01T01:00:00Z", "2026-02-28T11:20:00Z", "2026-04-30T11:20:00Z", 2},
		{"gap", Cycle{Day, "2026-03-07 02:30", 1}, newYork, "2026-03-08T07:00:00Z", "2026-03-08T07:00:00Z", "2026-03-09T06:30:00Z", 1},
		{"fold", Cycle{Day, "2026-10-31 01:30", 1}, newYork, "2026-11-01T06:15:00Z", "2026-11-01T05:30:00Z", "2026-11-02T06:30:00Z", 1},
		{"half-hour gap", Cycle{Day, "2026-10-03 02:15", 1}, "Australia/Lord_Howe", "2026-10-03T20:00:00Z", "2026-10-03T15:30:00Z", "2026-10-04T15:15:00Z", 1},
		{"half-hour fold", Cycle{Day, "2026-04-04 01:45", 1}, "Australia/Lord_Howe", "2026-04-04T15:15:00Z", "2026-04-04T14:45:00Z", "2026-04-05T15:15:00Z", 1},
		{"skipped date", Cycle{}, apia, "2011-12-30T10:00:00Z", "2011-12-30T10:00:00Z", "2011-12-31T10:00:00Z", 15339},
		{"missing midnight", Cycle{}, "America/Sao_Paulo", "2018-11-04T07:00:00Z", "2018-11-04T03:00:00Z", "2018-11-05T02:00:00Z", 17839},
		{"first year", Cycle{Day, "0001-01-01 00:00", 2}, utcName, "0001-01-02T03:00:00Z", "0001-01-01T00:00:00Z", "0001-01-03T00:00:00Z", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc := zone(t, tc.zone)
			r, err := NewRecurrence(tc.cycle, loc)
			if err != nil {
				t.Fatal(err)
			}
			p := r.At(stamp(t, tc.at))
			if !p.Start.Equal(stamp(t, tc.start)) || !p.End.Equal(stamp(t, tc.end)) || p.Index != tc.index {
				t.Fatalf("%+v", p)
			}
			prev, next := r.At(p.Start.Add(-time.Nanosecond)), r.At(p.End)
			if !prev.End.Equal(p.Start) || !next.Start.Equal(p.End) || prev.Index >= p.Index || next.Index <= p.Index {
				t.Fatalf("nonadjacent %+v %+v", prev, next)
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
		p := r.At(epoch)
		b := p.End
		if !p.Start.Equal(epoch) || p.Index != 0 {
			t.Fatal(p)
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

// A skipped date removes its index, and new zone rules keep the others.
func TestPeriodIndex(t *testing.T) {
	r, err := NewRecurrence(Cycle{Day, "2011-12-29 00:00", 1}, zone(t, apia))
	if err != nil {
		t.Fatal(err)
	}
	first := r.At(stamp(t, "2011-12-29T10:00:00Z"))
	second := r.At(first.End)
	if first.Index != 0 || second.Index != 2 {
		t.Fatal(first, second)
	}
	at := stamp(t, "2026-05-20T12:00:00Z")
	cycle := Cycle{Month, "2024-01-31 00:00", 1}
	var periods [2]Period
	for i, offset := range []int{3600, 7200} {
		if r, err = NewRecurrence(cycle, time.FixedZone("zone", offset)); err != nil {
			t.Fatal(err)
		}
		periods[i] = r.At(at)
	}
	if periods[0].Index != 27 || periods[1].Index != 27 || !periods[0].Start.Equal(periods[1].Start.Add(time.Hour)) {
		t.Fatal(periods)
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
	if p := zero.At(time.Time{}); !p.Start.IsZero() || !p.End.Equal(p.Start.Add(day)) {
		t.Fatal(p)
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
