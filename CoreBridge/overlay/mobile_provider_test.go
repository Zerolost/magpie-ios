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
