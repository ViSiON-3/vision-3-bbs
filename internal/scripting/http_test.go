package scripting

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/coder/websocket"
)

// allow lists servers without headers.
func allow(urls ...string) []config.AllowedHost {
	var hosts []config.AllowedHost
	for _, u := range urls {
		hosts = append(hosts, config.AllowedHost{URL: u})
	}
	return hosts
}

// newServer starts a loopback server that lasts for the test.
func newServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

// thrown runs the JS statement and returns the message and code it threw.
func (h *scriptHarness) thrown(stmt string) (msg, code string) {
	h.t.Helper()
	v := h.eval(`(function () { try { ` + stmt + ` } catch (e) { return [String(e), String(e.code)]; } return null; })()`)
	pair, ok := v.Export().([]any)
	if !ok {
		h.t.Fatalf("%s: threw nothing", stmt)
	}
	return pair[0].(string), pair[1].(string)
}

func TestHTTPRequestAndResponse(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Reply", "yes")
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusInternalServerError)
		}
		_, _ = fmt.Fprintf(w, "%s %s %s %s", r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type"), body)
	})
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL)})
	h.eval(`var base = "` + srv.URL + `"`)
	for expr, want := range map[string]string{
		`v3.http.get(base + "/a?b=c").body`:                                                  "GET /a?b=c  ",
		`v3.http.post(base + "/p", "½", {headers: {"content-type": "text/xml"}}).body`:       "POST /p text/xml ½",
		`v3.http.request("put", base + "/q", {body: "x"}).body`:                              "PUT /q  x",
		`v3.http.post(base, null, null).body`:                                                "POST /  ",
		`v3.http.request("HEAD", base).body`:                                                 "",
		`v3.http.get(base).headers["x-reply"]`:                                               "yes",
		`var r = v3.http.get(base); r.status + " " + r.ok`:                                   "200 true",
		`var f = v3.http.get(base + "/fail"); f.status + " " + f.ok + " " + (f.body !== "")`: "500 false true",
	} {
		if got := h.eval(expr).String(); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
}

// Only a server the sysop listed may be reached: not another port, scheme or
// host, and not one dressed up to look like an allowed one.
func TestHTTPRefusesUnlistedHosts(t *testing.T) {
	var hits atomic.Int32
	count := func(http.ResponseWriter, *http.Request) { hits.Add(1) }
	allowed, other := newServer(t, count), newServer(t, count)
	h := newHarness(t, harnessOpts{allowedHosts: allow(allowed.URL)})
	otherHost := strings.TrimPrefix(other.URL, "http://")
	allowedHost := strings.TrimPrefix(allowed.URL, "http://")

	for _, u := range []string{other.URL, "https://" + allowedHost, "http://localhost:" + strings.Split(allowedHost, ":")[1]} {
		msg, code := h.thrown(`v3.http.get("` + u + `")`)
		if code != "not_allowed" || !strings.Contains(msg, "allowed_hosts") {
			t.Errorf("get(%s) threw %q, code %q", u, msg, code)
		}
	}
	for _, u := range []string{"http://" + allowedHost + "@" + otherHost + "/", "file:///etc/passwd", "/relative", "http://%zz"} {
		h.thrown(`v3.http.get("` + u + `")`)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d refused requests reached a server", n)
	}

	none := newHarness(t, harnessOpts{})
	if _, code := none.thrown(`v3.http.get("` + allowed.URL + `")`); code != "not_allowed" {
		t.Errorf("a door with no allowed hosts: code %q", code)
	}
	bad := newHarness(t, harnessOpts{allowedHosts: allow(allowed.URL + "/path")})
	if _, code := bad.thrown(`v3.http.get("` + allowed.URL + `")`); code != "not_allowed" {
		t.Errorf("an invalid entry: code %q", code)
	}
}

