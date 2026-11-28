package civilwindow

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Weekday is a lowercase three-letter weekday name, from "mon" to "sun".
type Weekday string

// index is the position in the week starting at Monday, or -1 when unknown.
// It takes a pointer receiver like UnmarshalText so Weekday has one receiver kind.
func (d *Weekday) index() int {
	return slices.Index([]Weekday{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, *d)
}

// UnmarshalText accepts a weekday name.
func (d *Weekday) UnmarshalText(b []byte) error {
	v := Weekday(b)
	if v.index() < 0 {
		return Errors{{"days", "unknown weekday"}}
	}
	*d = v
	return nil
}

// TimeWindow is a half-open wall-clock interval within one day.
// Empty Days selects every day. Split overnight windows at midnight.
type TimeWindow struct {
	Days []Weekday `json:"days,omitempty"`
	From string    `json:"from"`
	To   string    `json:"to"`
}

// ParseClock parses exactly HH:MM, from 00:00 through 24:00, and returns
// the offset from local midnight. A malformed value matches ErrInvalid.
func ParseClock(s string) (time.Duration, error) {
	m, ok := parseMinutes(s)
	if !ok {
		return 0, fmt.Errorf("%w: clock %q, want HH:MM from 00:00 through 24:00", ErrInvalid, s)
	}
	return time.Duration(m) * time.Minute, nil
}

func parseMinutes(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	for _, i := range [...]int{0, 1, 3, 4} {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	const decimal = 10
	h := decimal*int(s[0]-'0') + int(s[1]-'0')
	m := decimal*int(s[3]-'0') + int(s[4]-'0')
	if h > 24 || m >= 60 || h == 24 && m != 0 {
		return 0, false
	}
	return h*minutesPerHour + m, true
}

// WeekdayMask is a set of weekdays. Bit zero is Monday and bit six is
// Sunday. The empty mask in WindowBounds selects every day.
type WeekdayMask uint8

// WindowBounds is a validated TimeWindow. From and To are offsets from
// local midnight with From < To.
type WindowBounds struct {
	Days     WeekdayMask
	From, To time.Duration
}

// Bounds validates w and returns its weekday set and half-open interval.
// A malformed window returns a FieldError naming the offending field.
func (w TimeWindow) Bounds() (WindowBounds, error) {
	days, interval, reason := w.parse()
	if reason != "" {
		return WindowBounds{}, FieldError{reasonField(reason), reason}
	}
	return WindowBounds{days, time.Duration(interval.from) * time.Minute, time.Duration(interval.to) * time.Minute}, nil
}

func reasonField(reason string) string {
	field, _, _ := strings.Cut(reason, " ")
	return field
}

func (w TimeWindow) parse() (WeekdayMask, span, string) {
	from, ok := parseMinutes(w.From)
	if !ok || from == 24*minutesPerHour {
		return 0, span{}, "from must be HH:MM between 00:00 and 23:59"
	}
	to, ok := parseMinutes(w.To)
	if !ok {
		return 0, span{}, "to must be HH:MM between 00:00 and 24:00"
	}
	if from >= to {
		return 0, span{}, "to must be later than from"
	}
	var days WeekdayMask
	for _, d := range w.Days {
		i := d.index()
		if i < 0 {
			return 0, span{}, "days contains an unknown weekday"
		}
		if days&(1<<i) != 0 {
			return 0, span{}, "days contains a duplicate weekday"
		}
		days |= 1 << i
	}
	return days, span{from, to}, ""
}

// CalendarDates is an inclusive range of YYYY-MM-DD dates. Empty bounds are open.
type CalendarDates struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// DateException replaces the whole weekly plan on one date. Its windows
// must omit Days. An empty replacement closes the date.
type DateException struct {
	Date    string       `json:"date"`
	Windows []TimeWindow `json:"windows"`
}

// Schedule combines a weekly union, date bounds and date replacements.
// Date bounds apply to both weekly and replacement windows.
type Schedule struct {
	Weekly     []TimeWindow    `json:"weekly"`
	Dates      *CalendarDates  `json:"dates,omitempty"`
	Exceptions []DateException `json:"exceptions,omitempty"`
}

type span struct{ from, to int }
type plan struct {
	weekly     [7][]span
	exceptions map[int64][]span
	edges      []int64 // civil midnights at which the weekly pattern can change
	from, to   int64   // inclusive civil day numbers
}

// Calendar is an immutable compiled schedule. Its zero value is always closed.
// Copies can be queried concurrently.
type Calendar struct {
	plan *plan
	loc  *time.Location
}

func dateNumber(s string) (int64, bool) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return 0, false
	}
	return t.Unix() / daySeconds, t.Year() > 0 && t.Format(time.DateOnly) == s
}

