package gui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMobileMarketHostedPythonNotice(t *testing.T) {
	root := t.TempDir()
	document := []byte(`<!doctype html><html><head><title>Dashboard</title></head><body data-mode="test"><main>content</main></body></html>`)
	r := httptest.NewRequest(http.MethodGet, "/ui", nil)
	const html = "text/html; charset=utf-8"
	unchanged := func(req *http.Request, content string, raw []byte) {
		t.Helper()
		if !bytes.Equal(raw, mobileDependencyNotice(req, root, content, raw)) {
			t.Fatal("unrelated content was modified")
		}
	}
	unchanged(r, html, document)
	if err := os.Mkdir(filepath.Join(root, "python"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "python", "requirements.txt")
	if err := os.WriteFile(file, []byte("# no dependencies\n"), 0600); err != nil {
		t.Fatal(err)
	}
	unchanged(r, html, document)
	if err := os.WriteFile(file, []byte("sample-package>=1.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := mobileDependencyNotice(r, root, html, document)
	if !bytes.Equal(bytes.Replace(got, []byte(mobilePythonNotice), nil, 1), document) || !bytes.Contains(got, []byte(`data-mode="test"><details`)) || bytes.Contains(got, []byte("sample-package")) {
		t.Fatal("missing or malformed local dependency notice")
	}
	unchanged(r, html, got)
	unchanged(r, html, []byte("<p>fragment</p>"))
	unchanged(r, "application/json", document)
	unchanged(httptest.NewRequest(http.MethodPost, "/ui", nil), html, document)
	unchanged(httptest.NewRequest(http.MethodGet, "/api/data", nil), html, document)
}
