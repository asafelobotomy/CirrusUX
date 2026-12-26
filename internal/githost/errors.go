// Package githost keeps bare Git repositories in one folder and answers
// questions about them by running the system git binary, always with a
// fixed argument list, a time limit and an output limit. It knows nothing
// about sign-in or the audit log: the gateway does that.
package githost

// Kind says what sort of failure it is, so the gateway can pick an HTTP
// status. Each code has one (codes.json).
type Kind string

const (
	Invalid     Kind = "invalid"     // the request doesn't make sense
	SignIn      Kind = "signin"      // who is asking isn't known
	Denied      Kind = "denied"      // it is known, and may not do this
	NotFound    Kind = "notfound"    // no such repository, ref or path
	Exists      Kind = "exists"      // the name is taken, or nothing to do
	Busy        Kind = "busy"        // another change is running on the repository
	TooLarge    Kind = "toolarge"    // more than the server takes
	Unavailable Kind = "unavailable" // the server has no room for it now
	Timeout     Kind = "timeout"     // git took too long
	Failed      Kind = "failed"      // git itself failed; details are in the log
	Internal    Kind = "internal"    // the gateway failed; details are in the log
)

// Error is a failure with a code and a message fit to show a person.
type Error struct {
	Code Code
	Kind Kind
	Msg  string
	// stderr is git's own message, for callers that show part of it
	// (import). Never shown whole: it can name paths and settings.
	stderr string
}

// Error is the message with its code last: "There's no repository called
// notes (CG-301)". The panel finds the code there and links it.
func (e *Error) Error() string { return e.Msg + " (" + string(e.Code) + ")" }
