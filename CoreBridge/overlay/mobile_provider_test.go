package plugin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/yetone/magpie/internal/settings"
)

func mobileProviderFixture(t *testing.T, source string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+strings.Repeat("a", 64))
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"fixture","main":"bundle.js","exports":{"./server":"./bundle.js"}}`
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	compiled := api.Transform(source, api.TransformOptions{Loader: api.LoaderJS, Format: api.FormatCommonJS, Target: api.ES2020, Platform: api.PlatformNeutral})
	if len(compiled.Errors) != 0 {
		t.Fatal(compiled.Errors)
	}
	if err := os.WriteFile(filepath.Join(root, "bundle.js"), compiled.Code, 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestMobileProviderEntryUsesGeneratedServerExport(t *testing.T) {
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	entry, ok := mobileProviderEntry(root)
	if !ok || entry != filepath.Join(root, "bundle.js") {
		t.Fatalf("entry = %q, %v", entry, ok)
	}
}

func TestMobileProviderFactoryStaticModelsAPIKeyAndLoader(t *testing.T) {
	source := `export default async function Plugin() { return { auth: { provider: "fixture", methods: [{type:"api",label:"API key"}], loader: async getAuth => ({apiKey:(await getAuth()).key,baseURL:"https://api.example.test/v1"}) }, provider: { id:"fixture", name:"Fixture", npm:"@ai-sdk/openai-compatible", models: { "fixture-model": { id:"fixture-model", name:"Fixture Model", api:{id:"fixture-model",npm:"@ai-sdk/openai-compatible"}, limit:{context:8192,output:1024} } } } } }`
	root := mobileProviderFixture(t, source)
	ctx := context.Background()
	vm, err := mobileOpen(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	base := map[string]any{"spec": root, "options": map[string]any{}, "config": map[string]any{}}
	var ids []string
	if err := vm.call(ctx, "providerInit", base, &ids); err != nil || len(ids) != 1 || ids[0] != "fixture" {
		t.Fatalf("provider ids = %v, err=%v", ids, err)
	}
	var providers []Provider
	if err := vm.call(ctx, "providerList", map[string]any{"spec": root}, &providers); err != nil || len(providers) != 1 {
		t.Fatalf("providers = %v, err=%v", providers, err)
	}
	if providers[0].ID != "fixture" || len(providers[0].Models) != 1 || providers[0].Models[0].ID != "fixture-model" {
		t.Fatalf("unexpected provider metadata: %+v", providers[0])
	}
	var authResult struct {
		Type string `json:"type"`
		Key  string `json:"key"`
	}
	if err := vm.call(ctx, "providerAPIKey", map[string]any{"provider": "fixture", "method": 0, "key": "magpie-fake-unit-key-2026"}, &authResult); err != nil || authResult.Type != "success" || authResult.Key != "magpie-fake-unit-key-2026" {
		t.Fatalf("API key result = %+v, err=%v", authResult, err)
	}
	var options Options
	if err := vm.call(ctx, "providerLoad", map[string]any{"provider": "fixture", "auth": map[string]any{"type": "api", "key": "magpie-fake-unit-key-2026"}}, &options); err != nil || options.APIKey != "magpie-fake-unit-key-2026" || options.BaseURL != "https://api.example.test/v1" {
		t.Fatalf("loader options = %+v, err=%v", options, err)
	}
}

func TestMobileProviderBundleToolLoadsAndRunsWithoutProvider(t *testing.T) {
	source := `import { tool } from "@opencode-ai/plugin"; export default async function Plugin() { return { tool: { greet: tool({description:"Greet",args:{name:tool.schema.string()},execute:async ({name}) => ({output:"Hello "+name})}) } } }`
	root := mobileProviderFixture(t, source)
	ctx := context.Background()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Remove(ctx, entry.Spec) }()
	loaded, err := mobilePlugins(ctx)
	if err != nil || len(loaded) != 1 || loaded[0].Error != "" || len(loaded[0].Tools) != 1 || loaded[0].Tools[0].Name != "greet" {
		t.Fatalf("loaded = %+v, err=%v", loaded, err)
	}
	answer, err := mobileRunTool(ctx, entry.Spec, "greet", json.RawMessage(`{"name":"Magpie"}`), "test")
	if err != nil || answer.Text != "Hello Magpie" {
		t.Fatalf("answer = %+v, err=%v", answer, err)
	}
}

func TestMobileProviderFetchRequestUsesGoHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Fixture") != "yes" {
			t.Errorf("request = %s %v", r.Method, r.Header)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	result, err := mobileProviderFetchRequest(context.Background(), server.URL, mobileFetchInput{Method: http.MethodPost, Headers: map[string]string{"X-Fixture": "yes"}, Body: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	text, _ := result["body"].(string)
	status, _ := result["status"].(int)
	var body struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(text), &body); err != nil || !body.OK || status != http.StatusOK {
		t.Fatalf("response = %v, err=%v", result, err)
	}
}

func TestMobileProviderRespectsRefreshScope(t *testing.T) {
	root := mobileProviderFixture(t, `export default async () => ({auth:{provider:"scoped",methods:[{type:"api"}]},provider:{id:"scoped",models:async()=>({live:{name:"Live"}})}})`)
	ctx := context.Background()
	vm, err := mobileOpen(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := vm.call(ctx, "providerInit", map[string]any{"spec": root}, nil); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []map[string]any{{"off": []string{"scoped"}}, {"only": []string{"other"}}} {
		var rows []Provider
		if err := vm.call(ctx, "providerList", scope, &rows); err != nil || len(rows) != 1 || len(rows[0].Models) != 0 {
			t.Fatalf("unexpected refresh of disabled provider: %v %+v", err, rows)
		}
	}
	var rows []Provider
	if err := vm.call(ctx, "providerList", map[string]any{"only": []string{root}}, &rows); err != nil || len(rows) != 1 || len(rows[0].Models) != 1 {
		t.Fatalf("selected provider did not refresh: %v %+v", err, rows)
	}
}

func TestMobileProviderCallAPIKeyLoadAndFetch(t *testing.T) {
	source := `export default async function Plugin() { return { auth: { provider: "fixture", methods: [{type:"api",label:"API key"}], loader: async getAuth => ({apiKey:(await getAuth()).key,baseURL:"https://api.example.test/v1"}) }, provider: { id:"fixture", name:"Fixture", npm:"@ai-sdk/openai-compatible", models: { "fixture-model": { id:"fixture-model", name:"Fixture Model", api:{id:"fixture-model",npm:"@ai-sdk/openai-compatible"}, limit:{context:8192,output:1024} } } } } }`
	root := mobileProviderFixture(t, source)
	ctx := context.Background()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Remove(ctx, entry.Spec) }()
	var providers []Provider
	if err := Call(ctx, "providers", map[string]any{}, &providers); err != nil || len(providers) != 1 || providers[0].ID != "fixture" {
		t.Fatalf("providers = %+v, err=%v", providers, err)
	}
	var signedIn struct {
		OK      bool   `json:"ok"`
		Account string `json:"account"`
	}
	if err := Call(ctx, "apiKey", map[string]any{"provider": "fixture", "method": 0, "key": "magpie-fake-unit-key-2026"}, &signedIn); err != nil || !signedIn.OK || signedIn.Account == "" {
		t.Fatalf("API key sign-in failed: account=%q err=%v", signedIn.Account, err)
	}
	var options Options
	if err := Call(ctx, "load", map[string]any{"provider": "fixture", "account": signedIn.Account}, &options); err != nil || options.APIKey != "magpie-fake-unit-key-2026" || options.BaseURL != "https://api.example.test/v1" {
		t.Fatalf("loader options = %+v, err=%v", options, err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer magpie-fake-unit-key-2026" {
			t.Error("authorization header was missing or incorrect")
		}
		_, _ = w.Write([]byte("streamed"))
	}))
	defer server.Close()
	if err := Call(ctx, "load", map[string]any{"provider": "fixture", "account": "fixture#missing"}, &options); err == nil {
		t.Fatal("missing account used the default account")
	}
	if reply, err := Fetch(ctx, FetchRequest{Provider: "fixture", Account: "fixture#missing", URL: server.URL, Proxy: "direct"}); err == nil {
		reply.Body.Close()
		t.Fatal("missing account dispatched a request")
	}
	response, err := Fetch(ctx, FetchRequest{Provider: "fixture", Account: signedIn.Account, NPM: "@ai-sdk/openai-compatible", URL: server.URL, Method: http.MethodPost, Body: []byte("{}"), Proxy: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != "streamed" {
		t.Fatalf("Fetch body = %q, err=%v", body, err)
	}
}

func TestMobileProviderEntryPrefersExportsRootToLegacyMain(t *testing.T) {
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	manifest := `{"name":"fixture","main":"opencode.mjs","exports":{".":"./opencode2.mjs"}}`
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "opencode.mjs"), []byte(`export default function Legacy() { return {} }`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "opencode2.mjs"), []byte(`export default function Modern() { return {} }`), 0600); err != nil {
		t.Fatal(err)
	}
	entry, ok := mobileProviderEntry(root)
	if !ok || entry != filepath.Join(root, "opencode2.mjs") {
		t.Fatalf("entry = %q, %v", entry, ok)
	}
}

func TestMobileProviderCustomLoaderFetchReturnsPluginResponse(t *testing.T) {
	source := `export default async function Plugin() { return { auth: { provider: "fetch-fixture", methods: [{type:"api",label:"API key"}], loader: async getAuth => ({apiKey:(await getAuth()).key,baseURL:"https://api.example.test/v1",fetch:async (url,init) => new Response(JSON.stringify({url,method:init.method,authorization:init.headers.get("Authorization")}),{status:209,headers:{"X-Loader":"active"}})}) }, provider: { id:"fetch-fixture", name:"Fetch Fixture", npm:"@ai-sdk/openai-compatible", models: { "fixture-model": { id:"fixture-model", name:"Fixture Model", api:{id:"fixture-model",npm:"@ai-sdk/openai-compatible"}, limit:{context:8192,output:1024} } } } } }`
	root := mobileProviderFixture(t, source)
	ctx := context.Background()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Remove(ctx, entry.Spec) }()
	var signedIn struct {
		OK      bool   `json:"ok"`
		Account string `json:"account"`
	}
	if err := Call(ctx, "apiKey", map[string]any{"provider": "fetch-fixture", "method": 0, "key": "test-key"}, &signedIn); err != nil || !signedIn.OK || signedIn.Account == "" {
		t.Fatalf("API key sign-in failed: account=%q err=%v", signedIn.Account, err)
	}
	response, err := Fetch(ctx, FetchRequest{Provider: "fetch-fixture", Account: signedIn.Account, NPM: "@ai-sdk/openai-compatible", URL: "https://api.example.test/v1/chat/completions", Method: http.MethodPost, Body: []byte(`{"model":"fixture-model"}`), Proxy: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	var result struct {
		URL           string `json:"url"`
		Method        string `json:"method"`
		Authorization string `json:"authorization"`
	}
	if err != nil || response.StatusCode != 209 || response.Header.Get("X-Loader") != "active" || json.Unmarshal(body, &result) != nil {
		t.Fatalf("custom loader response = status %d headers %v body %q err %v", response.StatusCode, response.Header, body, err)
	}
	if result.URL != "https://api.example.test/v1/chat/completions" || result.Method != http.MethodPost || result.Authorization != "Bearer test-key" {
		t.Fatalf("custom fetch request = %+v", result)
	}
}

func TestMobileProviderFetchRetriesEmptySuccessfulResponseOnce(t *testing.T) {
	source := `export default async function Plugin() { return { auth: { provider: "empty-retry-fixture", methods: [{type:"api",label:"API key"}], loader: async getAuth => ({apiKey:(await getAuth()).key,baseURL:"https://api.example.test/v1"}) }, provider: { id:"empty-retry-fixture", name:"Empty Retry Fixture", npm:"@ai-sdk/openai-compatible", models: { "fixture-model": { id:"fixture-model", name:"Fixture Model", api:{id:"fixture-model",npm:"@ai-sdk/openai-compatible"}, limit:{context:8192,output:1024} } } } } }`
	root := mobileProviderFixture(t, source)
	ctx := context.Background()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Remove(ctx, entry.Spec) }()
	var signedIn struct {
		OK      bool   `json:"ok"`
		Account string `json:"account"`
	}
	if err := Call(ctx, "apiKey", map[string]any{"provider": "empty-retry-fixture", "method": 0, "key": "test-key"}, &signedIn); err != nil || !signedIn.OK || signedIn.Account == "" {
		t.Fatalf("API key sign-in failed: account=%q err=%v", signedIn.Account, err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		requestBody, readErr := io.ReadAll(r.Body)
		if readErr != nil || string(requestBody) != `{"model":"fixture-model"}` || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("retry request lost body or auth header: body=%q authorization-present=%v error=%v", requestBody, r.Header.Get("Authorization") != "", readErr)
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"recovered"}}]}`))
	}))
	defer server.Close()
	response, err := Fetch(ctx, FetchRequest{Provider: "empty-retry-fixture", Account: signedIn.Account, NPM: "@ai-sdk/openai-compatible", URL: server.URL + "/v1/chat/completions", Method: http.MethodPost, Body: []byte(`{"model":"fixture-model"}`), Proxy: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || string(body) != `{"choices":[{"message":{"content":"recovered"}}]}` || requests.Load() != 2 {
		t.Fatalf("response = status %d body %q requests %d err %v", response.StatusCode, body, requests.Load(), err)
	}
}

func TestMobileProviderFetchRetryEmptySuccessIsBounded(t *testing.T) {
	cases := []struct {
		name      string
		method    string
		path      string
		responses []struct {
			status int
			body   string
		}
		wantCalls int
		wantBody  string
	}{
		{
			name:   "post empty then success",
			method: http.MethodPost,
			path:   "/v1/chat/completions",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusOK}, {status: http.StatusOK, body: "recovered"}},
			wantCalls: 2,
			wantBody:  "recovered",
		},
		{
			name:   "responses empty then success",
			method: http.MethodPost,
			path:   "/v1/responses",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusOK}, {status: http.StatusOK, body: "recovered"}},
			wantCalls: 2,
			wantBody:  "recovered",
		},
		{
			name:   "post nonempty",
			method: http.MethodPost,
			path:   "/v1/chat/completions",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusOK, body: "first"}},
			wantCalls: 1,
			wantBody:  "first",
		},
		{
			name:   "post non-success empty",
			method: http.MethodPost,
			path:   "/v1/chat/completions",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusBadGateway}},
			wantCalls: 1,
		},
		{
			name:   "post remains empty",
			method: http.MethodPost,
			path:   "/v1/chat/completions",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusOK}, {status: http.StatusOK}},
			wantCalls: 2,
		},
		{
			name:   "get empty",
			method: http.MethodGet,
			path:   "/v1/chat/completions",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusOK}},
			wantCalls: 1,
		},
		{
			name:   "unrelated post empty",
			method: http.MethodPost,
			path:   "/v1/models",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusOK}},
			wantCalls: 1,
		},
		{
			name:   "no content",
			method: http.MethodPost,
			path:   "/v1/chat/completions",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusNoContent}},
			wantCalls: 1,
		},
		{
			name:   "reset content",
			method: http.MethodPost,
			path:   "/v1/responses",
			responses: []struct {
				status int
				body   string
			}{{status: http.StatusResetContent}},
			wantCalls: 1,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			fetch := func() (*http.Response, error) {
				if calls >= len(test.responses) {
					return nil, io.EOF
				}
				response := test.responses[calls]
				calls++
				return &http.Response{StatusCode: response.status, Body: io.NopCloser(strings.NewReader(response.body))}, nil
			}
			response, err := mobileFetchRetryEmptySuccess(context.Background(), test.method, test.path, "upstream_transport", int64(len("request")), fetch)
			if err != nil || response == nil {
				t.Fatalf("response = %v, err = %v", response, err)
			}
			body, readErr := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if readErr != nil || calls != test.wantCalls || string(body) != test.wantBody {
				t.Fatalf("body = %q, calls = %d, err = %v", body, calls, readErr)
			}
		})
	}
}

