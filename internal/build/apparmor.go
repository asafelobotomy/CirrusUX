package build

import _ "embed"

// AppArmorProfile is the AppArmor profile build steps run with under
// Podman. Podman's own stops a step's processes from stopping each other:
// with no-new-privileges the kernel adds the runtime's label to theirs, and
// its rule no longer matches. Ours is the same but for a rule that does.
const AppArmorProfile = "cirrusux-build"

// AppArmorText is that profile's source, for apparmor_parser.
//
//go:embed cirrusux-build.apparmor
var AppArmorText string
