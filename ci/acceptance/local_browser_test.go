package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/yetone/magpie/internal/settings"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLocalBrowserFixture(t *testing.T) {
	dir := os.Getenv("TEST_LOCAL_BUNDLE")
	if dir == "" {
		t.SkipNow()
	}
	name := os.Getenv("TEST_PROVIDER_ID")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	files := map[string][]byte{}
	size := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 4<<20 || size > 16<<20 {
			return fs.ErrInvalid
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		size += len(raw)
		files[filepath.ToSlash(rel)] = raw
		return nil
	})
	check(err)
	meta := iosNPMManifestMap(files["package.json"])
	pkg := IOSPackageBundle{Name: iosNPMString(meta["name"]), Version: iosNPMString(meta["version"]), Manifest: meta, ManifestData: files["package.json"], Entry: iosNPMModuleEntry(meta, files), Files: files}
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+IOSNPMBundleDigest(pkg))
	check(os.MkdirAll(root, 0700))
	if p := os.Getenv("TEST_LOCAL_RUNTIME"); p != "" {
		b, e := os.ReadFile(p)
		check(e)
		mobileWrapper = string(b)
	}
	mobileWrapper = `const offlineIO=mobileIO
` + strings.ReplaceAll(mobileWrapper, "mobileIO(", "checkedOfflineIO(") + `
function checkedOfflineIO(op,...args){
  if(['fetch','socketConnect','socketListen','socketTLS','workerStart','workerRun'].includes(op))throw Error('fixture network disabled')
  return offlineIO(op,...args)
}`
	check(BuildIOSPluginBundle(root, pkg, "magpie.generated.cjs"))
	list, err := json.Marshal(List{Plugins: []Entry{{Spec: root}}})
	check(err)
	check(os.WriteFile(ListPath(), list, 0600))
	ctx, cancel := context.WithTimeout(context.Background(), 105*time.Second)
	defer cancel()
	t.Log("installed")
	h, _, err := mobileProviderFor(ctx, name)
	check(err)
	t.Log("initialized")
	for _, s := range strings.Split(os.Getenv("TEST_METHODS"), ",") {
		index, e := strconv.Atoi(s)
		check(e)
		if os.Getenv("TEST_PAGE_FLOW") == "1" {
			var info struct{ URL string }
			var page IOSModuleResponse
			check(h.call(ctx, "moduleHTTP", map[string]any{"fixtureStart": true}, &page))
			data, decodeErr := base64.StdEncoding.DecodeString(page.Body)
			check(decodeErr)
			check(json.Unmarshal(data, &info))
			if os.Getenv("TEST_BROWSER") == "system" {
				if !IOSMarkPluginLogin(info.URL, true) {
					t.Fatal("system handoff failed")
				}
			} else if os.Getenv("TEST_BROWSER") != "unconfirmed" && !IOSConfirmBrowser(info.URL) {
				t.Fatal("page handoff failed")
			}
			u, e := url.Parse(info.URL)
			if e != nil || u.Scheme != "https" || u.Query().Get("state") == "" {
				t.Fatal("invalid page response")
			}
			back, e := url.Parse(u.Query().Get("redirect_uri"))
			check(e)
			if back.Scheme != "http" || (back.Hostname() != "localhost" && back.Hostname() != "127.0.0.1") || back.Port() == "" || back.User != nil {
				t.Fatal("expected local return")
			}
			mobileHTTPServers.Lock()
			owned := false
			for _, server := range mobileHTTPServers.byID {
				if server.listener.Addr().String() == "127.0.0.1:"+back.Port() {
					owned = true
				}
			}
			mobileHTTPServers.Unlock()
			if !owned {
				t.Fatal("missing page listener")
			}
			client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			for i, state := range []string{"wrong", u.Query().Get("state")} {
				req, e := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+back.Port()+back.EscapedPath()+"?code=fixture-only&state="+url.QueryEscape(state), nil)
				check(e)
				req.Host = back.Host
				res, e := client.Do(req)
				if e != nil {
					t.Fatal("callback not processed")
				}
				res.Body.Close()
				t.Log("page callback", res.StatusCode)
				want := []int{400, 200}[i]
				if i == 0 && len(Auths(name)) != 0 {
					t.Fatal("rejected callback saved account")
				}
				if i == 1 && os.Getenv("TEST_BROWSER") == "system" {
					want = 303
					if res.Header.Get("Location") != "magpie-ios-login://complete" {
						t.Fatal("missing browser handoff")
					}
				}
				if res.StatusCode != want {
					t.Fatal("unexpected page callback status")
				}
			}
			check(h.call(ctx, "fixturePageEnd", map[string]any{}, nil))
			count := 1
			if os.Getenv("TEST_BROWSER") == "unconfirmed" {
				count = 0
			}
			t.Log("page records", len(Auths(name)))
			if len(Auths(name)) != count {
				t.Fatal("page registration failed")
			}
			IOSPackageRuntimeChanged(root)
			fresh, _, reloadErr := mobileProviderFor(ctx, name)
			check(reloadErr)
			if fresh == h || len(Auths(name)) != count {
				t.Fatal("page restart persistence")
			}
			t.Log("page restart passed")
			return
		}
		a, e := Authorize(ctx, name, index, nil, NewAccount)
		if e != nil {
			t.Errorf("start %d: %v", index, e)
			continue
		}
		if a.Session == "" {
			t.Fatal("missing session")
		}
		u, e := url.Parse(a.URL)
		if e != nil || u.Scheme != "https" || u.Host == "" {
			t.Error("invalid redirect")
		} else {
			q := u.Query()
			t.Logf("method %d: %s state=%d s256=%t challenge=%d", index, a.Method, len(q.Get("state")), q.Get("code_challenge_method") == "S256", len(q.Get("code_challenge")))
		}
		if os.Getenv("TEST_FINISH") == "1" {
			defer CancelAuthorization(a.Session)
			if e != nil || u.Query().Get("state") == "" {
				t.Fatal("invalid state")
			}
			back, err := url.Parse(u.Query().Get("redirect_uri"))
			check(err)
			if back.Scheme != "http" || (back.Hostname() != "localhost" && back.Hostname() != "127.0.0.1") || back.Port() == "" || back.User != nil {
				t.Fatal("expected local callback")
			}
			mobileOAuthSessions.Lock()
			registered := mobileOAuthSessions.byID[a.Session]
			mobileOAuthSessions.Unlock()
			owned := false
			mobileHTTPServers.Lock()
			for _, id := range registered.listeners {
				if server := mobileHTTPServers.byID[id]; server != nil && server.listener.Addr().String() == "127.0.0.1:"+back.Port() {
					owned = true
				}
			}
			mobileHTTPServers.Unlock()
			if !owned {
				t.Fatal("no registered callback listener")
			}
			expected := 200
			if os.Getenv("TEST_BROWSER") == "system" {
				if !IOSMarkPluginLogin(a.URL, true) {
					t.Fatal("provider handoff failed")
				}
				expected = 303
			}
			replies := make(chan [2]int, 1)
			go func() {
				client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				var codes [2]int
				for i, state := range []string{"wrong", u.Query().Get("state")} {
					req, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+back.Port()+back.EscapedPath()+"?code=fixture-only&state="+url.QueryEscape(state), nil)
					if err != nil {
						break
					}
					req.Host = back.Host
					res, err := client.Do(req)
					if err != nil {
						break
					}
					codes[i] = res.StatusCode
					if res.StatusCode == 303 && res.Header.Get("Location") != "magpie-ios-login://complete" {
						codes[i] = -1
					}
					res.Body.Close()
				}
				replies <- codes
			}()
			wait, stop := context.WithTimeout(ctx, 36*time.Second)
			_, err = Finish(wait, a.Session, "")
			stop()
			codes := <-replies
			t.Log("callback status", codes, "saved", len(Auths(name)))
			check(err)
			if codes != [2]int{400, expected} || len(Auths(name)) != 1 {
				t.Fatal("callback integrity")
			}
			if _, err := Finish(ctx, a.Session, ""); err == nil {
				t.Fatal("callback replay")
			}
			IOSPackageRuntimeChanged(root)
			fresh, _, err := mobileProviderFor(ctx, name)
			check(err)
			if fresh == h || len(Auths(name)) != 1 {
				t.Fatal("restart persistence")
			}
			t.Log("replay rejected, runtime reload passed")
			return
		}
		CancelAuthorization(a.Session)
		if h.vm.pendingListeners != nil {
			t.Error("active registration left behind")
		}
		mobileHTTPServers.Lock()
		n := len(mobileHTTPServers.byID)
		mobileHTTPServers.Unlock()
		if n != 0 {
			t.Error("listener leak", n)
		}
		if len(Auths(name)) != 0 {
			t.Error("unexpected auth persistence")
		}
	}
}
