package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/budget"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/gwbudget"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/usage"
)

func TestIOSFriendKeys(t *testing.T) {
	sandboxHome(t)
	t.Setenv("MAGPIE_IOS_GATEWAY", "1")
	t.Setenv("MAGPIE_ADDR", "127.0.0.1:3425")
	if err := settings.Save(settings.Settings{}); err != nil {
		t.Fatal(err)
	}
	budget.Forget()
	t.Cleanup(budget.Forget)
	t.Cleanup(gwbudget.Limit(budget.Limiter{}))
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "fixture", Chat: "http://127.0.0.1:1/v1", Models: []string{"visible", "hidden"}}); err != nil {
		t.Fatal(err)
	}
	var mux *http.ServeMux = http.NewServeMux()
	callerKeyRoutes(mux)
	type reply struct {
		Keys   []access.Key
		Secret string
	}
	post := func(action, body string, want int) reply {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/caller-keys/"+action, strings.NewReader(body)))
		var out reply
		if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("%s returned %d, expected %d and a valid reply", action, w.Code, want)
		}
		return out
	}
	owner := post("add-key", `{"name":"Magpie iOS"}`, 200)
	post("add-key", `{"name":" ","iosFriend":true}`, 400)
	post("add-key", `{"name":"X","iosFriend":true,"group":"family"}`, 400)
	post("add-key", `{"name":"X","iosFriend":true,"secret":"existing"}`, 400)
	added := post("add-key", `{"name":"Magpie iOS","iosFriend":true}`, 200)
	if len(added.Keys) != 2 || added.Secret != "" || !added.Keys[1].Off || !added.Keys[1].IOSFriend || added.Keys[0].IOSFriend {
		t.Fatal("unsafe creation")
	}
	id := added.Keys[1].ID
	change := `{"iosFriend":true,"key":"` + id + `"`
	for _, action := range []string{"copy-key", "remove-key", "off-key"} {
		post(action, `{"iosFriend":true,"key":"`+owner.Keys[0].ID+`"}`, 400)
	}
	post("on-key", change+`}`, 400)
	post("copy-key", change+`}`, 400)
	second := post("add-key", `{"name":"Other","iosFriend":true}`, 200)
	if len(second.Keys) != 3 || second.Keys[2].ID == id {
		t.Fatal("friend keys share an identity")
	}
	other := `{"iosFriend":true,"key":"` + second.Keys[2].ID + `"`
	post("models-key", other+`,"models":["relay/hidden"]}`, 200)
	post("on-key", other+`}`, 200)
	otherSecret := post("copy-key", other+`}`, 200).Secret
	post("models-key", change+`,"models":["relay/visible"]}`, 200)
	post("limit-key", change+`,"limit":{"period":"total","tokens":100}}`, 200)
	post("rename-key", change+`,"name":"Alex"}`, 200)
	post("on-key", change+`}`, 200)
	secret := post("copy-key", change+`}`, 200).Secret
	who, ok := access.Authenticate(secret)
	if !ok || secret == owner.Secret || who.KeyID != id || who.KeyName != "Alex" || !who.MCPOff() || !who.Allows("relay/visible") || who.Allows("relay/hidden") || !who.Limited() {
		t.Fatal("friend identity or permissions changed")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/caller-keys", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), owner.Secret) || !strings.Contains(w.Body.String(), `"iosFriend":true`) {
		t.Fatal("unexpected saved key list")
	}
	var api http.Handler = gateway.New().IOSShare()
	call := func(method, path, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "https://100.64.0.2:3425"+path, strings.NewReader(`{"model":"relay/visible","messages":[]}`))
		r.RemoteAddr = "100.64.0.3:50000"
		r.Header.Set("Authorization", "Bearer "+key)
		out := httptest.NewRecorder()
		api.ServeHTTP(out, r)
		if out.Code != want {
			t.Fatalf("%s %s returned %d, expected %d", method, path, out.Code, want)
		}
		return out.Body.String()
	}
	call("GET", "/api/caller-keys", secret, 404)
	models := call("GET", "/v1/models", secret, 200)
	if !strings.Contains(models, "relay/visible") || strings.Contains(models, "relay/hidden") {
		t.Fatal("model scope was not enforced")
	}
	usage.Append(usage.Record{Time: time.Now(), CallerKeyID: id, Provider: "relay", Model: "visible", Input: 100, Status: 200})
	budget.Forget()
	call("POST", "/v1/chat/completions", secret, 429)
	post("off-key", change+`}`, 200)
	call("GET", "/v1/models", secret, 401)
	post("on-key", change+`}`, 200)
	post("models-key", change+`,"models":["relay/*"]}`, 200)
	if !strings.Contains(call("GET", "/v1/models", secret, 200), "relay/hidden") {
		t.Fatal("provider grant ignored")
	}
	post("models-key", change+`,"models":[]}`, 200)
	call("GET", "/v1/models", secret, 403)
	post("remove-key", change+`}`, 200)
	call("GET", "/v1/models", secret, 401)
	call("GET", "/v1/models", owner.Secret, 200)
	otherModels := call("GET", "/v1/models", otherSecret, 200)
	if otherSecret == owner.Secret || otherSecret == secret || strings.Contains(otherModels, "relay/visible") || !strings.Contains(otherModels, "relay/hidden") {
		t.Fatal("changing one friend affected the other")
	}
	if s := settings.Load(); s.LAN || len(s.CORSOrigins) != 0 {
		t.Fatal("sharing settings changed")
	}
}
