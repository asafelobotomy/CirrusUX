package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/access"
	"cirrusux/internal/execx"
	"cirrusux/internal/helperapi"
)

// accountCreate makes a login account with no password and no key: it
// can't be used until a key is added, unless a removed account of the same
// name left its home folder with keys in it. The comment marks it as the panel's,
// so only such accounts are ever removed from the panel.
func accountCreate(ctx context.Context, name, role string) (helperapi.Result, error) {
	passwd, _ := os.ReadFile(rootFile("etc/passwd"))
	group, _ := os.ReadFile(rootFile("etc/group"))
	for _, text := range []string{string(passwd), string(group)} {
		for _, line := range strings.Split(text, "\n") {
			if n, _, _ := strings.Cut(line, ":"); n == name {
				return helperapi.Result{}, fmt.Errorf("the name %s is already used on %s", name, "this server")
			}
		}
	}
	args := []string{"--create-home", "--shell", "/bin/bash", "--comment", access.PanelComment}
	if uid := newAccountUID(string(passwd), rootFile("home"), name); uid > 0 {
		args = append(args, "--uid", strconv.Itoa(uid))
	}
	if role == "admin" {
		g := ""
		for _, c := range access.AdminGroups {
			if strings.Contains("\n"+string(group), "\n"+c+":") {
				g = c
				break
			}
		}
		if g == "" {
			return helperapi.Result{}, fmt.Errorf("no sudo, wheel or admin group exists here, so there is no admin role to give")
		}
		args = append(args, "--groups", g)
	}
	kept := keptKeys(rootFile("home"), name)
	if res, err := run(ctx, "useradd", append(args, "--", name)...); err != nil {
		return res, err
	}
	out := []string{"created " + name + " (" + role + "): " + createdNote(kept)}
	if role == "admin" {
		out = append(out, "sudo asks for a password and "+name+" has none: set one on the server with `sudo passwd "+name+"` before it can run commands as root")
	}
	return helperapi.Result{Output: out}, nil
}

// keptKeys says whether a home folder that a removed account of this name
// left behind still holds SSH keys. The new account gets that folder back,
// and those keys log in at once.
func keptKeys(homeDir, name string) bool {
	fi, err := os.Lstat(filepath.Join(homeDir, name, ".ssh", "authorized_keys"))
	return err == nil && fi.Size() > 0
}

func createdNote(kept bool) string {
	if kept {
		return "no password, but the home folder kept from before still has SSH keys, and they can log in now; check them on the Accounts page and remove any that shouldn't"
	}
	return "no password and no key yet, so nobody can log in as it until a key is added"
}

// newAccountUID picks the new account's number, so that files a removed
// account left in /home never become someone else's. A kept home folder
// of the same name gives its owner's number back if that is free;
// otherwise the number is one past every account's and every owner of a
// folder in /home. 0 leaves the choice to useradd.
func newAccountUID(passwd, homeDir, name string) int {
	const first, nobody = 1000, 65534
	used, top := map[int]bool{}, first-1
	note := func(uid int) {
		if uid >= first && uid < 60000 && uid != nobody && uid > top {
			top = uid
		}
	}
	for _, line := range strings.Split(passwd, "\n") {
		if f := strings.Split(line, ":"); len(f) > 2 {
			if uid, err := strconv.Atoi(f[2]); err == nil {
				used[uid] = true
				note(uid)
			}
		}
	}
	owners := map[string]int{}
	entries, _ := os.ReadDir(homeDir)
	for _, e := range entries {
		if fi, err := os.Lstat(filepath.Join(homeDir, e.Name())); err == nil && fi.IsDir() {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok {
				owners[e.Name()] = int(st.Uid)
				note(int(st.Uid))
			}
		}
	}
	if uid, ok := owners[name]; ok && uid >= first && uid < 60000 && !used[uid] {
		return uid
	}
	if len(owners) == 0 || top+1 >= 60000 {
		return 0
	}
	return top + 1
}

// sshdSettings is what sshd says its settings are; empty when it can't be
// asked.
func sshdSettings(ctx context.Context) access.SSH {
	st := access.SSH{}
	if out, err := execx.Run(ctx, execx.Options{}, "sshd", "-T"); err == nil {
		access.ApplySSHDConfig(&st, string(out))
	}
	return st
}

// keysFileRefusal refuses a key change when sshd reads keys from somewhere
// other than ~/.ssh/authorized_keys: the panel's change would go to a file
// sshd never looks at.
func keysFileRefusal(st access.SSH) error {
	if access.DefaultKeysFile(st.KeysFile) {
		return nil
	}
	return fmt.Errorf("sshd reads keys from %s, which the panel doesn't read or write; change keys on the server", st.KeysFile)
}

// accountRemove removes an account the panel created, keeping its home
// folder and files: nothing is deleted.
func accountRemove(ctx context.Context, name string) (helperapi.Result, error) {
	u, err := person(name)
	if err != nil {
		return helperapi.Result{}, err
	}
	if !u.CreatedByPanel {
		return helperapi.Result{}, fmt.Errorf("%s wasn't created from the panel, so the panel won't remove it (userdel on the server does)", name)
	}
	if u.Admin {
		shadow, _ := os.ReadFile(rootFile("etc/shadow"))
		passwd, _ := os.ReadFile(rootFile("etc/passwd"))
		group, _ := os.ReadFile(rootFile("etc/group"))
		all := access.ParseAccounts(string(passwd), string(group))
		access.ApplyShadow(all, string(shadow), time.Now().Unix()/86400)
		if !otherAdminCanSignIn(ctx, all, name) {
			return helperapi.Result{}, fmt.Errorf("%s is the only admin who can log in; removing it would shut everyone out", name)
		}
	}
	if res, err := run(ctx, "userdel", "--", name); err != nil {
		return res, err
	}
	return helperapi.Result{Output: []string{"removed " + name + "; its home folder " + u.Home + " is kept"}}, nil
}
