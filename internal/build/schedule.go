package build

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// A pipeline's schedule: times it builds by itself, on a repository whose
// owner has turned scheduled builds on. Each entry is one of
//
//	hourly
//	daily 03:00
//	weekly mon 03:00
//
// by the gateway's clock.

// MaxSchedule is how many times a pipeline can list.
const MaxSchedule = 5

var weekdays = map[string]time.Weekday{"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday,
	"wed": time.Wednesday, "thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday}

type when struct {
	every        string // hourly, daily or weekly
	day          time.Weekday
	hour, minute int
}

const scheduleHelp = "write hourly, daily 03:00, or weekly mon 03:00"

func parseWhen(s string) (when, error) {
	f := strings.Fields(s)
	bad := fmt.Errorf("schedule: %q: %s", s, scheduleHelp)
	if len(f) == 0 {
		return when{}, bad
	}
	w := when{every: f[0]}
	switch {
	case f[0] == "hourly" && len(f) == 1:
		return w, nil
	case f[0] == "daily" && len(f) == 2:
	case f[0] == "weekly" && len(f) == 3:
		d, ok := weekdays[f[1]]
		if !ok {
			return when{}, bad
		}
		w.day = d
	default:
		return when{}, bad
	}
	h, m, ok := strings.Cut(f[len(f)-1], ":")
	var err1, err2 error
	w.hour, err1 = strconv.Atoi(h)
	w.minute, err2 = strconv.Atoi(m)
	if !ok || len(h) != 2 || len(m) != 2 || err1 != nil || err2 != nil || w.hour < 0 || w.hour > 23 || w.minute < 0 || w.minute > 59 {
		return when{}, bad
	}
	return w, nil
}

// last is the latest time w names that isn't after now.
func (w when) last(now time.Time) time.Time {
	y, mo, d := now.Date()
	if w.every == "hourly" {
		return time.Date(y, mo, d, now.Hour(), 0, 0, 0, now.Location())
	}
	t := time.Date(y, mo, d, w.hour, w.minute, 0, 0, now.Location())
	if t.After(now) {
		t = t.AddDate(0, 0, -1)
	}
	for w.every == "weekly" && t.Weekday() != w.day {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func checkSchedule(list []string) error {
	if len(list) > MaxSchedule {
		return fmt.Errorf("schedule: up to %d times", MaxSchedule)
	}
	for _, s := range list {
		if _, err := parseWhen(s); err != nil {
			return err
		}
	}
	return nil
}

// Due reports whether one of the pipeline's scheduled times fell after
// prev and not after now.
func (p Pipeline) Due(prev, now time.Time) bool {
	for _, s := range p.Schedule {
		if w, err := parseWhen(s); err == nil && w.last(now).After(prev) {
			return true
		}
	}
	return false
}

// next is the first time w names after now.
func (w when) next(now time.Time) time.Time {
	t := w.last(now)
	switch w.every {
	case "hourly":
		return t.Add(time.Hour)
	case "daily":
		return t.AddDate(0, 0, 1)
	}
	return t.AddDate(0, 0, 7)
}

// Next is the first of the pipeline's scheduled times after now, or false
// if it lists none.
func (p Pipeline) Next(now time.Time) (time.Time, bool) {
	var first time.Time
	for _, s := range p.Schedule {
		if w, err := parseWhen(s); err == nil {
			if t := w.next(now); first.IsZero() || t.Before(first) {
				first = t
			}
		}
	}
	return first, !first.IsZero()
}
