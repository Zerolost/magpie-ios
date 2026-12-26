package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/netproxy"
	"tailscale.com/ipn/store/mem"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

func TestIOSPrivateNodePair(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	netns.SetEnabled(false)
	t.Cleanup(func() { netns.SetEnabled(true) })
	control := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"), DNSConfig: &tailcfg.DNSConfig{Proxied: true}, MagicDNSDomain: "private.ts.net", Logf: logger.Discard}
	control.HTTPTestServer = httptest.NewUnstartedServer(control)
	control.HTTPTestServer.Start()
	t.Cleanup(control.HTTPTestServer.Close)
	start := func(name string) *tsnet.Server {
		node := &tsnet.Server{Dir: t.TempDir(), ControlURL: control.HTTPTestServer.URL, Hostname: name, Store: new(mem.Store), Ephemeral: true, UserLogf: logger.Discard, Logf: logger.Discard}
		t.Cleanup(func() { node.Close() })
		if _, err := node.Up(ctx); err != nil {
			t.Fatal(err)
		}
		health := node.Sys().HealthTracker.Get()
		socket := node.Sys().MagicSock.Get()
		for {
			if report := socket.GetLastNetcheckReport(ctx); report != nil && report.PreferredDERP != 0 && !health.GetDERPRegionReceivedTime(report.PreferredDERP).IsZero() {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
		return node
	}
	service := start("office")
	ip, _ := service.TailscaleIPs()
	endpoint := fmt.Sprintf("%s:8312", ip)
	ln, err := service.Listen("tcp", endpoint)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Host != "office:8312" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, "private-model")
	})}
	go srv.Serve(ln)
	defer srv.Close()
	phone := start("magpie-ios")
	local, err := phone.LocalClient()
	if err != nil {
		t.Fatal(err)
	}
	r := &tailRuntime{server: phone, client: local, cfg: tailSettings{Hostname: "magpie-ios"}}
	defer func() {
		netproxy.IOSSetTailRoute(nil)
		if r.proxy != nil {
			r.proxy.Close()
		}
	}()
	st := r.command(t.TempDir(), tailRequest{Op: "status"})
	if st.Error != "" || st.State != "Running" || len(st.Peers) != 1 {
		t.Fatalf("unexpected pair state %s %s", st.State, st.Error)
	}
	dest, ok := r.route.Load().Match("office")
	if !ok || dest != ip.String() {
		t.Fatal("device name not mapped")
	}
	t.Setenv("MAGPIE_IOS_GATEWAY", "1")
	client := &http.Client{Transport: netproxy.Dispatch(&http.Transport{}), Timeout: 10 * time.Second}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(netproxy.With(ctx, "direct"), "GET", "http://office:8312/v1/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || string(data) != "private-model" {
		t.Fatal("private HTTP response mismatch")
	}
	if conn, err := phone.MagpieDial(ctx, "tcp", "192.0.2.1:80"); err == nil {
		conn.Close()
		t.Fatal("missing route leaked")
	}
}
