# civilwindow

Evaluate opening hours and billing periods in a chosen time zone. The package uses only the Go standard library.

```go
package main

import (
    "fmt"
    "time"

    "github.com/djylb/civilwindow"
)

func main() {
    plan, err := civilwindow.Compile(civilwindow.Schedule{
        Weekly: []civilwindow.TimeWindow{
            {Days: []civilwindow.Weekday{"mon", "fri"}, From: "09:00", To: "17:00"},
        },
        Exceptions: []civilwindow.DateException{{Date: "2024-01-01"}},
    }, time.UTC)
    if err != nil {
        panic(err)
    }
    at := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
    next, ok := plan.NextBoundary(at)
    fmt.Println(plan.Contains(at), ok, next.Format(time.RFC3339))
    // false true 2024-01-05T09:00:00Z
}
```

## Schedules

`Compile` takes a snapshot. Queries run synchronously. Readers can share a compiled calendar across goroutines, and the caller can edit the original schedule after compilation. A zero calendar is closed. A nil location selects UTC. Pass a location from `time.LoadLocation`, `time.LoadLocationFromTZData`, or `time.FixedZone` to choose the rules. Applications on systems without zone files can import `time/tzdata`. Use `Calendar.In` to evaluate the same plan in another zone.

Windows form a union. Times use exactly `HH:MM`, start inclusive and end exclusive. An empty weekday list applies every day. Use two windows for an overnight shift, ending the first at `24:00` and starting the second at `00:00` on the following weekday. Optional inclusive date bounds apply to the entire schedule. Each exception replaces one civil day, and an empty replacement closes it.

Both occurrences of a repeated wall minute share membership. Skipped minutes have no corresponding instant. `NextBoundary` returns the first actual change strictly after the query, in UTC, with a boolean indicating whether a change exists. `NextCandidate` also visits potential cuts such as offset changes, for callers that merge several cut sources cheaply. `NextChange(at, ChangeQuery{...})` searches several calendars and explicit instants using a caller-supplied `Changed` predicate for a combined state. Set `ChangeQuery.Through` as a search horizon for custom future time-zone rules.

`ParseClock` parses one `HH:MM` value into its offset from midnight. `TimeWindow.Bounds` validates a single window and returns its weekday set and interval as `time.Duration` offsets.

## Periods

`NewRecurrence(Cycle{Unit: Month, Anchor: "2024-01-31 09:30"}, loc)` defines a monthly period. `At(t)` returns the `Period` with `Start <= t < End`, in UTC, and its `Index`, counted from the anchor. Each short month clamps the original day to its last day. March returns to the January anchor day. A skipped anchor resolves to the transition, and a repeated anchor uses its first occurrence.

A zero recurrence represents UTC days. Cycles support `Day`, `Week` and `Month`. The default step is one. An explicit local anchor is required for larger steps. Default anchors are midnight on January 1, 1970 for days and months, and Monday, January 5 for weeks. Periods extend in both directions from the anchor, with negative indexes before it. When a zone skips every civil date of a period, that period and its index do not exist.

Time-zone rules change, and new rules can move a boundary that has not passed yet. To keep a period that is already in use, store its `Start`, `End` and `Index` and use the stored values until `End`. The index of a period depends only on the cycle, so it still identifies the period under the new rules. `Cycle` has JSON tags for storing it with the zone name.

`ResolveMinute`, `CivilDay` and `AddDays` use the same transition rules for individual minutes and date boundaries. `MinuteLayout` is the anchor layout, `YYYY-MM-DD HH:MM`.

Every configuration error matches `errors.Is(err, civilwindow.ErrInvalid)`. `Compile` and `NewRecurrence` return `civilwindow.Errors`, available via `errors.AsType[civilwindow.Errors](err)`; each `FieldError` gives a field path and a diagnostic message.
