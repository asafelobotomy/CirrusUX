// Package snapshot defines what the agent reports to the gateway. The agent
// pushes one every few minutes while the server is awake; the gateway
// caches the latest so the UI and the assistant can answer while it sleeps.
package snapshot

import (
	"time"

	"cirrusux/internal/access"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/disks"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/hostsetup"
	"cirrusux/internal/netinfo"
	"cirrusux/internal/offsite"
	"cirrusux/internal/osupdate"
	"cirrusux/internal/passwords"
	"cirrusux/internal/selfupgrade"
	"cirrusux/internal/storage"
)

// Protocol is the version of how the agent and the gateway talk: the
// snapshot's shape and the commands' shape. Bump it only when either changes
// in a way an older side can't cope with (a field changes meaning, a command's
// arguments change). Don't bump it for a new action: the agent lists the
// actions it knows in Snapshot.Actions, and the gateway checks that list.
const Protocol = 1

type Snapshot struct {
	Host string `json:"host"`
	// Protocol and Actions say what the agent can do, so a newer gateway
	// doesn't offer what an older agent would refuse.
	Protocol int      `json:"protocol"`
	Actions  []string `json:"actions"`
	// Version of the agent that took it, to spot a mismatch with the gateway.
	AgentVersion string `json:"agentVersion,omitempty"`
	// Install is the server's own CirrusUX install: the release in use,
	// the one before, and whether the panel can move between them.
	Install *selfupgrade.Info `json:"install,omitempty"`
	// WakeIface and WakeMAC are the network interface the server is woken
	// on and its MAC address, so the gateway can send Wake-on-LAN without
	// the owner copying the address over.
	WakeIface string    `json:"wakeIface,omitempty"`
	WakeMAC   string    `json:"wakeMAC,omitempty"`
	TakenAt   time.Time `json:"takenAt"`
	// Modules the server has (helperapi.Mod*): sleep, backup, security…
	// The UI shows only what a server has.
	Features   []string    `json:"features"`
	BootAt     time.Time   `json:"bootAt"`
	Power      Power       `json:"power"`
	Containers []Container `json:"containers"`
	Backups    Backups     `json:"backups"`
	Disk       *Disk       `json:"disk,omitempty"`
	// CPU temperature samples in °C, oldest first, one per sample interval.
	Temps []float64 `json:"temps"`
	// Usage is what the machine uses, averaged since the last report.
	Usage *Usage `json:"usage,omitempty"`
	// Disks is each disk's own health reading (disks module).
	Disks    []disks.Disk `json:"disks,omitempty"`
	Security *Security    `json:"security,omitempty"`
	Timeline []Segment    `json:"timeline"`
	// Apps installed by the app store, and its recent jobs (apps module).
	Apps []App `json:"apps,omitempty"`
	Jobs []Job `json:"jobs,omitempty"`
	// AppsHost is what installs use here, for the panel's previews.
	AppsHost *helperapi.AppsInfo `json:"appsHost,omitempty"`
	// Vault is the secrets root's helper keeps, never their values; nil when
	// it couldn't say.
	Vault []helperapi.VaultSecret `json:"vault,omitzero"`
	// OSUpdates is the last OS package check (os module).
	OSUpdates *osupdate.Result `json:"osUpdates,omitempty"`
	// Storage is the last measurement and the archive (storage module).
	Storage *storage.Result `json:"storage,omitempty"`
	// Access is login accounts, SSH keys, SFTP and FTPS (access module).
	Access *access.Status `json:"access,omitempty"`
	// NetEdit is the network settings the panel can change (network-edit module).
	NetEdit *helperapi.NetStatus `json:"netEdit,omitempty"`
	// BuildLimits is what one build may use (builds module).
	BuildLimits *helperapi.BuildLimits `json:"buildLimits,omitempty"`
	// Setup is how the server's own settings are set up (internal/hostsetup).
	Setup *hostsetup.Status `json:"setup,omitempty"`
	// Network is the server's interfaces, gateway and DNS, read without root.
	Network *netinfo.Info `json:"network,omitempty"`
	// Problems collecting individual sections; the rest of the snapshot is
	// still valid.
	Errors []string `json:"errors,omitempty"`
}

type Power struct {
	// Last resume from sleep, or boot.
	Since        time.Time  `json:"since"`
	LastActivity *time.Time `json:"lastActivity,omitempty"`
	IdleMin      int        `json:"idleMin"`
	GraceMin     int        `json:"graceMin"`
	// Set when /run/stay-awake exists. Forever when it has no expiry.
	StayAwakeUntil   *time.Time `json:"stayAwakeUntil,omitempty"`
	StayAwakeForever bool       `json:"stayAwakeForever,omitempty"`
	// What the idle check currently counts as activity.
	Reasons   []string `json:"reasons"`
	NextWakes []Wake   `json:"nextWakes"`
}

type Wake struct {
	At   time.Time `json:"at"`
	Unit string    `json:"unit"`
}

type Container struct {
	Name    string     `json:"name"`
	Image   string     `json:"image"`
	Tag     string     `json:"tag"`
	State   string     `json:"state"`  // running, exited, …
	Health  string     `json:"health"` // healthy, unhealthy, starting, running, paused, exited
	Status  string     `json:"status"` // Docker's own text, e.g. "Up 20 minutes (healthy)"
	Ports   []int      `json:"ports"`
	UpSince *time.Time `json:"upSince,omitempty"`
	// What it uses: processor in percent of the whole machine and network in
	// bytes a second, since the last report; nil when not known yet.
	CPU      *float64 `json:"cpu,omitempty"`
	MemBytes uint64   `json:"memBytes,omitempty"`
	NetIn    *float64 `json:"netIn,omitempty"`
	NetOut   *float64 `json:"netOut,omitempty"`
}

