package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/people"
)

// Who is on the gateway's tailnet, for the People page to offer.

// tailnetPeople are the logins with a device on the gateway's tailnet.
func (s *Server) tailnetPeople(ctx context.Context) []people.Request {
	out := []people.Request{}
	if s.cfg.Auth != "tailscale" || s.tailscaleStatus == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, err := s.tailscaleStatus(ctx)
	if err != nil {
		return out
	}
	return parseTailnet(b)
}

func tailscaleStatus(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
}

func parseTailnet(b []byte) []people.Request {
	out := []people.Request{}
	var st struct {
		User map[string]struct{ LoginName, DisplayName string }
	}
	if json.Unmarshal(b, &st) != nil {
		return out
	}
	for _, u := range st.User {
		// Tagged devices belong to nobody and have a made-up login.
		if l := strings.ToLower(u.LoginName); l != "" && l != "tagged-devices" {
			out = append(out, people.Request{Login: l, Name: u.DisplayName})
		}
	}
	slices.SortFunc(out, func(a, b people.Request) int { return cmp.Compare(a.Login, b.Login) })
	return out
}
