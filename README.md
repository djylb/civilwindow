# civilwindow

**Answer "are we open now?", "when does that change?" and "which billing month is
this?" in any time zone, with clock changes handled.**

Use it when your program has

- opening hours or access times, such as weekdays from 09:00 to 17:00 in Berlin,
  closed on holidays;
- something to switch at the next opening or closing, and needs the instant for
  a timer;
- billing or quota periods that start on a given day, such as the 31st of each
  month at 09:30.

It is not a job scheduler: it runs nothing and starts no timers, it only computes
instants. It does not read cron expressions or calendar files, and it knows no
holidays; you list them. For fixed UTC hours, a comparison of two `time.Time`
values is enough.

What it takes care of:

- A day with 23 or 25 hours. Windows are wall-clock times, so 09:00 stays 09:00.
- Minutes that occur twice when clocks go back, and those that are skipped when
  they go forward.
- Short months. A period anchored on the 31st starts on the last day of February
  and on the 31st again in March.
- Finding the next real change across adjoining windows and exceptions.

```sh
go get github.com/djylb/civilwindow
```

Requires Go 1.27 and nothing but the standard library.

## Opening hours

```go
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
```

An exception replaces its whole day; one without windows closes it.

## Billing periods

```go
r, err := civilwindow.NewRecurrence(civilwindow.Cycle{
	Unit: civilwindow.Month, Anchor: "2024-01-31 09:30",
}, nil)
if err != nil {
	panic(err)
}
p := r.At(time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
fmt.Println(p.Index, p.Start.Format(time.RFC3339), p.End.Format(time.RFC3339))
// Output: 1 2024-02-29T09:30:00Z 2024-03-31T09:30:00Z
```

## Good to know

- Write a night shift as two windows: one to `24:00`, one from `00:00` on the
  next day.
- A window without weekdays applies every day. A nil location means UTC.
- Zone rules change. For a period already in use, store its `Start`, `End` and
  `Index` and keep to them until it ends.
- Import `time/tzdata` if the program runs where no zone files are installed.
- A compiled calendar can be shared between goroutines.

See the [API reference](https://pkg.go.dev/github.com/djylb/civilwindow) for the
rest.

## License

[Apache-2.0](LICENSE)
