package civilwindow

import (
	"slices"
	"time"
)

// instant distinguishes the first representable civil date from no result.
type instant struct {
	t  time.Time
	ok bool
}

func (i *instant) include(t time.Time) {
	if !i.ok || t.Before(i.t) {
		*i = instant{t.UTC(), true}
	}
}

func (c Calendar) nextDate(at time.Time) instant {
	var next instant
	if c.plan == nil || len(c.plan.edges) == 0 {
		return next
	}
	local := at.In(c.loc)
	y, m, d := local.Date()
	n := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / daySeconds
	i, _ := slices.BinarySearch(c.plan.edges, n+1)
	if i < len(c.plan.edges) {
		t := ResolveMinute(time.Unix(c.plan.edges[i]*daySeconds, 0).UTC(), c.loc)
		if !t.After(at) {
			// A backwards jump crossed midnight. The first occurrence of
			// tomorrow has passed; project its second occurrence in this segment.
			_, offset := local.Zone()
			t = time.Unix(c.plan.edges[i]*daySeconds-int64(offset), 0)
		}
		next.include(t)
	}
	return next
}

// NextCandidate returns the earliest possible change strictly after at.
// Adjacent days and offset transitions can yield candidates with unchanged
// membership. Use NextBoundary to find an actual change.
func (c Calendar) NextCandidate(at time.Time) (time.Time, bool) {
	if c.plan == nil {
		return time.Time{}, false
	}
	local := at.In(c.loc)
	_, offset := local.Zone()
	n := floorDiv(at.Unix()+int64(offset), daySeconds)
	next := c.nextDate(at)
	// Weekly cuts recur within seven local days. Work within the current
	// offset segment so repeated cuts are visited again after a fold.
	for i := range int64(daysPerWeek + 1) {
		midnight := (n+i)*daySeconds - int64(offset)
		if next.ok && time.Unix(midnight, 0).After(next.t) {
			break
		}
		for _, s := range c.plan.windows(n + i) {
			for _, m := range [...]int{s.from, s.to} {
				cut := time.Unix(midnight+int64(m)*60, 0)
				if cut.After(at) {
					next.include(cut)
				}
			}
		}
	}
	if end := nextZoneBound(local); !end.IsZero() {
		// Even after the last date edge a nearby backwards transition can
		// re-enter yesterday's exception or date range.
		if next.ok || len(c.plan.edges) > 0 && !end.After(at.Add(zoneEnvelope)) {
			next.include(end)
		}
	}
	return next.t, next.ok
}

// NextBoundary returns the first UTC instant after the query where
// membership changes. ok is false for a calendar with no future changes.
func (c Calendar) NextBoundary(at time.Time) (time.Time, bool) {
	active := c.Contains(at)
	return nextChange([]Calendar{c}, nil, at, instant{}, func(t time.Time) bool { return c.Contains(t) != active })
}

// ChangeQuery describes a combined state for NextChange.
type ChangeQuery struct {
	// Calendars and Instants are the inputs the state depends on: membership
	// in each calendar and whether each instant has been crossed.
	Calendars []Calendar
	Instants  []time.Time
	// Through ends the search inclusively. The horizon makes the search
	// finite even for calendars in different locations with indefinitely
	// recurring zone rules. Zero scans all dated events; for mixed zones it
	// also scans a Gregorian cycle after the last event (at least through 2500
	// for historical IANA transitions). Set it for custom future zone rules.
	Through time.Time
	// Changed reports whether the state at an instant differs from its
	// value at the start of the search. It is required.
	Changed func(time.Time) bool
}

// NextChange finds the first change of the combined state q describes in
// (at, q.Through]. ok is false when no change exists in that range.
func NextChange(at time.Time, q ChangeQuery) (time.Time, bool) {
	return nextChange(q.Calendars, q.Instants, at, instant{q.Through, !q.Through.IsZero()}, q.Changed)
}

func mixedLocations(calendars []Calendar) bool {
	var first *time.Location
	for _, c := range calendars {
		if c.plan == nil {
			continue
		}
		if first != nil && c.loc != first {
			return true
		}
		first = c.loc
	}
	return false
}

func recurringHorizon(calendars []Calendar, instants []time.Time, at time.Time) time.Time {
	// IANA data includes projected one-off rules well beyond the Unix
	// 32-bit epoch. After the explicit rules, POSIX rules repeat every
	// 400 Gregorian years. Custom rules can use an explicit horizon.
	const gregorianYears = 400
	last := later(at, time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC))
	for _, t := range instants {
		last = later(last, t)
	}
	for _, c := range calendars {
		if c.plan != nil && len(c.plan.edges) > 0 {
			n := c.plan.edges[len(c.plan.edges)-1]
			last = later(last, time.Unix(n*daySeconds, 0).UTC().Add(zoneEnvelope))
		}
	}
	return last.UTC().AddDate(gregorianYears, 0, 0)
}

func specialCuts(cs []Calendar, instants []time.Time, at time.Time, limit instant) (instant, instant) {
	date := limit
	for _, t := range instants {
		if t.After(at) {
			date.include(t)
		}
	}
	var transition instant
	for _, c := range cs {
		if c.plan == nil {
			continue
		}
		if e := c.nextDate(at); e.ok {
			date.include(e.t)
		}
		if t := nextZoneBound(at.In(c.loc)); !t.IsZero() {
			transition.include(t)
		}
	}
	return date, transition
}

func scanSegment(cs []Calendar, at, end time.Time, changed func(time.Time) bool) instant {
	for at.Before(end) {
		next := instant{end, true}
		for _, c := range cs {
			if t, ok := c.NextCandidate(at); ok {
				next.include(t)
			}
		}
		if changed(next.t) {
			return next
		}
		at = next.t
	}
	return instant{}
}

func nextChange(calendars []Calendar, instants []time.Time, at time.Time, limit instant, changed func(time.Time) bool) (time.Time, bool) {
	mixed := mixedLocations(calendars)
	if mixed && !limit.ok {
		limit = instant{recurringHorizon(calendars, instants, at), true}
	}
	for !limit.ok || at.Before(limit.t) {
		special, transition := specialCuts(calendars, instants, at, limit)
		// A full week at fixed offsets explores every weekly membership
		// combination. Once covered, jump to the next dated event, or to
		// the next offset change if locations can move relative to each other.
		week := at.Add(daysPerWeek * day)
		stop := instant{week, true}
		if special.ok {
			stop.include(special.t)
		}
		if transition.ok {
			stop.include(transition.t)
		}
		if cut := scanSegment(calendars, at, stop.t, changed); cut.ok {
			return cut.t.UTC(), true
		}
		at = stop.t
		if at.Before(week) {
			continue
		}
		if transition.ok && (mixed || transition.t.Equal(week)) {
			special.include(transition.t)
		}
		if !special.ok {
			break
		}
		if changed(special.t) {
			return special.t.UTC(), true
		}
		at = special.t
	}
	return time.Time{}, false
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
