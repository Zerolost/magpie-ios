package plugin

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/yetone/magpie/internal/lastgood"
	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/settings"
	"golang.org/x/net/http/httpguts"
)

const mobileProviderPackageLimit = 30 << 20

type mobileFetchInput struct {
	HTTP2          bool              `json:"http2"`
	ManualRedirect bool              `json:"manualRedirect"`
	Method         string            `json:"method"`
	Headers        map[string]string `json:"headers"`
	Body           string            `json:"body"`
	BodyBase64     string            `json:"bodyBase64"`
	Proxy          string            `json:"proxy"`
	TimeoutMS      int64             `json:"timeoutMs"`
}

func mobileProviderExport(raw json.RawMessage) string {
	var target string
	if json.Unmarshal(raw, &target) == nil {
		return strings.TrimSpace(target)
	}
	var conditions map[string]json.RawMessage
	if json.Unmarshal(raw, &conditions) != nil {
		return ""
	}
	for _, name := range []string{"import", "default"} {
		if json.Unmarshal(conditions[name], &target) == nil && strings.TrimSpace(target) != "" {
			return strings.TrimSpace(target)
		}
	}
	return ""
}

func mobileProviderEntry(spec string) (string, bool) {
	if !filepath.IsAbs(spec) {
		resolved, ok := IOSPackageTarget(spec)
		if !ok {
			return "", false
		}
		spec = resolved
	}
	if _, only := Middleware(spec); only {
		return "", false
	}
	if MobileKind(spec) != "" {
		return "", false
	}
	base := filepath.Join(settings.Dir(), "ios-plugins")
	if !filepath.IsAbs(base) {
		return "", false
	}
	rel, err := filepath.Rel(base, spec)
	if err != nil || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 1 || !strings.HasPrefix(parts[0], "bundle-") {
		return "", false
	}
	digest := strings.TrimPrefix(parts[0], "bundle-")
	if len(digest) != 64 {
		return "", false
	}
	for _, c := range digest {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", false
		}
	}
	rootInfo, err := os.Lstat(base)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	versionRoot := filepath.Join(base, parts[0])
	versionInfo, err := os.Lstat(versionRoot)
	if err != nil || !versionInfo.IsDir() || versionInfo.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	for _, part := range parts[1:] {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	info, err := os.Lstat(spec)
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	if info.Mode().IsRegular() {
		if info.Size() < 1 || info.Size() > mobileProviderPackageLimit {
			return "", false
		}
		ext := strings.ToLower(filepath.Ext(spec))
		if ext != ".js" && ext != ".cjs" && ext != ".mjs" {
			return "", false
		}
		return spec, true
	}
	if !info.IsDir() {
		return "", false
	}
	pkgPath := filepath.Join(spec, "package.json")
	pkgInfo, err := os.Lstat(pkgPath)
	if err != nil || !pkgInfo.Mode().IsRegular() || pkgInfo.Mode()&os.ModeSymlink != 0 || pkgInfo.Size() > mobileLimit {
		return "", false
	}
	pkgBytes, err := os.ReadFile(pkgPath)
	if err != nil {
		return "", false
	}
	var pkg struct {
		Main    string                     `json:"main"`
		Exports map[string]json.RawMessage `json:"exports"`
	}
	if json.Unmarshal(pkgBytes, &pkg) != nil {
		return "", false
	}
	entry := mobileProviderExport(pkg.Exports["./server"])
	if iosHostsBoth(iosNPMManifestMap(pkgBytes)) {
		entry = IOSPageScript
	}
	if entry == "" {
		entry = mobileProviderExport(pkg.Exports["."])
	}
	if entry == "" {
		entry = strings.TrimSpace(pkg.Main)
	}
	if entry == "" {
		entry = "bundle.js"
	}
	if filepath.IsAbs(entry) {
		return "", false
	}
	entry = filepath.Clean(entry)
	if entry == "." || entry == ".." || strings.HasPrefix(entry, ".."+string(filepath.Separator)) {
		return "", false
	}
	path := filepath.Join(spec, entry)
	within, err := filepath.Rel(versionRoot, path)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) || filepath.IsAbs(within) {
		return "", false
	}
	for dir := spec; ; dir = filepath.Dir(dir) {
		partInfo, statErr := os.Lstat(dir)
		if statErr != nil || partInfo.Mode()&os.ModeSymlink != 0 {
			return "", false
		}
		if dir == versionRoot {
			break
		}
		if filepath.Dir(dir) == dir {
			return "", false
		}
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		partInfo, statErr := os.Lstat(dir)
		if statErr != nil || !partInfo.IsDir() || partInfo.Mode()&os.ModeSymlink != 0 {
			return "", false
		}
		if dir == versionRoot {
			break
		}
		if filepath.Dir(dir) == dir {
			return "", false
		}
	}
	entryInfo, err := os.Lstat(path)
	if err != nil || !entryInfo.Mode().IsRegular() || entryInfo.Mode()&os.ModeSymlink != 0 || entryInfo.Size() < 1 || entryInfo.Size() > mobileProviderPackageLimit {
		return "", false
	}
	return path, true
}

type mobileProviderRuntime struct {
	mu        sync.Mutex
	spec      string
	entry     string
	options   map[string]any
	providers []string
	vm        *mobileVM
	lastUsed  time.Time
}

var mobileProviderRuntimes = newIOSRuntimePool()

type mobileOAuthSession struct {
	listeners []string
	timer     *time.Timer
	runtime   *mobileProviderRuntime
	entry     Entry
	provider  string
	account   string
	again     string
	proxy     string
	expires   time.Time
}

