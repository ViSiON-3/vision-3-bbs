package config

// WebTerminalConfig configures the optional web terminal: a page that opens
// the board in a browser.
type WebTerminalConfig struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"` // default 127.0.0.1
	Port    int    `json:"port"` // default 8023

	// TrustedProxies lists the reverse proxies, as IP addresses or CIDR
	// ranges, whose X-Forwarded-For header is believed. A call that comes
	// through any other proxy is refused.
	TrustedProxies []string `json:"trustedProxies"`

	// AllowedOrigins lists the hosts, besides the one the browser asked for,
	// whose pages may open a call. It is for a proxy that changes the Host
	// header.
	AllowedOrigins []string `json:"allowedOrigins"`
}
