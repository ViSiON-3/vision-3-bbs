//go:build !windows

package menu

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// The board's scriptNetwork limits must reach the script a menu runs: without
// them it would quietly have the defaults, and this one would succeed.
func TestV3ScriptDoorNetworkLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, 1025))
	}))
	t.Cleanup(srv.Close)
	for _, tc := range []struct {
		kb      int
		refused bool
	}{{0, false}, {1, true}, {2, false}} {
		_, err := runScriptDoor(t, `v3.http.get("`+srv.URL+`");`, func(ctx *DoorCtx, _ *scriptDoorSession) {
			ctx.Config.AllowedHosts = []config.AllowedHost{{URL: srv.URL}}
			cfg := ctx.Executor.GetServerConfig()
			cfg.ScriptNetwork.HTTPResponseKB = tc.kb
			ctx.Executor.SetServerConfig(cfg)
		})
		if (err != nil) != tc.refused {
			t.Errorf("httpResponseKB %d: a response of 1025 bytes gave %v", tc.kb, err)
		}
	}
}
