package helperapi

import "time"

// The CirrusUX Vault (docs/SECRETS.md) is every secret CirrusUX keeps,
// locked. These are the commands for the ones root's helper has.
const (
	// CmdVaultList names them, without a value.
	CmdVaultList = "vault-list"
	// CmdVaultShow <app> gives the name and password to sign in to an app
	// with, one time only. It is the one secret the helper ever prints.
	CmdVaultShow = "vault-show"
	// CmdAppLogs <container> <lines> is the end of the log of a container
	// whose app has secrets, with those taken out. The agent's own way to
	// the logs (cirrusux-dockerfilter) refuses such a container.
	CmdAppLogs = "app-logs"
	// CmdVaultForget <app> deletes what is kept for an app that isn't
	// installed any more.
	CmdVaultForget = "vault-forget"
)

// AppSecretsDir holds apps' generated secrets (root only), in the folder the
// system backup takes with the rest of CirrusUX's state.
const AppSecretsDir = "/var/lib/cirrusux/app-secrets"

// The kinds of secret root's helper keeps.
const (
	VaultApp      = "app"      // made for an app
	VaultRegistry = "registry" // a token for private images
	VaultCopy     = "copy"     // the key to the backups' second place
	VaultProton   = "proton"   // the token that reads Proton Pass
	VaultSetting  = "setting"  // in a settings file in /etc/cirrusux
)

// VaultSecret is a kept secret as everybody but root may know it: never its
// value.
type VaultSecret struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	// For is what uses it: an app's name, an image, a place.
	For  string     `json:"for,omitempty"`
	Made *time.Time `json:"made,omitempty"`
	// App is the app's id, and Removed says it isn't installed any more:
	// the secret is kept for its archived data.
	App     string `json:"app,omitempty"`
	Removed bool   `json:"removed,omitempty"`
	// Login: the owner signs in to the app with it, as User. Shown is when
	// they saw it; until then it can be shown once.
	Login bool       `json:"login,omitempty"`
	User  string     `json:"user,omitempty"`
	Shown *time.Time `json:"shown,omitempty"`
	// Open: it isn't locked yet. The next cirrusux-setup apply does that.
	Open bool `json:"open,omitempty"`
}
