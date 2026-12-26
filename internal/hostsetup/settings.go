// Package hostsetup is what the panel's first-launch setup may ask of a
// machine's root-owned settings (/etc/cirrusux/host.env). Everything has a
// closed set of values: the caller picks from them, and the helper turns
// the pick into settings itself, so no text of the caller's ever reaches
// host.env, which root's shell reads.
package hostsetup

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Settings is one request. What's left out stays as it is.
type Settings struct {
	// Sleep is the quiet minutes before the server sleeps; 0 is never.
	Sleep *int `json:"sleep,omitempty"`
	// Backup is when backups run; Keep how many stay (0: all).
	Backup *Schedule `json:"backup,omitempty"`
	Keep   *int      `json:"keep,omitempty"`
	// Scan is when the virus scan runs: weekly, monthly or off.
	Scan string `json:"scan,omitempty"`
	// Pages are the optional pages that should be on, all others off.
	Pages *[]string `json:"pages,omitempty"`
	// Finish closes the setup window once everything else worked.
	Finish bool `json:"finish,omitempty"`
}

// Schedule is when something runs: every day, on some weekdays, or on one
// day of the month, at one or more times.
type Schedule struct {
	Every string   `json:"every"`          // day, week or month
	Days  []string `json:"days,omitempty"` // week: Mon…Sun
	Day   int      `json:"day,omitempty"`  // month: 1 to 28, which every month has
	Times []string `json:"times"`          // HH:MM
}

