package civilwindow_test

import (
	"fmt"
	"time"

	"github.com/djylb/civilwindow"
)

func ExampleCompile() {
	s := civilwindow.Schedule{
		Weekly:     []civilwindow.TimeWindow{{Days: []civilwindow.Weekday{"mon"}, From: "09:00", To: "17:00"}},
		Exceptions: []civilwindow.DateException{{Date: "2024-01-01"}},
	}
	c, err := civilwindow.Compile(s, nil)
	if err != nil {
		panic(err)
	}
	t := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	next, ok := c.NextBoundary(t)
	fmt.Println(c.Contains(t), ok, next.Format(time.RFC3339))
	// Output: false true 2024-01-08T09:00:00Z
}

func ExampleRecurrence_Bounds() {
	r, err := civilwindow.NewRecurrence(civilwindow.Cycle{
		Unit: civilwindow.Month, Anchor: "2024-01-31 09:30",
	}, nil)
	if err != nil {
		panic(err)
	}
	start, end := r.Bounds(time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
	fmt.Println(start.Format(time.RFC3339), end.Format(time.RFC3339))
	// Output: 2024-02-29T09:30:00Z 2024-03-31T09:30:00Z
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