var mobileOAuthSessions = struct {
	sync.Mutex
	byID map[string]mobileOAuthSession
}{byID: map[string]mobileOAuthSession{}}

func ValidateIOSPluginBundle(ctx context.Context, root string) error {
	entry, ok := mobileProviderEntry(root)
	if !ok {
		return errors.New("iOS plugin bundle entry is invalid")
	}
	data, err := os.ReadFile(entry)
	if err != nil {
		return err
	}
	vm, err := mobileLoadScoped(ctx, string(data), "", filepath.Dir(entry))
	if err != nil {
		return err
	}
	payload := map[string]any{"spec": root, "options": map[string]any{}, "config": map[string]any{}}
	var providers []string
	if err := vm.call(ctx, "providerInit", payload, &providers); err != nil {
		return fmt.Errorf("iOS plugin initialization failed: %w", err)
	}
	if len(providers) > 0 {
		return nil
	}
	var hooks []string
	if err := vm.call(ctx, "describe", nil, &hooks); err != nil {
		return fmt.Errorf("iOS plugin entry is unsupported: %w", err)
	}
	var tools []Tool
	if err := vm.call(ctx, "list", map[string]any{"options": map[string]any{}}, &tools); err != nil {
		return fmt.Errorf("iOS plugin tool initialization failed: %w", err)
	}
	if len(hooks) == 0 && len(tools) == 0 {
		return errors.New("npm package exposes no iOS provider, supported hook or OpenCode tool")
	}
	return nil
}

func mobileResolvedRuntime(ctx context.Context, e Entry, entry string) (*mobileProviderRuntime, error) {
	return mobileProviderRuntimes.get(ctx, e, entry, iosBuildRuntime)
}

func iosBuildRuntime(ctx context.Context, e Entry, entry string) (*mobileProviderRuntime, error) {
	vm, err := mobileOpen(ctx, entry)
	if err != nil {
		return nil, err
	}
	current := &mobileProviderRuntime{spec: e.Spec, entry: entry, options: e.Options, vm: vm}
	var ids []string
	payload := mobileProviderPayload(e, nil, "", "")
	payload["choices"] = settings.Load().PluginOptions
	if filepath.Base(entry) == IOSPageScript && IOSHostedModule(filepath.Dir(entry)) {
		l, err := readList()
		if err != nil {
			return nil, err
		}
		options := MovedServices(l)[e.Spec].Apply(e.Options)
		port, merged := iosPageOptions(e, filepath.Dir(entry), options)
		if port <= 0 || port > 65535 {
			return nil, errors.New("invalid page port")
		}
		payload["options"], payload["servicePort"] = merged, port
	}
	if err := vm.call(ctx, "providerInit", payload, &ids); err != nil {
		return nil, err
	}
	current.providers = ids
	vm.providerIDs = make(map[string]struct{}, len(ids))
	for _, id := range ids {
		vm.providerIDs[id] = struct{}{}
	}
	return current, nil
}

func IOSPackageRuntimeChanged(name string) {
	mobileProviderRuntimes.invalidate(name)
	iosStopWorkers(name)
}

func mobileProviderPayload(e Entry, params map[string]any, provider, account string) map[string]any {
	payload := map[string]any{
		"spec":        e.Spec,
		"options":     e.Options,
		"config":      cloneMap(list().Config),
		"provider":    provider,
		"account":     account,
		"proxy":       "",
		"auth":        map[string]any{},
		"authAccount": "",
	}
	for key, value := range params {
		switch key {
		case "auth", "authAccount", "spec", "provider", "config":
			continue
		}
		payload[key] = value
	}
	delete(payload, "againAuth")
	if provider != "" {
		if again := mobileString(payload["again"]); again != "" && again != NewAccount && ProviderOf(again) == provider {
			if _, auth := mobileProviderAuth(provider, again); auth != nil {
				payload["againAuth"] = auth
			}
		}
		if key, auth := mobileProviderAuth(provider, account); key != "" {
			payload["authAccount"] = key
			payload["auth"] = auth
		}
	}
	return payload
}

func mobileProviderAuth(provider, account string) (string, map[string]any) {
	all := Auths(provider)
	if account != "" {
		if auth := all[account]; account != NewAccount && auth != nil {
			return account, auth
		}
		return "", map[string]any{}
	}
	keys := make([]string, 0, len(all))
	for key := range all {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == provider {
			return true
		}
		if keys[j] == provider {
			return false
		}
		return keys[i] < keys[j]
	})
	if len(keys) == 0 {
		return "", map[string]any{}
	}
	return keys[0], all[keys[0]]
}

func mobileProviderAccount(provider, account, _ string, single bool) string {
	all := Auths(provider)
	if account != "" && account != "new" && strings.SplitN(account, "#", 2)[0] == provider {
		if _, ok := all[account]; ok {
			return account
		}
		return account
	}
	if single {
		if key, _ := mobileProviderAuth(provider, ""); key != "" {
			return key
		}
	}
	if _, ok := all[provider]; !ok {
		return provider
	}
	for n := 1; n < 10000; n++ {
		key := fmt.Sprintf("%s#%d", provider, n)
		if _, ok := all[key]; !ok {
			return key
		}
	}
	return ""
}

func (h *mobileProviderRuntime) call(ctx context.Context, op string, payload map[string]any, out any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if op == "moduleHTTP" {
		var listeners []string
		h.vm.pageOwner = h
		h.vm.pendingListeners = &listeners
		defer func() { h.vm.pageOwner = nil; h.vm.pendingListeners = nil }()
		if err := h.vm.call(ctx, op, payload, out); err != nil {
			for _, id := range listeners {
				mobileHTTPClose(id)
			}
			return err
		}
		mobileBindPageBrowser(listeners, out)
		return nil
	}
	return h.vm.call(ctx, op, payload, out)
}

