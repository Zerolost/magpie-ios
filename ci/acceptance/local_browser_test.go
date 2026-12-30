package plugin

import (
	"context"
	"encoding/json"
	"github.com/yetone/magpie/internal/settings"
	"io/fs"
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
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	t.Log("installed")
	h, _, err := mobileProviderFor(ctx, name)
	check(err)
	t.Log("initialized")
	for _, s := range strings.Split(os.Getenv("TEST_METHODS"), ",") {
		index, e := strconv.Atoi(s)
		check(e)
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
