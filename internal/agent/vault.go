package agent

import (
	"context"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

// collectVault asks the helper which secrets it keeps; never for a value.
func (c *Collector) collectVault(ctx context.Context, s *snapshot.Snapshot, errf func(string, ...any)) {
	if len(c.Helper) == 0 {
		return
	}
	if err := c.helper(ctx, helperapi.CmdVaultList, &s.Vault); err != nil {
		errf("vault: %v", err)
	}
}
