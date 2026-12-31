package scripting

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/jsutil"
	"github.com/dop251/goja"
)

// Values of the code property on an error thrown by a network call, so a
// script can tell a request that never left from one that may have been acted
// on.
const (
	netCodeNotAllowed = "not_allowed" // the server is not in allowed_hosts
	netCodeConnect    = "connect"     // no connection, so nothing was sent
	netCodeTimeout    = "timeout"     // no full answer in time; it may have been acted on
	netCodeNetwork    = "network"     // failed part way; it may have been acted on
	netCodeClosed     = "closed"      // the WebSocket is already closed
)

// scriptTransport is shared by every script so connections are reused. v3.http
// uses it without an http.Client, which would follow redirects, or fail on a
// Location it cannot parse: the script gets the 3xx response, and the sysop's
// headers never reach a server that is not in allowed_hosts.
var scriptTransport = http.DefaultTransport.(*http.Transport).Clone()

// netReason is an error text written here, so it is safe to log and to throw.
// Text from elsewhere can repeat what a server sent; see safeReason.
type netReason string

func (r netReason) Error() string { return string(r) }

// connTrace records the connection a request was given. While conn is nil
// nothing can have been sent.
type connTrace struct{ conn net.Conn }

// traceConn returns ctx set up to fill in the returned connTrace.
func traceConn(ctx context.Context) (context.Context, *connTrace) {
	t := &connTrace{}
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) { t.conn = info.Conn },
	}), t
}

// httpMethods are the methods v3.http.request accepts.
var httpMethods = []string{
	http.MethodGet, http.MethodHead, http.MethodPost,
	http.MethodPut, http.MethodPatch, http.MethodDelete,
}

// reservedHeaders are the headers a script may not set, in canonical form.
// The HTTP client manages them: Accept-Encoding because setting it turns off
// decompression, the rest because they frame the request.
var reservedHeaders = []string{
	"Accept-Encoding", "Connection", "Content-Length", "Host", "Transfer-Encoding", "Upgrade",
}

// registerHTTP creates the v3.http object, which sends HTTP requests to the
// servers in ScriptConfig.AllowedHosts. It is registered even with none, so a
// script on a door without the setting gets an error that names it.
func registerHTTP(v3 *goja.Object, eng *Engine) {
	vm := eng.vm
	obj := vm.NewObject()

	// get(url, opts)
	jsutil.Set(obj, "get", func(call goja.FunctionCall) goja.Value {
		return eng.httpRequest("v3.http.get", http.MethodGet, call.Argument(0), nil, call.Argument(1))
	})

	// post(url, body, opts)
	jsutil.Set(obj, "post", func(call goja.FunctionCall) goja.Value {
		return eng.httpRequest("v3.http.post", http.MethodPost, call.Argument(0), call.Argument(1), call.Argument(2))
	})

	// request(method, url, opts) — the body is opts.body.
	jsutil.Set(obj, "request", func(call goja.FunctionCall) goja.Value {
		method := strings.ToUpper(call.Argument(0).String())
		if !slices.Contains(httpMethods, method) {
			panic(vm.NewGoError(fmt.Errorf("v3.http.request: method must be one of %s", strings.Join(httpMethods, ", "))))
		}
		return eng.httpRequest("v3.http.request", method, call.Argument(1), nil, call.Argument(2))
	})

	jsutil.Set(v3, "http", obj)
}

