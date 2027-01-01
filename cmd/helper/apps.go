package main

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/sysinfo"
	"cirrusux/internal/tailnet"
)

// Saved, checked requests wait here for their job (root only).
const jobsQueue = "/var/lib/cirrusux/jobs"

// Apps' generated secrets (root only), in the folder the system backup
// takes with the rest of CirrusUX's state.
const appSecretsDir = "/var/lib/cirrusux/app-secrets"

// appSerialsDir remembers the newest definition run from each CirrusStore
// source (appjob/serials.go). Root's alone.
const appSerialsDir = "/var/lib/cirrusux/app-serials"

// appLinksFile remembers the links made between apps (appjob/links.go).
const appLinksFile = "/var/lib/cirrusux/app-links.json"

// podmanUnits is where Podman finds the units it makes services of.
const podmanUnits = "/etc/containers/systemd"

// appJobTime is how long a job may take in all. Downloads and starts have
// limits of their own (appjob); copying a big app's data has only this one,
// and ends in time to start the app again before systemd stops the job.
const appJobTime = 5 * time.Hour

// appEnv builds the job runner for this machine from the helper's config.
func appEnv(c conf) (*appjob.Env, error) {
	cat, err := catalogue.Load()
	if err != nil {
		return nil, err
	}
	u, err := user.Lookup(c.AppsUser)
	if err != nil {
		return nil, fmt.Errorf("APPS_USER %s: %v", c.AppsUser, err)
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	var rt appjob.Runtime = appjob.Docker{Exec: appjob.RunCommand}
	if c.ContainerRuntime == "podman" {
		rt = appjob.Podman{Exec: appjob.RunCommand, UnitDir: podmanUnits}
	}
	archive := c.archiveDir()
	sources, _ := storeSources(c)
	return &appjob.Env{
		Runtime: rt, Catalogue: cat, Sources: sources, OwnApps: c.OwnApps, Now: time.Now,
		Host: catalogue.Host{
			AppsDir: c.AppsDir, TZ: localZone(), UID: uid, GID: gid,
			Groups: deviceGroups(hostGroups("/etc/group"), cat), MediaRoots: c.MediaRoots, Places: c.AppsPlaces, BindAddress: c.AppsBind, Names: serverNames(), AppArmor: appsAppArmor(rt.Name()),
		},
		ArchiveDir: archive, RecordsDir: helperapi.AppRecordsDir, SecretsDir: appSecretsDir, SerialsDir: appSerialsDir, Links: appjob.Links{File: appLinksFile, HTTP: linkClient}, StatusDir: helperapi.JobsDir, Box: rootBox, SignIns: signIns(), Tailnet: tailnet.Client{Run: tailnet.Command},
		PortFree: portFree, Healthy: healthy, HealthTimeout: 3 * time.Minute, Chown: os.Lchown, Free: appjob.DiskFree,
		Mounted: diskMounted, RootOnly: rootAlone, CanUse: appsCanUse(uid, gid),
	}, nil
}

// deviceGroups are the host groups a container may join to use a device:
// the usual ones for graphics, sound and serial ports, and whatever the
// built-in apps name. A definition from a source, or one of the owner's
// own, gets no other: not docker's group, say, or a person's.
func deviceGroups(all map[string]int, cat []catalogue.App) map[string]int {
	groups := map[string]int{}
	add := func(g string) {
		if gid, ok := all[g]; ok {
			groups[g] = gid
		}
	}
	for _, g := range []string{"render", "video", "audio", "dialout"} {
		add(g)
	}
	for _, a := range cat {
		for _, d := range a.Devices {
			for _, g := range d.HostGroups {
				add(g)
			}
		}
	}
	return groups
}

// appsInfo reports the facts installs use (those groups among them) and the CirrusStore sources the helper trusts.
func appsInfo(c conf) (helperapi.AppsInfo, error) {
	env, err := appEnv(c)
	if err != nil {
		return helperapi.AppsInfo{}, err
	}
	h := env.Host
	_, sources := storeSources(c)
	registries, err := env.SignIns.List()
	if err != nil {
		return helperapi.AppsInfo{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tn := env.Tailnet.Info(ctx)
	return helperapi.AppsInfo{Runtime: env.Runtime.Name(), AppsDir: h.AppsDir, MediaRoots: h.MediaRoots, Bind: h.BindAddress, Names: h.Names, TZ: h.TZ, UID: h.UID, GID: h.GID, Groups: h.Groups, AppArmor: h.AppArmor, Sources: sources, OwnApps: c.OwnApps, Places: c.appPlaces(), Registries: registries, Tailnet: &tn}, nil
}

// appJob takes the oldest request the agent left, checks it in full, and
// starts it as a background job (cirrusux-job-<id>.service), which the idle
// checker counts as busy. A request that fails the check never runs.
func appJob(ctx context.Context, c conf, job string) (helperapi.Result, error) {
	env, err := appEnv(c)
	if err != nil {
		return helperapi.Result{}, err
	}
	b, err := readRequest(helperapi.RequestsDir, job)
	if err != nil {
		return helperapi.Result{}, err
	}
	req, err := parseJob(b, job)
	if err != nil {
		return helperapi.Result{}, fmt.Errorf("request: %v", err)
	}
	if _, err := env.Check(req); err != nil {
		_ = env.Refuse(req, err) // records the refusal in the job's status
		return helperapi.Result{}, err
	}
	if err := os.MkdirAll(jobsQueue, 0o700); err != nil {
		return helperapi.Result{}, err
	}
	saved := filepath.Join(jobsQueue, req.Job+".json")
	if err := os.WriteFile(saved, b, 0o600); err != nil {
		return helperapi.Result{}, err
	}
	_ = env.Queue(req) // shows as running in the agent's next report
	unit, err := launchJob(ctx, req.Job, []string{"RuntimeMaxSec=6h"}, helperapi.CmdAppRun, req.Job)
	if err != nil {
		_ = env.Refuse(req, err)
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{fmt.Sprintf("%s %s: started as %s", req.Action, req.App, unit)}}, nil
}

// parseJob reads a request saved under job's name. Its id must be that
// name: the id names the job's status, queue file and unit, so a request
// carrying another job's id could overwrite that job's files.
func parseJob(b []byte, job string) (appjob.Request, error) {
	req, err := appjob.ParseRequest(b)
	if err == nil && req.Job != job {
		err = fmt.Errorf("request %s carries job id %q", job, req.Job)
	}
	return req, err
}

// appRun is the job itself, started by systemd-run as root.
func appRun(c conf, job string) (helperapi.Result, error) {
	env, err := appEnv(c)
	if err != nil {
		return helperapi.Result{}, err
	}
	saved := filepath.Join(jobsQueue, job+".json")
	b, err := os.ReadFile(saved)
	if err != nil {
		return helperapi.Result{}, err
	}
	req, err := parseJob(b, job)
	if err != nil {
		return helperapi.Result{}, fmt.Errorf("saved request %s is damaged", job)
	}
	defer os.Remove(saved)
	ctx, cancel := context.WithTimeout(context.Background(), appJobTime)
	defer cancel()
	if err := env.Run(ctx, req); err != nil {
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{req.Action + " " + req.App + ": done"}}, nil
}

// readRequest reads and removes the request <job>.json in dir. The agent
// writes that folder and root reads it, so everything goes through an
// os.Root opened at its parent. That parent (/run/cirrusux-agent) is the
// agent's own, so the agent could replace the folder or the file with a
// link; the os.Root keeps every lookup inside it, so a link can't lead root
// anywhere else, to read or to remove.
func readRequest(dir, job string) ([]byte, error) {
	if !helperapi.JobRe.MatchString(job) {
		return nil, errors.New("not a job ID")
	}
	// Whatever it holds, the request has been seen: readAgentFile removes it.
	return readAgentFile(dir, job+".json", 16<<10)
}

// portFree tries to bind the port: if it can, nothing else has it.
func portFree(port int, proto string) bool {
	addr := ":" + strconv.Itoa(port)
	if proto == "udp" {
		c, err := net.ListenPacket("udp", addr)
		if err != nil {
			return false
		}
		c.Close()
		return true
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	l.Close()
	return true
}

// healthClient is shared by every health check: a client (and transport) per
// call would leave each check's idle keep-alive connection open for good.
var healthClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		// Apps on 127.0.0.1 with their own certificate: only liveness is checked.
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, // #nosec G402 — loopback health check
		DisableKeepAlives: true,
	},
	// The answer itself is the signal: a redirect (to a login page, say) is
	// not followed, so the check never leaves the app's own address.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// linkClient is for the apps' own APIs, on this server. An app tries a link
// before it takes it, which may need some time.
var linkClient = &http.Client{
	Timeout:       time.Minute,
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// healthy is one GET on the app's own address. Anything below 500 means
// it's answering (a login page or a redirect is fine).
func healthy(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := healthClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

// hostGroups reads group name → gid from /etc/group.
func hostGroups(p string) map[string]int {
	m := map[string]int{}
	f, err := os.Open(p)
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Split(sc.Text(), ":")
		if len(fs) >= 3 {
			if gid, err := strconv.Atoi(fs[2]); err == nil {
				m[fs[0]] = gid
			}
		}
	}
	return m
}

// serverNames is what the server calls itself, whole and up to the first dot.
func serverNames() []string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return nil
	}
	short, _, dotted := strings.Cut(name, ".")
	if !dotted {
		return []string{name}
	}
	return []string{short, name}
}

// localZone is the machine's IANA zone name, for apps' TZ.
func localZone() string { return cmp.Or(sysinfo.ZoneName(), "UTC") }