// Compile validates the complete schedule and takes a snapshot of it.
// A nil location means UTC. On failure the calendar is closed and err is Errors.
func Compile(s Schedule, loc *time.Location) (Calendar, error) {
	p := &plan{from: math.MinInt64, to: math.MaxInt64}
	var fields Errors
	p.weekly = compileWindows(s.Weekly, "weekly", false, &fields)
	fields = append(fields, p.setRange(s.Dates)...)
	if len(s.Exceptions) > 0 {
		p.exceptions = make(map[int64][]span, len(s.Exceptions))
	}
	for i, e := range s.Exceptions {
		path := fmt.Sprintf("exceptions[%d]", i)
		n, ok := dateNumber(e.Date)
		if _, exists := p.exceptions[n]; !ok || exists {
			fields = append(fields, FieldError{path + ".date", "expected a unique YYYY-MM-DD"})
		}
		windows := compileWindows(e.Windows, path+".windows", true, &fields)
		p.exceptions[n] = windows[0]
		if p.from <= n && n <= p.to {
			p.edges = append(p.edges, n, n+1)
		}
	}
	if len(fields) > 0 {
		return Calendar{}, fields
	}
	slices.Sort(p.edges)
	p.edges = slices.Compact(p.edges)
	return Calendar{p, location(loc)}, nil
}

func (p *plan) setRange(r *CalendarDates) Errors {
	if r == nil {
		return nil
	}
	var fields Errors
	if r.From != "" {
		n, ok := dateNumber(r.From)
		if !ok {
			fields = append(fields, FieldError{"dates.from", "expected YYYY-MM-DD"})
		}
		p.from = n
		p.edges = append(p.edges, n)
	}
	if r.To != "" {
		n, ok := dateNumber(r.To)
		if !ok || n < p.from {
			fields = append(fields, FieldError{"dates.to", "expected a valid end date on or after the start"})
		}
		p.to = n
		p.edges = append(p.edges, n+1)
	}
	return fields
}

func compileWindows(ws []TimeWindow, path string, exception bool, fields *Errors) [daysPerWeek][]span {
	var week [daysPerWeek][]span
	for i, w := range ws {
		mask, interval, reason := w.parse()
		if reason != "" {
			*fields = append(*fields, FieldError{fmt.Sprintf("%s[%d]", path, i), reason})
		}
		if exception && len(w.Days) > 0 {
			*fields = append(*fields, FieldError{fmt.Sprintf("%s[%d].days", path, i), "omit weekdays on a date replacement"})
		}
		if reason != "" {
			continue
		}
		for d := range week {
			if mask == 0 || mask&(1<<d) != 0 {
				week[d] = append(week[d], interval)
			}
			if exception {
				break
			}
		}
	}
	for d, spans := range week {
		slices.SortFunc(spans, func(a, b span) int { return cmp.Compare(a.from, b.from) })
		merged := spans[:0]
		for _, s := range spans {
			n := len(merged)
			if n > 0 && s.from <= merged[n-1].to {
				merged[n-1].to = max(merged[n-1].to, s.to)
			} else {
				merged = append(merged, s)
			}
		}
		week[d] = merged
	}
	return week
}

// In evaluates the same compiled civil plan in loc. A nil location means UTC.
func (c Calendar) In(loc *time.Location) Calendar { c.loc = location(loc); return c }

func (p *plan) windows(n int64) []span {
	if n < p.from || n > p.to {
		return nil
	}
	if w, ok := p.exceptions[n]; ok {
		return w
	}
	// The epoch was a Thursday (Monday-based index 3).
	const thursday = 3
	return p.weekly[(n%daysPerWeek+daysPerWeek+thursday)%daysPerWeek]
}

// Contains reports whether at is in the schedule. Both occurrences of a
// repeated wall minute have the same membership.
func (c Calendar) Contains(at time.Time) bool {
	if c.plan == nil {
		return false
	}
	local := at.In(c.loc)
	y, m, d := local.Date()
	ws := c.plan.windows(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / daySeconds)
	minute := local.Hour()*minutesPerHour + local.Minute()
	_, found := slices.BinarySearchFunc(ws, minute, func(s span, m int) int {
		if s.to <= m {
			return -1
		}
		if s.from > m {
			return 1
		}
		return 0
	})
	return found
}
