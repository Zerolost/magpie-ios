package plugin

import (
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestMobileProviderSystemReturn(t *testing.T) {
	id := uuid.NewString()
	if _, err := mobileHTTPListen(id, "0", ""); err != nil {
		t.Fatal(err)
	}
	defer mobileHTTPClose(id)
	mobileHTTPServers.Lock()
	server := mobileHTTPServers.byID[id]
	mobileHTTPServers.Unlock()
	_, port, _ := strings.Cut(server.listener.Addr().String(), ":")
	cb := "http://localhost:" + port + "/auth/callback"
	address := "https://auth.openai.com/oauth/authorize?response_type=code&code_challenge_method=S256&code_challenge=fixture&state=expected&redirect_uri=" + url.QueryEscape(cb)
	ids := []string{id}
	mobileBindBrowser(ids, address+"&state=another")
	if IOSMarkPluginLogin(address+"&state=another", true) {
		t.Fatal("ambiguous state accepted")
	}
	mobileBindBrowser([]string{uuid.NewString()}, address)
	if IOSMarkPluginLogin(address, true) {
		t.Fatal("mismatched listener accepted")
	}
	mobileBindBrowser(ids, address)
	if IOSMarkPluginLogin(address+"&extra=field", true) || !IOSMarkPluginLogin(address, true) {
		t.Fatal("unexpected login matching")
	}
	check := func(route string, status int, want bool) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", route, nil)
		r.Host = "localhost:" + port
		if server.browserReturn(w, r, status) != want {
			t.Fatal("unexpected return decision")
		}
		if want && (w.Code != 303 || w.Header().Get("Location") != "magpie-ios-login://complete" || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store" || w.Body.Len() != 0) {
			t.Fatal("unsafe handoff")
		}
	}
	good := "/auth/callback?code=test&state=expected"
	check(good, 400, false)
	check(good+"&state=other", 200, false)
	check(good+"&error=denied", 200, false)
	check("/auth/callback?code=test&state=other", 200, false)
	check("/else?code=test&state=expected", 200, false)
	if !IOSMarkPluginLogin(address, false) {
		t.Fatal("cancel")
	}
	check(good, 200, false)
	if !IOSMarkPluginLogin(address, true) {
		t.Fatal("resume")
	}
	check(good, 200, true)
	check(good, 200, false)
	mobileHTTPClose(id)
	if IOSMarkPluginLogin(address, true) {
		t.Fatal("stale listener")
	}
}

func TestMobileProviderPageAccountBoundary(t *testing.T) {
	a := mobilePageAccount{provider: "sample", existing: map[string]map[string]any{"sample": {"key": "fixture-old", "accountId": "old"}}}
	const body = `{"type":"api","key":"fixture-new","accountId":"new"}`
	if a.stage("sample", body) || a.stage("other", body) || a.stage("sample#../other", body) || a.stage("sample#2", "{}") || a.auth != nil {
		t.Fatal("invalid account accepted")
	}
	if !a.stage("sample#2", body) || a.stage("sample#3", body) || a.key != "sample#2" {
		t.Fatal("one callback must add at most one record")
	}
}
