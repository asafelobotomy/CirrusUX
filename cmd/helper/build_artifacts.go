package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"cirrusux/internal/build"
	"cirrusux/internal/helperapi"
)

// reown gives the workspace and the cache back to the build user after a
// step that ran as root.
func (b *builder) reown() error {
	if err := chownTree(b.workspace(), build.UID, build.UID); err != nil {
		return err
	}
	if b.cache != "" {
		return chownTree(b.cache, build.UID, build.UID)
	}
	return nil
}

// agentOwner is who owns the agent's requests folder: the agent's user,
// which is the only one that needs to read a build's kept files. Tests
// replace it.
var agentOwner = func() (uid, gid int, ok bool) {
	fi, err := os.Stat(helperapi.RequestsDir)
	if err != nil {
		return 0, 0, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return int(st.Uid), int(st.Gid), true
}

// keepArtifacts packs the files the pipeline asks to keep, whether the
// steps passed or failed (a failed test's screenshots are worth having).
// The pack is for the agent to send to the gateway; nobody else on the
// server can read it. A problem here is logged and doesn't change the
// build's result.
func (b *builder) keepArtifacts() {
	patterns := b.req.Pipeline.Artifacts
	if len(patterns) == 0 {
		return
	}
	if _, err := os.Lstat(b.workspace()); err != nil {
		return // the build never got as far as a workspace
	}
	path := filepath.Join(b.dir, build.ArtifactsFile)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		b.logf("\nCouldn't keep the build's files: %v\n", err)
		return
	}
	files, err := build.Collect(b.workspace(), patterns, f, b.c.Build.artifactBytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	fi, serr := os.Stat(path)
	switch {
	case errors.Is(err, build.ErrArtifactsTooLarge):
		b.logf("\nThe files under artifacts: are over %d MB or %d files (BUILD_ARTIFACTS_MB), so none were kept.\n", b.c.Build.artifactBytes()>>20, build.MaxArtifactFiles)
	case err != nil || serr != nil:
		b.logf("\nCouldn't keep the build's files: %v\n", errors.Join(err, serr))
	case files == 0:
		b.logf("\nNo files matched artifacts:, so none were kept.\n")
	default:
		if uid, gid, ok := agentOwner(); ok {
			_ = os.Chown(path, uid, gid)
		}
		b.st.Artifacts = &build.Artifacts{Files: files, Bytes: fi.Size()}
		word := "files"
		if files == 1 {
			word = "file"
		}
		b.logf("\nKept %d %s (%d KB packed).\n", files, word, (fi.Size()+1023)>>10)
		return
	}
	os.Remove(path)
}

// readReports puts what the build's test results and coverage say in its
// status and log. It returns why the coverage fails the build, or "".
func (b *builder) readReports(failed bool) string {
	want := b.req.Pipeline.Reports
	if want == nil {
		return ""
	}
	if _, err := os.Lstat(b.workspace()); err != nil {
		return "" // the build never got as far as a workspace
	}
	r := build.ReadReports(b.workspace(), *want, b.hide)
	if failed && r.Tests == nil && r.Coverage == nil {
		return "" // it failed before there was anything to report
	}
	b.st.Reports = r
	b.logf("\n")
	if t := r.Tests; t != nil {
		b.logf("Tests: %d ran, %d failed, %d skipped.\n", t.Total-t.Skipped, t.Failed, t.Skipped)
	}
	if c := r.Coverage; c != nil {
		b.logf("Coverage: %.1f%% (%d of %d).\n", c.Percent(), c.Covered, c.Total)
	}
	if r.Problem != "" {
		b.logf("Reports: %s.\n", r.Problem)
	}
	return r.TooLow(want.MinCoverage)
}