func (c *IOSCatalog) provider(e Entry) (string, bool) {
	root := c.Resolve(e.Spec)
	if root == "" {
		return "", false
	}
	return mobileProviderEntry(root)
}

func HasMobileBundle() bool {
	catalog, _ := IOSActiveCatalog()
	for _, entry := range catalog.Entries {
		if _, ok := catalog.provider(entry); ok {
			return true
		}
	}
	return false
}

func mobileProviderHosts(ctx context.Context) ([]*mobileProviderRuntime, []Entry) {
	var hosts []*mobileProviderRuntime
	var entries []Entry
	catalog, _ := IOSActiveCatalog()
	for _, e := range catalog.Entries {
		if ctx.Err() != nil {
			break
		}
		entry, ok := catalog.provider(e)
		if !ok {
			continue
		}
		h, err := mobileResolvedRuntime(ctx, e, entry)
		if err != nil {
			continue
		}
		hosts = append(hosts, h)
		entries = append(entries, e)
	}
	return hosts, entries
}

func mobileProviderLoaded(ctx context.Context, e Entry, entry string) Loaded {
	item := Loaded{Spec: e.Spec}
	h, err := mobileResolvedRuntime(ctx, e, entry)
	if err != nil {
		item.Error = err.Error()
		return item
	}
	item.Provides = append([]string(nil), h.providers...)
	if len(e.Options) == 0 {
		e.Options = map[string]any{}
	}
	var tools []Tool
	if err := h.call(ctx, "list", map[string]any{"options": e.Options}, &tools); err != nil {
		item.Error = err.Error()
	} else {
		item.Tools = tools
	}
	return item
}

func mobileCallWithTimeout(ctx context.Context, method string, params, out any, timeout time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		return mobileCall(ctx, method, params, out)
	}
	bounded, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return mobileCall(bounded, method, params, out)
}

func mobileCall(ctx context.Context, method string, params, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := netproxy.Held(ctx); err != nil {
		return err
	}
	data, err := json.Marshal(params)
	if err != nil {
		return errMobile
	}
	var input map[string]any
	if len(data) > 0 && string(data) != "null" {
		if err := json.Unmarshal(data, &input); err != nil {
			return errMobile
		}
	}
	if input == nil {
		input = map[string]any{}
	}
	if method == "setProviderOptions" {
		hosts, entries := mobileProviderHosts(ctx)
		if len(entries) == 0 {
			return errors.New("iOS has no bundled Provider package")
		}
		var first error
		for i, h := range hosts {
			if err := h.call(ctx, "providerOptions", mobileProviderPayload(entries[i], input, "", ""), nil); err != nil && first == nil {
				first = err
			}
		}
		return first
	}
	if method == "providers" {
		hosts, entries := mobileProviderHosts(ctx)
		var providers []Provider
		var first error
		for i, h := range hosts {
			var rows []Provider
			payload := mobileProviderPayload(entries[i], input, "", "")
			auths, accounts := map[string]any{}, map[string]any{}
			for _, id := range h.providers {
				key, auth := mobileProviderAuth(id, "")
				auths[id], accounts[id] = auth, key
			}
			payload["providerAuths"], payload["providerAccounts"] = auths, accounts
			if err := h.call(ctx, "providerList", payload, &rows); err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			for n := range rows {
				rows[n].Spec = h.spec
				mobileProviderAccounts(&rows[n])
				providers = append(providers, rows[n])
			}
		}
		if len(providers) == 0 && len(entries) > 0 && first != nil {
			return fmt.Errorf("iOS bundled provider listing failed: %w", first)
		}
		return mobileDecodeOutput(providers, out)
	}
	if method == "authorize" {
		return mobileProviderAuthorize(ctx, input, out)
	}
	if method == "callback" {
		return mobileProviderCallback(ctx, input, out)
	}
	if method == "cancelAuthorization" {
		return mobileProviderCancel(ctx, mobileString(input["session"]))
	}
	provider, _ := input["provider"].(string)
	if provider == "" {
		return fmt.Errorf("iOS bundled provider method %q requires a provider id", method)
	}
	if account, ok := input["account"]; ok {
		if _, valid := account.(string); !valid {
			return errors.New("插件账户参数无效")
		}
	}
	switch method {
	case "import", "take", "signOut":
		return mobileProviderRecords(ctx, provider, method, input, out)
	case "cliInstalled", "installCli":
		return errors.New("iOS 不支持检测或安装外部命令行程序")
	}
	h, e, err := mobileProviderFor(ctx, provider)
	if err != nil {
		return err
	}
	switch method {
	case "checkin", "usage", "calls", "action", "keepSignedIn", "check", "load", "reload":
		return h.accountCall(ctx, e, provider, method, input, out)
	case "importFiles":
		return h.importFiles(ctx, e, provider, input, out)
	}
	payload := mobileProviderPayload(e, input, provider, mobileString(input["account"]))
	switch method {
	case "apiKey":
		return mobileProviderAPIKey(ctx, h, e, payload, out)
	case "prompt":
		var result struct {
			Prompt *Prompt `json:"prompt"`
		}
		if err := h.call(ctx, "providerPrompt", payload, &result); err != nil {
			return err
		}
		return mobileDecodeOutput(result, out)
	case "validate":
		var result struct {
			Error *string `json:"error"`
		}
		if err := h.call(ctx, "providerValidate", payload, &result); err != nil {
			return err
		}
		return mobileDecodeOutput(result, out)
	default:
		return fmt.Errorf("iOS bundled provider method %q is unsupported", method)
	}
}

