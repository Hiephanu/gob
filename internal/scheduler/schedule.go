package scheduler

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Schedule struct {
	minute map[int]bool
	hour   map[int]bool
	dom    map[int]bool
	month  map[int]bool
	dow    map[int]bool
	every  time.Duration
	desc   string
}

var dowNames = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
}

func ParseSchedule(expr string) (*Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("schedule is empty")
	}

	lower := strings.ToLower(expr)
	switch lower {
	case "@daily", "@midnight":
		expr = "0 0 * * *"
	case "@hourly":
		expr = "0 * * * *"
	case "@weekly":
		expr = "0 0 * * 0"
	case "@monthly":
		expr = "0 0 1 * *"
	case "@yearly", "@annually":
		expr = "0 0 1 1 *"
	}
	if strings.HasPrefix(lower, "@every ") {
		d, err := time.ParseDuration(strings.TrimSpace(expr[len("@every "):]))
		if err != nil {
			return nil, fmt.Errorf("invalid @every duration: %w", err)
		}
		if d <= 0 {
			return nil, fmt.Errorf("@every duration must be positive")
		}
		return &Schedule{every: d, desc: expr}, nil
	}
	if strings.HasPrefix(expr, "@") {
		return nil, fmt.Errorf("unknown schedule %q", expr)
	}

	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("invalid schedule %q: expected 5 cron fields (minute hour dom month dow)", expr)
	}

	minute, err := parseField(fields[0], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	hour, err := parseField(fields[1], 0, 23)
	if err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	dom, err := parseField(fields[2], 1, 31)
	if err != nil {
		return nil, fmt.Errorf("dom: %w", err)
	}
	month, err := parseField(fields[3], 1, 12)
	if err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	dow, err := parseField(fields[4], 0, 7)
	if err != nil {
		return nil, fmt.Errorf("dow: %w", err)
	}

	return &Schedule{minute: minute, hour: hour, dom: dom, month: month, dow: dow, desc: expr}, nil
}

func parseField(f string, min, max int) (map[int]bool, error) {
	f = strings.TrimSpace(f)
	if f == "*" {
		return nil, nil
	}
	var set map[int]bool
	add := func(v int) {
		if set == nil {
			set = make(map[int]bool)
		}
		set[v] = true
	}
	for _, part := range strings.Split(f, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty field entry")
		}
		if strings.HasPrefix(part, "*/") {
			step, err := strconv.Atoi(strings.TrimPrefix(part, "*/"))
			if err != nil || step <= 0 {
				return nil, fmt.Errorf("invalid step %q", part)
			}
			for v := min; v <= max; v += step {
				add(v)
			}
			continue
		}
		lo, hi, err := parseRange(part, min, max)
		if err != nil {
			return nil, err
		}
		for v := lo; v <= hi; v++ {
			add(v)
		}
	}
	return set, nil
}

func parseRange(part string, min, max int) (int, int, error) {
	if strings.Contains(part, "-") {
		pieces := strings.SplitN(part, "-", 2)
		lo, err := atoiField(pieces[0], min, max)
		if err != nil {
			return 0, 0, err
		}
		hi, err := atoiField(pieces[1], min, max)
		if err != nil {
			return 0, 0, err
		}
		if lo > hi {
			return 0, 0, fmt.Errorf("invalid range %q", part)
		}
		return lo, hi, nil
	}
	v, err := atoiField(part, min, max)
	if err != nil {
		return 0, 0, err
	}
	return v, v, nil
}

func atoiField(s string, min, max int) (int, error) {
	if max == 7 && min == 0 {
		if v, ok := dowNames[strings.ToUpper(strings.TrimSpace(s))]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("invalid value %q", s)
	}
	if v < min || v > max {
		return 0, fmt.Errorf("value %d out of range [%d,%d]", v, min, max)
	}
	if max == 7 && min == 0 && v == 7 {
		v = 0
	}
	return v, nil
}

func (s *Schedule) Matches(t time.Time) bool {
	if s.every != 0 {
		return false
	}
	if s.month != nil && !s.month[int(t.Month())] {
		return false
	}
	if s.minute != nil && !s.minute[t.Minute()] {
		return false
	}
	if s.hour != nil && !s.hour[t.Hour()] {
		return false
	}
	switch {
	case s.dom != nil && s.dow != nil:
		if !s.dom[t.Day()] && !s.dow[int(t.Weekday())] {
			return false
		}
	case s.dom != nil:
		if !s.dom[t.Day()] {
			return false
		}
	case s.dow != nil:
		if !s.dow[int(t.Weekday())] {
			return false
		}
	}
	return true
}

func (s *Schedule) Next(after time.Time) time.Time {
	if s.every != 0 {
		return after.Add(s.every)
	}
	t := after.Truncate(time.Minute).Add(time.Minute)
	limit := after.AddDate(5, 0, 0)
	for t.Before(limit) {
		if s.Matches(t) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}
}

func (s *Schedule) String() string {
	return s.desc
}