// httpRequest sends one request for the script-facing function named call and
// returns its response object. body nil means take it from opts.body. Every
// failure is thrown as a JS exception; any HTTP status is a normal return.
func (eng *Engine) httpRequest(call, method string, rawURL, body, opts goja.Value) goja.Value {
	vm := eng.vm
	throw := func(err error) { panic(vm.NewGoError(err)) }

	target, origin, secret := eng.allowedTarget(call, rawURL, nil)
	o := eng.netOptions(call, opts, secret)
	if body == nil {
		body = o.body
	}
	content, err := textArg(call, "body", body)
	if err != nil {
		throw(err)
	}
	if err := checkBytes(call, "body", len(content), eng.net.HTTPRequestBytes); err != nil {
		throw(err)
	}

	eng.startReader() // a hang-up is noticed by reading the session
	ctx, cancel := context.WithTimeout(eng.ctx, o.timeout)
	defer cancel()
	ctx, trace := traceConn(ctx)
	var reader io.Reader
	if content != "" {
		reader = strings.NewReader(content)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		throw(fmt.Errorf("%s: the request is not valid", call))
	}
	req.Header = o.headers

	start := time.Now()
	resp, err := scriptTransport.RoundTrip(req)
	if err != nil {
		eng.throwNet(call, origin, o.timeout, trace.conn != nil, err)
	}
	defer func() { _ = resp.Body.Close() }() // read-only
	// The transport decompresses as this reads, so the cap is on what the
	// script would hold, not on what came over the wire.
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(eng.net.HTTPResponseBytes)+1))
	if err != nil {
		eng.throwNet(call, origin, o.timeout, true, err)
	}
	if len(data) > eng.net.HTTPResponseBytes {
		throw(fmt.Errorf("%s: the response is over the %s limit", call, formatBytes(eng.net.HTTPResponseBytes)))
	}
	slog.Info("V3 script HTTP request", "node", eng.session.NodeNumber, "method", method,
		"host", origin, "status", resp.StatusCode, "duration_ms", time.Since(start).Milliseconds())

	headers := vm.NewObject()
	for name, values := range resp.Header {
		jsutil.Set(headers, strings.ToLower(name), strings.Join(values, ", "))
	}
	result := vm.NewObject()
	jsutil.Set(result, "status", resp.StatusCode)
	jsutil.Set(result, "ok", resp.StatusCode >= 200 && resp.StatusCode < 300)
	jsutil.Set(result, "headers", headers)
	jsutil.Set(result, "body", string(data))
	return result
}

// webSocketSchemes maps the WebSocket schemes to those allowed hosts are
// written with.
var webSocketSchemes = map[string]string{"ws": "http", "wss": "https"}

// allowedTarget parses the URL a script gave and finds its server in
// AllowedHosts. schemes, unless nil, are the only schemes the URL may have,
// each with the http or https it stands for. It returns the URL, its origin and the sysop's headers for
// the server, and throws when the server is not allowed.
func (eng *Engine) allowedTarget(call string, rawURL goja.Value, schemes map[string]string) (*url.URL, string, map[string]string) {
	if isNullish(rawURL) {
		panic(eng.vm.NewGoError(errMissingArgs(call, "url")))
	}
	target, err := url.Parse(rawURL.String())
	if err != nil {
		panic(eng.vm.NewGoError(fmt.Errorf("%s: the URL is not valid", call)))
	}
	if schemes != nil {
		scheme, ok := schemes[target.Scheme] // url.Parse lowercased it
		if !ok {
			panic(eng.vm.NewGoError(fmt.Errorf("%s: URL must start with ws:// or wss://", call)))
		}
		target.Scheme = scheme
	}
	origin, err := config.URLOrigin(target)
	if err != nil {
		panic(eng.vm.NewGoError(fmt.Errorf("%s: %w", call, err)))
	}
	for _, host := range eng.cfg.AllowedHosts {
		// An entry that does not parse allows nothing; LoadDoors warned of it.
		if allowed, err := config.NormalizeOrigin(host.URL); err == nil && allowed == origin {
			return target, origin, host.Headers
		}
	}
	panic(eng.netError(netCodeNotAllowed,
		fmt.Errorf("%s: %s is not in this door's allowed_hosts", call, origin)))
}

// netOpts are the options a script passes to a network call.
type netOpts struct {
	headers http.Header
	timeout time.Duration
	body    goja.Value
}

// netOptions reads a script's options object, which may be absent, and throws
// when one of its values is unusable. The headers it returns include secret,
// the sysop's, over any the script gave.
func (eng *Engine) netOptions(call string, v goja.Value, secret map[string]string) netOpts {
	throw := func(err error) { panic(eng.vm.NewGoError(err)) }
	o := eng.scriptOptions(call, v)
	for name, value := range secret {
		if !validHeader(name, value) {
			throw(fmt.Errorf("%s: a header in this door's allowed_hosts is not valid", call))
		}
		o.headers.Set(name, value)
	}
	return o
}

// validHeader reports whether name and value can be sent as a header: the
// transport refuses others only once it has a connection.
func validHeader(name, value string) bool {
	return name != "" &&
		!strings.ContainsFunc(name, func(r rune) bool {
			return r <= ' ' || r >= 0x7f || strings.ContainsRune("\"(),/:;<=>?@[\\]{}", r)
		}) &&
		!strings.ContainsFunc(value, func(r rune) bool { return (r < ' ' && r != '\t') || r == 0x7f })
}