var (
	SleepChoices = []int{0, 15, 30, 60}
	KeepChoices  = []int{0, 7, 14, 30}
	// PageNames are the optional pages (deploy/host/modules/features.sh).
	PageNames = []string{"git", "builds", "terminal", "accounts", "files", "network"}
	// gatewayPages belong to the gateway's machine in a split setup, the
	// others to the server's.
	gatewayPages = []string{"git", "terminal"}

	weekdays = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	timeRe   = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

const (
	maxTimes = 6
	// The scan's times are the security module's own.
	scanWeekly, scanMonthly = "Sun *-*-* 04:00", "*-*-01 04:00"
)

// PagesFor is the pages a machine with this role (CIRRUS_ROLE) carries.
func PagesFor(role string) []string {
	return slices.DeleteFunc(slices.Clone(PageNames), func(p string) bool {
		gw := slices.Contains(gatewayPages, p)
		return role == "gateway" && !gw || role == "server" && gw
	})
}

// Check refuses anything outside the closed sets.
func (s Settings) Check() error {
	if s.Sleep != nil && !slices.Contains(SleepChoices, *s.Sleep) {
		return errors.New("sleep after 15, 30 or 60 minutes, or 0 for never")
	}
	if s.Keep != nil && !slices.Contains(KeepChoices, *s.Keep) {
		return errors.New("keep 7, 14 or 30 backups, or 0 for all")
	}
	if s.Backup != nil {
		if err := s.Backup.check(); err != nil {
			return err
		}
	}
	if !slices.Contains([]string{"", "weekly", "monthly", "off"}, s.Scan) {
		return errors.New("scan weekly, monthly or off")
	}
	if s.Pages != nil {
		for i, p := range *s.Pages {
			if !slices.Contains(PageNames, p) || slices.Contains((*s.Pages)[:i], p) {
				return errors.New("pages: choose each once, from " + strings.Join(PageNames, ", "))
			}
		}
	}
	return nil
}

func (b Schedule) check() error {
	switch {
	case b.Every == "day" && len(b.Days) == 0 && b.Day == 0:
	case b.Every == "week" && len(b.Days) > 0 && b.Day == 0:
		for i, d := range b.Days {
			if !slices.Contains(weekdays, d) || slices.Contains(b.Days[:i], d) {
				return errors.New("backup days: each weekday once, Mon to Sun")
			}
		}
	case b.Every == "month" && len(b.Days) == 0 && b.Day >= 1 && b.Day <= 28:
	default:
		return errors.New("back up every day, on at least one weekday, or on a day of the month from 1 to 28")
	}
	if len(b.Times) == 0 || len(b.Times) > maxTimes {
		return fmt.Errorf("back up at 1 to %d times", maxTimes)
	}
	for i, t := range b.Times {
		if !timeRe.MatchString(t) || slices.Contains(b.Times[:i], t) {
			return errors.New("backup times: each once, as HH:MM")
		}
	}
	return nil
}

// Calendar is the schedule in systemd's words (OnCalendar), one entry per
// time, joined by "; " as BACKUP_SCHEDULE takes them.
func (b Schedule) Calendar() string {
	date := "*-*-*"
	switch b.Every {
	case "week":
		var days []string
		for _, d := range weekdays {
			if slices.Contains(b.Days, d) {
				days = append(days, d)
			}
		}
		date = strings.Join(days, ",") + " *-*-*"
	case "month":
		date = fmt.Sprintf("*-*-%02d", b.Day)
	}
	times := slices.Clone(b.Times)
	slices.Sort(times)
	for i, t := range times {
		times[i] = date + " " + t
	}
	return strings.Join(times, "; ")
}

// ParseCalendar reads a schedule back. Nil for one that Calendar couldn't
// have written: the owner's own, set in the terminal.
func ParseCalendar(text string) *Schedule {
	var s Schedule
	var date string
	for i, part := range strings.Split(text, ";") {
		part = strings.TrimSpace(part)
		cut := strings.LastIndexByte(part, ' ')
		if cut < 0 || i > 0 && part[:cut] != date {
			return nil
		}
		date = part[:cut]
		s.Times = append(s.Times, part[cut+1:])
	}
	switch days, isWeek := strings.CutSuffix(date, " *-*-*"); {
	case date == "*-*-*":
		s.Every = "day"
	case isWeek:
		s.Every, s.Days = "week", strings.Split(days, ",")
	default:
		n, err := strconv.Atoi(strings.TrimPrefix(date, "*-*-"))
		if err != nil {
			return nil
		}
		s.Every, s.Day = "month", n
	}
	if s.check() != nil || s.Calendar() != text {
		return nil
	}
	return &s
}

// scanOf names a SEC_AV_SCHEDULE: weekly, monthly, off, or custom.
func scanOf(cal string) string {
	switch cal {
	case "", scanWeekly:
		return "weekly"
	case scanMonthly:
		return "monthly"
	case "off":
		return "off"
	}
	return "custom"
}

// Assignments are the settings as host.env's KEY=value, in a fixed order.
// Check them first.
func (s Settings) Assignments() []string {
	var out []string
	if s.Sleep != nil {
		out = append(out, "SLEEP_IDLE_MIN="+strconv.Itoa(*s.Sleep))
	}
	if s.Backup != nil {
		out = append(out, "BACKUP_SCHEDULE="+s.Backup.Calendar())
	}
	if s.Keep != nil {
		out = append(out, "BACKUP_KEEP="+strconv.Itoa(*s.Keep))
	}
	if cal := map[string]string{"weekly": scanWeekly, "monthly": scanMonthly, "off": "off"}[s.Scan]; cal != "" {
		out = append(out, "SEC_AV_SCHEDULE="+cal)
	}
	if s.Pages != nil {
		var on []string
		for _, p := range PageNames {
			if slices.Contains(*s.Pages, p) {
				on = append(on, p)
			}
		}
		out = append(out, "CIRRUS_FEATURES="+strings.Join(on, " "))
	}
	return out
}

// Encode packs checked settings into one word for a command line.
func (s Settings) Encode() (string, error) {
	if err := s.Check(); err != nil {
		return "", err
	}
	b, err := json.Marshal(s)
	return base64.RawURLEncoding.EncodeToString(b), err
}

// Decode unpacks and checks what Encode packed, refusing unknown fields.
func Decode(word string) (Settings, error) {
	var s Settings
	if len(word) > 2048 {
		return s, errors.New("too long")
	}
	b, err := base64.RawURLEncoding.DecodeString(word)
	if err != nil {
		return s, errors.New("not setup settings")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return s, fmt.Errorf("not setup settings: %v", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return s, errors.New("not setup settings: more than one")
	}
	return s, s.Check()
}
