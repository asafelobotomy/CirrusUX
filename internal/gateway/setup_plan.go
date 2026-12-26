package gateway

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/hostsetup"
	"cirrusux/internal/snapshot"
)

// setupPlan is what the wizard's last step sends: only what changes.
type setupPlan struct {
	Panel PanelSettings `json:"panel"`
	// Host is for the server's and, in a split setup, the gateway's own
	// settings; planHost shares the pages out between the two.
	Host   hostsetup.Settings `json:"host"`
	Apps   []setupApp         `json:"apps"`
	People setupPeople        `json:"people"`
}

type setupApp struct {
	App     string `json:"app"`
	Store   string `json:"store"`
	Name    string `json:"name"`
	Options string `json:"options"`
}

const maxSetupApps = 12

// errStatus is a refusal with its HTTP status.
type errStatus struct {
	code int
	msg  string
}

func (e errStatus) Error() string { return e.msg }

// planSetup checks a whole plan before any of it starts, and lists its steps.
func (s *Server) planSetup(p setupPlan, snap *snapshot.Snapshot) ([]setupStep, error) {
	var steps []setupStep
	if err := p.Panel.check(); err != nil {
		return nil, err
	}
	if p.Panel.Assistant != "" && p.Panel.Assistant != "off" && !s.cfg.AssistantEnabled() {
		return nil, errors.New("the assistant has no provider yet: that is set in gateway.env (docs/CONFIG.md)")
	}
	if p.Panel != (PanelSettings{}) {
		steps = append(steps, setupStep{Kind: stepPanel, Label: "The panel's own settings", Panel: &p.Panel})
	}
	host, err := s.planHost(p.Host)
	if err != nil {
		return nil, err
	}
	steps = append(steps, host...)
	if len(p.Apps) > maxSetupApps {
		return nil, errors.New("too many apps at once: install the rest from CirrusStore")
	}
	for i, a := range p.Apps {
		if slices.ContainsFunc(p.Apps[:i], func(b setupApp) bool { return b.App == a.App }) {
			return nil, errors.New("each app once")
		}
		args := map[string]string{"app": a.App, "store": a.Store, "options": a.Options}
		clean, _, err := ActionReq{Action: "app_install", Args: args}.Validate(snap)
		if err != nil {
			return nil, err
		}
		found, ok := s.findStoreApp(a.Store, a.App)
		if !ok {
			return nil, errors.New("no app " + a.App + " in the catalogue")
		}
		steps = append(steps, setupStep{Kind: stepApp, Label: "Install " + found.Name, Args: clean.Args})
	}
	if !slices.ContainsFunc(steps, func(x setupStep) bool { return x.Kind == stepServer || x.Kind == stepApp }) {
		return steps, nil
	}
	for _, action := range []string{"setup_apply", "app_install"} {
		if msg := s.agentRefuses(action, snap); msg != "" {
			return nil, errStatus{http.StatusConflict, msg}
		}
	}
	if s.power.View(time.Now(), snap).State != "awake" {
		return nil, errStatus{http.StatusConflict, s.serverName() + " isn't awake. Wake it first."}
	}
	return steps, nil
}

// planHost checks the settings against each machine and makes a step for
// each that changes. Each step also closes its machine's setup window.
func (s *Server) planHost(q hostsetup.Settings) ([]setupStep, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	server, gw := s.hostStatus()
	var steps []setupStep
	add := func(kind, where string, h *hostsetup.Status, q hostsetup.Settings) error {
		if h == nil || !h.Managed {
			if len(q.Assignments()) == 0 {
				return nil // nothing to close either
			}
			if h == nil {
				return errStatus{http.StatusConflict, where + " hasn't reported how it is set up yet. Try again in a minute."}
			}
		}
		q.Finish = h.Window != nil
		if len(q.Assignments()) == 0 && !q.Finish {
			return nil
		}
		if err := h.Allows(q, time.Now()); err != nil {
			return errors.New(where + ": " + err.Error())
		}
		label := "Finish setup on " + where
		if what := describeHost(q); what != "" {
			label = where + ": " + what
		}
		word, err := q.Encode()
		if err != nil {
			return err
		}
		steps = append(steps, setupStep{Kind: kind, Label: label, Args: map[string]string{"settings": word}})
		return nil
	}
	mine := hostsetup.Settings{}
	if q.Pages != nil && s.cfg.Split() {
		q.Pages, mine.Pages = sharePages(*q.Pages, "server"), sharePages(*q.Pages, "gateway")
	}
	if err := add(stepServer, s.serverName(), server, q); err != nil {
		return nil, err
	}
	if s.cfg.Split() {
		if err := add(stepGateway, s.cfg.GatewayName, gw, mine); err != nil {
			return nil, err
		}
	}
	return steps, nil
}

// sharePages is the pages that belong to the machine with this role.
func sharePages(pages []string, role string) *[]string {
	out := []string{}
	for _, p := range hostsetup.PagesFor(role) {
		if slices.Contains(pages, p) {
			out = append(out, p)
		}
	}
	return &out
}

var pageTitles = map[string]string{"git": "Git hosting", "builds": "Builds", "terminal": "Terminal", "accounts": "File transfer and accounts", "files": "File manager", "network": "Network changes"}

// describeHost says what settings change, for the progress list and Activity.
func describeHost(q hostsetup.Settings) string {
	var out []string
	if q.Sleep != nil {
		if *q.Sleep == 0 {
			out = append(out, "never sleeps")
		} else {
			out = append(out, "sleeps after "+plural(*q.Sleep, "minute"))
		}
	}
	if b := q.Backup; b != nil {
		when := "every day"
		switch b.Every {
		case "week":
			when = "on " + strings.Join(b.Days, ", ")
		case "month":
			when = "on day " + strconv.Itoa(b.Day) + " of the month"
		}
		out = append(out, "backs up "+when+" at "+strings.Join(b.Times, " and "))
	}
	if q.Keep != nil {
		if *q.Keep == 0 {
			out = append(out, "keeps every backup")
		} else {
			out = append(out, "keeps "+plural(*q.Keep, "backup"))
		}
	}
	switch q.Scan {
	case "off":
		out = append(out, "virus scan only when asked")
	case "weekly", "monthly":
		out = append(out, q.Scan+" virus scan")
	}
	if q.Pages != nil {
		var names []string
		for _, p := range *q.Pages {
			names = append(names, pageTitles[p])
		}
		if len(names) == 0 {
			names = []string{"none"}
		}
		out = append(out, "optional pages: "+strings.Join(names, ", "))
	}
	return strings.Join(out, "; ")
}

func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return strconv.Itoa(n) + " " + what
}