func (s mobileOAuthSession) closeListeners() {
	if s.timer != nil {
		s.timer.Stop()
	}
	for _, id := range s.listeners {
		mobileHTTPClose(id)
	}
}

func (s *mobileOAuthSession) start(ctx context.Context, payload map[string]any, out any) error {
	h := s.runtime
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	h.vm.pendingListeners = &s.listeners
	defer func() { h.vm.pendingListeners = nil }()
	return h.vm.call(ctx, "providerAuthorize", payload, out)
}

func mobileProviderAuthorize(ctx context.Context, input map[string]any, out any) error {
	provider, _ := input["provider"].(string)
	if provider == "" {
		return errors.New("iOS bundled provider authorize requires a provider id")
	}
	h, e, err := mobileProviderFor(ctx, provider)
	if err != nil {
		return err
	}
	method := int(mobileNumber(input["method"]))
	var info struct {
		Single  bool     `json:"single"`
		Methods []Method `json:"methods"`
	}
	if err := h.call(ctx, "providerInfo", mobileProviderPayload(e, input, provider, ""), &info); err != nil {
		return err
	}
	if method < 0 || method >= len(info.Methods) || info.Methods[method].Type != "oauth" {
		return errors.New("iOS bundled provider method is not OAuth")
	}
	account, _ := input["account"].(string)
	again, _ := input["again"].(string)
	accountKey := mobileProviderAccount(provider, account, again, info.Single)
	if accountKey == "" {
		return errors.New("iOS bundled provider has no free account slot")
	}
	proxy, _ := input["proxy"].(string)
	payload := mobileProviderPayload(e, input, provider, accountKey)
	payload["authAccount"] = accountKey
	payload["account"] = account
	payload["again"] = again
	payload["proxy"] = proxy
	var authorization struct {
		OK           bool   `json:"ok"`
		Error        string `json:"error"`
		Session      string `json:"session"`
		URL          string `json:"url"`
		Instructions string `json:"instructions"`
		Method       string `json:"method"`
		Opened       bool   `json:"opened"`
	}
	pending := mobileOAuthSession{runtime: h, entry: e, provider: provider, account: accountKey, again: again, proxy: proxy}
	registered := false
	defer func() {
		if registered {
			return
		}
		pending.closeListeners()
		if authorization.Session != "" {
			cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = h.call(cleanup, "providerCancel", map[string]any{"session": authorization.Session}, nil)
		}
	}()
	if err := pending.start(ctx, payload, &authorization); err != nil {
		return err
	}
	if !authorization.OK {
		return mobileDecodeOutput(map[string]any{"ok": false, "error": mobileAuthorizationFailure(authorization.Error, true)}, out)
	}
	if authorization.Session == "" || len(authorization.Session) > 128 {
		return errors.New("iOS bundled provider returned an invalid OAuth session")
	}
	if err := mobileDecodeOutput(authorization, out); err != nil {
		return err
	}
	if authorization.Method == "auto" {
		mobileBindBrowser(pending.listeners, authorization.URL)
	}
	id := authorization.Session
	mobileOAuthSessions.Lock()
	defer mobileOAuthSessions.Unlock()
	if len(mobileOAuthSessions.byID) >= 16 {
		return errors.New("too many iOS provider sign-ins are already running")
	}
	pending.expires = time.Now().Add(10 * time.Minute)
	pending.timer = time.AfterFunc(time.Until(pending.expires), func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = mobileProviderCancel(cleanup, id)
	})
	mobileOAuthSessions.byID[id] = pending
	registered = true
	return nil
}

func mobileProviderCallback(ctx context.Context, input map[string]any, out any) error {
	sessionID, _ := input["session"].(string)
	if sessionID == "" {
		return errors.New("iOS bundled provider callback requires a session")
	}
	mobileOAuthSessions.Lock()
	session, ok := mobileOAuthSessions.byID[sessionID]
	delete(mobileOAuthSessions.byID, sessionID)
	mobileOAuthSessions.Unlock()
	if ok {
		if session.timer != nil {
			session.timer.Stop()
		}
		defer session.closeListeners()
	}
	if !ok || time.Now().After(session.expires) {
		return errors.New("iOS provider sign-in session expired")
	}
	payload := mobileProviderPayload(session.entry, nil, session.provider, session.account)
	payload["authAccount"] = session.account
	payload["account"] = session.account
	payload["proxy"] = session.proxy
	payload["session"] = sessionID
	payload["code"] = input["code"]
	var result map[string]any
	if err := session.runtime.call(ctx, "providerCallback", payload, &result); err != nil {
		return err
	}
	if result == nil || mobileString(result["type"]) != "success" {
		return mobileDecodeOutput(map[string]any{"ok": false, "error": mobileFailure("providerCallback", mobileString(result["error"])).Error()}, out)
	}
	provider := mobileString(result["provider"])
	if provider == "" {
		provider = session.provider
	}
	if !slices.Contains(session.runtime.providers, provider) {
		return errors.New("iOS provider sign-in returned an undeclared provider")
	}
	auth := mobileSignInAuth(result, "")
	if auth == nil {
		return mobileDecodeOutput(map[string]any{"ok": false, "error": "插件未返回可保存的登录信息"}, out)
	}
	account := session.account
	if provider != session.provider {
		var info struct {
			Single bool `json:"single"`
		}
		if err := session.runtime.call(ctx, "providerInfo", mobileProviderPayload(session.entry, nil, provider, ""), &info); err != nil {
			return err
		}
		account = mobileProviderAccount(provider, "new", "", info.Single)
	}
	if provider == session.provider {
		account = mobileAuthDestination(provider, account, session.again, auth)
	}
	if err := mobileStoreAuth(ctx, provider, account, auth, false); err != nil {
		return err
	}
	return mobileDecodeOutput(map[string]any{"ok": true, "provider": provider, "account": account}, out)
}

