package files

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Request is one thing for the file manager to do, as the agent leaves it
// for the helper.
type Request struct {
	Job string `json:"job"`
	Op  string `json:"op"`
	// Path is what it is about; To is where a move goes.
	Path string `json:"path,omitempty"`
	To   string `json:"to,omitempty"`
	// Move takes the original away after a copy.
	Move bool `json:"move,omitempty"`
	// Match narrows a listing to names that hold it.
	Match string `json:"match,omitempty"`
	// Sort and Down are a listing's order (ListBy).
	Sort string `json:"sort,omitempty"`
	Down bool   `json:"down,omitempty"`
	// Was and Mode are permissions, before and after.
	Was  string `json:"was,omitempty"`
	Mode string `json:"mode,omitempty"`
	// Trash names something deleted; Confirm is its name again.
	Trash   string `json:"trash,omitempty"`
	Confirm string `json:"confirm,omitempty"`
	// By is who asked; Size is an upload's length.
	By   string `json:"by,omitempty"`
	Size int64  `json:"size,omitempty"`
	// From and Length are the part of a file to read. A From below zero
	// counts from the end; a Length of 0 is all the rest.
	From   int64 `json:"from,omitempty"`
	Length int64 `json:"length,omitempty"`
}

// WholeHeader is the whole file's size, when the agent sends a part of it.
const WholeHeader = "X-Cirrus-Whole"

// The operations.
const (
	OpPlaces  = "places"
	OpList    = "list"
	OpFolder  = "folder"
	OpMove    = "move"
	OpPermit  = "permit"
	OpDelete  = "delete"
	OpRestore = "restore"
	OpPurge   = "purge"
	OpGet     = "get"
	OpPut     = "put"
	OpPart    = "part"
	OpSizes   = "sizes"
	OpCopy    = "copy"
)

// ParseRequest reads a request, refusing anything it doesn't know.
func ParseRequest(raw []byte, job string) (Request, error) {
	var q Request
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&q); err != nil {
		return q, fmt.Errorf("file request: %v", err)
	}
	if q.Job != job {
		return q, errors.New("file request: made for another job")
	}
	if len(q.By) > 200 || len(q.Match) > 255 || len(q.Sort) > 20 || q.Size < 0 || q.Length < 0 {
		return q, errors.New("file request: a value is too long")
	}
	return q, nil
}

// Do runs a request that isn't an upload or a download.
func (r Rules) Do(q Request, accounts func() []Account, now time.Time) (any, string, error) {
	switch q.Op {
	case OpPlaces:
		return r.Overview(accounts()), "", nil
	case OpList:
		l, err := r.ListBy(q.Path, q.Match, q.Sort, q.Down)
		return l, "", err
	case OpFolder:
		return nil, "made " + q.Path, r.MakeFolder(q.Path)
	case OpMove:
		return nil, "moved " + q.Path + " to " + q.To, r.Move(q.Path, q.To)
	case OpPermit:
		return nil, q.Path + " is " + q.Mode + " now", r.Permit(q.Path, q.Was, q.Mode)
	case OpDelete:
		return nil, "deleted " + q.Path, r.Delete(q.Path, q.Trash, q.By, now)
	case OpRestore:
		p, err := r.Restore(q.Trash, q.To)
		return nil, "put back " + p, err
	case OpPurge:
		p, err := r.Purge(q.Trash, q.Confirm)
		return nil, "deleted " + p + " for good", err
	}
	return nil, "", fmt.Errorf("unknown file operation %q", q.Op)
}
