package plugin

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"
)

func (s *mobileHTTPServer) dispatchPage(w http.ResponseWriter, r *http.Request, event mobileHTTPEvent, account **mobilePageAccount) bool {
	host, port, err := net.SplitHostPort(r.Host)
	_, bound, _ := net.SplitHostPort(s.listener.Addr().String())
	if err != nil || port != bound || (host != "127.0.0.1" && !strings.EqualFold(host, "localhost")) || r.URL.IsAbs() || r.Header.Get("Origin") != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	select {
	case s.pageBusy <- struct{}{}:
		defer func() { <-s.pageBusy }()
	default:
		http.Error(w, "busy", http.StatusTooManyRequests)
		return false
	}
	raw, err := json.Marshal(event)
	if err != nil {
		http.Error(w, "invalid callback", http.StatusBadRequest)
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	h := s.page
	h.mu.Lock()
	defer h.mu.Unlock()
	select {
	case <-s.closed:
		http.Error(w, "expired", http.StatusGone)
		return false
	default:
	}
	*account = s.pageRegistration(r)
	h.vm.pageAccount = *account
	defer func() { h.vm.pageAccount = nil }()
	payload := map[string]any{"server": s.id, "raw": string(raw), "register": *account != nil}
	if err := h.vm.call(ctx, "moduleCallback", payload, nil); err != nil {
		http.Error(w, "callback failed", http.StatusBadGateway)
		return false
	}
	s.mu.Lock()
	pending := s.waiting[event.ID] != nil
	s.mu.Unlock()
	if pending {
		http.Error(w, "no callback reply", http.StatusBadGateway)
		return false
	}
	return true
}

func mobileClosePageCallbacks(h *mobileProviderRuntime) {
	if h == nil {
		return
	}
	var ids []string
	mobileHTTPServers.Lock()
	for id, s := range mobileHTTPServers.byID {
		if s.page == h {
			ids = append(ids, id)
		}
	}
	mobileHTTPServers.Unlock()
	for _, id := range ids {
		mobileHTTPClose(id)
	}
}
