# Web Terminal

The web terminal lets a caller open your board in a browser, with nothing to
install. It serves one page that draws the same ANSI screens a caller sees in
SyncTERM, in the VGA font and colours, with blink and iCE colours. It is a
third way to call, beside SSH and Telnet: the same menus, doors, limits and
time rules apply. It is experimental and off by default.

> **The listener itself is not encrypted.** It speaks plain HTTP and
> WebSocket, so passwords would cross the network in the clear. For callers
> from outside, keep it on loopback and put a reverse proxy with a
> certificate in front of it, as shown below. Browsers then use HTTPS for the
> page and WSS for the call.

## Setup

The settings are in `configs/config.json`; the config editor does not have
them yet. Restart the BBS after changing them.

```json
"webTerminal": {
  "enabled": true,
  "host": "127.0.0.1",
  "port": 8023,
  "trustedProxies": [],
  "allowedOrigins": []
}
```

| Key | Default | Description |
|-----|---------|-------------|
| `enabled` | `false` | Start the web terminal. A `config.json` without the block leaves it off |
| `host` | `127.0.0.1` | Address to listen on. The default is reachable only from the board's own machine |
| `port` | `8023` | TCP port |
| `trustedProxies` | `[]` | The reverse proxies whose word about a caller's address is believed, as IP addresses or CIDR ranges. An empty list trusts none |
| `allowedOrigins` | `[]` | Extra host names whose pages may open a call, such as `bbs.example.com`. The host the browser asked for is always allowed |

With the settings above, open `http://127.0.0.1:8023/` on the board's own
machine to try it.

## Going public

You need a domain name that points at your server, with ports 80 and 443
reachable. Both examples run the proxy on the same machine as the board and
use this setting:

```json
"trustedProxies": ["127.0.0.1"]
```

### Caddy

Caddy gets and renews the certificate by itself. This is the whole
`Caddyfile`; `reverse_proxy` already handles the WebSocket, keeps the public
`Host` and sets `X-Forwarded-For`:

```
bbs.example.com {
    reverse_proxy 127.0.0.1:8023
}
```

### nginx

Get a certificate first, for example with certbot as in
[V3Net Hub TLS](v3net/hub-tls.md#option-2-nginx-with-certbot). nginx needs the
WebSocket upgrade, the host and the caller's address spelled out:

```nginx
server {
    listen 443 ssl;
    server_name bbs.example.com;

    ssl_certificate     /etc/letsencrypt/live/bbs.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/bbs.example.com/privkey.pem;

    location / {
        proxy_pass         http://127.0.0.1:8023;
        proxy_http_version 1.1;
        proxy_set_header   Upgrade $http_upgrade;
        proxy_set_header   Connection "upgrade";
        proxy_set_header   Host $http_host;
        proxy_set_header   X-Forwarded-For $remote_addr;
    }
}
```

The board pings every caller twice a minute, so a quiet call does not run into
nginx's 60-second timeout.

### Which proxies to trust

Behind a proxy, every connection reaches the board from the proxy's address.
Your per-IP limits, blocklist and login lockout need the caller's own, which
the proxy passes on in `X-Forwarded-For`. Anyone can write that header, so the
board believes it only from an address in `trustedProxies`.

List the address the board sees the proxy connect from, and nothing wider. If
a caller comes through several proxies, such as a CDN in front of your own,
list each of them. A call that carries a forwarding header from an unlisted
address is refused, not let in under the proxy's address.

### When `allowedOrigins` is needed

A browser says which site's page is opening the call. The board accepts its
own page and refuses others, so a stranger's site cannot make its visitors
call you. Its own page is the one on the `Host` it was asked for, which is why
both examples pass the public host on. Leave the list empty for them.

Add your public host name only if your proxy has to change the `Host` header,
or if a page on another host of yours opens the call.

### Proxy on another machine

The stretch between the proxy and the board is not encrypted. Carry it over a
VPN such as WireGuard or an SSH tunnel, set `host` to the board's address on
that private link, and put the proxy's address on it in `trustedProxies`. Have
the firewall accept the web terminal's port from the proxy only.

### Docker

Inside the container the board has to listen on every interface, so set
`host` to `0.0.0.0` and limit access where the port is published:

```yaml
ports:
  - "127.0.0.1:8023:8023"
```

A proxy on the Docker host then reaches the board from the Docker network's
gateway, not from `127.0.0.1`. Find that address and put it in
`trustedProxies`:

```bash
docker inspect vision3-bbs --format '{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}'
```

Keep the `127.0.0.1:` in front of the port. Without it, others can reach the
listener around your proxy, unencrypted, and some of those connections also
arrive from the gateway address you trust.

## Checklist before you go public

- [ ] The page opens over `https://`, and `http://` with port 8023 does not
      answer from another machine.
- [ ] **Callers show up under their own address.** Call once from home and
      once from a phone on mobile data, and look for
      `web terminal connection` in the board's log. The two addresses must
      differ, and match the ones in the proxy's log.
- [ ] **Bot defenses are a choice you have made.** `enableChallengeGate` and
      `enableConnRateLimit` are both **off** in a new install. A public web
      page draws bots as an open Telnet port does, so consider turning them
      on: [Bot Defense](configuration/security.md#bot-defense).
- [ ] The [per-IP limit](configuration/security.md#max-connections-per-ip),
      [blocklist](configuration/security.md#blocklist) and
      [login lockout](configuration/security.md#authentication-lockout) suit
      you. They count web callers together with SSH and Telnet callers.

## What is different in a browser

- **Screen size** is always 80x25. The page enlarges it in whole steps, and
  shrinks it to fit a small window or a phone.
- **Encoding** is always UTF-8. A caller's saved **Encoding** setting and
  `--output-mode` are left alone for their other terminals and do not apply
  here. See [Encoding](advanced/encoding.md).
- **File transfers** are refused with a message to call by SSH or Telnet,
  since a browser does not speak ZMODEM. This includes QWK packets.
- **iCE colours** can be switched with the checkbox under the screen. Art that
  sends SyncTERM's `ESC[?33h` and `ESC[?33l` switches them itself.
- **Access control:** `CONN=web` matches these callers in an
  [ACS string](reference/acs.md). Doors are told the caller is on Telnet.

## Troubleshooting

| What you see | Cause | What to do |
|--------------|-------|------------|
| "The board did not answer", and the log says `caller's address unknown` | The proxy is not in `trustedProxies`, or sends no `X-Forwarded-For` | The log line names the address it saw. Add it, or set the header in the proxy |
| "The board did not answer", and the log says the request `Origin` is not authorized | The proxy changes the `Host` header | Pass the public host on, or add it to `allowedOrigins` |
| "The board did not answer", and the log says `does not contain Upgrade` | The proxy does not pass the WebSocket upgrade on | Compare your proxy's settings with the examples above |
| `web terminal not started` in the log | A bad `port` or `trustedProxies` entry | The rest of the line says which. The board runs on without the web terminal |
| Every caller has the same address | A second proxy or a CDN in front of yours | List it in `trustedProxies` as well |
