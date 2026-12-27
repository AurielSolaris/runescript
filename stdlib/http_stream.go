package stdlib

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"math"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/AurielSolaris/runescript/internal/types"
)

const httpStreamBufferSize = 64 * 1024

var httpStreamTransport = http.DefaultTransport.(*http.Transport)

type httpStreamOptions struct {
	headerTimeout    time.Duration
	totalTimeout     time.Duration
	roots            *x509.CertPool
	followSameOrigin bool
}

type httpStreamResponse struct {
	status    int64
	header    http.Header
	body      io.ReadCloser
	reader    *bufio.Reader
	transport *http.Transport
	cancel    context.CancelFunc
	eof       bool
}

func addHTTPStreamFunctions(p *Package, headers, data, stringsArray *types.Type) {
	s, v := types.StringT, types.VoidT
	options := types.NewOpaque("http.StreamOptions")
	response := types.NewOpaque("http.StreamResponse")
	p.Types["StreamOptions"], p.Types["StreamResponse"] = options, response
	p.add(
		fn("streamOptions", options, func(_ []any) any {
			return &httpStreamOptions{headerTimeout: 30 * time.Second, totalTimeout: 30 * time.Second}
		}),
		fn("setTimeouts", v, func(a []any) any {
			opts := a[0].(*httpStreamOptions)
			header, total := httpTimeout(a[1].(int64)), httpTimeout(a[2].(int64))
			opts.headerTimeout, opts.totalTimeout = header, total
			return nil
		}, options, types.Int64, types.Int64),
		fn("addRootCA", v, func(a []any) any {
			a[0].(*httpStreamOptions).addRootCA(str(a[1]))
			return nil
		}, options, s),
		fn("setFollowSameOriginRedirects", v, func(a []any) any {
			a[0].(*httpStreamOptions).followSameOrigin = a[1].(bool)
			return nil
		}, options, types.BoolT),
		envFn("open", response, func(env *Env, a []any) any {
			req := newHTTPRequest(str(a[0]), str(a[1]), a[2].([][]string), strings.NewReader(str(a[3])))
			return openHTTPStream(env, req, a[4].(*httpStreamOptions))
		}, s, s, headers, s, options),
		envFn("open", response, func(env *Env, a []any) any {
			req := newHTTPRequest(str(a[0]), str(a[1]), a[2].([][]string), bytes.NewReader(a[3].([]byte)))
			return openHTTPStream(env, req, a[4].(*httpStreamOptions))
		}, s, s, headers, data, options),
		fn("status", types.Int, func(a []any) any { return a[0].(*httpStreamResponse).status }, response),
		fn("header", s, func(a []any) any { return a[0].(*httpStreamResponse).header.Get(str(a[1])) }, response, s),
		fn("headerValues", stringsArray, func(a []any) any {
			return a[0].(*httpStreamResponse).header.Values(str(a[1]))
		}, response, s),
		envFn("read", data, func(env *Env, a []any) any {
			return a[0].(*httpStreamResponse).read(env, a[1].(int64))
		}, response, types.Int),
		envFn("close", v, func(env *Env, a []any) any {
			a[0].(*httpStreamResponse).close(env)
			return nil
		}, response),
	)
	p.Overloads["open"][1].JSName = "openBytes"
	p.Overloads["status"][1].JSName = "streamStatus"
	p.Overloads["header"][1].JSName = "streamHeader"
	p.Overloads["headerValues"][1].JSName = "streamHeaderValues"
}

func httpTimeout(ms int64) time.Duration {
	if ms < 0 || ms > math.MaxInt64/int64(time.Millisecond) {
		rangeFault("timeout in milliseconds is out of range")
	}
	return time.Duration(ms) * time.Millisecond
}

func (opts *httpStreamOptions) addRootCA(pem string) {
	roots := opts.roots
	if roots == nil {
		var err error
		roots, err = x509.SystemCertPool()
		if err != nil {
			panic(Fault{Type: "Error", Message: "cannot load system trust roots: " + err.Error()})
		}
	}
	if !roots.AppendCertsFromPEM([]byte(pem)) {
		argFault("expected at least one PEM certificate")
	}
	opts.roots = roots
}

func openHTTPStream(env *Env, req *http.Request, opts *httpStreamOptions) *httpStreamResponse {
	if runtime.GOOS == "js" {
		panic(Fault{Type: "Error", Message: "HTTP streaming requires a non-browser Go VM"})
	}
	transport := httpStreamTransport.Clone()
	transport.ResponseHeaderTimeout = opts.headerTimeout
	transport.DisableCompression = true
	if opts.roots != nil {
		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = &tls.Config{}
		}
		transport.TLSClientConfig.RootCAs = opts.roots.Clone()
	}
	follow := opts.followSameOrigin
	client := http.Client{
		Transport: transport,
		Timeout:   opts.totalTimeout,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			origin := via[0].URL
			if !follow || next.URL.Scheme != origin.Scheme || !strings.EqualFold(next.URL.Host, origin.Host) || len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	ctx, cancel := context.WithCancel(req.Context())
	res, err := client.Do(req.WithContext(ctx))
	if err != nil {
		cancel()
		transport.CloseIdleConnections()
		panic(Fault{Type: "Error", Message: err.Error()})
	}
	stream := &httpStreamResponse{
		status: int64(res.StatusCode), header: res.Header, body: res.Body,
		reader: bufio.NewReaderSize(res.Body, httpStreamBufferSize), transport: transport, cancel: cancel,
	}
	if env.httpStreams == nil {
		env.httpStreams = make(map[*httpStreamResponse]struct{})
	}
	env.httpStreams[stream] = struct{}{}
	return stream
}

func (stream *httpStreamResponse) read(env *Env, maxBytes int64) []byte {
	if maxBytes <= 0 {
		argFault("byte count must be positive")
	}
	if stream.eof {
		return nil
	}
	if stream.reader == nil {
		panic(Fault{Type: "Error", Message: "response body is closed"})
	}
	chunk, err := readChunk(stream.reader, int(min(maxBytes, httpStreamBufferSize)))
	if len(chunk) == 0 || err != nil {
		stream.eof = err == nil
		stream.close(env)
	}
	if err != nil {
		panic(Fault{Type: "Error", Message: "cannot read response body: " + err.Error()})
	}
	return chunk
}

func (stream *httpStreamResponse) close(env *Env) {
	if stream.body == nil {
		return
	}
	stream.cancel()
	stream.body.Close()
	stream.transport.CloseIdleConnections()
	stream.body, stream.reader, stream.transport, stream.cancel = nil, nil, nil, nil
	delete(env.httpStreams, stream)
}

// CloseHTTPStreams releases open response bodies when the program exits.
func (env *Env) CloseHTTPStreams() {
	for stream := range env.httpStreams {
		stream.close(env)
	}
}