func mobileNumber(value any) float64 {
	switch number := value.(type) {
	case float64:
		return number
	case int:
		return float64(number)
	case int64:
		return float64(number)
	default:
		return 0
	}
}

func mobileProviderFor(ctx context.Context, provider string) (*mobileProviderRuntime, Entry, error) {
	catalog, err := IOSActiveCatalog()
	if err != nil {
		return nil, Entry{}, err
	}
	for _, e := range catalog.Entries {
		if err := ctx.Err(); err != nil {
			return nil, Entry{}, err
		}
		entry, ok := catalog.provider(e)
		if !ok {
			continue
		}
		h, err := mobileResolvedRuntime(ctx, e, entry)
		if err != nil {
			continue
		}
		if _, ok := h.vm.providerIDs[provider]; ok {
			return h, e, nil
		}
	}
	return nil, Entry{}, fmt.Errorf("iOS bundled provider %q is not loaded", provider)
}

func mobileProviderAPIKey(ctx context.Context, h *mobileProviderRuntime, e Entry, payload map[string]any, out any) error {
	provider := mobileString(payload["provider"])
	var info struct {
		Single bool `json:"single"`
	}
	if err := h.call(ctx, "providerInfo", payload, &info); err != nil {
		return err
	}
	account := mobileString(payload["account"])
	again := mobileString(payload["again"])
	accountKey := mobileProviderAccount(provider, account, again, info.Single)
	if accountKey == "" {
		return errors.New("iOS bundled provider has no free account slot")
	}
	payload["authAccount"] = accountKey
	var result map[string]any
	if err := h.call(ctx, "providerAPIKey", payload, &result); err != nil {
		return err
	}
	if mobileString(result["type"]) != "success" {
		return mobileDecodeOutput(map[string]any{"ok": false, "error": mobileFailure("providerAPIKey", mobileString(result["error"])).Error()}, out)
	}
	targetProvider := mobileString(result["provider"])
	if targetProvider == "" {
		targetProvider = provider
	}
	if !slices.Contains(h.providers, targetProvider) {
		return errors.New("iOS bundled provider sign-in returned an unknown provider")
	}
	if targetProvider != provider {
		if err := h.call(ctx, "providerInfo", mobileProviderPayload(e, payload, targetProvider, ""), &info); err != nil {
			return err
		}
		accountKey = mobileProviderAccount(targetProvider, "new", "", info.Single)
		if accountKey == "" {
			return errors.New("iOS bundled provider has no free account slot")
		}
	}
	auth := mobileSignInAuth(result, mobileString(payload["key"]))
	if auth == nil {
		return mobileDecodeOutput(map[string]any{"ok": false, "error": "插件未返回可保存的登录信息"}, out)
	}
	if targetProvider != provider {
		again = ""
	}
	accountKey = mobileAuthDestination(targetProvider, accountKey, again, auth)
	if err := mobileStoreAuth(ctx, targetProvider, accountKey, auth, false); err != nil {
		return err
	}
	return mobileDecodeOutput(map[string]any{"ok": true, "provider": targetProvider, "account": accountKey}, out)
}

func mobileProviderAccounts(p *Provider) {
	all := Auths(p.ID)
	keys := make([]string, 0, len(all))
	for key := range all {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == p.ID {
			return true
		}
		if keys[j] == p.ID {
			return false
		}
		return keys[i] < keys[j]
	})
	p.Accounts = make([]Account, 0, len(keys))
	for _, key := range keys {
		auth := all[key]
		var account struct {
			Type      string `json:"type"`
			AccountID string `json:"accountId"`
			Email     string `json:"email"`
			Key       string `json:"key"`
			Metadata  struct {
				Email string `json:"email"`
			} `json:"metadata"`
		}
		b, _ := json.Marshal(auth)
		_ = json.Unmarshal(b, &account)
		id := account.AccountID
		if id == "" {
			id = account.Metadata.Email
		}
		if id == "" {
			id = account.Email
		}
		row := Account{Key: key, Type: account.Type, AccountID: id}
		meta, _ := auth["metadata"].(map[string]any)
		row.Plan = strings.TrimSpace(firstNonEmpty(mobileString(meta["plan"]), mobileString(auth["plan"])))
		if account.Type == "api" && len(account.Key) >= 12 {
			row.Hint = account.Key[len(account.Key)-4:]
		}
		p.Accounts = append(p.Accounts, row)
	}
	p.SignedIn = len(p.Accounts) > 0
	if p.SignedIn {
		p.AuthType = p.Accounts[0].Type
		p.AccountID = p.Accounts[0].AccountID
	}
}

func mobileStoreAuth(ctx context.Context, provider, account string, auth map[string]any, renewal bool) error {
	return mobileStoreCurrentAuth(ctx, provider, account, auth, renewal, nil)
}

func mobileStoreCurrentAuth(ctx context.Context, provider, account string, auth map[string]any, renewal bool, expected map[string]any) error {
	return mobileWriteAuth(ctx, provider, account, auth, renewal, expected, false)
}

