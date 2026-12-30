package plugin

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type mobileBrowserLink struct {
	address   string
	state     string
	host      string
	path      string
	deadline  time.Time
	active    bool
	confirmed bool
}

func mobileBindBrowser(ids []string, address string) {
	if len(ids) == 0 || len(address) > 16384 {
		return
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return
	}
	for _, name := range []string{"response_type", "state", "code_challenge_method", "code_challenge", "redirect_uri"} {
		if len(q[name]) != 1 || q.Get(name) == "" {
			return
		}
	}
	if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
		return
	}
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || back.Scheme != "http" || back.User != nil || back.Fragment != "" || back.RawQuery != "" || back.ForceQuery || back.Port() == "" || (back.Hostname() != "localhost" && back.Hostname() != "127.0.0.1") {
		return
	}
	switch u.Host + u.EscapedPath() {
	case "auth.openai.com/oauth/authorize", "auth.openai.com/api/accounts/authorize":
		if back.EscapedPath() != "/auth/callback" {
			return
		}
	case "accounts.google.com/o/oauth2/v2/auth":
		if back.EscapedPath() != "/oauth2callback" && back.EscapedPath() != "/oauth-callback" {
			return
		}
	default:
		return
	}
	mobileHTTPServers.Lock()
	defer mobileHTTPServers.Unlock()
	for _, id := range ids {
		s := mobileHTTPServers.byID[id]
		if s == nil || s.access != "" || s.listener.Addr().String() != net.JoinHostPort("127.0.0.1", back.Port()) {
			continue
		}
		s.mu.Lock()
		if s.browser == nil {
			s.browser = &mobileBrowserLink{address: address, host: back.Host, path: back.EscapedPath(), state: q.Get("state"), deadline: time.Now().Add(10 * time.Minute)}
		}
		s.mu.Unlock()
		return
	}
}

func mobileBindPageBrowser(ids []string, out any) {
	reply, ok := out.(*IOSModuleResponse)
	if !ok || len(ids) == 0 || reply.Status != 200 || len(reply.Body) > 65536 {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(reply.Body)
	if err != nil {
		return
	}
	var result struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(raw, &result) == nil {
		mobileBindBrowser(ids, result.URL)
	}
}

func IOSMarkPluginLogin(address string, enabled bool) bool {
	return mobileMarkBrowser(address, enabled, enabled)
}

func IOSConfirmBrowser(address string) bool {
	return mobileMarkBrowser(address, true, false)
}

func mobileMarkBrowser(address string, confirmed, enabled bool) bool {
	mobileHTTPServers.Lock()
	defer mobileHTTPServers.Unlock()
	for _, s := range mobileHTTPServers.byID {
		s.mu.Lock()
		b := s.browser
		match := b != nil && b.address == address && time.Now().Before(b.deadline)
		if match {
			b.active = enabled
			b.confirmed = confirmed
		}
		s.mu.Unlock()
		if match {
			return true
		}
	}
	return false
}

func (s *mobileHTTPServer) matchesBrowser(r *http.Request) bool {
	if r.Method != http.MethodGet || r.URL.IsAbs() || r.Header.Get("Origin") != "" {
		return false
	}
	b := s.browser
	if b == nil || !b.confirmed || time.Now().After(b.deadline) || !strings.EqualFold(r.Host, b.host) || r.URL.EscapedPath() != b.path {
		return false
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 || q.Get("state") != b.state || len(q["code"]) != 1 || q.Get("code") == "" || q.Has("error") {
		return false
	}
	return true
}

func (s *mobileHTTPServer) browserReturn(w http.ResponseWriter, r *http.Request, status int) bool {
	if status < 200 || status >= 300 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.matchesBrowser(r) || !s.browser.active {
		return false
	}
	s.browser = nil
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Location", "magpie-ios-login://complete")
	w.WriteHeader(http.StatusSeeOther)
	return true
}
