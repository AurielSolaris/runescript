package stdlib

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AurielSolaris/runescript/internal/types"
)

const httpBodyLimit = 16 * 1024 * 1024

var httpClient = &http.Client{Timeout: 30 * time.Second}

type httpResponse struct {
	status int64
	header http.Header
	body   []byte
}

var HTTPResponse = types.NewOpaque("http.Response")
var HTTPPending = types.NewOpaque("http.Pending")

type httpCompletion struct {
	response *httpResponse
	failure  any
}

type httpPending struct {
	mu     sync.Mutex
	done   chan httpCompletion
	result *httpCompletion
}

func startHTTPRequest(method, url string, headers [][]string, body string) *httpPending {
	// Snapshot request data before crossing the goroutine boundary.
	req := newHTTPRequest(method, url, headers, strings.NewReader(body))
	pending := &httpPending{done: make(chan httpCompletion, 1)}
	go func() {
		var result httpCompletion
		defer func() {
			result.failure = recover()
			pending.done <- result
		}()
		result.response = receiveHTTPResponse(req)
	}()
	return pending
}

func (p *httpPending) poll() any {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.result == nil {
		select {
		case result := <-p.done:
			p.result = &result
		default:
			return nil
		}
	}
	if p.result.failure != nil {
		panic(p.result.failure)
	}
	return p.result.response
}

func init() {
	s := types.StringT
	data, stringsArray := types.NewArray(types.Uint8), types.NewArray(s)
	headers := types.NewArray(stringsArray)
	response := HTTPResponse
	p := &Package{Path: "http", Qualifier: "http", NoJavaScript: true, Types: map[string]*types.Type{
		"Response": response, "Pending": HTTPPending,
	}}
	p.add(
		fn("get", response, func(a []any) any {
			return sendHTTPRequest(http.MethodGet, str(a[0]), nil, nil)
		}, s),
		fn("request", response, func(a []any) any {
			return sendHTTPRequest(str(a[0]), str(a[1]), a[2].([][]string), strings.NewReader(str(a[3])))
		}, s, s, headers, s),
		fn("request", response, func(a []any) any {
			return sendHTTPRequest(str(a[0]), str(a[1]), a[2].([][]string), bytes.NewReader(a[3].([]byte)))
		}, s, s, headers, data),
		fn("start", HTTPPending, func(a []any) any {
			return startHTTPRequest(str(a[0]), str(a[1]), a[2].([][]string), str(a[3]))
		}, s, s, headers, s),
		fn("poll", response, func(a []any) any { return a[0].(*httpPending).poll() }, HTTPPending),
		fn("status", types.Int, func(a []any) any { return a[0].(*httpResponse).status }, response),
		fn("header", s, func(a []any) any { return a[0].(*httpResponse).header.Get(str(a[1])) }, response, s),
		fn("headerValues", stringsArray, func(a []any) any {
			return a[0].(*httpResponse).header.Values(str(a[1]))
		}, response, s),
		fn("body", data, func(a []any) any { return a[0].(*httpResponse).body }, response),
		fn("text", s, func(a []any) any { return decodeUTF8(a[0].(*httpResponse).body) }, response),
	)
	p.Overloads["request"][1].JSName = "requestBytes"
	addHTTPStreamFunctions(p, headers, data, stringsArray)
	register(p)
}

func newHTTPRequest(method, url string, headers [][]string, body io.Reader) *http.Request {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		argFault("invalid request: %s", err)
	}
	if req.URL.Hostname() == "" || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		argFault("expected an absolute HTTP or HTTPS URL")
	}
	for _, pair := range headers {
		if len(pair) != 2 {
			argFault("each header must have a name and a value")
		}
		req.Header.Add(pair[0], pair[1])
	}
	return req
}

func sendHTTPRequest(method, url string, headers [][]string, body io.Reader) *httpResponse {
	return receiveHTTPResponse(newHTTPRequest(method, url, headers, body))
}

func receiveHTTPResponse(req *http.Request) *httpResponse {
	res, err := httpClient.Do(req)
	if err != nil {
		panic(Fault{Type: "Error", Message: err.Error()})
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, httpBodyLimit+1))
	if err != nil {
		panic(Fault{Type: "Error", Message: "cannot read response body: " + err.Error()})
	}
	if len(data) > httpBodyLimit {
		rangeFault("response body exceeds %d bytes", httpBodyLimit)
	}
	return &httpResponse{status: int64(res.StatusCode), header: res.Header, body: data}
}
