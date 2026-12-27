package gateway

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/regauth"
	"cirrusux/internal/registry"
)

// Images that aren't public. Their sign-ins are root's, on the server, and
// never come here (internal/regauth): the server asks the registry, and the
// gateway gets the version and digest. Public images it asks about itself.

// privateWait is how long the server has to answer; its helper gives up
// after 30 seconds.
const privateWait = 45 * time.Second

// isPrivate reports whether the server has a sign-in for an image.
func (s *Server) isPrivate(image string) bool {
	snap := s.store.Snapshot()
	return snap != nil && snap.AppsHost != nil && slices.ContainsFunc(snap.AppsHost.Registries, func(r helperapi.Registry) bool { return r.Covers(image) })
}

// imageDigest is the digest a version has at its registry now.
func (s *Server) imageDigest(ctx context.Context, image, tag string) (string, error) {
	if s.isPrivate(image) {
		_, digest, err := s.lookPrivate(ctx, image, tag, false)
		return digest, err
	}
	digest, err := s.registry.Digest(ctx, image, tag)
	return digest, notPublic(image, err)
}

// newerImage is the version after tag and its digest; both are empty when
// there is none.
func (s *Server) newerImage(ctx context.Context, image, tag string) (latest, digest string, err error) {
	if s.isPrivate(image) {
		return s.lookPrivate(ctx, image, tag, true)
	}
	tags, err := s.registry.Tags(ctx, image)
	if err != nil {
		return "", "", notPublic(image, err)
	}
	if latest = registry.Newest(tag, tags); latest == "" {
		return "", "", nil
	}
	if digest, err = s.registry.Digest(ctx, image, latest); err != nil {
		return "", "", notPublic(image, err)
	}
	return latest, digest, nil
}

// notPublic says what to do about an image that may be private.
func notPublic(image string, err error) error {
	if errors.Is(err, registry.ErrNotPublic) {
		return errors.New(regauth.Missing(image))
	}
	return err
}

// lookPrivate has the server ask, and waits for its answer. It never wakes
// the server for it.
func (s *Server) lookPrivate(ctx context.Context, image, tag string, newest bool) (latest, digest string, err error) {
	snap := s.store.Snapshot()
	if msg := s.agentRefuses("image_look", snap); msg != "" {
		return "", "", errors.New(msg)
	}
	if v := s.power.View(time.Now(), snap); v.State != "awake" {
		return "", "", errors.New("this image is private, and only " + s.serverName() + " has the sign-in for it. Wake it first.")
	}
	ctx, cancel := context.WithTimeout(ctx, privateWait)
	defer cancel()
	c := &Command{ActionReq: ActionReq{Action: "image_look", Args: map[string]string{"image": image, "tag": tag, "newest": strconv.FormatBool(newest)}},
		Label: "Looked up " + image, ReadOnly: true}
	s.queue.Add(c)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		now, ok := s.queue.Get(c.ID)
		switch {
		case !ok:
			return "", "", errors.New(s.serverName() + " gave no answer")
		case now.State == "failed":
			return "", "", errors.New(now.Error)
		case now.State == "done" && len(now.Output) == 0 && newest:
			return "", "", nil
		case now.State == "done":
			if len(now.Output) != 2 || !catalogue.ValidPin(now.Output[0], now.Output[1]) {
				return "", "", errors.New(s.serverName() + "'s answer isn't a version and a digest")
			}
			return now.Output[0], now.Output[1], nil
		}
		select {
		case <-ctx.Done():
			return "", "", errors.New(s.serverName() + " took too long to answer")
		case <-tick.C:
		}
	}
}
