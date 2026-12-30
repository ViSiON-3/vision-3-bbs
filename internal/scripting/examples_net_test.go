package scripting

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/coder/websocket"
)

// example returns the source of a script shipped in scripts/examples.
func example(t *testing.T, name string) string {
	t.Helper()
	src, err := os.ReadFile("../../scripts/examples/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// receive returns what a server saw, failing the test if nothing came.
func receive(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case s := <-ch:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("the server got nothing from the script")
		return ""
	}
}

// TestWeatherExample catches the shipped script asking for the wrong place or
// units, and failing with a script error when the service lets it down.
func TestWeatherExample(t *testing.T) {
	const answer = `{"current":{"temperature_2m":14.4,"relative_humidity_2m":80,"weather_code":3,"wind_speed_10m":1.3}}`
	const unavailable = "The weather is unavailable right now"
	for _, tc := range []struct {
		name    string
		args    []string
		status  int
		body    string
		refused bool // the server is not in allowed_hosts
		want    []string
		query   string
	}{
		{name: "metric", args: []string{"38.72", "-9.14", "Lisbon"}, status: 200, body: answer,
			want: []string{"Weather in Lisbon", "Overcast", "14.4 C", "80%", "1.3 km/h"}, query: "latitude=38.72&longitude=-9.14&"},
		{name: "fahrenheit", args: []string{"38.72", "-9.14", "Lisbon", "F"}, status: 200, body: answer,
			want: []string{"14.4 F", "1.3 mph"}, query: "temperature_unit=fahrenheit"},
		{name: "server error", args: []string{"1", "2", "X"}, status: 500, body: "oops", want: []string{unavailable}},
		{name: "not JSON", args: []string{"1", "2", "X"}, status: 200, body: "<html>", want: []string{unavailable}},
		{name: "not allowed", args: []string{"1", "2", "X"}, refused: true, want: []string{"has not allowed"}},
		{name: "no arguments", want: []string{"needs a latitude"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := make(chan string, 1)
			srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				query <- r.URL.RawQuery
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			var hosts []config.AllowedHost
			if !tc.refused {
				hosts = allow(srv.URL)
			}
			h := newHarness(t, harnessOpts{args: tc.args, allowedHosts: hosts, input: "\r", maxRunTime: 20 * time.Second})
			h.mustRun(strings.Replace(example(t, "weather.js"), "https://api.open-meteo.com\";", srv.URL+"\";", 1))
			for _, want := range tc.want {
				if !strings.Contains(h.output(), want) {
					t.Errorf("%q not shown:\n%q", want, h.output())
				}
			}
			if tc.query != "" {
				if got := receive(t, query); !strings.Contains(got, tc.query) {
					t.Errorf("query %q lacks %q", got, tc.query)
				}
			}
		})
	}
}

// TestWSFeedExample catches the shipped script losing a line either way,
// passing on a server's escape sequences, or failing when the feed ends.
func TestWSFeedExample(t *testing.T) {
	got := make(chan string, 1)
	srv := newWSServer(t, func(ctx context.Context, c *websocket.Conn, _ *http.Request) {
		_ = c.Write(ctx, websocket.MessageText, []byte("hi \x1b[2J|04there\a"))
		if _, data, err := c.Read(ctx); err == nil {
			got <- string(data)
		}
	})
	url := strings.Replace(srv.URL, "http", "ws", 1)
	run := func(hosts []config.AllowedHost, input string, args ...string) string {
		h := newHarness(t, harnessOpts{args: args, allowedHosts: hosts, input: input, maxRunTime: 20 * time.Second})
		h.mustRun(example(t, "wsfeed.js"))
		return h.output()
	}

	// The server ends the feed once it has the caller's line. The spare Enters
	// answer the closing pause, whenever that comes.
	out := run(allow(srv.URL), "thello"+strings.Repeat("\r", 100), url)
	if !strings.Contains(out, "hi |04there ") || !strings.Contains(out, "The server closed the feed.") {
		t.Errorf("message or ending not shown as expected:\n%q", out)
	}
	if line := receive(t, got); line != "hello" {
		t.Errorf("the server got %q", line)
	}

	if out := run(allow(srv.URL), "q\r", url); !strings.Contains(out, "Goodbye.") {
		t.Errorf("Q did not leave:\n%q", out)
	}
	if out := run(nil, "\r", url); !strings.Contains(out, "has not allowed") {
		t.Errorf("unlisted server not explained:\n%q", out)
	}
	if out := run(nil, "\r"); !strings.Contains(out, "needs the address") {
		t.Errorf("missing argument not explained:\n%q", out)
	}
}