// scriptOptions is netOptions without the sysop's headers.
func (eng *Engine) scriptOptions(call string, v goja.Value) netOpts {
	throw := func(err error) { panic(eng.vm.NewGoError(err)) }
	o := netOpts{headers: http.Header{}, timeout: eng.net.Timeout}
	if isNullish(v) {
		return o
	}
	obj := v.ToObject(eng.vm)
	o.body = obj.Get("body")
	if t := obj.Get("timeout"); !isNullish(t) {
		ms := t.ToInteger()
		if ms <= 0 || ms > eng.net.MaxTimeout.Milliseconds() {
			throw(fmt.Errorf("%s: timeout must be 1 to %d milliseconds", call, eng.net.MaxTimeout.Milliseconds()))
		}
		o.timeout = time.Duration(ms) * time.Millisecond
	}
	if h := obj.Get("headers"); !isNullish(h) {
		headers := h.ToObject(eng.vm)
		for _, name := range headers.Keys() {
			canonical := http.CanonicalHeaderKey(name)
			if slices.Contains(reservedHeaders, canonical) || strings.HasPrefix(canonical, "Sec-Websocket-") {
				throw(fmt.Errorf("%s: a script cannot set the %s header", call, canonical))
			}
			value := headers.Get(name).String()
			if !validHeader(name, value) {
				throw(fmt.Errorf("%s: invalid header %q", call, name))
			}
			o.headers.Set(name, value)
		}
	}
	return o
}

// throwNet throws err, a failed exchange with origin, as an error that says
// what happened in words of its own (safeReason), without the path, query or
// headers of the request or anything the server sent. When the script
// itself is being stopped it throws ErrTerminated instead. connected says a
// connection was made at some point. The transport sends a request again when
// a reused connection drops, so a failure to connect can come after the server
// had the request.
func (eng *Engine) throwNet(call, origin string, timeout time.Duration, connected bool, err error) {
	if eng.ctx.Err() != nil {
		panic(eng.vm.NewGoError(ErrTerminated))
	}
	var op *net.OpError
	code := netCodeNetwork
	switch {
	case !connected && errors.As(err, &op) && op.Op == "dial":
		code = netCodeConnect
	case errors.Is(err, context.DeadlineExceeded):
		code = netCodeTimeout
		err = netReason(fmt.Sprintf("no answer within %s", timeout))
	}
	reason := safeReason(err)
	slog.Warn("V3 script network call failed", "node", eng.session.NodeNumber,
		"call", call, "host", origin, "code", code, "error", reason)
	panic(eng.netError(code, fmt.Errorf("%s: %s: %s", call, origin, reason)))
}

// safeReason describes err without any text a server sent. Errors from the HTTP and WebSocket libraries can quote a response header, such as a
// Location with a token in it.
func safeReason(err error) string {
	var (
		reason    netReason
		dns       *net.DNSError
		errno     syscall.Errno
		op        *net.OpError
		notTLS    tls.RecordHeaderError
		cert      *tls.CertificateVerificationError
		authority x509.UnknownAuthorityError
		name      x509.HostnameError
	)
	switch {
	case errors.As(err, &reason):
		return string(reason)
	case errors.As(err, &dns):
		return "name lookup failed: " + dns.Err
	case errors.As(err, &errno):
		return errno.Error()
	case errors.As(err, &op):
		return op.Op + " failed"
	case errors.As(err, &notTLS):
		return "the server does not speak TLS on this port"
	case errors.As(err, &authority):
		return "certificate refused: unknown authority"
	case errors.As(err, &name):
		return "certificate refused: it is for another name"
	case errors.As(err, &cert):
		return "certificate refused"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "the server closed the connection"
	}
	return "the exchange failed"
}

// netError makes the JS exception for err with its code property set.
func (eng *Engine) netError(code string, err error) *goja.Object {
	ex := eng.vm.NewGoError(err)
	jsutil.Set(ex, "code", code)
	return ex
}

// textArg returns v as text, "" when it is absent. Anything but a string is an
// error: an object would otherwise be sent as "[object Object]".
func textArg(call, what string, v goja.Value) (string, error) {
	if isNullish(v) {
		return "", nil
	}
	s, ok := v.Export().(string)
	if !ok {
		return "", fmt.Errorf("%s: %s must be a string (use JSON.stringify for an object)", call, what)
	}
	return s, nil
}

// isNullish reports whether v is missing, undefined or null.
func isNullish(v goja.Value) bool {
	return v == nil || goja.IsUndefined(v) || goja.IsNull(v)
}
