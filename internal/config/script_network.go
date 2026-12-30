package config

import (
	"fmt"
	"time"
)

// MaxScriptQueueMB caps what one script's WebSockets may hold for it unread:
// wsConnections times wsQueue times wsMessageKB.
const MaxScriptQueueMB = 256

// ScriptNetworkConfig is config.json's scriptNetwork: the limits on what a
// v3_script door may do with v3.http and v3.ws. A setting left out, or 0, has
// its default. Limits gives the values in force; Problems says what is wrong
// with those that can't be used.
type ScriptNetworkConfig struct {
	TimeoutSeconds       int `json:"timeoutSeconds,omitempty"`       // request or connect, when the script sets no timeout
	MaxTimeoutSeconds    int `json:"maxTimeoutSeconds,omitempty"`    // the most a script may ask for
	WSSendTimeoutSeconds int `json:"wsSendTimeoutSeconds,omitempty"` // one WebSocket send
	HTTPRequestKB        int `json:"httpRequestKB,omitempty"`        // request body
	HTTPResponseKB       int `json:"httpResponseKB,omitempty"`       // response body, decompressed
	WSConnections        int `json:"wsConnections,omitempty"`        // open at once in one running script
	WSMessageKB          int `json:"wsMessageKB,omitempty"`          // one message, either way
	WSQueue              int `json:"wsQueue,omitempty"`              // messages waiting on one connection
}

// ScriptNetworkSetting describes one setting of ScriptNetworkConfig.
type ScriptNetworkSetting struct {
	Key               string // its name in config.json
	Default, Min, Max int
	// Value points at the setting in c.
	Value func(c *ScriptNetworkConfig) *int
}

// ScriptNetworkSettings lists every setting, in the order they are shown.
var ScriptNetworkSettings = []ScriptNetworkSetting{
	{"timeoutSeconds", 15, 1, 300, func(c *ScriptNetworkConfig) *int { return &c.TimeoutSeconds }},
	{"maxTimeoutSeconds", 60, 1, 300, func(c *ScriptNetworkConfig) *int { return &c.MaxTimeoutSeconds }},
	{"wsSendTimeoutSeconds", 15, 1, 300, func(c *ScriptNetworkConfig) *int { return &c.WSSendTimeoutSeconds }},
	{"httpRequestKB", 1024, 1, 65536, func(c *ScriptNetworkConfig) *int { return &c.HTTPRequestKB }},
	{"httpResponseKB", 4096, 1, 65536, func(c *ScriptNetworkConfig) *int { return &c.HTTPResponseKB }},
	{"wsConnections", 4, 1, 64, func(c *ScriptNetworkConfig) *int { return &c.WSConnections }},
	{"wsMessageKB", 256, 1, 16384, func(c *ScriptNetworkConfig) *int { return &c.WSMessageKB }},
	{"wsQueue", 32, 1, 1024, func(c *ScriptNetworkConfig) *int { return &c.WSQueue }},
}

// ScriptNetworkProblem is a setting, or a combination of them, that can't be
// used as it is.
type ScriptNetworkProblem struct {
	Setting string // the setting, or settings, at fault
	Text    string // what is wrong, for the sysop: short enough for a line of the editor
	Using   string // what is in force instead
}

// ScriptNetworkLimits are the limits in force, ready to use.
type ScriptNetworkLimits struct {
	Timeout, MaxTimeout, WSSendTimeout     time.Duration
	HTTPRequestBytes, HTTPResponseBytes    int
	WSConnections, WSMessageBytes, WSQueue int
}

// Limits returns the limits in force: every setting within its range, with
// the default for one that is left out or can't be used.
func (c ScriptNetworkConfig) Limits() ScriptNetworkLimits {
	c, _ = c.resolve()
	return ScriptNetworkLimits{
		Timeout:           time.Duration(c.TimeoutSeconds) * time.Second,
		MaxTimeout:        time.Duration(c.MaxTimeoutSeconds) * time.Second,
		WSSendTimeout:     time.Duration(c.WSSendTimeoutSeconds) * time.Second,
		HTTPRequestBytes:  c.HTTPRequestKB << 10,
		HTTPResponseBytes: c.HTTPResponseKB << 10,
		WSConnections:     c.WSConnections,
		WSMessageBytes:    c.WSMessageKB << 10,
		WSQueue:           c.WSQueue,
	}
}

// Problems returns what is wrong with the settings, nil when nothing is.
func (c ScriptNetworkConfig) Problems() []ScriptNetworkProblem {
	_, problems := c.resolve()
	return problems
}

// InForce returns c with every setting as Limits applies it.
func (c ScriptNetworkConfig) InForce() ScriptNetworkConfig {
	c, _ = c.resolve()
	return c
}

// resolve fills in defaults and replaces what can't be used, saying why.
func (c ScriptNetworkConfig) resolve() (ScriptNetworkConfig, []ScriptNetworkProblem) {
	var problems []ScriptNetworkProblem
	timeoutSet := c.TimeoutSeconds != 0
	for _, s := range ScriptNetworkSettings {
		v := s.Value(&c)
		if *v != 0 && (*v < s.Min || *v > s.Max) {
			problems = append(problems, ScriptNetworkProblem{s.Key,
				fmt.Sprintf("%s is %d, must be %d-%d", s.Key, *v, s.Min, s.Max),
				fmt.Sprintf("the default, %d", s.Default)})
			*v = 0
			timeoutSet = timeoutSet && s.Key != "timeoutSeconds"
		}
		if *v == 0 {
			*v = s.Default
		}
	}
	if c.TimeoutSeconds > c.MaxTimeoutSeconds {
		// The default timeout follows a lower maximum without a word.
		if timeoutSet {
			problems = append(problems, ScriptNetworkProblem{"timeoutSeconds, maxTimeoutSeconds",
				fmt.Sprintf("timeoutSeconds (%d) is over maxTimeoutSeconds (%d)", c.TimeoutSeconds, c.MaxTimeoutSeconds),
				fmt.Sprintf("%d for both", c.MaxTimeoutSeconds)})
		}
		c.TimeoutSeconds = c.MaxTimeoutSeconds
	}
	// Each factor is in range, so this fits an int on 32-bit targets too.
	if kb := c.WSConnections * c.WSQueue * c.WSMessageKB; kb > MaxScriptQueueMB<<10 {
		problems = append(problems, ScriptNetworkProblem{"wsConnections, wsQueue, wsMessageKB",
			fmt.Sprintf("connections x queue x message size = %d MB, over %d MB", (kb+1023)>>10, MaxScriptQueueMB),
			"the defaults for all three"})
		c.WSConnections, c.WSQueue, c.WSMessageKB = 0, 0, 0
		c, _ = c.resolve()
	}
	return c, problems
}
