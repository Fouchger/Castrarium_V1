package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
)

func TestRefuseCrossOrigin(t *testing.T) {
	handler := (&Server{}).refuseCrossOrigin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	const site, other = "http://castrarium.local:5056", "http://castrarium.local:8080"
	for _, c := range []struct {
		name, method, origin, referer, contentType, apiKey, upgrade string
		signedIn                                                    bool
		want                                                        int
	}{
		{name: "same origin", method: "POST", origin: site, contentType: "application/json", signedIn: true, want: 200},
		{name: "same site by referer", method: "DELETE", referer: site + "/movies", signedIn: true, want: 200},
		{name: "cross-origin POST", method: "POST", origin: other, contentType: "application/json", signedIn: true, want: 403},
		{name: "cross-origin PUT", method: "PUT", origin: other, contentType: "application/json", signedIn: true, want: 403},
		{name: "cross-origin DELETE", method: "DELETE", origin: other, signedIn: true, want: 403},
		{name: "opaque origin", method: "POST", origin: "null", signedIn: true, want: 403},
		{name: "no origin with a session", method: "POST", signedIn: true, want: 403},
		{name: "cross-origin WebSocket", method: "GET", origin: other, upgrade: "websocket", signedIn: true, want: 403},
		{name: "same-origin WebSocket", method: "GET", origin: site, upgrade: "websocket", signedIn: true, want: 200},
		{name: "cross-origin read", method: "GET", origin: other, signedIn: true, want: 200},
		{name: "cross-origin sign-in", method: "POST", origin: other, contentType: "application/json", want: 403},
		{name: "form post", method: "POST", origin: site, contentType: "text/plain", signedIn: true, want: 415},
		{name: "upload", method: "POST", origin: site, contentType: "multipart/form-data; boundary=x", signedIn: true, want: 200},
		{name: "API key", method: "POST", origin: other, apiKey: "key", signedIn: true, want: 200},
		{name: "script without a session", method: "POST", contentType: "application/json", want: 200},
	} {
		body := ""
		if c.contentType != "" {
			body = "{}"
		}
		req := httptest.NewRequest(c.method, site+"/api/v1/x", strings.NewReader(body))
		for header, value := range map[string]string{
			"Origin": c.origin, "Referer": c.referer, "Content-Type": c.contentType, "X-API-Key": c.apiKey, "Upgrade": c.upgrade,
		} {
			if value != "" {
				req.Header.Set(header, value)
			}
		}
		if c.signedIn {
			req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: "session"})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
