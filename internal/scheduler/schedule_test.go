package scheduler

import (
	"testing"
	"time"
)

func TestParseScheduleDaily(t *testing.T) {
	s, err := ParseSchedule("0 9 * * *")
	if err != nil {
		t.Fatal(err)
	}
	next := s.Next(time.Date(2026, 8, 13, 8, 0, 0, 0, time.Local))
	want := time.Date(2026, 8, 13, 9, 0, 0, 0, time.Local)
	if !next.Equal(want) {
		t.Errorf("got %v, want %v", next, want)
	}
	next = s.Next(time.Date(2026, 8, 13, 9, 30, 0, 0, time.Local))
	want = time.Date(2026, 8, 14, 9, 0, 0, 0, time.Local)
	if !next.Equal(want) {
		t.Errorf("got %v, want %v", next, want)
	}
}

func TestParseScheduleWeekdays(t *testing.T) {
	s, err := ParseSchedule("0 8 * * mon-fri")
	if err != nil {
		t.Fatal(err)
	}
	next := s.Next(time.Date(2026, 8, 15, 0, 0, 0, 0, time.Local)) // saturday
	want := time.Date(2026, 8, 17, 8, 0, 0, 0, time.Local)         // monday
	if !next.Equal(want) {
		t.Errorf("got %v, want %v", next, want)
	}
}

func TestParseScheduleEvery(t *testing.T) {
	s, err := ParseSchedule("@every 5m")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 8, 13, 10, 0, 0, 0, time.Local)
	if got := s.Next(base); !got.Equal(base.Add(5 * time.Minute)) {
		t.Errorf("got %v, want %v", got, base.Add(5*time.Minute))
	}
}

func TestParseScheduleEveryMinute(t *testing.T) {
	s, err := ParseSchedule("* * * * *")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Matches(time.Date(2026, 8, 13, 10, 42, 0, 0, time.Local)) {
		t.Error("expected match")
	}
}

func TestParseScheduleInvalid(t *testing.T) {
	if _, err := ParseSchedule("61 * * * *"); err == nil {
		t.Error("expected error for minute 61")
	}
	if _, err := ParseSchedule("bad expr here"); err == nil {
		t.Error("expected error for bad fields")
	}
}
