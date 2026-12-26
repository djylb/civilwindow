// Package civilwindow evaluates recurring windows and periods in civil time.
//
// Compile turns a Schedule, such as opening hours, into a Calendar that tells
// whether an instant is inside and when that changes next. NewRecurrence
// describes periods of days, weeks or months counted from an anchor, such as
// billing months.
//
// # Clock changes
//
// Windows are wall-clock times. When clocks go back, both occurrences of a
// repeated minute are in the same windows; when they go forward, the skipped
// minutes do not exist and a window that starts in them starts at the
// transition. A period's anchor resolves as ResolveMinute does.
//
// Time-zone rules change, and new rules can move a boundary that has not
// passed yet. To keep a period that is already in use, store its Start, End
// and Index and use them until End.
//
// Pass a location from time.LoadLocation. Programs for systems without zone
// files can import time/tzdata.
package civilwindow

import (
	"errors"
	"strings"
	"time"
)

// ErrInvalid reports an invalid configuration value. FieldError and Errors
// match it with errors.Is.
var ErrInvalid = errors.New("civilwindow: invalid configuration")

// FieldError describes one invalid configuration field. Path uses dotted
// field names and zero-based array subscripts.
type FieldError struct {
	Path    string
	Message string
}

func (f FieldError) Error() string { return "civilwindow: " + f.Path + ": " + f.Message }

// Is reports whether target is ErrInvalid.
func (FieldError) Is(target error) bool { return target == ErrInvalid }

// Errors contains the field errors in configuration order.
type Errors []FieldError

func (e Errors) Error() string {
	var s strings.Builder
	s.WriteString("civilwindow: ")
	for i, f := range e {
		if i != 0 {
			s.WriteString("; ")
		}
		s.WriteString(f.Path)
		s.WriteString(": ")
		s.WriteString(f.Message)
	}
	return s.String()
}

// Is reports whether target is ErrInvalid.
func (Errors) Is(target error) bool { return target == ErrInvalid }

func location(loc *time.Location) *time.Location {
	if loc == nil {
		return time.UTC
	}
	return loc
}

// Some POSIX extension rules yield a synthetic end of year before the
// last day of a leap year. The next lookup must advance into January.
func nextZoneBound(at time.Time) time.Time {
	_, end := at.ZoneBounds()
	if !end.IsZero() && !end.After(at) {
		return at.UTC().Truncate(day).Add(day)
	}
	return end
}

const (
	day            = 24 * time.Hour
	daySeconds     = int64(day / time.Second)
	minutesPerHour = int(time.Hour / time.Minute)
	daysPerWeek    = 7
	monthsPerYear  = 12
	zoneEnvelope   = 2 * day // Covers IANA UTC offsets and international date-line jumps.
)

// ResolveMinute interprets the date, hour and minute of wall in loc (nil
// means UTC). A fold selects the first occurrence. A gap selects the instant
// of the transition. Seconds and nanoseconds are discarded.
func ResolveMinute(wall time.Time, loc *time.Location) time.Time {
	loc = location(loc)
	y, m, d := wall.Date()
	wall = time.Date(y, m, d, wall.Hour(), wall.Minute(), 0, 0, time.UTC)
	// A fixed location has no transitions and may have a caller-defined offset.
	probe := wall.In(loc)
	start, end := probe.ZoneBounds()
	if start.IsZero() && end.IsZero() {
		_, offset := probe.Zone()
		return time.Unix(wall.Unix()-int64(offset), 0).In(loc)
	}
	// All IANA offsets and date-line jumps lie within two days of wall.
	for at := wall.Add(-zoneEnvelope).In(loc); ; {
		_, offset := at.Zone()
		cut := wall.Add(-time.Duration(offset) * time.Second)
		if cut.Before(at) {
			return at
		}
		transition := nextZoneBound(at)
		if transition.IsZero() || cut.Before(transition) {
			return cut.In(loc)
		}
		at = transition.In(loc)
	}
}

// CivilDay returns the first instant of the civil date, normalizing month
// and day like time.Date. A skipped date resolves to the following date.
func CivilDay(year int, month time.Month, date int, loc *time.Location) time.Time {
	return ResolveMinute(time.Date(year, month, date, 0, 0, 0, 0, time.UTC), loc)
}

// AddDays returns the first instant of the local date days away from t's
// date, in t's location.
func AddDays(t time.Time, days int) time.Time {
	y, m, d := t.Date()
	wall := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	wall = time.Unix(wall.Unix()+int64(days)*daySeconds, 0).UTC()
	return ResolveMinute(wall, t.Location())
}