func TestMobileProviderFetchRetryEmptySuccessHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	fetch := func() (*http.Response, error) {
		calls++
		cancel()
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	response, err := mobileFetchRetryEmptySuccess(ctx, http.MethodPost, "/v1/chat/completions", "upstream_transport", 7, fetch)
	if response != nil || err != context.Canceled || calls != 1 {
		t.Fatalf("response=%v err=%v calls=%d, want cancellation after first empty response", response, err, calls)
	}
}

func TestMobileProviderCustomLoaderFetchRetriesEmptyResponse(t *testing.T) {
	source := `let calls = 0; export default async function Plugin() { return { auth: { provider: "fetch-retry-fixture", methods: [{type:"api",label:"API key"}], loader: async getAuth => ({apiKey:(await getAuth()).key,baseURL:"https://api.example.test/v1",fetch:async () => { calls++; if (calls === 1) return new Response("",{status:200}); return new Response(JSON.stringify({attempt:calls}),{status:200,headers:{"X-Loader":"active"}}) }}) }, provider: { id:"fetch-retry-fixture", name:"Fetch Retry Fixture", npm:"@ai-sdk/openai-compatible", models: { "fixture-model": { id:"fixture-model", name:"Fixture Model", api:{id:"fixture-model",npm:"@ai-sdk/openai-compatible"}, limit:{context:8192,output:1024} } } } } }`
	root := mobileProviderFixture(t, source)
	ctx := context.Background()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Remove(ctx, entry.Spec) }()
	var signedIn struct {
		OK      bool   `json:"ok"`
		Account string `json:"account"`
	}
	if err := Call(ctx, "apiKey", map[string]any{"provider": "fetch-retry-fixture", "method": 0, "key": "test-key"}, &signedIn); err != nil || !signedIn.OK || signedIn.Account == "" {
		t.Fatalf("API key sign-in failed: account=%q err=%v", signedIn.Account, err)
	}
	response, err := Fetch(ctx, FetchRequest{Provider: "fetch-retry-fixture", Account: signedIn.Account, NPM: "@ai-sdk/openai-compatible", URL: "https://api.example.test/v1/chat/completions", Method: http.MethodPost, Body: []byte(`{"model":"fixture-model"}`), Proxy: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	var result struct {
		Attempt int `json:"attempt"`
	}
	if err != nil || response.StatusCode != http.StatusOK || response.Header.Get("X-Loader") != "active" || json.Unmarshal(body, &result) != nil || result.Attempt != 2 {
		t.Fatalf("custom fetch response = status %d headers %v body %q err %v", response.StatusCode, response.Header, body, err)
	}
}

func mobileTraceFixture(t *testing.T, loader string) FetchRequest {
	t.Helper()
	root := mobileProviderFixture(t, `let generation = 0
export default async () => ({
  auth: { provider: 'trace-fixture', methods: [{type:'api',label:'API key'}], loader: `+loader+` },
  provider: { id:'trace-fixture', name:'Trace Fixture', npm:'@ai-sdk/openai-compatible', models:{fixture:{name:'Fixture'}} }
})`)
	ctx := context.Background()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Remove(ctx, entry.Spec) })
	var signedIn struct {
		OK      bool   `json:"ok"`
		Account string `json:"account"`
	}
	if err := Call(ctx, "apiKey", map[string]any{"provider": "trace-fixture", "method": 0, "key": "test-key"}, &signedIn); err != nil || !signedIn.OK || signedIn.Account == "" {
		t.Fatal("fixture sign-in failed")
	}
	return FetchRequest{Provider: "trace-fixture", Account: signedIn.Account, Method: "POST", URL: "https://example.invalid/v1/chat/completions?private=1", Body: []byte("{}"), Proxy: "direct"}
}

