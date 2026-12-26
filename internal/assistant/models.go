package assistant

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Models asks the API which models it has (GET /models).
func (c *Client) Models(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+"/models", nil)
	if err != nil {
		return nil, err
	}
	c.sign(req)
	if c.Key != "" && strings.Contains(c.Base, "anthropic.com") {
		// Anthropic lists models for its own header, not a bearer key.
		req.Header.Set("x-api-key", c.Key)
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	resp, err := c.client(15 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, &APIError{Status: resp.StatusCode}
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, errors.New("the answer was not a list of models")
	}
	var ids []string
	for _, m := range out.Data {
		if id := strings.TrimPrefix(m.ID, "models/"); id != "" && len(id) <= 200 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// ollamaRoot is where Ollama's own API is, next to its OpenAI-style one.
func (c *Client) ollamaRoot() string {
	return strings.TrimSuffix(strings.TrimRight(c.Base, "/"), "/v1")
}

// OllamaModel is a model an Ollama server has on disk.
type OllamaModel struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// OllamaModels lists what an Ollama server has, with sizes.
func (c *Client) OllamaModels(ctx context.Context) ([]OllamaModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.ollamaRoot()+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client(15 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, &APIError{Status: resp.StatusCode}
	}
	var out struct {
		Models []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, errors.New("the answer was not Ollama's list of models")
	}
	list := []OllamaModel{}
	for _, m := range out.Models {
		list = append(list, OllamaModel{Name: m.Name, Bytes: m.Size})
	}
	return list, nil
}

// PullProgress is one step of a download.
type PullProgress struct {
	Status    string `json:"status"`
	Completed int64  `json:"completed,omitempty"`
	Total     int64  `json:"total,omitempty"`
}

// OllamaPull has an Ollama server download a model, reporting as it goes.
// It returns when the download ends; ending ctx stops it, and Ollama picks
// it up where it left off next time.
func (c *Client) OllamaPull(ctx context.Context, model string, progress func(PullProgress)) error {
	body, _ := json.Marshal(map[string]any{"model": model, "stream": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ollamaRoot()+"/api/pull", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client(0).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return &APIError{Status: resp.StatusCode}
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	done := false
	for sc.Scan() {
		var line struct {
			PullProgress
			Error string `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil {
			continue
		}
		if line.Error != "" {
			return errors.New(line.Error)
		}
		done = line.Status == "success"
		progress(line.PullProgress)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if !done {
		return errors.New("the download ended before it finished")
	}
	return nil
}
