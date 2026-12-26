package hostsetup

import (
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func TestScheduleRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		s    Schedule
		want string
	}{
		{Schedule{Every: "day", Times: []string{"03:30"}}, "*-*-* 03:30"},
		{Schedule{Every: "day", Times: []string{"15:30", "03:30"}}, "*-*-* 03:30; *-*-* 15:30"},
		{Schedule{Every: "week", Days: []string{"Fri", "Mon"}, Times: []string{"22:00"}}, "Mon,Fri *-*-* 22:00"},
		{Schedule{Every: "month", Day: 5, Times: []string{"04:00"}}, "*-*-05 04:00"},
	} {
		if err := tc.s.check(); err != nil {
			t.Errorf("%+v refused: %v", tc.s, err)
		}
		got := tc.s.Calendar()
		if got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.s, got, tc.want)
		}
		if back := ParseCalendar(got); back == nil || back.Calendar() != got {
			t.Errorf("%q doesn't read back: %+v", got, back)
		}
	}
	// The owner's own schedules aren't shown as something they aren't.
	for _, s := range []string{"", "daily", "*-*-* 03:30:00", "Mon..Fri *-*-* 03:30", "*-*-31 03:30", "*-*-* 03:30; Sun *-*-* 04:00", "*-*-*  03:30", "*:0/15"} {
		if got := ParseCalendar(s); got != nil {
			t.Errorf("%q read as %+v", s, got)
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	at := []string{"03:30"}
	for name, s := range map[string]Settings{
		"sleep":        {Sleep: ptr(1)},
		"keep":         {Keep: ptr(1)},
		"scan":         {Scan: "Sun *-*-* 04:00"},
		"page":         {Pages: &[]string{"root"}},
		"page twice":   {Pages: &[]string{"git", "git"}},
		"every":        {Backup: &Schedule{Every: "hour", Times: at}},
		"no weekday":   {Backup: &Schedule{Every: "week", Times: at}},
		"weekday":      {Backup: &Schedule{Every: "week", Days: []string{"Mon\nX=1"}, Times: at}},
		"day 31":       {Backup: &Schedule{Every: "month", Day: 31, Times: at}},
		"mixed":        {Backup: &Schedule{Every: "day", Day: 3, Times: at}},
		"no time":      {Backup: &Schedule{Every: "day"}},
		"time":         {Backup: &Schedule{Every: "day", Times: []string{`03:30"; reboot`}}},
		"time newline": {Backup: &Schedule{Every: "day", Times: []string{"03:30\n"}}},
		"time twice":   {Backup: &Schedule{Every: "day", Times: []string{"03:30", "03:30"}}},
		"many times":   {Backup: &Schedule{Every: "day", Times: []string{"01:00", "02:00", "03:00", "04:00", "05:00", "06:00", "07:00"}}},
	} {
		if s.Check() == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := s.Encode(); err == nil {
			t.Errorf("%s: encoded", name)
		}
	}
}

func TestEncodeDecode(t *testing.T) {
	in := Settings{Sleep: ptr(0), Backup: &Schedule{Every: "week", Days: []string{"Mon"}, Times: []string{"03:30"}}, Keep: ptr(14), Scan: "off", Pages: &[]string{"network", "git"}, Finish: true}
	word, err := in.Encode()
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(word)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"SLEEP_IDLE_MIN=0", "BACKUP_SCHEDULE=Mon *-*-* 03:30", "BACKUP_KEEP=14", "SEC_AV_SCHEDULE=off", "CIRRUS_FEATURES=git network"}
	if got := out.Assignments(); !slices.Equal(got, want) || !out.Finish {
		t.Errorf("got %q", got)
	}
	for _, raw := range []string{`{"sleep":5}`, `{"path":"/etc"}`, `{"sleep":30}{"keep":0}`, `x`, ``} {
		if _, err := Decode(base64.RawURLEncoding.EncodeToString([]byte(raw))); err == nil {
			t.Errorf("%s accepted", raw)
		}
	}
	if _, err := Decode(strings.Repeat("A", 4000)); err == nil {
		t.Error("a long word accepted")
	}
}