func mobileWriteAuth(ctx context.Context, provider, account string, auth map[string]any, renewal bool, expected map[string]any, createOnly bool) error {
	if provider == "" || account == "" || ProviderOf(account) != provider {
		return errors.New("插件认证账户不匹配")
	}
	if auth == nil || mobileString(auth["type"]) != "api" && mobileString(auth["type"]) != "oauth" {
		return errors.New("插件认证记录格式无效")
	}
	b, err := json.Marshal(auth)
	if err != nil || !json.Valid(b) {
		return errors.New("插件认证记录格式无效")
	}
	mobileStorage.Lock()
	defer mobileStorage.Unlock()
	unlock := lockAuth()
	defer unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	all := map[string]json.RawMessage{}
	old, err := readAuthFile()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("无法读取本机插件认证记录，已保留原文件")
	}
	if len(old) > 0 && (json.Unmarshal(old, &all) != nil || all == nil) {
		return errors.New("本机插件认证记录格式异常，已保留原文件")
	}
	if createOnly {
		if _, exists := all[account]; exists {
			return errors.New("账号已存在，未覆盖")
		}
		for key, data := range all {
			if ProviderOf(key) != provider {
				continue
			}
			var previous struct {
				Account string `json:"accountId"`
			}
			if json.Unmarshal(data, &previous) == nil && previous.Account == mobileString(auth["accountId"]) {
				return errors.New("已有同名账号，未覆盖")
			}
		}
	}
	if renewal {
		previous, exists := all[account]
		if !exists {
			return errors.New("所选插件账户已退出，请重新登录")
		}
		if expected != nil {
			var current map[string]any
			if json.Unmarshal(previous, &current) != nil {
				return errMobile
			}
			for _, field := range []string{"type", "access", "refresh", "key"} {
				if mobileString(current[field]) != mobileString(expected[field]) {
					return errors.New("所选插件账户认证已更新，请重试")
				}
			}
		}
		var compact bytes.Buffer
		if json.Compact(&compact, previous) == nil && bytes.Equal(compact.Bytes(), b) {
			return nil
		}
	}
	all[account] = json.RawMessage(b)
	encoded, err := json.MarshalIndent(all, "", "  ")
	if err != nil || lastgood.Keep(AuthPath(), validAuth, 0o600) != nil {
		return errors.New("本机认证记录备份失败，已取消写入")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := writeWhole(AuthPath(), append(encoded, '\n')); err != nil {
		return errors.New("本机认证写入失败，请检查可用空间")
	}
	if renewal {
		savedAgain(provider, account)
	} else {
		addedOrRemoved(provider, account)
	}
	return nil
}

func mobileDecodeOutput(value, out any) error {
	if out == nil {
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return errMobile
	}
	if err := json.Unmarshal(b, out); err != nil {
		return errMobile
	}
	return nil
}

func mobileString(value any) string {
	text, _ := value.(string)
	return text
}

var mobileH2Client = sync.OnceValue(func() *http.Client {
	var protocols http.Protocols
	protocols.SetHTTP2(true)
	return &http.Client{Transport: netproxy.Dispatch(&http.Transport{Proxy: netproxy.Func, Protocols: &protocols, ForceAttemptHTTP2: true})}
})

var mobileProviderClient = &http.Client{
	Transport: netproxy.Dispatch(&http.Transport{Proxy: netproxy.Func}),
}

type mobileReplayBody struct {
	body    io.ReadCloser
	prefix  []byte
	pending error
}

func (b *mobileReplayBody) Read(buffer []byte) (int, error) {
	if len(buffer) == 0 {
		return 0, nil
	}
	if len(b.prefix) > 0 {
		n := copy(buffer, b.prefix)
		b.prefix = b.prefix[n:]
		return n, nil
	}
	if b.pending != nil {
		err := b.pending
		b.pending = nil
		return 0, err
	}
	return b.body.Read(buffer)
}

func (b *mobileReplayBody) Close() error {
	return b.body.Close()
}

func (a *mobileFetchAttempt) retryEligible(status int) bool {
	if a.Method != http.MethodPost || status < http.StatusOK || status >= http.StatusMultipleChoices || status == http.StatusNoContent || status == http.StatusResetContent {
		return false
	}
	return a.Endpoint == "chat_completions" || a.Endpoint == "responses"
}

type mobileFetchResponse struct {
	Status     int               `json:"status"`
	StatusText string            `json:"statusText"`
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	BodyBase64 string            `json:"bodyBase64"`
}

func (r *mobileFetchResponse) httpResponse(request *http.Request) (*http.Response, error) {
	if r == nil || r.Status < 100 || r.Status > 599 {
		return nil, errors.New("iOS bundled provider loader returned an invalid response")
	}
	body := []byte(r.Body)
	if r.BodyBase64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(r.BodyBase64)
		if err != nil {
			return nil, errors.New("iOS bundled provider loader returned an invalid body")
		}
		body = decoded
	}
	if len(body) > mobileProviderPackageLimit {
		return nil, errors.New("iOS bundled provider loader response exceeds 30 MiB")
	}
	header := make(http.Header, len(r.Headers))
	for key, value := range r.Headers {
		if !httpguts.ValidHeaderFieldName(key) || !httpguts.ValidHeaderFieldValue(value) {
			return nil, errors.New("iOS bundled provider loader returned an invalid response header")
		}
		header.Set(key, value)
	}
	header.Del("Content-Encoding")
	header.Del("Content-Length")
	statusText := r.StatusText
	if statusText == "" {
		statusText = http.StatusText(r.Status)
	}
	responseURL := request.URL
	if r.URL != "" {
		parsed, err := url.ParseRequestURI(r.URL)
		if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.User != nil {
			return nil, errors.New("iOS bundled provider loader returned an invalid response URL")
		}
		responseURL = parsed
	}
	responseRequest := request.Clone(request.Context())
	responseRequest.URL = responseURL
	return &http.Response{
		StatusCode: r.Status, Status: fmt.Sprintf("%d %s", r.Status, statusText), Header: header,
		Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)),
		Request: responseRequest, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
	}, nil
}

