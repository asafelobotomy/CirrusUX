package gateway

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/files"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

// The file manager's gateway side (docs/FILES.md). Looking, moving and
// deleting are ordinary actions the server runs. Uploads and downloads
// stream between the browser and the agent through the gateway, which holds
// neither. The helper on the server decides what a path may lead to; the
// checks here only save it the trip.

func init() {
	name := func(a map[string]string) string { return path.Base(a["file"]) }
	add := func(action string, spec actionSpec) {
		check := spec.check
		spec.check = func(a map[string]string, snap *snapshot.Snapshot) error {
			if snap == nil || !slices.Contains(snap.Features, helperapi.ModFiles) {
				return errors.New("the file manager isn't switched on for this server (FILES=yes in its helper.env; see docs/FILES.md)")
			}
			if check == nil {
				return nil
			}
			return check(a, snap)
		}
		actionSpecs[action] = spec
	}
	file := func(a map[string]string, _ *snapshot.Snapshot) error { return files.CleanPath(a["file"]) }
	trash := func(a map[string]string, _ *snapshot.Snapshot) error {
		if !files.TrashRe.MatchString(a["trash"]) {
			return errors.New("pick a deleted file")
		}
		return nil
	}
	add("files_places", actionSpec{readOnly: true, label: func(map[string]string) string { return "Looked at the drives" }})
	add("files_list", actionSpec{readOnly: true, check: file, label: func(a map[string]string) string { return "Opened " + a["file"] }})
	add("files_folder", actionSpec{check: file, label: func(a map[string]string) string { return "Made the folder " + a["file"] }})
	add("files_move", actionSpec{
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if err := file(a, snap); err != nil {
				return err
			}
			if a["to"] == a["file"] {
				return errors.New("that is where it is already")
			}
			return files.CleanPath(a["to"])
		},
		label: func(a map[string]string) string {
			if path.Dir(a["to"]) == path.Dir(a["file"]) {
				return "Renamed " + a["file"] + " to " + path.Base(a["to"])
			}
			return "Moved " + a["file"] + " to " + a["to"]
		},
		undo: func(a map[string]string) *ActionReq {
			return &ActionReq{Action: "files_move", Args: map[string]string{"file": a["to"], "to": a["file"]}}
		},
	})
	add("files_permit", actionSpec{
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if !files.ModeRe.MatchString(a["mode"]) || !files.ModeRe.MatchString(a["was"]) {
				return errors.New("permissions are three digits, such as 755")
			}
			return file(a, snap)
		},
		label: func(a map[string]string) string {
			return "Changed who can use " + a["file"] + " (" + a["was"] + " to " + a["mode"] + ")"
		},
		undo: func(a map[string]string) *ActionReq {
			return &ActionReq{Action: "files_permit", Args: map[string]string{"file": a["file"], "was": a["mode"], "mode": a["was"]}}
		},
	})
	add("files_delete", actionSpec{
		check: file,
		label: func(a map[string]string) string { return "Deleted " + a["file"] + " (kept in Deleted files)" },
		undo: func(a map[string]string) *ActionReq {
			return &ActionReq{Action: "files_restore", Args: map[string]string{"trash": a["trash"], "file": a["file"]}}
		},
	})
	// to: another name in the same folder, when its own was taken meanwhile.
	add("files_restore", actionSpec{
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if to := a["to"]; to != "" && (files.CleanPath(to) != nil || files.CleanPath(a["file"]) != nil || path.Dir(to) != path.Dir(a["file"])) {
				return errors.New("a deleted file goes back to the folder it was in")
			}
			return trash(a, snap)
		},
		label: func(a map[string]string) string {
			if a["to"] != "" && a["to"] != a["file"] {
				return "Put back " + a["file"] + " as " + path.Base(a["to"])
			}
			return "Put back " + cmp.Or(a["file"], "a deleted file")
		},
	})
	// Like the archive's, a real deletion: the name typed again, no undo.
	add("files_purge", actionSpec{
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if a["confirm"] == "" || a["confirm"] != name(a) {
				return errors.New("type the name exactly to confirm")
			}
			return trash(a, snap)
		},
		label: func(a map[string]string) string { return "Deleted " + name(a) + " for good" },
	})
	actionSpecs["transfers"] = actionSpec{readOnly: true, label: func(map[string]string) string { return "Read the transfer history" }}
	actionSpecs["sleep_now"] = actionSpec{label: func(map[string]string) string { return "Put {server} to sleep" }}
}

// finishFileArgs adds what the panel doesn't get to choose: who asked, and
// the name a deleted file is kept under.
func finishFileArgs(q *ActionReq, who string) {
	if q.Args == nil || !strings.HasPrefix(q.Action, "files_") {
		return
	}
	q.Args["by"] = who
	if q.Action == "files_delete" {
		q.Args["trash"] = newTrashID(time.Now())
	}
}

func newTrashID(now time.Time) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return now.UTC().Format("20060102-150405-") + hex.EncodeToString(b)
}
