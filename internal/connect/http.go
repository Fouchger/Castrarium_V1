package connect

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 30 * time.Second}

type request struct {
	method, url string
	query       url.Values
	form        url.Values
	json        any
	headers     map[string]string
	user, pass  string
}

// statusError is a service's refusal.
type statusError struct {
	code int
	body string
}

func (e statusError) Error() string {
	body := strings.TrimSpace(e.body)
	if len(body) > 200 {
		body = body[:200]
	}
	return strings.TrimSpace(fmt.Sprintf("%d %s %s", e.code, http.StatusText(e.code), body))
}

// do sends a request and returns the response's body.
func do(ctx context.Context, r request) ([]byte, error) {
	target := r.url
	if len(r.query) > 0 {
		sep := "?"
		if strings.Contains(target, "?") {
			sep = "&"
		}
		target += sep + r.query.Encode()
	}
	var body io.Reader
	contentType := ""
	switch {
	case r.json != nil:
		data, err := json.Marshal(r.json)
		if err != nil {
			return nil, err
		}
		body, contentType = bytes.NewReader(data), "application/json"
	case r.form != nil:
		body, contentType = strings.NewReader(r.form.Encode()), "application/x-www-form-urlencoded"
	}
	if r.method == "" {
		r.method = http.MethodGet
		if body != nil {
			r.method = http.MethodPost
		}
	}
	req, err := http.NewRequestWithContext(ctx, r.method, target, body)
	if err != nil {
		return nil, errors.New("invalid address")
	}
	req.Header.Set("User-Agent", "Castrarium")
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	if r.user != "" || r.pass != "" {
		req.SetBasicAuth(r.user, r.pass)
	}
	res, err := client.Do(req)
	if err != nil {
		// The address may hold a token; say only what went wrong.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("unable to connect to %s: %w", req.URL.Host, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err == nil && res.StatusCode >= 300 {
		err = statusError{res.StatusCode, string(data)}
	}
	return data, err
}

func send(ctx context.Context, r request) error {
	_, err := do(ctx, r)
	return err
}

// baseURL builds the address of a server from host, port, TLS and URL base
// settings.
func baseURL(s Settings) string {
	scheme := "http"
	if s.Bool("useSsl") {
		scheme = "https"
	}
	host := s.Str("host")
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if port := s.Int("port"); port > 0 {
		host += ":" + strconv.Itoa(port)
	}
	base := strings.Trim(s.Str("urlBase"), "/")
	if base != "" {
		base = "/" + base
	}
	return scheme + "://" + host + base
}

func serverFields(port int) []Field {
	return []Field{
		{Name: "host", Label: "Host", Type: "text", Required: true, Placeholder: "localhost"},
		{Name: "port", Label: "Port", Type: "number", Required: true, Default: port},
		{Name: "useSsl", Label: "Use SSL", Type: "checkbox", Help: "Connect over HTTPS instead of HTTP"},
		{Name: "urlBase", Label: "URL Base", Type: "text", Advanced: true, Help: "Adds a prefix to the url, such as http://[host]:[port]/[urlBase]"},
	}
}
