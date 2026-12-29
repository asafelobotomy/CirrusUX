package gateway

import (
	"testing"

	"cirrusux/internal/helperapi"
)

// A listing's order reaches the server: the gateway once dropped sort and
// down, so a big folder was always cut by name.
func TestListingKeepsItsOrder(t *testing.T) {
	q := ActionReq{Action: "files_list", Args: map[string]string{"file": "/srv/media", "sort": "size", "down": "1", "nonsense": "x"}}
	snap := awakeSnap()
	snap.Features = []string{helperapi.ModFiles}
	got, _, err := q.Validate(&snap)
	if err != nil {
		t.Fatal(err)
	}
	if got.Args["sort"] != "size" || got.Args["down"] != "1" || got.Args["nonsense"] != "" {
		t.Fatalf("args = %v", got.Args)
	}
}