func mobileFetchRetryEmptySuccess(ctx context.Context, method, path, source string, requestBytes int64, fetch func() (*http.Response, error)) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	a := newMobileFetchAttempt(ctx, "provider_fetch", source, method, path, requestBytes)
	return a.run(ctx, func(_ context.Context, attempt *mobileFetchAttempt) (*http.Response, error) {
		attempt.FailurePoint = "transport"
		if source == "plugin_loader" {
			attempt.FailurePoint = "loader_call"
		}
		return fetch()
	})
}

func (a *mobileFetchAttempt) run(ctx context.Context, fetch func(context.Context, *mobileFetchAttempt) (*http.Response, error)) (*http.Response, error) {
	for {
		if err := ctx.Err(); err != nil {
			a.fail(err)
			return nil, err
		}
		response, err := fetch(context.WithValue(ctx, mobileFetchTraceKey{}, a), a)
		if err != nil {
			a.fail(err)
			return nil, err
		}
		if response == nil {
			a.report("invalid_response", "invalid_response", nil)
			return nil, errors.New("iOS bundled provider fetch returned no response")
		}
		empty := a.observe(response, a.retryEligible(response.StatusCode))
		if !empty || a.Attempt >= 2 {
			return response, nil
		}
		a = &mobileFetchAttempt{started: time.Now(), MobileFetchDiagnostic: MobileFetchDiagnostic{
			Stage: a.Stage, Source: a.Source, TraceID: a.TraceID, Method: a.Method,
			Endpoint: a.Endpoint, Attempt: a.Attempt + 1, RequestBytes: a.RequestBytes,
		}}
	}
}

func mobileFetch(ctx context.Context, r FetchRequest) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	method := strings.TrimSpace(r.Method)
	if method == "" {
		method = http.MethodPost
	}
	target := strings.TrimSpace(r.URL)
	var path string
	if parsed, err := url.ParseRequestURI(target); err == nil {
		path = parsed.Path
	}
	a := newMobileFetchAttempt(ctx, "provider_fetch", "plugin_loader", method, path, int64(len(r.Body)))
	var host *mobileProviderRuntime
	var entry Entry
	var options Options
	account, choice := r.Account, r.Proxy
	if choice == "" {
		choice = netproxy.Choice(ctx)
	}
	return a.run(ctx, func(ctx context.Context, attempt *mobileFetchAttempt) (*http.Response, error) {
		if attempt.Attempt == 1 {
			if err := netproxy.Held(ctx); err != nil {
				attempt.FailurePoint = "proxy"
				return nil, err
			}
			attempt.FailurePoint = "provider"
			if r.Provider == "" {
				return nil, errors.New("iOS bundled provider fetch requires a provider id")
			}
			if len(r.Body) > mobileProviderPackageLimit {
				attempt.FailurePoint = "limit"
				return nil, errors.New("iOS bundled provider fetch request exceeds 30 MiB")
			}
			var err error
			host, entry, err = mobileProviderFor(ctx, r.Provider)
			if err != nil {
				return nil, err
			}
			if account == "" {
				account, _ = mobileProviderAuth(r.Provider, "")
			}
		}
		ctx = netproxy.IOSWithOwner(ctx, r.Provider, "account:"+account)
		if attempt.Attempt == 1 || options.Fetch {
			host.mu.Lock()
			release := sync.OnceFunc(host.mu.Unlock)
			defer release()
			payload := mobileProviderPayload(entry, map[string]any{"proxy": choice, "fetchPair": true}, r.Provider, account)
			if account != "" && mobileString(payload["authAccount"]) != account {
				attempt.FailurePoint = "auth"
				return nil, errors.New("所选插件账户已不可用，请重新选择")
			}
			attempt.FailurePoint = "loader_init"
			options = Options{}
			if err := host.vm.call(ctx, "providerLoad", payload, &options); err != nil {
				return nil, err
			}
			if !options.Fetch {
				if attempt.Attempt > 1 {
					attempt.FailurePoint = "loader_missing"
					return nil, errors.New("iOS bundled provider loader fetch is unavailable")
				}
				release()
			}
		}
		if !options.Fetch {
			attempt.Source = "upstream_transport"
		}
		address := target
		if address == "" {
			address = strings.TrimSpace(options.BaseURL)
		}
		headers := mobileFetchHeaders(options, r)
		request, err := attempt.request(netproxy.With(ctx, choice), address, method, headers, r.Body)
		if err != nil {
			return nil, err
		}
		if !options.Fetch {
			return attempt.send(request)
		}
		fetchPayload := mobileProviderPayload(entry, map[string]any{"proxy": choice}, r.Provider, account)
		if account != "" && mobileString(fetchPayload["authAccount"]) != account {
			attempt.FailurePoint = "auth"
			return nil, errors.New("所选插件账户已退出，请重新登录")
		}
		requestData := map[string]any{"url": request.URL.String(), "method": method, "headers": headers}
		if utf8.Valid(r.Body) {
			requestData["body"] = string(r.Body)
		} else {
			requestData["bodyBase64"] = base64.StdEncoding.EncodeToString(r.Body)
		}
		fetchPayload["fetchRequest"] = requestData
		var loaded struct {
			Response *mobileFetchResponse `json:"response"`
		}
		attempt.FailurePoint = "loader_call"
		if err := host.vm.call(ctx, "providerFetch", fetchPayload, &loaded); err != nil {
			return nil, err
		}
		if loaded.Response == nil {
			attempt.FailurePoint = "loader_missing"
			return nil, errors.New("iOS bundled provider loader fetch returned no response")
		}
		attempt.FailurePoint = "loader_response"
		return loaded.Response.httpResponse(request)
	})
}

