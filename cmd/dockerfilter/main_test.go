package main

import (
	"bytes"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestLogs(t *testing.T) {
	for target, want := range map[string]bool{
		"/v1.43/containers/jellyfin/logs?stdout=1&stderr=1&tail=200": true,
		"/containers/jellyfin/logs?follow=0&tail=10":                 true,
		"/containers/jellyfin/logs?follow=1":                         false,
		"/containers/jellyfin/logs?follow=true":                      false,
	} {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		if allow(r) != want {
			t.Errorf("%s: allowed = %v", target, !want)
		}
	}
}

func TestAllow(t *testing.T) {
	ok := []string{
		"POST /containers/kavita/restart",
		"POST /v1.47/containers/abc/stop?t=10",
		"POST /containers/abc/start",
		"GET /containers/json?all=1",
		"GET /v1.47/containers/json",
		"GET /containers/abc123def456/json",
		"GET /_ping",
		"GET /containers/abc/stats?stream=false&one-shot=true",
	}
	denied := []string{
		"POST /containers/create",
		"GET /containers/abc/logs?follow=1",
		"GET /containers/abc/archive",
		"GET /containers/abc/stats",
		"GET /containers/abc/stats?stream=true",
		"GET /images/json",
		"DELETE /containers/abc",
		"GET /containers/../images/json",
		"POST /v1.47/containers/abc/exec",
		"POST /containers/abc/kill",
		"POST /containers/abc/pause",
		"POST /containers/abc/update",
		"POST /containers/abc/restart?signal=KILL",
		"POST /containers/../images/create/start",
		"PUT /containers/abc/archive",
		"POST /v1.23/containers/abc/start",
		"POST /v1.9/containers/abc/start",
	}
	for _, s := range ok {
		if !allow(req(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
	for _, s := range denied {
		if allow(req(s)) {
			t.Errorf("%s should be denied", s)
		}
	}
	withBody := req("POST /containers/abc/start")
	withBody.ContentLength = 20
	if allow(withBody) {
		t.Error("a POST with a body should be denied")
	}
}

func req(s string) *http.Request {
	method, target, _ := strings.Cut(s, " ")
	return httptest.NewRequest(method, target, nil)
}

func TestNoEngineYetIsSaidOnceAndPlainly(t *testing.T) {
	var said bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&said, nil)))
	defer slog.SetDefault(old)

	e := &engine{socket: "/var/run/docker.sock"}
	gone := &net.OpError{Op: "dial", Net: "unix", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ENOENT}}
	for range 3 {
		w := httptest.NewRecorder()
		e.failed(w, httptest.NewRequest(http.MethodGet, "/containers/json", nil), gone)
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status %d", w.Code)
		}
	}
	if got := said.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "no container engine is set up yet") || strings.Contains(got, "docker.sock") || strings.Contains(got, "level=WARN") {
		t.Errorf("logged: %s", got)
	}
	// Once it has answered, a new failure is news again, and one that isn't
	// a missing socket is a warning with the reason.
	said.Reset()
	if err := e.answered(&http.Response{Header: http.Header{}, Body: http.NoBody, Request: httptest.NewRequest(http.MethodGet, "/_ping", nil)}); err != nil {
		t.Fatal(err)
	}
	e.failed(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/_ping", nil), syscall.ECONNREFUSED)
	if got := said.String(); !strings.Contains(got, "level=WARN") || !strings.Contains(got, "connection refused") {
		t.Errorf("logged: %s", got)
	}
}
