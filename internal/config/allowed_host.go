package config

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// AllowedHost is one server a v3_script door may connect to.
type AllowedHost struct {
	// URL is the server's scheme, host and optional port, such as
	// "https://api.example.com"; see NormalizeOrigin for what is accepted.
	URL string `json:"url"`
	// Headers are added to every request the script sends to the server, over
	// any header of the same name the script sets. The script cannot read
	// them, so they are the place for API keys and passwords.
	Headers map[string]string `json:"headers,omitempty"`
}

// NormalizeOrigin reduces an http or https server address to the form allowed
// hosts are compared in: lowercase scheme and host, and the port always given
// ("https://api.example.com:443"). It refuses an address with credentials, a
// path beyond "/", a query or a fragment. Its errors never repeat the address,
// which may hold a password.
func NormalizeOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", errors.New("host must be a URL such as https://api.example.com")
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("host must have no path, query or fragment")
	}
	return URLOrigin(u)
}

// URLOrigin returns the origin of u in the form NormalizeOrigin gives, whatever
// path and query u has. It refuses a scheme other than http and https, and a
// URL with credentials.
func URLOrigin(u *url.URL) (string, error) {
	scheme, port := strings.ToLower(u.Scheme), u.Port()
	switch scheme {
	case "http":
		if port == "" {
			port = "80"
		}
	case "https":
		if port == "" {
			port = "443"
		}
	default:
		return "", errors.New("URL must start with http:// or https://")
	}
	if u.User != nil {
		return "", errors.New("URL must not hold a user name or password")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", errors.New("URL has no host")
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", errors.New("URL port must be 1-65535")
	}
	return scheme + "://" + net.JoinHostPort(host, strconv.FormatUint(n, 10)), nil
}
