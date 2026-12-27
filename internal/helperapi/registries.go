package helperapi

import (
	"strings"
	"time"
)

// Registry is a sign-in to a container registry as everybody but root may
// know it: never its token (internal/regauth).
type Registry struct {
	// Image is the image it is for, or the start of the names it is for.
	Image string    `json:"image"`
	User  string    `json:"user"`
	Added time.Time `json:"added"`
	// Problem is why it failed the last time; "" when it worked.
	Problem string `json:"problem,omitempty"`
}

// Covers reports whether a sign-in is meant for image (without a tag): the
// same one, or one under it.
func (r Registry) Covers(image string) bool {
	return image == r.Image || strings.HasPrefix(image, r.Image+"/")
}

// ImageLook is what CmdImageLook is asked: the digest of image:tag, or with
// Newest the newest version after it and that one's digest. The answer's
// output is the version and the digest, or nothing if none is newer.
type ImageLook struct {
	Image  string `json:"image"`
	Tag    string `json:"tag"`
	Newest bool   `json:"newest,omitempty"`
}