// The sysop's header reaches the server over the script's own, and a redirect
// does not carry it to another server.
func TestHTTPSecretHeaders(t *testing.T) {
	var elsewhere atomic.Int32
	other := newServer(t, func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) })
	var got atomic.Value
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		got.Store(strings.Join(r.Header.Values("Authorization"), ","))
		http.Redirect(w, r, other.URL, http.StatusFound)
	})
	h := newHarness(t, harnessOpts{allowedHosts: []config.AllowedHost{
		{URL: srv.URL, Headers: map[string]string{"authorization": "Basic s3cret"}},
		{URL: other.URL},
	}})
	res := h.eval(`JSON.stringify(v3.http.get("` + srv.URL + `", {headers: {Authorization: "mine"}}))`).String()
	if got.Load() != "Basic s3cret" {
		t.Errorf("server got Authorization %q", got.Load())
	}
	if !strings.Contains(res, `"status":302`) || elsewhere.Load() != 0 {
		t.Errorf("redirect followed: %s, %d requests elsewhere", res, elsewhere.Load())
	}
	if strings.Contains(res, "s3cret") {
		t.Errorf("the response shows the script the secret: %s", res)
	}

	bad := newHarness(t, harnessOpts{allowedHosts: []config.AllowedHost{
		{URL: srv.URL, Headers: map[string]string{"X-Key": "s3cret\n"}}}})
	if msg, _ := bad.thrown(`v3.http.get("` + srv.URL + `")`); !strings.Contains(msg, "header in this door's allowed_hosts") || strings.Contains(msg, "s3cret") {
		t.Errorf("an unusable header threw %q", msg)
	}

	srv.Close()
	scriptTransport.CloseIdleConnections() // one still in use could have taken the request
	msg, code := h.thrown(`v3.http.get("` + srv.URL + `/path?token=abc")`)
	if code != "connect" || strings.Contains(msg, "s3cret") || strings.Contains(msg, "token") {
		t.Errorf("closed server threw %q, code %q", msg, code)
	}
}

// A script must be able to tell a request that was never sent from one the
// server may have acted on.
func TestHTTPFailureCodes(t *testing.T) {
	release := make(chan struct{})
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			<-release
		case "/stall": // headers arrive, the body does not
			w.WriteHeader(http.StatusOK)
			_ = http.NewResponseController(w).Flush()
			<-release
		case "/drop":
			panic(http.ErrAbortHandler)
		}
	})
	t.Cleanup(func() { close(release) }) // before srv.Close, which waits
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL)})
	for path, want := range map[string]string{"/slow": "timeout", "/stall": "timeout", "/drop": "network"} {
		if msg, code := h.thrown(`v3.http.get("` + srv.URL + path + `", {timeout: 200})`); code != want {
			t.Errorf("%s threw %q, code %q, want %q", path, msg, code, want)
		}
	}
}

func TestHTTPLimits(t *testing.T) {
	var hits atomic.Int32
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		n := testLimits.HTTPResponseBytes
		if r.URL.Path != "/fits" {
			n++
		}
		out := io.Writer(w)
		if r.URL.Path == "/gzip" {
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			defer func() { _ = gz.Close() }()
			out = gz
		}
		_, _ = io.WriteString(out, strings.Repeat("x", n))
	})
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL)})
	h.eval(`var base = "` + srv.URL + `"`)
	if n := h.eval(`v3.http.get(base + "/fits").body.length`).ToInteger(); n != int64(testLimits.HTTPResponseBytes) {
		t.Errorf("a response at the limit has %d bytes", n)
	}
	for _, path := range []string{"/over", "/gzip"} {
		if msg, _ := h.thrown(`v3.http.get(base + "` + path + `")`); !strings.Contains(msg, "4 MB limit") {
			t.Errorf("%s threw %q", path, msg)
		}
	}
	hits.Store(0)
	for stmt, want := range map[string]string{
		`v3.http.post(base, new Array(1024*1024+2).join("x"))`:    "1 MB limit",
		`v3.http.post(base, {a: 1})`:                              "JSON.stringify",
		`v3.http.get(base, {timeout: 0})`:                         "timeout must be",
		`v3.http.get(base, {timeout: 60001})`:                     "timeout must be",
		`v3.http.get(base, {headers: {host: "x"}})`:               "Host header",
		`v3.http.get(base, {headers: {"X-A": "a\r\nX-Evil: b"}})`: "invalid header",
		`v3.http.get(base, {headers: {"X A": "a"}})`:              "invalid header",
		`v3.http.request("TRACE", base)`:                          "method must be",
		`v3.http.get()`:                                           "requires arguments",
	} {
		if msg, _ := h.thrown(stmt); !strings.Contains(msg, want) {
			t.Errorf("%s threw %q, want %q", stmt, msg, want)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d refused requests reached the server", n)
	}
}