func collectMobileFetchTrace(t *testing.T) *[]MobileFetchDiagnostic {
	t.Helper()
	var events []MobileFetchDiagnostic
	SetMobileFetchTraceHook(func(stage, source, outcome string, status, attempt int, request, response, ms int64, id uint64, method, endpoint, point string, us, sent int64) {
		events = append(events, MobileFetchDiagnostic{
			Stage: stage, Source: source, Outcome: outcome, Status: status, Attempt: attempt,
			RequestBytes: request, ResponseBytes: response, DurationMS: ms, TraceID: id, Method: method,
			Endpoint: endpoint, FailurePoint: point, DurationUS: us, SentBytes: sent,
		})
	})
	t.Cleanup(func() { SetMobileFetchTraceHook(nil) })
	return &events
}

func TestMobileProviderTracePairsRetryAndChildRequests(t *testing.T) {
	r := mobileTraceFixture(t, `async getAuth => {
  const version = String(++generation)
  return {headers:{'x-generation':version}, fetch:async (url, init) => {
    if (!(await getAuth())?.key || init.headers.get('x-generation') !== version) throw new Error('stale loader')
    return fetch(url.replace('/chat/completions','/messages'), {...init, body: init.body + version})
  }}
}`)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		n := calls.Add(1)
		if err != nil || len(body) != 3 || req.Header.Get("X-Generation") != string(body[2:]) || req.URL.Path != "/v1/messages" {
			t.Error("loader headers and request body do not match")
		}
		if n > 1 {
			_, _ = io.WriteString(w, "OK")
		}
	}))
	defer server.Close()
	r.URL = server.URL + "/v1/chat/completions?private=1"
	trace := collectMobileFetchTrace(t)
	var oldCount int
	SetMobileFetchDiagnosticHook(func(string, string, string, int, int, int64, int64, int64) { oldCount++ })
	t.Cleanup(func() { SetMobileFetchDiagnosticHook(nil) })
	res, err := Fetch(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil || string(body) != "OK" || calls.Load() != 2 || len(*trace) != 4 || oldCount != 4 {
		t.Fatalf("retry did not recover or hooks diverged, requests=%d traces=%d legacy=%d", calls.Load(), len(*trace), oldCount)
	}
	for i, e := range *trace {
		if e.TraceID == 0 || e.TraceID != (*trace)[0].TraceID || e.Attempt != i/2+1 || e.DurationUS < 0 || e.DurationMS != e.DurationUS/1000 || e.Status != 200 || e.Method != "POST" || e.ResponseBytes != int64(i/2*2) {
			t.Errorf("inconsistent trace at event %d", i)
		}
		if i%2 == 0 {
			if e.Stage != "provider_transport" || e.Source != "upstream_transport" || e.RequestBytes != 3 || e.SentBytes != 3 || e.Endpoint != "messages" || e.Outcome != "completed" || e.FailurePoint != "" {
				t.Errorf("unexpected transport metadata at event %d", i)
			}
		} else if e.Stage != "provider_fetch" || e.Source != "plugin_loader" || e.RequestBytes != 2 || e.SentBytes != -1 || e.Endpoint != "chat_completions" || (i == 1 && (e.Outcome != "empty_response" || e.FailurePoint != "empty_response")) || (i == 3 && (e.Outcome != "completed" || e.FailurePoint != "")) {
			t.Errorf("unexpected loader metadata at event %d", i)
		}
	}
}