func TestWindow(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	at := func(d time.Duration) string { return strconv.FormatInt(now.Add(d).Unix(), 10) + "\n" }
	if Window(at(time.Hour), now) == nil {
		t.Error("an open window reads as closed")
	}
	for name, s := range map[string]string{"past": at(-time.Second), "now": at(0), "years off": at(1000 * 24 * time.Hour), "text": "yes", "empty": ""} {
		if Window(s, now) != nil {
			t.Errorf("%s: open", name)
		}
	}
}

const hostEnv = `
HOST_MODULES="base cirrusux network backup security apps store sleep features"
HOST_TZ=Europe/Paris
CIRRUS_ROLE=server
CIRRUS_FEATURES="accounts git"
BACKUP_AGE_RECIPIENT=age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqzz9y8x
BACKUP_KEEP=14
SLEEP_IDLE_MIN=15
`

func TestParseStatus(t *testing.T) {
	s := ParseStatus(hostEnv, nil)
	if !s.Managed || s.Role != "server" || s.Sleep != 15 || s.Keep != 14 || s.KeyEnd != "zz9y8x" || s.Scan != "weekly" || !s.Apps || s.Firewall {
		t.Errorf("got %+v", s)
	}
	if s.Backup == nil || s.Backup.Every != "day" {
		t.Errorf("default backup schedule: %+v", s.Backup)
	}
	// git belongs to the gateway's machine.
	if !slices.Equal(s.Pages, []string{"accounts"}) {
		t.Errorf("pages %v", s.Pages)
	}
	s = ParseStatus("HOST_MODULES=\"base backup\"\nBACKUP_SCHEDULE=\"Mon..Fri 03:00\"\n", nil)
	if s.Backup != nil || s.BackupText != "Mon..Fri 03:00" || s.Role != "single" {
		t.Errorf("custom schedule: %+v", s)
	}
}

// Turning a page on takes an open window; turning one off never does.
func TestAllows(t *testing.T) {
	now := time.Now()
	shut := ParseStatus(hostEnv, nil)
	open := ParseStatus(hostEnv, ptr(now.Add(time.Hour)))
	over := ParseStatus(hostEnv, ptr(now.Add(-time.Hour)))
	pages := func(p ...string) Settings { return Settings{Pages: &p} }
	for name, tc := range map[string]struct {
		s  Status
		q  Settings
		ok bool
	}{
		"schedules, closed":     {shut, Settings{Sleep: ptr(30), Keep: ptr(7), Scan: "monthly"}, true},
		"off, closed":           {shut, pages(), true},
		"same, closed":          {shut, pages("accounts"), true},
		"on, closed":            {shut, pages("accounts", "network"), false},
		"on, window over":       {over, pages("accounts", "network"), false},
		"on, open":              {open, pages("accounts", "network", "builds"), true},
		"the gateway's":         {open, pages("git"), false},
		"no sleep module":       {ParseStatus("", nil), Settings{Sleep: ptr(30)}, false},
		"no backups":            {ParseStatus("", nil), Settings{Keep: ptr(7)}, false},
		"no scans":              {ParseStatus("HOST_MODULES=security\nSEC_AV=no", nil), Settings{Scan: "off"}, false},
		"no host.env":           {Status{}, Settings{Finish: true}, false},
		"builds without apps":   {ParseStatus("", ptr(now.Add(time.Hour))), pages("git", "builds"), false},
		"builds without git":    {ParseStatus("HOST_MODULES=apps", ptr(now.Add(time.Hour))), pages("builds"), false},
		"builds, single, whole": {ParseStatus("HOST_MODULES=apps", ptr(now.Add(time.Hour))), pages("git", "builds"), true},
	} {
		if err := tc.s.Allows(tc.q, now); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
