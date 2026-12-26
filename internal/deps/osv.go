package deps

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// OSV is the public database's address for many questions at once.
const OSV = "https://api.osv.dev/v1/querybatch"

// batch is how many packages go in one question.
const batch = 500

// Finding is a package with the ids of what is known against it.
type Finding struct {
	Package
	IDs []string `json:"ids"`
}

// Check asks the database at addr about pkgs, and returns those with
// something known against them, in the order given.
func Check(ctx context.Context, client *http.Client, addr string, pkgs []Package) ([]Finding, error) {
	out := []Finding{}
	for len(pkgs) > 0 {
		n := min(len(pkgs), batch)
		ids, err := ask(ctx, client, addr, pkgs[:n])
		if err != nil {
			return nil, err
		}
		for i, got := range ids {
			if len(got) > 0 {
				out = append(out, Finding{pkgs[i], got})
			}
		}
		pkgs = pkgs[n:]
	}
	return out, nil
}

func ask(ctx context.Context, client *http.Client, addr string, pkgs []Package) ([][]string, error) {
	type pkg struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	}
	type query struct {
		Package pkg    `json:"package"`
		Version string `json:"version"`
	}
	var q struct {
		Queries []query `json:"queries"`
	}
	for _, p := range pkgs {
		q.Queries = append(q.Queries, query{pkg{p.Name, p.Ecosystem}, p.Version})
	}
	body, _ := json.Marshal(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "CirrusUX")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the database couldn't be reached")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the database answered %d", res.StatusCode)
	}
	var a struct {
		Results []struct {
			Vulns []struct {
				ID string `json:"id"`
			} `json:"vulns"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&a); err != nil || len(a.Results) != len(pkgs) {
		return nil, fmt.Errorf("the database's answer couldn't be read")
	}
	out := make([][]string, len(pkgs))
	for i, r := range a.Results {
		// More than a page of them is left at the first page: the
		// package is flagged either way.
		for _, v := range r.Vulns {
			if len(out[i]) < 20 {
				out[i] = append(out[i], v.ID)
			}
		}
	}
	return out, nil
}