func TestMobileProviderTraceLoaderFailuresBeforeTransport(t *testing.T) {
	for _, tc := range []struct{ name, loader, point string }{
		{"init", `async () => { throw new Error('private init') }`, "loader_init"},
		{"call", `async () => ({fetch: async () => { throw new Error('private network failure') }})`, "loader_call"},
		{"response", `async () => ({fetch: async () => ({status:700, headers:{}, arrayBuffer:async()=>new ArrayBuffer(0)})})`, "loader_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := mobileTraceFixture(t, tc.loader)
			trace := collectMobileFetchTrace(t)
			res, err := Fetch(context.Background(), r)
			if err == nil || res != nil || strings.Contains(err.Error(), "private") || len(*trace) != 1 {
				t.Fatal("expected one redacted loader failure without child requests")
			}
			e := (*trace)[0]
			if e.Stage != "provider_fetch" || e.Source != "plugin_loader" || e.Outcome != "loader_failure" || e.Status != 0 || e.TraceID == 0 || e.Attempt != 1 || e.Method != "POST" || e.Endpoint != "chat_completions" || e.FailurePoint != tc.point || e.SentBytes != -1 {
				t.Fatal("wrong loader failure metadata")
			}
		})
	}
}

func TestMobileProviderTraceBuildAndCancellation(t *testing.T) {
	trace := collectMobileFetchTrace(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for i, tc := range []struct {
		ctx                              context.Context
		target                           string
		input                            mobileFetchInput
		method, endpoint, outcome, point string
	}{
		{context.Background(), "not a url", mobileFetchInput{Method: "private"}, "OTHER", "other", "request_failure", "url"},
		{context.Background(), "https://example.invalid/v1/models?private", mobileFetchInput{BodyBase64: "!"}, "GET", "models", "request_failure", "decode"},
		{context.Background(), "https://example.invalid/v1/unused?path=/messages", mobileFetchInput{Method: "private method"}, "OTHER", "other", "request_failure", "request_build"},
		{ctx, "https://example.invalid/v1/responses", mobileFetchInput{Method: "PATCH"}, "PATCH", "responses", "cancelled", "cancelled"},
	} {
		result, err := mobileProviderFetchRequest(tc.ctx, tc.target, tc.input)
		if (err == nil && result["error"] == nil) || len(*trace) != i+1 {
			t.Fatalf("missing error or trace for request %d", i)
		}
		e := (*trace)[i]
		if e.Stage != "provider_transport" || e.Source != "upstream_transport" || e.TraceID == 0 || (i > 0 && e.TraceID <= (*trace)[i-1].TraceID) || e.Method != tc.method || e.Endpoint != tc.endpoint || e.Outcome != tc.outcome || e.FailurePoint != tc.point || e.SentBytes != 0 || e.Status != 0 {
			t.Fatalf("unexpected request failure metadata at event %d", i)
		}
	}
}

type mobileTraceRoundTrip func(*http.Request) (*http.Response, error)

func (fn mobileTraceRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestMobileProviderTracePartialWritesAndReadErrors(t *testing.T) {
	trace := collectMobileFetchTrace(t)
	old := mobileProviderClient
	defer func() { mobileProviderClient = old }()
	mobileProviderClient = &http.Client{Transport: mobileTraceRoundTrip(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if _, err := io.CopyN(io.Discard, req.Body, 2); err != nil {
			return nil, err
		}
		if req.URL.Path == "/messages" {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(io.MultiReader(strings.NewReader("abc"), io.LimitReader(mobileTraceReadError{}, 1)))}, nil
	})}
	for _, path := range []string{"/messages", "/responses"} {
		result, err := mobileProviderFetchRequest(context.Background(), "https://example.invalid"+path, mobileFetchInput{Method: "POST", Body: "12345"})
		if err != nil || result["error"] == nil {
			t.Fatal("expected a sanitized transport error")
		}
	}
	if len(*trace) != 2 {
		t.Fatal("expected one event for each partial transfer")
	}
	first, second := (*trace)[0], (*trace)[1]
	if first.SentBytes != 2 || first.RequestBytes != 5 || first.Status != 0 || first.Outcome != "network_failure" || first.FailurePoint != "transport" || second.SentBytes != 2 || second.Status != 200 || second.ResponseBytes != 3 || second.FailurePoint != "response_read" {
		t.Fatal("inaccurate partial transfer metadata")
	}
}

type mobileTraceReadError struct{}

func (mobileTraceReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