func mobileFetchHeaders(options Options, r FetchRequest) map[string]string {
	headers := map[string]string{}
	if options.APIKey != "" {
		switch r.NPM {
		case "@ai-sdk/anthropic", "@ai-sdk/google-vertex/anthropic":
			headers["X-Api-Key"] = options.APIKey
		case "@ai-sdk/google":
			headers["X-Goog-Api-Key"] = options.APIKey
		default:
			headers["Authorization"] = "Bearer " + options.APIKey
		}
	}
	for key, value := range options.Headers {
		headers[http.CanonicalHeaderKey(key)] = value
	}
	for key, value := range r.Headers {
		if !strings.HasPrefix(strings.ToLower(key), "x-magpie-") {
			headers[http.CanonicalHeaderKey(key)] = value
		}
	}
	return headers
}

func (a *mobileFetchAttempt) request(ctx context.Context, target, method string, headers map[string]string, body []byte) (*http.Request, error) {
	a.FailurePoint = "url"
	parsed, err := url.ParseRequestURI(target)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.User != nil {
		return nil, errors.New("iOS bundled fetch URL is invalid")
	}
	a.Endpoint = mobileFetchEndpoint(parsed.Path)
	a.FailurePoint = "request_build"
	req, err := http.NewRequestWithContext(ctx, method, parsed.String(), bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("插件网络请求参数无效")
	}
	for key, value := range headers {
		if !httpguts.ValidHeaderFieldName(key) || !httpguts.ValidHeaderFieldValue(value) {
			return nil, errors.New("插件网络请求头无效")
		}
		req.Header.Set(key, value)
	}
	return req, nil
}

func mobileProviderFetchRequest(ctx context.Context, target string, request mobileFetchInput) (map[string]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	method := request.Method
	if method == "" {
		method = http.MethodGet
	}
	a := newMobileFetchAttempt(ctx, "provider_transport", "upstream_transport", method, "", int64(len(request.Body)))
	body := []byte(request.Body)
	if request.BodyBase64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(request.BodyBase64)
		if err != nil {
			if parsed, err := url.ParseRequestURI(target); err == nil {
				a.Endpoint = mobileFetchEndpoint(parsed.Path)
			}
			a.report("request_failure", "decode", nil)
			return nil, errors.New("iOS bundled fetch request body is invalid")
		}
		body = decoded
	}
	a.RequestBytes = int64(len(body))
	if len(body) > mobileProviderPackageLimit {
		a.report("request_failure", "limit", nil)
		return nil, errors.New("iOS bundled fetch request exceeds 30 MiB")
	}
	if request.TimeoutMS > 0 && request.TimeoutMS <= 2147483647 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(request.TimeoutMS)*time.Millisecond)
		defer cancel()
	}
	if request.Proxy == "" {
		request.Proxy = netproxy.Choice(ctx)
	}
	req, err := a.request(netproxy.With(ctx, request.Proxy), target, method, request.Headers, body)
	if err != nil {
		a.fail(err)
		return nil, err
	}
	client := mobileProviderClient
	if request.HTTP2 {
		if req.URL.Scheme != "https" || !request.ManualRedirect {
			return nil, errMobile
		}
		client = mobileH2Client()
	}
	reach, _ := ctx.Value(mobileProviderReachKey{}).(*mobileProviderReach)
	if reach != nil {
		reach.tried = true
	}
	response, err := a.sendWithRedirectPolicy(req, request.ManualRedirect, client)
	if reach != nil && err == nil {
		reach.reached = true
	}
	if err != nil {
		a.fail(err)
		return map[string]any{"error": err.Error(), "timeout": errors.Is(err, context.DeadlineExceeded)}, nil
	}
	defer response.Body.Close()
	a.Status = response.StatusCode
	body, err = io.ReadAll(io.LimitReader(response.Body, mobileProviderPackageLimit+1))
	a.ResponseBytes = int64(len(body))
	if err != nil {
		failure := mobileNetworkFailure(err)
		a.complete(failure)
		return map[string]any{"error": failure.Error(), "timeout": errors.Is(failure, context.DeadlineExceeded)}, nil
	}
	if len(body) > mobileProviderPackageLimit {
		a.report("response_failure", "limit", nil)
		return map[string]any{"error": "iOS bundled fetch response exceeds 30 MiB"}, nil
	}
	a.complete(nil)
	var rawHeaders []string
	headers := map[string]string{}
	for key, values := range response.Header {
		if request.ManualRedirect {
			for _, value := range values {
				rawHeaders = append(rawHeaders, key, value)
			}
		}
		headers[key] = response.Header.Get(key)
	}
	responseURL := req.URL.String()
	if response.Request != nil && response.Request.URL != nil {
		responseURL = response.Request.URL.String()
	}
	return map[string]any{
		"status": response.StatusCode, "statusText": http.StatusText(response.StatusCode),
		"url": responseURL, "headers": headers, "rawHeaders": rawHeaders, "proto": response.Proto, "body": string(body),
		"bodyBase64": base64.StdEncoding.EncodeToString(body),
	}, nil
}
