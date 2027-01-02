package configeditor

import (
	"errors"
	"slices"
	"strconv"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// scriptNetworkText is the label and help of each config.ScriptNetworkSettings
// entry, by key.
var scriptNetworkText = map[string][2]string{
	"timeoutSeconds":       {"Timeout Secs", "Seconds an HTTP request or WebSocket connect may take when the script doesn't say"},
	"maxTimeoutSeconds":    {"Max Timeout", "Most seconds a script may ask for"},
	"wsSendTimeoutSeconds": {"WS Send Secs", "Seconds one WebSocket send may take"},
	"httpRequestKB":        {"HTTP Send KB", "Largest HTTP request body, in KB"},
	"httpResponseKB":       {"HTTP Reply KB", "Largest HTTP response body, in KB once decompressed"},
	"wsConnections":        {"WS Connections", "WebSockets one running script may have open"},
	"wsMessageKB":          {"WS Message KB", "Largest WebSocket message either way, in KB"},
	"wsQueue":              {"WS Queue", "Messages held for a script on each WebSocket until it reads them"},
}

// sysFieldsScriptNetwork returns fields for the Script Networking sub-screen.
// A setting that is not in config.json shows the value in force.
func sysFieldsScriptNetwork(cfg *config.ServerConfig) []fieldDef {
	fields := make([]fieldDef, len(config.ScriptNetworkSettings))
	for i, s := range config.ScriptNetworkSettings {
		get := func() int {
			if v := *s.Value(&cfg.ScriptNetwork); v != 0 {
				return v
			}
			force := cfg.ScriptNetwork.InForce()
			return *s.Value(&force)
		}
		text := scriptNetworkText[s.Key]
		fields[i] = fieldDef{
			Label: text[0], Help: text[1] + " (default " + strconv.Itoa(s.Default) + ")",
			Type: ftInteger, Col: 3, Row: i + 1, Width: 5, Min: s.Min, Max: s.Max,
			Get: func() string { return strconv.Itoa(get()) },
			Set: func(val string) error {
				n, err := strconv.Atoi(val)
				if err != nil {
					return err
				}
				broken := slices.ContainsFunc(cfg.ScriptNetwork.Problems(), func(p config.ScriptNetworkProblem) bool {
					return p.Setting == s.Key || p.Setting == "scriptNetwork"
				})
				if n == get() && !broken {
					return nil // passing over a field doesn't write its default
				}
				next := cfg.ScriptNetwork
				*s.Value(&next) = n
				if err := newScriptNetworkProblem(cfg.ScriptNetwork, next, s.Key); err != nil {
					return err
				}
				cfg.ScriptNetwork = next
				return nil
			},
		}
	}
	return fields
}

// newScriptNetworkProblem returns what changing the setting key from was to
// next would break or make worse, or nil. A problem there already, such as one
// from editing config.json by hand, doesn't stop the sysop from working
// towards a fix.
func newScriptNetworkProblem(was, next config.ScriptNetworkConfig, key string) error {
	had := map[string]int{}
	for _, p := range was.Problems() {
		had[p.Setting] = p.Over
	}
	for _, p := range next.Problems() {
		over, ok := had[p.Setting]
		if p.Setting == key || !ok || p.Over > over {
			return errors.New(p.Text)
		}
	}
	return nil
}
