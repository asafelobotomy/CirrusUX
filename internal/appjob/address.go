package appjob

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/tailnet"
)

// An app's HTTPS address on the tailnet (internal/tailnet), if the owner
// chose one: it goes up once the app answers, and comes down with it.

// Tailnet is what publishes; tests replace it.
type Tailnet interface {
	Info(ctx context.Context) tailnet.Info
	Free(ctx context.Context, port int) error
	Change(ctx context.Context, had, want tailnet.Served) error
}

const tailnetTime = time.Minute

// served is how a plan with these choices is published.
func (e *Env) served(p catalogue.Plan, o catalogue.Options) tailnet.Served {
	if o.Tailnet == 0 {
		return tailnet.Served{}
	}
	main := p.App.MainPort()
	scheme := "http"
	if main.HTTPS {
		scheme = "https+insecure" // its own certificate names nobody
	}
	return tailnet.Served{Port: o.Tailnet, Target: scheme + "://" + e.hostAddr(p, main)}
}

// hostAddr is where the server itself reaches one of an app's ports.
func (e *Env) hostAddr(p catalogue.Plan, port catalogue.Port) string {
	bind := e.Host.BindAddress
	for _, pm := range p.Ports {
		if pm.Name == port.Name {
			bind = pm.Bind
		}
	}
	return net.JoinHostPort(probeHost(bind), strconv.Itoa(hostPortOf(p, port)))
}

// publish changes an app's address on the tailnet from had to want.
func (e *Env) publish(ctx context.Context, st *Status, had, want tailnet.Served) error {
	if had == want {
		return nil
	}
	if e.Tailnet == nil {
		return errors.New("this server can't publish on a tailnet")
	}
	if want.Port != 0 {
		e.step(st, "Publishing "+st.Name+" over HTTPS on your tailnet", "")
	}
	ctx, cancel := context.WithTimeout(ctx, tailnetTime)
	defer cancel()
	return e.Tailnet.Change(ctx, had, want)
}

// checkTailnet says why an app can't have the HTTPS port its new choices
// name. One it has already isn't asked about again.
func (e *Env) checkTailnet(had, want int) error {
	if want == 0 || want == had {
		return nil
	}
	if e.Tailnet == nil {
		return errors.New("this server can't publish on a tailnet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if i := e.Tailnet.Info(ctx); i.Problem != "" {
		return errors.New(i.Problem)
	}
	if err := e.Tailnet.Free(ctx, want); err != nil {
		return err
	}
	if !e.PortFree(want, "tcp") {
		return fmt.Errorf("port %d is already in use on the server: pick another for HTTPS", want)
	}
	return nil
}

// tailnetName is the server's name there, for an app that is published: as
// Tailscale gives it now or, while it can't say, as it was.
func (e *Env) tailnetName(app string) string {
	if e.Tailnet != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if n := e.Tailnet.Info(ctx).Name; n != "" {
			return n
		}
	}
	rec, err := e.record(app)
	if err != nil {
		return ""
	}
	u, err := url.Parse(rec.URL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// urlOf is the address a record keeps for these choices.
func (e *Env) urlOf(app string, o catalogue.Options) string {
	if o.Tailnet == 0 {
		return ""
	}
	return tailnet.Info{Name: e.tailnetName(app)}.URL(o.Tailnet)
}
