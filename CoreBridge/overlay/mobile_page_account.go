package plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type mobilePageAccount struct {
	provider string
	key      string
	auth     map[string]any
	existing map[string]map[string]any
}

func (s *mobileHTTPServer) pageRegistration(r *http.Request) *mobilePageAccount {
	if s.page == nil || len(s.page.providers) != 1 {
		return nil
	}
	s.mu.Lock()
	confirmed := s.matchesBrowser(r)
	s.mu.Unlock()
	if !confirmed {
		return nil
	}
	id := s.page.providers[0]
	if _, ok := s.page.vm.providerIDs[id]; !ok || id == "" || strings.Contains(id, "#") {
		return nil
	}
	return &mobilePageAccount{provider: id, existing: Auths(id)}
}

func (a *mobilePageAccount) stage(key, raw string) bool {
	if len(key) > 128 || ProviderOf(key) != a.provider || len(raw) > 16384 || key == "" {
		return false
	}
	if _, suffix, ok := strings.Cut(key, "#"); ok {
		if suffix == "" {
			return false
		}
		for _, c := range suffix {
			if (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && c != '-' && c != '_' {
				return false
			}
		}
	}
	var auth map[string]any
	if json.Unmarshal([]byte(raw), &auth) != nil || mobileString(auth["type"]) != "api" || mobileString(auth["key"]) == "" {
		return false
	}
	account := mobileString(auth["accountId"])
	if strings.TrimSpace(account) == "" || len(account) > 256 || strings.ContainsAny(account, "\x00\r\n") {
		return false
	}
	if prev := a.existing[key]; prev != nil {
		return mobileString(prev["accountId"]) == account && mobileString(prev["key"]) == mobileString(auth["key"])
	}
	for _, prev := range a.existing {
		if mobileString(prev["accountId"]) == account {
			return true
		}
	}
	if a.auth != nil {
		return false
	}
	a.key = key
	a.auth = map[string]any{"type": "api", "key": auth["key"], "accountId": account}
	if meta, ok := auth["metadata"].(map[string]any); ok {
		a.auth["metadata"] = meta
	}
	return true
}

func (a *mobilePageAccount) commit(ctx context.Context) error {
	return mobileWriteAuth(ctx, a.provider, a.key, a.auth, false, nil, true)
}
