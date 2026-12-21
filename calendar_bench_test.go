package civilwindow

import (
	"testing"
	"time"
)

func BenchmarkCalendar(b *testing.B) {
	c := calendar(b, Schedule{Weekly: []TimeWindow{{From: "01:30", To: "01:45"}}}, zone(b, newYork))
	at := stamp(b, "2026-11-01T05:40:00Z")
	b.Run("Contains", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if !c.Contains(at) {
				b.Fatal("lost repeated-minute membership")
			}
		}
	})
	b.Run("NextBoundary", func(b *testing.B) {
		want := at.Add(5 * time.Minute)
		b.ReportAllocs()
		for b.Loop() {
			if got, ok := c.NextBoundary(at); !ok || !got.Equal(want) {
				b.Fatalf("cut=%s ok=%v", got, ok)
			}
		}
	})
}

func BenchmarkMonthBounds(b *testing.B) {
	r, err := NewRecurrence(Cycle{Unit: Month, Anchor: "2024-01-31 09:30"}, zone(b, newYork))
	if err != nil {
		b.Fatal(err)
	}
	at := stamp(b, "2026-03-04T12:00:00Z")
	b.ReportAllocs()
	for b.Loop() {
		if from, to := r.Bounds(at); from.After(at) || !to.After(at) {
			b.Fatalf("invalid period [%s,%s)", from, to)
		}
	}
}
