package civilwindow_test

import (
	"fmt"
	"time"

	"github.com/djylb/civilwindow"
)

// A shop in Berlin, closed on Easter Monday. The clocks change on the Sunday
// before.
func ExampleCompile() {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	hours, err := civilwindow.Compile(civilwindow.Schedule{
		Weekly: []civilwindow.TimeWindow{
			{Days: []civilwindow.Weekday{"mon", "tue", "wed", "thu", "fri"}, From: "09:00", To: "17:00"},
		},
		Exceptions: []civilwindow.DateException{{Date: "2024-04-01"}},
	}, berlin)
	if err != nil {
		panic(err)
	}
	friday := time.Date(2024, 3, 29, 18, 0, 0, 0, berlin)
	next, ok := hours.NextBoundary(friday)
	fmt.Println(hours.Contains(friday), ok, next.In(berlin))
	// Output: false true 2024-04-02 09:00:00 +0200 CEST
}

func ExampleRecurrence_At() {
	r, err := civilwindow.NewRecurrence(civilwindow.Cycle{
		Unit: civilwindow.Month, Anchor: "2024-01-31 09:30",
	}, nil)
	if err != nil {
		panic(err)
	}
	p := r.At(time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
	fmt.Println(p.Index, p.Start.Format(time.RFC3339), p.End.Format(time.RFC3339))
	// Output: 1 2024-02-29T09:30:00Z 2024-03-31T09:30:00Z
}

func ExampleNextChange() {
	open, err := civilwindow.Compile(civilwindow.Schedule{
		Weekly: []civilwindow.TimeWindow{{From: "09:00", To: "17:00"}},
	}, nil)
	if err != nil {
		panic(err)
	}
	start := time.Date(2024, 1, 1, 8, 0, 0, 0, time.UTC)
	deadline := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	// The state is "open and before the deadline".
	state := func(t time.Time) bool { return open.Contains(t) && t.Before(deadline) }
	initial := state(start)
	next, ok := civilwindow.NextChange(start, civilwindow.ChangeQuery{
		Calendars: []civilwindow.Calendar{open},
		Instants:  []time.Time{deadline},
		Changed:   func(t time.Time) bool { return state(t) != initial },
	})
	fmt.Println(ok, next.Format(time.RFC3339))
	// Output: true 2024-01-01T09:00:00Z
}
