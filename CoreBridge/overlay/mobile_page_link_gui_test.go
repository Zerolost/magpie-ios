package gui

import (
	"bytes"
	"net/http/httptest"
	"testing"
)

func TestMobileMarketPageBrowserLink(t *testing.T) {
	r := httptest.NewRequest("GET", "/service/ui", nil)
	page := []byte(`<body><input readonly><button type="button">Open</button></body>`)
	updated := mobileLinkDocument(r, "text/html; charset=utf-8", page)
	if !bytes.Contains(updated, []byte(`<body><script src="./_ios_login_link.js" defer></script>`)) || !bytes.Equal(updated, mobileLinkDocument(r, "text/html", updated)) {
		t.Fatal("link bridge unavailable or repeated")
	}
	for _, test := range []struct{ path, method, content, data string }{
		{"/ui", "GET", "application/json", string(page)},
		{"/api", "GET", "text/html", string(page)},
		{"/ui", "POST", "text/html", string(page)},
		{"/ui", "GET", "text/html", "<body><input></body>"},
	} {
		r := httptest.NewRequest(test.method, test.path, nil)
		if string(mobileLinkDocument(r, test.content, []byte(test.data))) != test.data {
			t.Fatal("unrelated document changed")
		}
	}
}
