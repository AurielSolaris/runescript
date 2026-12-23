package stdlib

import (
	"bytes"
	"io"
	"net/http"
	"slices"
	"testing"
)

type httpTestTransport func(*http.Request) (*http.Response, error)

func (f httpTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestHTTPRequestAndResponse(t *testing.T) {
	transport := httpClient.Transport
	t.Cleanup(func() { httpClient.Transport = transport })
	httpClient.Transport = httpTestTransport(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		want := []byte{255, 0, 65}
		body, err := io.ReadAll(req.Body)
		if err != nil || !bytes.Equal(body, want) || req.Method != "POST" ||
			req.URL.String() != "https://example.test/resource" || req.Header.Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("request: %s %s, %v, %v, %v", req.Method, req.URL, req.Header, body, err)
		}
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     http.Header{"X-Test": {"first", "second"}},
			Body:       io.NopCloser(bytes.NewReader(want)),
		}, nil
	})
	p := Lookup("http")
	response := p.Overloads["request"][1].Impl([]any{
		"POST", "https://example.test/resource",
		[][]string{{"content-type", "application/octet-stream"}}, []byte{255, 0, 65},
	})
	if got := p.Funcs["status"].Impl([]any{response}); got != int64(404) {
		t.Errorf("status: %v", got)
	}
	if got := p.Funcs["headerValues"].Impl([]any{response, "x-test"}).([]string); !slices.Equal(got, []string{"first", "second"}) {
		t.Errorf("header values: %v", got)
	}
	if got := p.Funcs["body"].Impl([]any{response}).([]byte); !bytes.Equal(got, []byte{255, 0, 65}) {
		t.Errorf("body: %v", got)
	}
	if got := p.Funcs["text"].Impl([]any{response}); got != "\uFFFD\x00A" {
		t.Errorf("text: %q", got)
	}
}
