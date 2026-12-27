package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

func TestIOSNPMRaccoonChatTransport(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("MAGPIE_TEST_RACCOON_TGZ"))
	if err != nil {
		t.Fatal(err)
	}
	if err := iosNPMVerifyIntegrity(data, iosNPMDist{Integrity: "sha512-Wai+JSj0333hk7QNAAVGLwnIFFyZJ2rsMzqXJ0aVz12pmKtacJja6oaeBdAYX4HXb/xeUDNDLUotnpeeMUFRHQ=="}); err != nil {
		t.Fatal(err)
	}
	files, err := iosNPMTarballFiles(data)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	manifest := iosNPMManifestMap(files["package.json"])
	b := IOSPackageBundle{Name: iosNPMString(manifest["name"]), Version: iosNPMString(manifest["version"]), Manifest: manifest, ManifestData: files["package.json"], Files: files, Entry: iosNPMModuleEntry(manifest, files)}
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+IOSNPMBundleDigest(b))
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := BuildIOSPluginBundle(root, b, "magpie.generated.cjs"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	old := mobileProviderClient
	defer func() { mobileProviderClient = old }()
	const model = "sn-deepseek-v4-1-flash-1214"
	var chats int
	mobileProviderClient = &http.Client{Transport: mobileTraceRoundTrip(func(req *http.Request) (*http.Response, error) {
		content := "application/json"
		var answer string
		switch {
		case strings.HasSuffix(req.URL.Path, "/model_catalog"):
			answer = `{"data":{"categories":[{"models":[{"name":"` + model + `"}]}]}}`
		case strings.HasSuffix(req.URL.Path, "/chat/completions"):
			var params struct {
				Model  string
				Stream bool
			}
			if req.Method != "POST" || req.Header.Get("X-Client-Os-Version") == "" || req.Header.Get("X-Client-Os-Version") != iosRuntimeOSRelease() || req.Header.Get("Authorization") != "Bearer offline-fixture" || json.NewDecoder(req.Body).Decode(&params) != nil || !strings.HasSuffix(params.Model, model) {
				return nil, fmt.Errorf("incomplete outbound chat")
			}
			chats++
			answer = `{"model":"rewritten-by-upstream","choices":[{"message":{"content":"收到"}}]}`
			if params.Stream {
				content = "text/event-stream"
				answer = "data: " + answer + "\n\ndata: [DONE]\n\n"
			}
		default:
			return nil, fmt.Errorf("unexpected outbound operation")
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(answer)), Header: http.Header{"Content-Type": {content}}, Request: req}, nil
	})}
	vm, err := mobileOpen(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := vm.call(ctx, "providerInit", map[string]any{"spec": root}, &ids); err != nil || len(ids) != 1 || ids[0] != "raccoon" {
		t.Fatalf("init: %v %v", ids, err)
	}
	for _, stream := range []bool{false, true} {
		payload := map[string]any{"provider": "raccoon", "authAccount": "offline", "auth": map[string]any{"type": "oauth", "access": "offline-fixture", "expires": time.Now().Add(time.Hour).UnixMilli()}, "fetchPair": true}
		var opts struct{ Fetch bool }
		if err := vm.call(ctx, "providerLoad", payload, &opts); err != nil || !opts.Fetch {
			t.Fatalf("load: %v", err)
		}
		payload["fetchRequest"] = map[string]any{"method": "POST", "url": "https://offline.invalid/api/web/llm/v2/chat/completions", "body": fmt.Sprintf(`{"model":"%s","messages":[{"role":"user","content":"hi"}],"stream":%t}`, model, stream)}
		var out struct{ Response *mobileFetchResponse }
		if err := vm.call(ctx, "providerFetch", payload, &out); err != nil || out.Response == nil {
			t.Fatalf("fetch stream=%t chats=%d: %v", stream, chats, err)
		}
		req, _ := http.NewRequestWithContext(ctx, "POST", "https://offline.invalid/api/web/llm/v2/chat/completions", nil)
		res, err := out.Response.httpResponse(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || !strings.Contains(string(body), model) || !strings.Contains(string(body), "收到") || stream != strings.Contains(string(body), "data: [DONE]") {
			t.Fatalf("bad reply stream=%t status=%d bytes=%d", stream, res.StatusCode, len(body))
		}
	}
	if chats != 2 {
		t.Fatalf("got %d chat requests", chats)
	}
	t.Run("Checkin", func(t *testing.T) {
		entry, err := AddExact(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = Remove(ctx, entry.Spec) }()
		const key = "raccoon#2"
		if err := mobileStoreAuth(ctx, "raccoon", key, map[string]any{"type": "oauth", "access": "offline-checkin", "expires": time.Now().Add(time.Hour).UnixMilli()}, false); err != nil {
			t.Fatal(err)
		}
		var providers []Provider
		if err := Call(ctx, "providers", map[string]any{"off": []string{"raccoon"}}, &providers); err != nil || len(providers) != 1 || !providers[0].Checkin || !providers[0].Usage || !providers[0].Actions {
			t.Fatalf("missing bundled capabilities: %v", err)
		}
		var bills, settingsReads, onboarding, unexpected int
		mobileProviderClient = &http.Client{Transport: mobileTraceRoundTrip(func(req *http.Request) (*http.Response, error) {
			var answer string
			status := 200
			switch {
			case strings.HasSuffix(req.URL.Path, "/model_catalog"):
				answer = `{"data":{"categories":[{"models":[{"name":"` + model + `"}]}]}}`
			case req.Header.Get("Authorization") != "Bearer offline-checkin":
				unexpected++
				return nil, fmt.Errorf("wrong account")
			case req.URL.Path == "/api/web/points/v2/bills" && req.Method == "GET" && req.URL.Query().Get("type") == "income":
				bills++
				answer = `{"data":{"items":[]}}`
			case req.URL.Path == "/api/web/office/v3/setting_info" && req.Method == "GET":
				settingsReads++
				answer = `{"data":{"daily_point_claim":{"enabled":true,"status":"claimable"}}}`
				if settingsReads == 2 {
					answer = `{"data":{"daily_point_claim":{"enabled":true,"status":"claimed"}}}`
				} else if settingsReads == 3 {
					status, answer = 403, `{"code":403}`
				}
			case req.URL.Path == "/api/web/desktop/v1/login/points/grant" && req.Method == "POST":
				onboarding++
				answer = `{"data":{"granted":true,"popup":{"points":37}}}`
			default:
				unexpected++
				return nil, fmt.Errorf("unexpected outbound operation")
			}
			return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(answer)), Header: http.Header{"Content-Type": {"application/json"}}, Request: req}, nil
		})}
		for i, want := range []string{"captcha", "done", "failed"} {
			got, err := AccountCheckin(ctx, "raccoon", key)
			if err != nil || got.Outcome != want || got.Message == "" || i == 0 && (got.Credit != 37 || !strings.Contains(got.Message, "领取")) || i > 0 && got.Credit != 0 {
				t.Fatalf("checkin #%d: outcome=%q credit=%v error=%v", i, got.Outcome, got.Credit, err)
			}
		}
		if unexpected != 0 || bills != 5 || settingsReads != 3 || onboarding != 1 || Auths("raccoon")[key]["onboardingSettled"] != true {
			t.Fatalf("unexpected=%d bills=%d settings=%d grants=%d", unexpected, bills, settingsReads, onboarding)
		}
	})
}
