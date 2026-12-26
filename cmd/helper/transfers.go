package main

import (
	"context"
	"encoding/json"

	"cirrusux/internal/access"
	"cirrusux/internal/execx"
	"cirrusux/internal/helperapi"
)

// transfers is what SFTP and FTPS moved in the last month, from the
// journal: the newest 600 files, which fits an action's result.
func transfers(ctx context.Context) (helperapi.Result, error) {
	args := []string{"-o", "json", "--output-fields=SYSLOG_IDENTIFIER,_PID,MESSAGE", "--since=-31 days", "-n", "20000", "--no-pager", "--quiet"}
	for _, t := range access.TransferTags {
		args = append(args, "-t", t)
	}
	out, err := execx.Run(ctx, execx.Options{MaxOutput: 32 << 20}, "journalctl", args...)
	if err != nil {
		return helperapi.Result{}, err
	}
	list := access.ParseTransfers(string(out), 600)
	b, err := json.Marshal(list)
	for err == nil && len(b) > 180<<10 { // long paths: keep the newest
		list = list[:len(list)/2]
		b, err = json.Marshal(list)
	}
	return helperapi.Result{Output: []string{string(b)}}, err
}
