package regauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/registry"
)

// Add tries a sign-in and stores it, in the place of one for the same name.
// One the registry refuses isn't stored.
func (s Store) Add(ctx context.Context, image, user, token string) error {
	image = strings.TrimSuffix(image, "/")
	switch {
	case !imageRe.MatchString(image) || !strings.ContainsAny(strings.Split(image, "/")[0], ".:"):
		return fmt.Errorf("%q: write the image with its registry and without a version, like ghcr.io/owner/app", image)
	case !userRe.MatchString(user):
		return fmt.Errorf("%q isn't a user name", user)
	case !tokenRe.MatchString(token) || len(token) > 8<<10:
		return errors.New("the token must be one line without spaces")
	}
	host, _, _ := strings.Cut(image, "/")
	service, err := s.Client.TryLogin(ctx, host, user, token)
	if err != nil {
		return err
	}
	box, err := s.Box()
	if err != nil {
		return err
	}
	locked, err := box.Seal(secretName(image), token)
	if err != nil {
		return err
	}
	all, err := s.read()
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(e Entry) bool { return e.Image == image })
	all = append(all, Entry{Registry: helperapi.Registry{Image: image, User: user, Added: s.Now()}, Token: locked, Service: service})
	slices.SortFunc(all, func(a, b Entry) int { return strings.Compare(a.Image, b.Image) })
	return s.write(all)
}

// Remove forgets a sign-in.
func (s Store) Remove(image string) error {
	all, err := s.read()
	if err != nil {
		return err
	}
	left := slices.DeleteFunc(slices.Clone(all), func(e Entry) bool { return e.Image == strings.TrimSuffix(image, "/") })
	if len(left) == len(all) {
		return fmt.Errorf("there is no sign-in for %s", image)
	}
	return s.write(left)
}

// PullFile writes the sign-in for one image where docker and podman read it:
// config.json in a new folder. dir is "" when the image has none. done removes it.
func (s Store) PullFile(image string) (dir string, done func(), err error) {
	none := func() {}
	in, err := s.For(image)
	if err != nil || in == nil {
		return "", none, err
	}
	if err := os.MkdirAll(s.RunDir, 0o700); err != nil {
		return "", none, err
	}
	dir, err = os.MkdirTemp(s.RunDir, "pull-") // 0700
	if err != nil {
		return "", none, err
	}
	done = func() { os.RemoveAll(dir) }
	type login struct {
		Auth string `json:"auth"`
	}
	host, _, _ := strings.Cut(image, "/")
	l := login{base64.StdEncoding.EncodeToString([]byte(in.User + ":" + in.Token))}
	auths := map[string]login{host: l}
	if host == "docker.io" {
		auths["https://index.docker.io/v1/"] = l // docker's name for it
	}
	b, err := json.Marshal(map[string]any{"auths": auths})
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "config.json"), b, 0o600)
	}
	if err != nil {
		done()
		return "", none, err
	}
	return dir, done, nil
}

// refusal is how docker and podman say that an image may not be read.
var refusal = regexp.MustCompile(`(?i)unauthorized|denied|authentication required|forbidden|repository [^ ]+ not found`)

// unknown is how they say that there is no such version. Without a sign-in,
// a private image can look like that too.
var unknown = regexp.MustCompile(`(?i)manifest unknown`)

// PullFailed puts what docker or podman said about a refused download in
// words, and notes it. in says whether a sign-in was used.
func (s Store) PullFailed(image string, in bool, err error) error {
	switch {
	case !refusal.MatchString(err.Error()) && (in || !unknown.MatchString(err.Error())):
		return err
	case in:
		return s.failed(image, ErrRefused)
	}
	return errors.New(Missing(image))
}

// Refused is what a person reads when a registry turned the sign-in for
// image down.
func Refused(image string) string {
	host, _, _ := strings.Cut(image, "/")
	return fmt.Sprintf("%s refused the sign-in for %s: its token is wrong, has expired or may not read this image. Add a new one on the server: sudo cirrusux-helper registry add %s USER", host, image, image)
}

// Missing is what a person reads when an image isn't there for everybody and
// the server has no sign-in for it.
func Missing(image string) string {
	return fmt.Sprintf("%s: there is no such image or version, or it is private. For a private image, add a sign-in on the server: sudo cirrusux-helper registry add %s USER", image, image)
}

// Look answers what the panel asks about a private image. latest is "" when
// nothing newer is there.
func (s Store) Look(ctx context.Context, q helperapi.ImageLook) (latest, digest string, err error) {
	image, tag := q.Image, q.Tag
	if !catalogue.ValidImage(image) || !catalogue.ValidTag(tag) {
		return "", "", errors.New("not an image and an exact version")
	}
	in, err := s.For(image)
	if err != nil {
		return "", "", err
	}
	if in == nil {
		return "", "", errors.New("this server has no sign-in for " + image)
	}
	c := s.Client
	c.SignIn = in
	latest = tag
	if q.Newest {
		tags, err := c.Tags(ctx, image)
		if err != nil {
			return "", "", s.failed(image, err)
		}
		if latest = registry.Newest(tag, tags); latest == "" {
			s.Note(image, "")
			return "", "", nil
		}
	}
	digest, err = c.Digest(ctx, image, latest)
	if err != nil {
		return "", "", s.failed(image, err)
	}
	s.Note(image, "")
	return latest, digest, nil
}

// failed notes a refused sign-in, and says so plainly.
func (s Store) failed(image string, err error) error {
	if !errors.Is(err, ErrRefused) {
		return err
	}
	s.Note(image, "refused by the registry")
	return errors.New(Refused(image))
}
