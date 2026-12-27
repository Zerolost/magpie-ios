package main

import (
	"context"
	"encoding/json"
	"github.com/yetone/magpie/internal/netproxy"
	"net"
	"net/netip"
	"strings"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
	"testing"
)

func TestIOSPrivateNodeSettings(t *testing.T) {
	for _, host := range []string{"", "https://control.example.org", "https://head.example.org:9999/control"} {
		c := tailSettings{Hostname: "magpie-ios", ControlURL: host}
		if !c.valid() {
			t.Fatal(host)
		}
	}
	for _, host := range []string{"http://control.example.org", "https://auth:pass@control.example.org", "https://control.example.org?a=1", "https://x/#abc", "https://"} {
		c := tailSettings{Hostname: "magpie-ios", ControlURL: host}
		if c.valid() {
			t.Fatal(host)
		}
	}
	r := &tailRuntime{}
	req := tailRequest{Op: "connect", AuthKey: "transient-test-only", tailSettings: tailSettings{Hostname: "magpie-ios", SharePort: 1111}}
	if r.command(t.TempDir(), req).Error == "" {
		t.Fatal("must not share on connect")
	}
	for _, op := range []string{"disconnect", "status", "logout", "invalid"} {
		req.Op = op
		b, err := json.Marshal(r.command("", req))
		if err != nil || strings.Contains(string(b), req.AuthKey) {
			t.Fatal("leaked sign-in material")
		}
	}
}
func TestIOSPrivateRouting(t *testing.T) {
	ip := netip.MustParseAddr("100.65.8.4")
	st := &ipnstate.Status{BackendState: "Running", AuthURL: "https://example.com/private", Peer: map[key.NodePublic]*ipnstate.PeerStatus{{}: {ID: "n1", HostName: "box", DNSName: "box.example.ts.net.", ExitNodeOption: true, TailscaleIPs: []netip.Addr{ip}}}}
	out, route := tailSnapshot(st, tailSettings{})
	if len(out.Peers) != 1 || out.AuthURL != "" || out.Peers[0].ID != "n1" || !out.Peers[0].Exit {
		t.Fatal("invalid private device snapshot")
	}
	route.Routes = []netip.Prefix{netip.MustParsePrefix("10.82.0.0/16")}
	for _, host := range []string{"100.65.8.4", "Box.EXAMPLE.ts.net.", "10.82.3.5", "fd7a:115c:a1e0::5"} {
		if _, ok := route.Match(host); !ok {
			t.Fatal(host)
		}
	}
	for _, host := range []string{"127.0.0.1", "::1", "example.org", "10.83.3.5", "169.254.169.254", "box.example.ts.net.evil.example"} {
		if _, ok := route.Match(host); ok {
			t.Fatal(host)
		}
	}
	route.Exit = true
	if _, ok := route.Match("example.org"); !ok {
		t.Fatal("missing exit")
	}
	if _, ok := route.Match("127.0.0.1"); ok {
		t.Fatal("routed loopback")
	}
	runtime := &tailRuntime{}
	routed := ""
	route.Dial = func(_ context.Context, _, target string) (net.Conn, error) {
		routed = target
		return nil, net.ErrClosed
	}
	runtime.route.Store(route)
	_, err := runtime.proxyDial(context.Background(), "tcp", "box.example.ts.net:8443")
	if err != net.ErrClosed || routed != "100.65.8.4:8443" {
		t.Fatal("private target fell through")
	}
	runtime.route.Store((*netproxy.IOSTailRoute)(nil))
	if _, err = runtime.proxyDial(context.Background(), "tcp", "box.example.ts.net:8443"); err == nil {
		t.Fatal("stale proxy")
	}
}
