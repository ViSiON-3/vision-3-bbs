package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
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

	// unusable holds, for each of ScriptNetworkSettings, the JSON of a value
	// that is not a whole number an int can hold. The setting itself is then 0,
	// and once it is set this no longer counts.
	unusable [8]string
	// unusableBlock is the JSON of a scriptNetwork that is not an object. It
	// no longer counts once a setting is set.
	unusableBlock string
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

// UnmarshalJSON reads the settings. A value that is not a whole number, or a
// block that is not an object, is kept for Problems to report rather than
// refused, which would fail all of config.json and stop the board.
func (c *ScriptNetworkConfig) UnmarshalJSON(data []byte) error {
	var values map[string]json.RawMessage
	// A null leaves values nil without an error.
	if err := json.Unmarshal(data, &values); err != nil || values == nil {
		text, err := compactJSON(data)
		if err != nil {
			return err
		}
		*c = ScriptNetworkConfig{unusableBlock: text}
		return nil
	}
	c.unusableBlock = ""
	for i, s := range ScriptNetworkSettings {
		raw, ok := values[s.Key]
		if !ok {
			// As encoding/json does, take the name in any case.
			for key, v := range values {
				if strings.EqualFold(key, s.Key) {
					raw, ok = v, true
				}
			}
		}
		if !ok {
			continue
		}
		var n int
		c.unusable[i] = ""
		// A null leaves n alone without an error.
		if json.Unmarshal(raw, &n) != nil || string(raw) == "null" {
			n = 0
			text, err := compactJSON(raw)
			if err != nil {
				return err
			}
			c.unusable[i] = text
		}
		*s.Value(c) = n
	}
	return nil
}

// compactJSON returns data without its white space, or an error if it is not
// valid JSON.
func compactJSON(data []byte) (string, error) {
	var out bytes.Buffer
	err := json.Compact(&out, data)
	return out.String(), err
}

// badBlock reports whether the settings came from a scriptNetwork that is not
// an object, and none has been set since.
func (c ScriptNetworkConfig) badBlock() bool {
	return c.unusableBlock != "" && c == ScriptNetworkConfig{unusableBlock: c.unusableBlock}
}

// MarshalJSON writes the settings that are set, those that can't be used as
// they were read, so saving another setting doesn't lose what the sysop has to
// correct.
func (c ScriptNetworkConfig) MarshalJSON() ([]byte, error) {
	if c.badBlock() {
		return []byte(c.unusableBlock), nil
	}
	var out bytes.Buffer
	out.WriteByte('{')
	for i, s := range ScriptNetworkSettings {
		value := c.unusable[i]
		if n := *s.Value(&c); n != 0 {
			value = fmt.Sprint(n)
		}
		if value == "" {
			continue
		}
		if out.Len() > 1 {
			out.WriteByte(',')
		}
		fmt.Fprintf(&out, "%q:%s", s.Key, value)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// ScriptNetworkProblem is a setting, or a combination of them, that can't be
// used as it is.
type ScriptNetworkProblem struct {
	Setting string // the setting, or settings, at fault
	Text    string // what is wrong, for the sysop: short enough for a line of the editor
	Using   string // what is in force instead
	Over    int    // for a combination, how far it is over what is allowed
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
	if c.badBlock() {
		problems = append(problems, ScriptNetworkProblem{Setting: "scriptNetwork",
			Text:  fmt.Sprintf("the block is %s, must be an object of settings, { }", shorten(c.unusableBlock)),
			Using: "the defaults for all settings"})
	}
	timeoutSet := c.TimeoutSeconds != 0
	for i, s := range ScriptNetworkSettings {
		v := s.Value(&c)
		text := ""
		switch {
		case *v == 0 && c.unusable[i] != "":
			text = fmt.Sprintf("%s is %s, must be a whole number, %d-%d", s.Key, shorten(c.unusable[i]), s.Min, s.Max)
		case *v != 0 && (*v < s.Min || *v > s.Max):
			text = fmt.Sprintf("%s is %d, must be %d-%d", s.Key, *v, s.Min, s.Max)
		}
		if text != "" {
			problems = append(problems, ScriptNetworkProblem{Setting: s.Key, Text: text,
				Using: fmt.Sprintf("the default, %d", s.Default)})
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
			problems = append(problems, ScriptNetworkProblem{
				Setting: "timeoutSeconds, maxTimeoutSeconds",
				Text:    fmt.Sprintf("timeoutSeconds (%d) is over maxTimeoutSeconds (%d)", c.TimeoutSeconds, c.MaxTimeoutSeconds),
				Using:   fmt.Sprintf("%d for both", c.MaxTimeoutSeconds),
				Over:    c.TimeoutSeconds - c.MaxTimeoutSeconds})
		}
		for i := range problems {
			if problems[i].Setting == "timeoutSeconds" {
				problems[i].Using = fmt.Sprintf("%d, the most maxTimeoutSeconds allows", c.MaxTimeoutSeconds)
			}
		}
		c.TimeoutSeconds = c.MaxTimeoutSeconds
	}
	// Each factor is in range, so this fits an int on 32-bit targets too.
	if kb := c.WSConnections * c.WSQueue * c.WSMessageKB; kb > MaxScriptQueueMB<<10 {
		problems = append(problems, ScriptNetworkProblem{
			Setting: "wsConnections, wsQueue, wsMessageKB",
			Text:    fmt.Sprintf("connections x queue x message size = %d MB, over %d MB", (kb+1023)>>10, MaxScriptQueueMB),
			Using:   "the defaults for all three",
			Over:    kb - MaxScriptQueueMB<<10})
		c.WSConnections, c.WSQueue, c.WSMessageKB = 0, 0, 0
		c, _ = c.resolve()
	}
	c.unusable, c.unusableBlock = [8]string{}, ""
	return c, problems
}

// shorten cuts a value from config.json to a length that fits a message.
func shorten(s string) string {
	if r := []rune(s); len(r) > 24 {
		return string(r[:21]) + "..."
	}
	return s
}
