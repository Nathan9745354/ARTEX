package server

import (
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func TestRepeatOccurrence(t *testing.T) {
	loc := scheduleLocation("beijing")
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	daily := &db.TaskSchedule{ScheduleType: "weekly", TimezoneMode: "beijing", Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, StartTime: "00:00:00"}

	// An open-ended daily plan gets a new occurrence every midnight.
	a, in, ok := repeatOccurrence(daily, at("2026-12-30 19:08"))
	if !ok || !in || !a.Equal(at("2026-12-30 00:00")) {
		t.Fatalf("evening: got %v in=%v ok=%v", a, in, ok)
	}
	b, in, ok := repeatOccurrence(daily, at("2026-12-31 00:00"))
	if !ok || !in || !b.Equal(at("2026-12-31 00:00")) {
		t.Fatalf("midnight: got %v in=%v ok=%v", b, in, ok)
	}
	if a.Equal(b) {
		t.Fatal("the next day must be a different occurrence")
	}

	// A bounded window: inside it, then after it has closed.
	night := &db.TaskSchedule{ScheduleType: "weekly", TimezoneMode: "beijing", Weekdays: []int{4}, StartTime: "22:00:00", EndTime: "02:00:00"}
	// 2026-12-31 is a Thursday.
	if s, in, ok := repeatOccurrence(night, at("2027-01-01 01:00")); !ok || !in || !s.Equal(at("2026-12-31 22:00")) {
		t.Fatalf("inside overnight window: got %v in=%v ok=%v", s, in, ok)
	}
	if s, in, ok := repeatOccurrence(night, at("2027-01-01 09:00")); !ok || in || !s.Equal(at("2026-12-31 22:00")) {
		t.Fatalf("after the window closed: got %v in=%v ok=%v", s, in, ok)
	}
	// Before the first occurrence of the week there is still last week's.
	if s, _, ok := repeatOccurrence(night, at("2026-12-31 10:00")); !ok || !s.Equal(at("2026-12-24 22:00")) {
		t.Fatalf("before this week's start: got %v ok=%v", s, ok)
	}

	// One-shot plans never repeat.
	if _, _, ok := repeatOccurrence(&db.TaskSchedule{ScheduleType: "once", RunDate: "2026-12-31", StartTime: "00:00:00"}, at("2026-12-31 05:00")); ok {
		t.Fatal("a one-shot plan must not repeat")
	}
}