// Usage is what the whole machine uses. CPU is in percent of all its
// processors, the network in bytes a second.
type Usage struct {
	CPU       *float64 `json:"cpu,omitempty"`
	CPUs      int      `json:"cpus"`
	MemTotal  uint64   `json:"memTotal"`
	MemUsed   uint64   `json:"memUsed"`
	SwapTotal uint64   `json:"swapTotal,omitempty"`
	SwapUsed  uint64   `json:"swapUsed,omitempty"`
	NetIn     *float64 `json:"netIn,omitempty"`
	NetOut    *float64 `json:"netOut,omitempty"`
}

type Backups struct {
	Files   []BackupFile `json:"files"`
	LastRun *BackupRun   `json:"lastRun,omitempty"`
	// RunningSince is when the backup that runs now started.
	RunningSince *time.Time `json:"runningSince,omitempty"`
	// NextRun is when the backup unit's timer fires next.
	NextRun *time.Time `json:"nextRun,omitempty"`
	// Copy is the second place backups are copied to; nil when that is off.
	Copy *offsite.Status `json:"copy,omitempty"`
	// Passwords is the encrypted copies of a password manager; nil when the
	// server can't make them.
	Passwords *passwords.Status `json:"passwords,omitempty"`
}

type BackupFile struct {
	Name      string    `json:"name"`
	At        time.Time `json:"at"`
	Bytes     int64     `json:"bytes"`
	Encrypted bool      `json:"encrypted"`
}

type BackupRun struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	OK    bool      `json:"ok"`
	// Last relevant journal line, e.g. "OK 2.0G".
	Summary string `json:"summary"`
}

type Disk struct {
	Mount      string `json:"mount"`
	TotalBytes uint64 `json:"totalBytes"`
	FreeBytes  uint64 `json:"freeBytes"`
	// USB link speed in Mb/s when the disk sits behind USB, else 0.
	LinkMbps int `json:"linkMbps"`
}

// App is one app the app store installed.
type App struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Tag    string `json:"tag"`
	Digest string `json:"digest,omitempty"`
	// The version before the last update, for rolling back.
	PreviousTag    string `json:"previousTag,omitempty"`
	PreviousDigest string `json:"previousDigest,omitempty"`
	// PreviousData is when the copy of its data from before that update was
	// made; nil without one.
	PreviousData *time.Time `json:"previousData,omitempty"`
	Runtime      string     `json:"runtime"`
	// Source is the CirrusStore source it came from ("" for the built-in
	// catalogue), and Serial its definition's.
	Source    string    `json:"source,omitempty"`
	Serial    int64     `json:"serial,omitempty"`
	MainPort  int       `json:"mainPort"`
	HTTPS     bool      `json:"https,omitempty"`
	Installed time.Time `json:"installed"`
	// URL is its HTTPS address on the tailnet, if the owner gave it one.
	URL string `json:"url,omitempty"`
	// Image is the image its recorded definition names, so updates can be
	// looked for when no catalogue lists the app any more.
	Image string `json:"image,omitempty"`
	// Services are the containers it runs beside its main one, by name.
	Services []string `json:"services,omitempty"`
	// Own is the definition of an app the owner described themselves: no
	// catalogue has it.
	Own *catalogue.App `json:"own,omitempty"`
	// Options are the owner's choices it runs with; Change settings starts
	// from them.
	Options *catalogue.Options `json:"options,omitempty"`
}

// Job is an app-store install or removal, running or recent.
type Job struct {
	ID       string     `json:"id"`
	Action   string     `json:"action"` // install, remove, update, os-check, os-upgrade, storage-scan, archive-delete, self-upgrade, self-rollback
	App      string     `json:"app"`
	Name     string     `json:"name"`
	State    string     `json:"state"` // running, done, failed
	Step     string     `json:"step"`
	Detail   string     `json:"detail,omitempty"`
	Error    string     `json:"error,omitempty"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished,omitempty"`
}

type Security struct {
	ClamAV *ClamAV `json:"clamav,omitempty"`
	// Scanning is set while a virus scan runs, the first one too, which has
	// no earlier result to say so on.
	Scanning bool `json:"scanning,omitempty"`
	// Addresses banned by the fail2ban jail; nil without one.
	Banned   *int            `json:"banned,omitempty"`
	Firewall []FirewallCheck `json:"firewall"`
}

// FirewallCheck is one configured rule check: OK when the chain holds the
// expected rule.
type FirewallCheck struct {
	Chain string `json:"chain"`
	OK    bool   `json:"ok"`
}

// FirewallFailing names the checks that failed.
func (s *Security) FirewallFailing() []string {
	var bad []string
	for _, c := range s.Firewall {
		if !c.OK {
			bad = append(bad, c.Chain)
		}
	}
	return bad
}

type ClamAV struct {
	At       time.Time `json:"at"`
	Files    int       `json:"files"`
	Infected int       `json:"infected"`
	// Found are the paths of the infected files, the first MaxFound of them.
	Found []string `json:"found,omitempty"`
	// Running is set while the next scan runs. The first scan has no result
	// to carry it, so the panel doesn't see that one run.
	Running bool `json:"running,omitempty"`
}

// MaxFound is how many infected files a report names.
const MaxFound = 20

type Segment struct {
	From   time.Time  `json:"from"`
	To     *time.Time `json:"to,omitempty"` // nil while ongoing
	State  string     `json:"state"`        // awake, asleep
	Reason string     `json:"reason,omitempty"`
}
