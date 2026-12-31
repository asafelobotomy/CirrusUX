package catalogue

import (
	"errors"
	"fmt"
	"strconv"
)

// Where an app answers: on its port for the whole network, and if the owner
// chooses so, over HTTPS on the tailnet (Options.Tailnet) or only on the
// server itself (Options.Local).

// loopback is where a port is published that only the server may reach.
const loopback = "127.0.0.1"

// checkAddress checks the owner's choices about it.
func (o Options) checkAddress(a App) error {
	if !o.Local && o.Tailnet == 0 {
		return nil
	}
	main := a.MainPort()
	if main.Protocol == "udp" {
		return errors.New("its main port isn't a web page")
	}
	if o.Tailnet == 0 {
		return nil
	}
	if o.Tailnet < 1024 || o.Tailnet > 65535 {
		return fmt.Errorf("the HTTPS port %d must be 1024–65535", o.Tailnet)
	}
	for _, p := range a.Ports {
		host := p.Host
		if v, ok := o.Ports[p.Name]; ok {
			host = v
		}
		if host == o.Tailnet && p.Protocol != "udp" {
			return fmt.Errorf("the HTTPS port %d is the app's own port %s: pick another", o.Tailnet, p.Name)
		}
	}
	return nil
}

// address is the app's HTTPS address on the tailnet, for {{url:name}}; ""
// while it has none.
func (o Options) address(h Host) string {
	if o.Tailnet == 0 || h.TailnetName == "" {
		return ""
	}
	return "https://" + h.TailnetName + ":" + strconv.Itoa(o.Tailnet)
}