// A caller who hangs up must not leave the node waiting on a slow server, and
// the script cannot catch its way past it.
func TestHTTPStopsOnDisconnect(t *testing.T) {
	arrived, release := make(chan struct{}), make(chan struct{})
	srv := newServer(t, func(http.ResponseWriter, *http.Request) {
		close(arrived)
		<-release
	})
	t.Cleanup(func() { close(release) })
	ctx, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	h := newHarness(t, harnessOpts{ctx: ctx, allowedHosts: allow(srv.URL)})
	go func() {
		<-arrived
		hangUp()
	}()
	start := time.Now()
	err := h.run(`try { v3.http.get("` + srv.URL + `", {timeout: 60000}); } catch (e) {} while (true) {}`)
	if !errors.Is(err, ErrDisconnect) {
		t.Errorf("Run = %v, want ErrDisconnect", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("the script took %s to stop", d)
	}
}

// A caller who hangs up is noticed even when the script has not read a key yet:
// only a session read sees it.
func TestNetStopsOnHangUpBeforeInput(t *testing.T) {
	for name, stmt := range map[string]string{
		"http": `v3.http.get("URL", {timeout: 60000})`,
		"ws":   `v3.ws.connect("URL".replace("http", "ws")).recv()`,
	} {
		t.Run(name, func(t *testing.T) {
			arrived, release := make(chan struct{}), make(chan struct{})
			srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				if name == "ws" {
					c, err := websocket.Accept(w, r, nil)
					if err != nil {
						return
					}
					defer func() { _ = c.CloseNow() }()
				}
				close(arrived)
				<-release
			})
			t.Cleanup(func() { close(release) })
			h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL), maxRunTime: 20 * time.Second})
			go func() {
				<-arrived
				h.disconnect()
			}()
			start := time.Now()
			err := h.run(`try { ` + strings.Replace(stmt, "URL", srv.URL, 1) + `; } catch (e) {} while (true) {}`)
			if d := time.Since(start); !errors.Is(err, ErrDisconnect) || d > 10*time.Second {
				t.Errorf("Run = %v after %s, want ErrDisconnect at once", err, d)
			}
		})
	}
}

// A redirect is an answer even when its Location is not a valid URL, and what
// a server sends must reach neither the log nor an exception through an
// error's text.
func TestNetMalformedLocation(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/x/%zz?token=s3cret")
		w.WriteHeader(http.StatusFound)
	})
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL)})
	got := h.eval(`var r = v3.http.get("` + srv.URL + `"); r.status + " " + r.headers.location`).String()
	if got != "302 /x/%zz?token=s3cret" {
		t.Errorf("get = %q", got)
	}
	msg, code := h.thrown(`v3.ws.connect("` + strings.Replace(srv.URL, "http", "ws", 1) + `")`)
	if code != "network" || strings.Contains(msg, "s3cret") || strings.Contains(msg, "%zz") {
		t.Errorf("connect threw %q, code %q", msg, code)
	}
	if out := log.String(); strings.Contains(out, "s3cret") || !strings.Contains(out, "network call failed") {
		t.Errorf("log = %s", out)
	}
}

// The transport repeats a GET when a reused connection drops. If it then can't
// connect, the server has still had the request once, so the code must not say
// that nothing was sent.
func TestHTTPFailedRetryIsNotConnect(t *testing.T) {
	var srv *httptest.Server
	srv = newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/drop" {
			return
		}
		_ = srv.Listener.Close() // the repeat finds nobody
		c, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = c.Close()
		}
	})
	h := newHarness(t, harnessOpts{allowedHosts: allow(srv.URL)})
	h.eval(`v3.http.get("` + srv.URL + `").status`)
	if msg, code := h.thrown(`v3.http.get("` + srv.URL + `/drop")`); code != "network" {
		t.Errorf("threw %q, code %q, want network", msg, code)
	}
	if msg, code := h.thrown(`v3.http.get("` + srv.URL + `/")`); code != "connect" {
		t.Errorf("a new request threw %q, code %q, want connect", msg, code)
	}
}

// The log and the script are told why a connection failed in words of our own.
func TestSafeReason(t *testing.T) {
	for want, err := range map[string]error{
		"no answer":             netReason("no answer within 1s"),
		"no such host":          &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host"}},
		"dial failed":           &net.OpError{Op: "dial", Err: errors.New("s3cret")},
		"does not speak TLS":    tls.RecordHeaderError{Msg: "s3cret"},
		"unknown authority":     &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}},
		"for another name":      &tls.CertificateVerificationError{Err: x509.HostnameError{Host: "s3cret", Certificate: &x509.Certificate{}}},
		"certificate refused":   &tls.CertificateVerificationError{Err: errors.New("s3cret")},
		"closed the connection": fmt.Errorf("s3cret: %w", io.EOF),
		"the exchange failed":   errors.New("s3cret"),
	} {
		if got := safeReason(err); !strings.Contains(got, want) || strings.Contains(got, "s3cret") {
			t.Errorf("safeReason(%T) = %q, want %q", err, got, want)
		}
	}
}

// A name that does not resolve is a connection that was never made.
func TestNetErrorDialIsConnect(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	defer func() {
		ex, ok := recover().(interface{ String() string })
		if !ok || !strings.Contains(ex.String(), "no such host") {
			t.Errorf("threw %v", ex)
		}
	}()
	h.eng.throwNet("v3.http.get", "http://x:80", time.Second, false,
		&net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "x"}})
}
