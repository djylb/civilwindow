package civilwindow

import "time"

// Unit is a civil calendar unit.
type Unit string

// Supported units of recurrence.
const (
	Day   Unit = "day"
	Week  Unit = "week"
	Month Unit = "month"
)

// MinuteLayout is the layout for a local date and minute.
const MinuteLayout = "2006-01-02 15:04"

// Cycle describes an anchored period. Empty Unit means Day and zero Every
// means one. Multi-unit periods require an explicit Anchor in MinuteLayout.
type Cycle struct {
	Unit   Unit   `json:"unit,omitempty"`
	Anchor string `json:"anchor,omitempty"`
	Every  uint32 `json:"every,omitempty"`
}

// Period is one half-open interval [Start, End) of a Recurrence, in UTC.
type Period struct {
	Start, End time.Time
	// Index counts periods from the anchor: the period that starts at the
	// anchor is 0, earlier ones are negative. It depends on the cycle, not on
	// the zone's rules, so it identifies a period across zone data updates.
	// A period whose civil dates were all skipped by the zone does not exist,
	// and neither does its index.
	Index int64
}

// Recurrence is immutable. Its zero value describes UTC calendar days.
type Recurrence struct {
	anchor time.Time
	loc    *time.Location
	unit   Unit
	every  uint32
}

// NewRecurrence validates the cycle and resolves its defaults. A nil location
// means UTC. The default anchor is midnight on January 1, 1970 (January 5,
// a Monday, for weeks).
func NewRecurrence(c Cycle, loc *time.Location) (Recurrence, error) {
	var fields Errors
	switch c.Unit {
	case "", Day, Week, Month:
	default:
		fields = append(fields, FieldError{"unit", "expected day, week or month"})
	}
	anchor := time.Unix(0, 0).UTC()
	if c.Unit == Week {
		anchor = time.Date(1970, time.January, 5, 0, 0, 0, 0, time.UTC)
	}
	if c.Anchor != "" {
		a, err := time.Parse(MinuteLayout, c.Anchor)
		if err != nil || a.Year() < 1 || a.Format(MinuteLayout) != c.Anchor {
			fields = append(fields, FieldError{"anchor", "expected YYYY-MM-DD HH:MM"})
		} else {
			anchor = a
		}
	} else if c.Every > 1 {
		fields = append(fields, FieldError{"anchor", "required for a multi-unit cycle"})
	}
	if len(fields) > 0 {
		return Recurrence{}, fields
	}
	return Recurrence{unit: c.Unit, every: c.Every, anchor: anchor, loc: location(loc)}, nil
}

// WallAnchor returns the anchor's civil fields in UTC, before zone resolution.
func (r Recurrence) WallAnchor() time.Time {
	if r.loc == nil {
		return time.Unix(0, 0).UTC()
	}
	return r.anchor
}

// At returns the period containing t. The End of a period is the Start of
// the next one. Months clamp the original anchor day independently in each
// month.
func (r Recurrence) At(t time.Time) Period {
	a := r.WallAnchor()
	local := t.In(location(r.loc))
	y, m, d := local.Date()
	every := int64(max(r.every, 1))
	var index int64
	var wall func(int64) time.Time
	if r.unit == Month {
		index = floorDiv((int64(y)-int64(a.Year()))*monthsPerYear+int64(m-a.Month()), every)
		wall = func(i int64) time.Time {
			months := int64(a.Month()-1) + i*every
			year := int64(a.Year()) + floorDiv(months, monthsPerYear)
			month := time.Month((months%monthsPerYear+monthsPerYear)%monthsPerYear + 1)
			last := time.Date(int(year), month+1, 0, a.Hour(), a.Minute(), 0, 0, time.UTC)
			return last.AddDate(0, 0, min(a.Day(), last.Day())-last.Day())
		}
	} else {
		if r.unit == Week {
			every *= daysPerWeek
		}
		date := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		base := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
		index = floorDiv(date.Unix()/daySeconds-base.Unix()/daySeconds, every)
		wall = func(i int64) time.Time { return time.Unix(a.Unix()+i*every*daySeconds, 0).UTC() }
	}
	boundary := func(i int64) time.Time { return ResolveMinute(wall(i), r.loc).UTC() }
	start := boundary(index)
	for start.After(t) {
		index--
		start = boundary(index)
	}
	for {
		end := boundary(index + 1)
		if end.After(t) {
			return Period{Start: start, End: end, Index: index}
		}
		start = end
		index++
	}
}

func floorDiv(n, step int64) int64 {
	q := n / step
	if n%step < 0 {
		q--
	}
	return q
}
