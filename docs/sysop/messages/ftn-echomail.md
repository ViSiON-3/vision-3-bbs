# FTN Echomail Setup Guide

This guide walks you through configuring FTN (FidoNet Technology Network) echomail
on your Vision/3 BBS. By the end, your board will be sending and receiving echomail
across one or more FTN networks.

## Overview

FTN echomail requires two components working together: a **tosser** (internal) and a **mailer** (external). Vision/3 includes both: the internal tosser and a bundled binkd mailer that the BBS can supervise directly or run externally.

### Tosser (Internal) — `v3mail`

The tosser is built into Vision/3 via the `v3mail` command, conceptually similar to Vision/2's `V2MAIL`. It handles all message processing between the FTN network and your JAM message bases:

| Command | Purpose |
|---------|---------|
| `v3mail toss` | Unpacks ZIP bundles and tosses `.pkt` files into JAM message bases |
| `v3mail scan` | Scans JAM bases for new outbound echomail and creates `.pkt` files |
| `v3mail ftn-pack` | Packs outbound `.pkt` files into ZIP bundles for mailer pickup |

Configured via `configs/ftn.json`. The [Configuration Editor](configuration/configuration.md#configuration-editor-tui) (`./config`, section 4 — Echomail Networking → Echomail Networks and Echomail Links) manages network and link settings interactively.

> **Current limitation — single uplink per network:** Vision/3 currently supports one uplink (hub) per FTN network. All outbound echomail for a network is sent to every configured link, so defining more than one link will result in duplicate packets being delivered to each. Multi-link routing (hub/downlink operation) is planned for a future release.

### Mailer — `binkd`

The mailer handles network transport — BinkP sessions with your hub to send and receive mail bundles. Vision/3 releases include a pre-built **binkd** binary at `bin/binkd`, and Vision/3 can run and supervise it for you directly — no separate daemon or systemd unit required.

- binkd source: <https://github.com/pgul/binkd>

Configured via `data/ftn/binkd.conf`, which the [FTN Setup Wizard](#quick-setup-ftn-setup-wizard-recommended) generates and keeps in sync. Vision/3 also works with **any FTN-compatible mailer** that uses standard inbound/outbound directory conventions if you'd rather run your own — see [Running in Production](#running-in-production) for the external/systemd alternative.

#### Enabling the Integrated Mailer (Recommended)

Once the FTN Setup Wizard has created `data/ftn/binkd.conf` (or you've created it manually — [Step 4](#step-4-configure-your-mailer-binkd-example)), enable the built-in mailer:

- **Configuration Editor:** `./config` → **System Setup** → **Server Setup** → set **"Binkd Mailer"** to `Y`
- **Or directly in `configs/ftn.json`:** set `"binkd": {"enabled": true}`

Restart the BBS afterward. On startup, Vision/3 launches `bin/binkd` as a supervised child process: it restarts binkd automatically if it crashes (exponential backoff, 5s up to 5min), and stops it cleanly (SIGTERM, then a 5s grace period) on BBS shutdown.

The `binkd` keys and their editor labels are listed in the
[Technical Reference](#ftnjson-binkd-block-integrated-mailer).

**When changes take effect:** the running mailer re-reads `ftn.json` on its own, so a config-editor save is no longer silently reverted while the BBS is up. `export_interval_seconds` is applied **live** — the export ticker retunes on its next cycle, no restart needed. Everything else (`port`, `log_level`, `disable_cram_md5`, the outbound path, and network/link changes) takes effect on the **next binkd launch** — that is, when binkd next respawns or when the BBS restarts — because binkd only reads `binkd.conf` at startup and the tosser is deliberately kept in step with the directory binkd is actually watching. So for network add/edit, still restart the BBS (below) to apply the change promptly.

**About `disable_cram_md5`:** binkp normally negotiates CRAM-MD5, so the password is never sent in the clear. Leave this off. `-m` both stops binkd offering CRAM-MD5 to callers and stops it answering a remote's offer, so it repairs a failing handshake in both directions; the cost is that the session password crosses the network in plaintext on every link, not just the one that misbehaves. It is a workaround, not a fix — if CRAM-MD5 is failing, read [CRAM-MD5 authentication fails](#cram-md5-authentication-fails) first, because the usual cause is a miscompiled binkd binary that you can simply replace.

**Preflight checks:** before starting binkd, Vision/3 verifies the binary is present and executable, that `data/ftn/binkd.conf` exists and contains no unconfigured template placeholders (the wizard creates and fills it), and that at least one configured network has an `own_address` set. If any check fails, the BBS logs a warning and continues running without the mailer — it never blocks startup.

**Inbound and outbound flow with the integrated mailer:**

- **Inbound:** `binkd.conf`'s `exec "v3mail toss"` hook runs automatically after each receive, so mail is tossed into JAM bases without any scheduler event.
- **Outbound:** every `export_interval_seconds`, Vision/3 scans JAM bases and packs outbound bundles in-process for any network with `internal_tosser_enabled: true` — equivalent to running `v3mail scan` + `v3mail ftn-pack` on a timer.

With the integrated mailer enabled, you don't need `v3mail toss`/`v3mail scan`/`v3mail ftn-pack` scheduler events — those steps run in-process. **Hub polling is the exception**: the daemon only calls out when outbound mail is queued, so inbound mail held at your hub needs the periodic poll event the wizard creates (see below). See [event-scheduler.md](advanced/event-scheduler.md#ftn-mail-polling-binkd) for tuning it or forcing an out-of-cycle poll.

### How It Works

```text
Your Hub <--binkd--> secure_in/ --v3mail toss--> JAM bases <-- Vision/3 --> Users
                                                       |
                               v3mail scan+ftn-pack --> out/ --binkd--> Hub
```

1. **binkd** connects to your hub and receives ZIP bundles/`.pkt` files into a secure
   inbound directory
2. **v3mail toss** unpacks bundles and tosses packets into JAM message bases
3. Vision/3 reads the JAM bases and displays messages to your users
4. When a user posts a reply, Vision/3 writes it to the JAM base
5. **v3mail scan** creates outbound `.pkt` files from new JAM messages
6. **v3mail ftn-pack** bundles the `.pkt` files into ZIP archives
7. **binkd** picks up the outbound bundles and delivers them to your hub

## Quick Setup: FTN Setup Wizard (Recommended)

The fastest way to join an FTN network is the built-in **FTN Setup Wizard** in
the configuration editor — it automates almost everything described in the
manual steps below. Launch it with:

```bash
./config
```

then go to **Echomail Networking → FTN Setup Wizard**.

On a system with no networks configured yet the wizard opens straight on a blank
form. Once you have set one up, it opens on a picker instead, listing what you
already carry alongside **Add a new network**:

```text
┌──────────────────────────────────────────────────────────────────────┐
│                           FTN Setup Wizard                           │
│  Network         Your Address      Hub                               │
│──────────────────────────────────────────────────────────────────────│
│+ Add a new network...                                                │
│  fsxnet          21:4/158          agency.bbs.nz:24554               │
│──────────────────────────────────────────────────────────────────────│
│  fsxnet — address 21:4/158                                           │
│  Hub: 21:1/100 at agency.bbs.nz:24554                                │
│  Areas: 2 echos + netmail                                            │
│  Tosser: on   Poll: 900s                                             │
└──────────────────────────────────────────────────────────────────────┘
```

Choosing **Add a new network** runs the walkthrough below. Choosing a configured
network loads it for editing — see [Editing a configured
network](#editing-a-configured-network).

### Adding a network

The wizard walks you through:

1. **Pick a network** — choose from a built-in registry of known FTN networks
   (fsxNet, FidoNet, etc.). Selecting one pre-fills the hub address, hostname,
   BinkP port, and coordinator details.
2. **Enter your details** — your FTN address (validated), AreaFix / session /
   packet passwords, and origin line. **Hub IP Family** (Enter or Space
   cycles Auto / IPv4 / IPv6) pins the address family binkd calls the hub
   over; leave it on Auto unless polls fail over IPv6, see
   [Hub polls fail over IPv6](#hub-polls-fail-over-ipv6). **Bad/Dupe Areas** (Y by default when
   they are not set up yet) creates the sysop-only areas described in
   [Bad/undeliverable messages](#badundeliverable-messages).
3. **Select echo areas** — the wizard downloads the network's echo list
   (`backbone.na`) and lets you check the areas you want to carry.
   **File Echoes** does the same for the network's file echo list, when the
   registry knows one (tqwNet's `tqw_file.na`, for example); it is optional.
   See [FTN File Echoes](files/file-echoes.md).
4. **Save** — it then creates everything for you:
   - the network and uplink in `configs/ftn.json`
   - a single conference for the network, plus one message area per selected echo
   - a netmail area for the network
   - one file area per selected file echo, linked to the echo so `v3mail toss`
     delivers its files there (stored under `<network>/<echo>`, list `s10`,
     download `s20`, upload `s250`)
   - with Bad/Dupe Areas on, `ftn_bad` and `ftn_dupe` message areas (local,
     ungrouped, read and post access `SYSOP`), set as `bad_area_tag` and
     `dupe_area_tag`. A setting that already names an existing area is kept.
   - a matching `data/ftn/binkd.conf` (identity, domains, your FTN address,
     mailer/inbound/outbound paths, and the hub node)
   - an enabled scheduler event that polls your hub every 15 minutes (the
     daemon only calls out when outbound mail is queued), and it enables the
     seeded toss safety-net and nightly message-base maintenance events

After saving, **restart the BBS** so the new `ftn.json` settings take effect,
then initialize the message bases and test the connection (see
[Step 7](#step-7-initialize-message-bases) and [Step 8](#step-8-test-the-connection)).

> Identity fields and link details are re-synced to `binkd.conf` whenever you
> save from the config editor: each link's hostname, port, session password
> and IP family (Echomail Links is the source of truth) update or create the
> matching `node` line, and the network's poll event follows a changed hub address (created
> automatically if missing when the link has a hostname — manually created
> networks poll without any Events-editor setup). A changed own address
> replaces the `address` line that declared the old one; any other `address`
> line is treated as an AKA of your own and left alone, and if none matches
> `own_address` the BBS log says so. If
> `binkd.conf` has been deleted, saving from the config editor regenerates a
> complete file from your configuration — deleting it is a supported reset.

For networks **not** in the registry — or to understand exactly what the wizard
configures — follow the manual steps below.

### Editing a configured network

Selecting an existing network from the picker loads its address, hub details and
AreaFix / session / packet passwords into the same form, so you can see what was
originally set up and change it. Opening **Echo Areas** downloads the current
echo list with the areas you already carry ticked, so you can add more without
re-picking the ones you have. **File Echoes** works the same way for the file
echoes the network already feeds to file areas.

Saving an edit updates `configs/ftn.json`, the hub's `node` line in
`data/ftn/binkd.conf`, and the network's poll event, and creates a message area
for any newly ticked echo.

Three behaviours are worth knowing before you rely on it:

- **Unticking an echo area does not delete it.** That area is a message base
  holding real mail, and the wizard will not remove one as a side effect of
  saving a form. The area stays and keeps tossing; the save message tells you
  how many were left in place. To actually retire one, remove it under **Message
  Areas** — and send an AreaFix unsubscribe to your hub so it stops sending it.
- **The network name cannot be changed.** Renaming would have to migrate the
  conference, every area tag and every message base path on disk. Add a new
  network instead.
- **Settings the wizard does not ask about are left alone.** Tosser enable and
  origin belong to **Echomail Networks**; hub poll schedules belong to **Events**.
  An edit here will not reset them. Links other than the hub — downstream
  systems you feed — are likewise untouched.

Changing **Your Address** also restamps the origin address on every message area
belonging to that network, so outbound mail matches the new address.

As with adding, **restart the BBS** after saving.

## Prerequisites

Before starting, you need:

- A working Vision/3 installation
- An FTN network membership (address assigned by your hub/network coordinator)
- Your hub's connection details (address, hostname/IP, port, password)
- The network's `.na` file (list of available echo areas)
- An FTN-compatible mailer — binkd is included in `bin/` and is what Vision/3 has been tested with

## Directory Structure

FTN data lives under `data/ftn/` within your Vision/3 installation. Here is the
full directory layout:

```text
vision3/
├── bin/
│   └── binkd              # binkd binary
├── configs/
│   ├── config.json        # Main BBS config (boardName used in origin lines)
│   ├── ftn.json           # FTN network configuration (tosser, links, paths)
│   ├── message_areas.json # Message area definitions
│   └── conferences.json   # Conference groupings
├── data/
│   ├── ftn/
│   │   ├── binkd.conf      # binkd configuration
│   │   ├── in/             # Unsecure inbound (rarely used)
│   │   ├── secure_in/      # Secure inbound (where binkd puts received bundles)
│   │   ├── temp_in/        # Temporary extraction dir (v3mail toss)
│   │   ├── temp_out/       # Staged outbound .pkt files (v3mail scan output)
│   │   ├── out/            # Outbound bundles (binkd picks up here)
│   │   └── dupes.json      # Dupe detection database
│   └── msgbases/
│       ├── fsx_gen.jhr    # JAM message base files (one set per area)
│       ├── fsx_gen.jdt
│       ├── fsx_gen.jdx
│       ├── fsx_gen.jlr    # Per-user lastread + v3mail export high-water mark
│       └── ...
└── helper                 # Setup utility
```

## Step-by-Step Setup (Manual / Advanced)

> Most sysops can use the [FTN Setup Wizard](#quick-setup-ftn-setup-wizard-recommended)
> instead of the steps below. Follow this manual path for networks not in the
> wizard's registry, for custom topologies, or to understand each piece.

### Step 1: Create FTN Directories

Create the required directory structure:

```bash
mkdir -p data/ftn/{in,secure_in,temp_in,temp_out,out} data/logs
```

### Step 2: Set Up Your FTN Mailer

A pre-built `binkd` binary is included in the Vision/3 release archive under `bin/`.
If you downloaded a release, it's already there. Any other FTN-compatible mailer
that uses standard inbound/outbound directories will work the same way.

To build binkd from source or install via package manager instead:

```bash
# From source — use the script, it builds binkd correctly and self-tests it
./scripts/build-binkd.sh --out /path/to/vision3/bin/binkd

# Or via package manager (Debian/Ubuntu)
apt install binkd
cp $(which binkd) bin/
```

**Do not build binkd with a bare `git clone && make`.** binkd picks the 32-bit
integer type for its MD5 code from `SIZEOF_INT`, which only its `configure`
script defines; without it the fallback makes every MD5 word 64 bits wide on
any 64-bit platform and MD5 silently computes wrong digests. Plaintext binkp
passwords still work, so the only symptom is CRAM-MD5 failing against every
peer — see [CRAM-MD5 authentication fails](#cram-md5-authentication-fails)
below. The correct sequence is `cp mkfls/unix/* . && ./configure && make`,
which is what `scripts/build-binkd.sh` runs before verifying the result
against the RFC 2202 HMAC-MD5 test vector.

### Step 3: Import Echo Areas with `helper`

The `helper` utility reads a standard `.na` file and configures Vision/3's JSON
config files automatically. This is the easiest way to set up a new network.

**Get the NA file** from your hub or network coordinator. It looks like this:

```text
FSX_GEN              General Chat + More..
FSX_BBS              BBS Support/Dev
FSX_RETRO            Retro Computing/Tech
FSX_GAMING           Games/Gaming
```

Each line has an echo tag followed by a description.

**Run `helper ftnsetup`:**

```bash
./helper ftnsetup \
  --na fsxnet.na \
  --address 21:4/158.1 \
  --hub 21:4/158 \
  --hub-password MYSECRET \
  --network fsxnet \
  --acs-write s10
```

Every flag is listed under [helper ftnsetup](#helper-ftnsetup) in the
Technical Reference.

**What `helper ftnsetup` does:**

1. Parses the `.na` file for echo area tags and descriptions
2. Creates a conference entry in `conferences.json` for the network (if one
   doesn't exist)
3. Adds echomail area entries to `message_areas.json` for each echo tag
4. Updates `ftn.json` with network and link configuration
5. Skips any echo tags that already exist (safe to re-run with updated NA files)

**Tip:** Use `--dry-run` first to preview what will be changed:

```bash
./helper ftnsetup --na fsxnet.na --address 21:4/158.1 --hub 21:4/158 --dry-run
```

With `--tag-prefix fd_`, areas get prefixed tags (e.g. `FD_LINUX`) and base paths (e.g. `msgbases/fd_linux`), useful to avoid conflicts with local areas when importing Fidonet.

Each imported area is created with the ACS you gave, `max_messages: 1000` and
`max_age: 365` (enforced only while a `v3mail purge` event is enabled; see
[Message Purge Configuration](messages/message-areas.md#message-purge-configuration)),
and no Real Name Only or Auto Join flag.

**Area settings in bulk:** imported areas get default settings. To change
them all at once — for example, requiring real names in every echo of the
new conference — use `helper areas set --conference <TAG> --real-name on`.
See [Changing Many Areas at Once](messages/message-areas.md#changing-many-areas-at-once).

**File echoes:** some networks also publish a *file* echo list, sometimes
also named `.na` (tqwNet's `tqw_file.na`, with lines like
`Area TQW_NODE 0 ! Weekly Nodelists`). `helper ftnsetup` refuses it; import
it with `helper fileecho` to create file areas that receive the network's
files by TIC. See [File Echoes](files/file-echoes.md).

**Nodelists:** once the network's nodelist echo (e.g. `FSX_NODE`) has a file
area, set the network's **Nodelist Echo** and **Nodelist Files** so each new
nodelist is compiled as it arrives, and run `helper nodelist import` once for
the first one. Callers then see who they are sending netmail to. See
[FTN Nodelists](messages/nodelists.md).

### Step 3b: Send AreaFix Commands

The `helper areafix` command sends an AreaFix netmail to your hub. AreaFix lets you subscribe/unsubscribe to echo areas, list areas, and rescan without contacting your hub operator.

**Prerequisites:** Set `areafix_password` on the hub link in `configs/ftn.json` (Configuration Editor, section 4 — Echomail Networking → Echomail Links). Your hub assigns this password.

**Run `helper areafix`:**

```bash
./helper areafix --network fidonet --command "%LIST"
```

The flags are listed under [helper areafix](#helper-areafix) in the Technical
Reference.

**AreaFix commands:**

| Command     | Description                                      |
| ----------- | ------------------------------------------------ |
| `%HELP`     | Return list of available commands                |
| `%LIST`     | List all available areas                         |
| `%QUERY`    | List currently subscribed areas                  |
| `%UNLINKED` | List areas not yet subscribed                    |
| `+areaname` | Subscribe to an area                             |
| `-areaname` | Unsubscribe from an area                         |
| `=areaname,R=<days>` | Update/rescan area (R = days of old msgs) |
| `%RESCAN`   | Rescan all newly added/updated areas             |

The command creates a netmail packet in the outbound directory. Run `v3mail ftn-pack` and binkd will pick it up on the next poll.

**Seed new echomail network:** Use `--seed` to subscribe to all echomail areas configured in `message_areas.json` for the network, with a request for the last N messages per area (useful when setting up a new network and seeding it):

```bash
./helper areafix --network fidonet --seed
./helper areafix --network fidonet --seed --seed-messages 50
```

**File echoes** are subscribed the same way with `helper filefix`, which
addresses the hub's FileFix robot. See [File Echoes](files/file-echoes.md#4-subscribe-at-your-hub).

### Step 4: Configure Your Mailer (binkd example)

The following is a binkd configuration. If you're using a different mailer, consult
its documentation — the key things to align with `ftn.json` are the inbound directory
and outbound directory paths (see the verification table in Step 6).

Create `data/ftn/binkd.conf`. Replace the example values with your own details:

```conf
# binkd.conf - Vision/3 BBS

#
# Domain - defines the FTN network and outbound directory
# Format: domain <network> <outbound_path> <zone>
#
domain fsxnet /home/bbs/vision3/data/ftn/out 21

#
# Your FTN address
#
address 21:4/158.1@fsxnet

#
# BBS information
#
sysname "My BBS Name"
location "City, State"
sysop "Your Name"
nodeinfo 9600,TCP,BINKP

#
# Connection settings
#
oblksize 4096
timeout 60
connect-timeout 0
call-delay 300
rescan-delay 60
maxservers 4
maxclients 1

#
# Logging
#
log /home/bbs/vision3/data/logs/binkd.log
loglevel 4
conlog 4

#
# Inbound directories
#
inbound /home/bbs/vision3/data/ftn/secure_in
inbound-nonsecure /home/bbs/vision3/data/ftn/in

#
# Housekeeping
#
kill-dup-partial-files
kill-old-partial-files 86400
kill-old-bsy 43200
try 2
hold 1800

#
# Listening port (if accepting inbound connections)
#
iport 24554

#
# Hub connection
# Format: node <address> <host:port> <password> <flags>
#
node 21:4/158@fsxnet your-hub-hostname:24555 MYSECRET -

#
# Additional options
#
percents
```

**Key settings to customize:**

- `domain` - Your network name, outbound path, and zone number
- `address` - Your assigned FTN address
- `sysname`, `location`, `sysop` - Your BBS details
- `inbound` - Must match `secure_inbound_path` in `ftn.json`
- `node` - Your hub's address, hostname:port, and shared password
- `iport` - Port to listen on for incoming BinkP connections (if your hub polls you)

### Step 5: Configure ftn.json

Edit `configs/ftn.json` to configure the internal tosser. The `helper ftnsetup`
command (Step 3) populates this file with network and link settings, but you should
verify the directory paths are correct for your installation:

```json
{
    "dupe_db_path": "data/ftn/dupes.json",
    "inbound_path": "data/ftn/in",
    "secure_inbound_path": "data/ftn/secure_in",
    "outbound_path": "data/ftn/temp_out",
    "binkd_outbound_path": "data/ftn/out",
    "temp_path": "data/ftn/temp_in",
    "networks": {
        "fsxnet": {
            "internal_tosser_enabled": true,
            "own_address": "21:4/158.1",
            "origin": "",
            "links": [
                {
                    "address": "21:4/158",
                    "packet_password": "MYSECRET",
                    "areafix_password": "",
                    "name": "Hub 21:4/158",
                    "flavour": "Crash"
                }
            ]
        }
    }
}
```

**Key settings to customize:**

- `own_address` - Your FTN address (must match binkd.conf)
- `secure_inbound_path` - Must match binkd's `inbound` directive
- `binkd_outbound_path` - Must match binkd's `domain` outbound path
- `links[].address` - Your hub's FTN address
- `links[].packet_password` - Packet password shared with your hub
- `links[].areafix_password` - Password for AreaFix netmail (subject line; set by hub operator)

All paths are relative to the Vision/3 installation root (where you run the BBS from).

### Step 6: Verify Configuration

Check that all paths are consistent across your config files:

| What           | binkd.conf    | ftn.json              |
| -------------- | ------------- | --------------------- |
| Secure inbound | `inbound`     | `secure_inbound_path` |
| Outbound       | `domain` path | `binkd_outbound_path` |
| Hub password   | `node` line   | `links[].packet_password` |
| Your address   | `address`     | `own_address`         |

### Step 7: Initialize Message Bases

JAM message bases are created automatically the first time they are accessed, but
you can verify them with `v3mail`:

```bash
./v3mail stats --all
```

This will show statistics for all configured message areas and create any missing
base files.

### Step 8: Test the Connection

Start binkd in client mode to test your hub connection:

```bash
bin/binkd -c data/ftn/binkd.conf
```

The `-c` flag runs binkd as a client (calls out once and exits). Check
`data/logs/binkd.log` for connection results. It rolls by the same settings as the
board's own logs, under [Logging](configuration/configuration.md#logging).

To manually toss any received bundles/packets:

```bash
./v3mail toss --config configs --data data
```

To scan for outbound messages and pack bundles:

```bash
./v3mail scan --config configs --data data
./v3mail ftn-pack --config configs --data data
```

## Running in Production

> **Prefer the integrated mailer:** enabling `binkd` in Server Setup (see
> [Enabling the Integrated Mailer](#enabling-the-integrated-mailer-recommended)
> above) covers everything below — Vision/3 starts, supervises, and stops
> binkd for you. The instructions in this section are for sysops who want to
> run binkd as an independent process outside the BBS (e.g., under systemd),
> which remains fully supported.

### Running Your FTN Mailer Externally

For ongoing operation outside the BBS, run your mailer as a daemon so it can both accept incoming
connections and poll your hub. Example using binkd:

```bash
bin/binkd -D data/ftn/binkd.conf
```

Or use a systemd service:

```ini
[Unit]
Description=Binkd FTN Mailer
After=network.target

[Service]
Type=forking
ExecStart=/home/bbs/vision3/bin/binkd -D /home/bbs/vision3/data/ftn/binkd.conf
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

### Scanning and Packing Outbound Mail

When users post new echomail, `v3mail scan` creates outbound `.pkt` files from new
JAM messages, and `v3mail ftn-pack` bundles them for binkd. Use the Vision/3 event
scheduler (configured in `configs/events.json`) to run these automatically:

```json
{
  "id": "v3mail_scan",
  "name": "Scan Outbound Echomail",
  "schedule": "*/5 * * * *",
  "command": "/usr/bin/go",
  "args": ["run", "{BBS_ROOT}/cmd/v3mail", "scan", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 300,
  "enabled": true
}
```

See [event-scheduler.md](advanced/event-scheduler.md) for the full recommended FTN workflow configuration.

## Adding a Second Network

To add another FTN network (e.g., AgoraNet alongside fsxNet):

1. Get the network's `.na` file from your hub
2. Run `helper ftnsetup` again with the new network details (or add the
   network by hand in `./config` → **Echomail Networks**):

```bash
./helper ftnsetup \
  --na agoranet.na \
  --address 46:1/100.1 \
  --hub 46:1/100 \
  --hub-password HUBPASS \
  --network agoranet
```

3. The new network gets its own BSO outbound automatically: a directory
   next to the global one named after the network, e.g. `data/ftn/out_agoranet`
   (see **Binkd Outbound** under **Echomail Networks**; change it there if you
   want another, with no dots in the name — binkd reserves `.<zone>` suffixes
   on the base outbound and refuses a dotted one). Every network needs its own
   outbound: bundle and flow filenames carry only the destination net/node, so
   two networks sharing one directory can hand mail to the wrong hub when two
   hubs share a net/node pair. Networks added from **Echomail Networks** get
   one too. Older configs where several networks share the global outbound
   are split the same way when the BBS starts: the new paths are saved to
   `ftn.json`, the `domain` lines in `data/ftn/binkd.conf` are repointed, and
   the log names each network moved. One network keeps the global directory,
   so mail already queued there still goes out. The one kept is a network
   whose **Binkd Outbound** already names the global directory, or else a
   network that is enabled and has an address, or else the first by name. Its
   path is saved too, so a network added by hand later cannot take the global
   directory over. If you run binkd yourself with a config other than
   `data/ftn/binkd.conf`, update its `domain` lines to match and restart it.
4. Under **Echomail Links**, make sure the new hub link has a **Hostname**.
   Without one binkd has nothing to dial, the network only ever receives mail
   when the hub calls in, and no poll event is created.

That is all with the integrated mailer. On save it adds the `domain`,
`address` and `node` lines to `binkd.conf`, creates the outbound directory,
creates an `echomail_poll_agoranet` event, and restarts binkd on the new
configuration within 15 seconds.

If you run an external binkd instead, add the lines to its config yourself and
restart it:

```conf
domain agoranet /home/bbs/vision3/data/ftn/out_agoranet 46
address 46:1/100.1@agoranet
node 46:1/100@agoranet hub-hostname:24554 HUBPASS -
```

## Troubleshooting

### No messages arriving

- Check your mailer's log for connection errors (binkd: `data/logs/binkd.log`)
- Verify your hub's hostname, port, and password are correct
- Make sure `secure_inbound_path` in `ftn.json` matches your mailer's inbound directory
- Run your mailer in one-shot client mode manually and watch the output (binkd: `bin/binkd -c data/ftn/binkd.conf`)

### Hub polls fail over IPv6

A hub whose hostname has both an IPv4 (A) and an IPv6 (AAAA) record is
usually called over IPv6 first. On a host with no working IPv6 route every
poll then fails, and the binkd log shows connection errors to the hub's IPv6
address while the hub is reachable over IPv4.

Set the link's **IP Family** to **IPv4** (under **Echomail Links**, or **Hub
IP Family** in the FTN Setup Wizard) and save. The hub's `node` line in
`data/ftn/binkd.conf` gets binkd's `-4` option:

```
node 21:1/100@fsxnet -4 agency.bbs.nz:24556 MYSECRET
```

**IPv6** does the reverse with `-6`. A hub entered as a literal IP address
can only be pinned to that address's own family; the editor refuses the other
one. Back on **Auto**, the option is removed and binkd uses whatever the
hostname resolves to.

If you had already added `-4` or `-6` to `binkd.conf` by hand, the config
editor reads it in as the link's IP Family when it loads, so it is kept when
you save. A `-46` or `-64` (try one family, then the other; only in binkd
builds configured `--with-af-force`) is left alone unless you pin the link to
a single family.

### Messages arriving but not visible in BBS

- Run `./v3mail toss --config configs --data data` manually to toss pending
  bundles/packets
- Verify `echo_tag` in message_areas.json matches the AREA tag in the incoming
  packets (case does not matter: `0n-warez` from the hub reaches `0N-WAREZ`)
- Verify each FTN area's `network` matches the network name in `ftn.json`
  exactly apart from case — `zer0net` and `zeronet` are different networks.
  Startup and `v3mail toss` log a warning for any area that names an unknown
  network, and a network with no matching netmail area logs
  `dropped netmail` for every netmail it receives.
- A packet holding any message that failed to import is moved whole to
  `temp_path` (`data/ftn/temp_in` by default). Once the cause is fixed, move
  the `.pkt` files back into the inbound and toss again; messages already
  imported are recognized by MSGID and skipped:

  ```bash
  mv data/ftn/temp_in/*.pkt data/ftn/in/
  ./v3mail toss --config configs --data data
  ```
- Empty (zero-byte) `.pkt` files carry no mail. Some tossers send them when
  a packet ends up empty; the tosser deletes them and logs `removed empty packet`.
- Run `./v3mail stats --all` to verify message counts

### Outbound messages not sending

- Run `./v3mail scan --config configs --data data` to create outbound packets
- Run `./v3mail ftn-pack --config configs --data data` to bundle them
- Check that `binkd_outbound_path` in `ftn.json` matches the domain path in binkd.conf

### CRAM-MD5 authentication fails

The symptom is a session password that works in plaintext but is rejected the
moment MD5 is negotiated, in both directions and against every peer:

```
send message PWD CRAM-MD5-4cabd69d0a2cc73b8a19928e70f31a46
rcvd msg ERR Bad address or password
```

with `'CRAM-MD5-...': incorrect password` appearing in your own log when that
peer calls you, while `binkd -m` (plaintext) succeeds with the same password.

This is almost always a **miscompiled binkd binary**, not a password or a
remote-end problem. binkd's `md5b.h` chooses the 32-bit type its MD5 code
needs from `SIZEOF_INT`, which only binkd's `configure` script defines.
Built without configure — a bare `git clone && make` will do it — the
fallback `typedef unsigned long int UINT4` makes every MD5 word 64 bits wide
on any LP64 platform, and MD5 returns wrong digests. Nothing else in binkd
uses MD5, so plaintext sessions are unaffected and the binary looks healthy.

Rebuild and replace the binary:

```bash
./scripts/build-binkd.sh --out /path/to/vision3/bin/binkd
```

The script refuses to install a binary whose HMAC-MD5 does not match the
RFC 2202 test vector. Restart the BBS afterwards so the supervisor picks up
the new binkd, and clear any `-m` workaround you put in place: set
`disable_cram_md5` back to `false` in `configs/ftn.json` and drop `-m` from
the poll events in `configs/events.json`. A repaired link logs
`pwd protected session (MD5)` instead of `(plain text)`.

If a rebuilt binkd still fails against one specific peer while working with
others, that peer is the problem. Prefer binkd's per-node `-nomd` option to the
global `disable_cram_md5`, so only that one link falls back to a plaintext
password:

```
node 21:4/158@fsxnet -nomd hub.example.org:24554 secret
```

Options may sit anywhere on a node line; Vision/3 preserves them when it syncs
the host and password from your link settings.

### Duplicate messages

The tosser records every echomail message it imports in `data/ftn/dupes.json`,
by echo tag and MSGID. The file is a record of what has been seen, not a list
of dupes, so it grows with ordinary traffic. When a message arrives in an echo
that already has its MSGID, it is written to the `DUPE` message area
(sysop-only) instead of the normal area. The same MSGID crossposted to two
different echoes is imported into both. Entries older than 30 days are
auto-purged.

Echomail that arrives with **no MSGID** (TriBBS/TriToss sends it that way) is
recorded too, keyed by the echo tag and a hash of what its author wrote — from,
to, subject, date written and body text. Kludges, SEEN-BY and PATH are left
out of the hash because systems along the way add to them, so a hub forwarding
the same message twice with different TID or DBID lines is still caught.
Imported messages are stored exactly as received: the tosser never invents a
MSGID for one that came without, and never stamps its own PID/TID on it, so a
message does not acquire a different identity on every system it reaches.

A message is recorded only once it has been stored. One that fails to toss
(for example an unlinked echo with no `bad_area_tag` set) leaves its packet in
`temp_path`, and moving that packet back to the inbound directory after fixing
the cause imports it normally.

Each dupe is logged at Info level in `v3mail.log` as `dupe message`, with the
echo, MSGID, sender, subject, packet name, the link that sent the packet and
when the message was first seen. That is usually enough to tell a second
uplink or a resent bundle from a real problem.

**Reading `dupes.json`:** Each entry is a key/value pair:

```json
{
  "entries": {
    "FSX_GEN 21:4/100 deadbeef": 1772208000,
    "FSX_BOT 21:4/100 cafebabe": 1772208001
  }
}
```

- Key: `<ECHO TAG> <MSGID>`, e.g. `FSX_GEN 21:4/100 deadbeef`, or
  `<ECHO TAG> NOMSGID <hash>` for a message that had no MSGID. Entries written
  by older versions have no echo tag; they are no longer matched and age out
  after 30 days.
- Value: Unix timestamp when the MSGID was first seen

You will rarely need to look at this file. It is fully managed by the tosser.
Useful things you can do with it:

| Action | Why |
|---|---|
| Count entries (`jq '.entries | length' data/ftn/dupes.json`) | Gauge how much traffic has been processed in the last 30 days |
| Delete the file | Reset dupe detection — e.g. after a crash or if you want to re-import old mail without every message being flagged as a dupe |

**DUPE area:** Messages routed here indicate the same message arrived via two
different paths (common in meshed networks) or a hub retransmitting old traffic.
A low dupe rate is normal. A consistently high rate (dozens per poll) suggests a
routing loop or that your hub is resending mail — contact your hub sysop if it
persists.

### Bad/undeliverable messages

When a packet contains an `AREA:` tag that doesn't match any subscribed echo
area, the message is written to the bad area instead of being dropped.

Both the bad and dupe areas are ordinary message areas that `ftn.json` names by
tag. The FTN Setup Wizard can create them for you (**Bad/Dupe Areas**), or you
can create your own under Message Areas and choose them in **Echomail
Networks → G (Global)** as **Bad Area** and **Dupe Area**. Make them `local`
rather than echomail, and restrict read access to the sysop. With no bad area,
a message for an unknown echo fails the toss and its packet is moved to
`temp_path`; with no dupe area, dupes are logged and discarded.

### Auto-creating echo areas

Echo lists such as Fidonet's `backbone.na` are often out of date, so a hub can
send echoes that aren't on the list you set up from. Instead of picking them out
of the bad area and adding them by hand, turn on **Auto-Create** for the network
(Echomail Networks → the network → **Auto-Create**). `v3mail toss` then creates
an echomail area the first time a message arrives in an echo with no area, and
tosses the message into it.

```json
"networks": {
  "fidonet": {
    "auto_create": {
      "enabled": true,
      "acs_read": "s10",
      "acs_write": "s20",
      "conference_id": 0,
      "max_messages": 500,
      "max_age": 365,
      "auto_join": true,
      "real_name_only": false
    }
  }
}
```

| Field           | Default | Description |
| --------------- | ------- | ----------- |
| `enabled`       | `false` | Create areas for unknown echoes. Off: they go to the bad area, as before. |
| `acs_read`      | `s10`   | Read access for new areas. |
| `acs_write`     | `s20`   | Post access for new areas. |
| `conference_id` | `0`     | Conference for new areas. `0` uses the conference of the network's other echomail areas. |
| `max_messages`  | `500`   | Purge limit for new areas (`0` = unlimited). |
| `max_age`       | `365`   | Purge age in days for new areas (`0` = unlimited). |
| `auto_join`     | `true`  | Join new users to new areas automatically. |
| `real_name_only` | `false` | Posts in new areas use real names instead of handles. |

The defaults are the ones Mystic's MUTIL uses for the bases it auto-creates
(`acs_read`, `acs_post`, `max_msgs`, `max_msgs_age`, `new_scan`,
`use_realname`), so a board moving from Mystic gets the areas it is used to.
Unlike Mystic, auto-create is off until you turn it on.

These settings are copied into an area once, when it is created. Changing one
later does not change the areas you already have. When you change one in the
config editor, it offers to apply the new value to the network's existing
echomail areas; answer **Yes** to update them. From the command line,
`./helper areas set --network <net> --type echomail --real-name on
--max-messages 500` does the same. The purge limits are only enforced when the
nightly `v3mail purge` event is enabled (see
[Message Purge Configuration](messages/message-areas.md#message-purge-configuration)).

New areas are named the way the setup wizard names its areas: the tag is
`<network>_<echo>` in lower case (e.g. `fidonet_linux`), the name is the echo
tag, and the message base is `msgbases/fn.<network>_<echo>`. Rename an area or
give it a description under Message Areas afterwards. The running BBS picks the
new area up without a restart.

Creating an area changes your configuration, so the packet must prove it came
from your hub. The address in a packet header is whatever the sender wrote, so
it isn't enough on its own. Mail can create an area only when the packet is
from one of the network's configured links and:

- the link has a `packet_password` and the packet carries it, or
- the link has no `packet_password` and the packet arrived in the
  `secure_inbound_path`, which binkd only writes for password-checked sessions.
  It must be a different directory from `inbound_path`; if the two are the
  same, nothing counts as secure.

This is the same rule `v3mail toss` applies to TIC files. The echo tag must also
be valid: letters, digits, `_`, `-` and `.`, at most 50 characters. Mail that
fails any of these checks goes to the bad area, and the log line `auto-create:
not creating an area` gives the reason. Each new area is logged as
`auto-created echomail area`.

Auto-create doesn't send an AreaFix request. The hub is already sending the
echo, so you're subscribed to it. To drop an echo you don't want, unsubscribe
with `helper areafix --network <net> --command "-AREATAG"` and delete the area.

**BAD area:** Read it via the BBS message reader. Each message will show the
original `AREA:` tag in the header — that tells you what echo the sender thought
they were writing to.

Common causes and actions:

| What you see in BAD | Likely cause | What to do |
|---|---|---|
| Area tags from a network you're on | Hub is forwarding areas you haven't subscribed to | Subscribe via `helper areafix` if you want them; otherwise ignore |
| Area tags you want to add | You forgot to subscribe after running `ftnsetup`, or the echo isn't on your echo list | Run `./helper areafix --network <net> --command "+AREATAG"`, or turn on [Auto-Create](#auto-creating-echo-areas) so future mail creates the area |
| Junk/unknown area tags | Misconfigured remote, spam | Ignore. The wizard's bad area has no purge limit; give it a **Max Age** under Message Areas if you want it to clear itself |
| Tags that look like your own areas but differ in case | `echo_tag` case mismatch in `message_areas.json` | Fix the `echo_tag` field to match exactly what the hub sends |

## Useful Commands

```bash
# Test hub connection (one-shot client call)
bin/binkd -c data/ftn/binkd.conf

# Toss received bundles/packets into JAM bases
./v3mail toss --config configs --data data

# Scan JAM bases for new outbound messages (creates .pkt files)
./v3mail scan --config configs --data data

# Pack outbound .pkt files into ZIP bundles for binkd pickup
./v3mail ftn-pack --config configs --data data

# View message base statistics
./v3mail stats --all

# Check a specific area
./v3mail stats data/msgbases/fsx_gen

# Fix corrupted message base
./v3mail fix data/msgbases/fsx_gen

# Purge old messages (90 days)
./v3mail purge --days 90 --all

# Pack/defragment message bases
./v3mail pack --all

# Preview helper changes before applying
./helper ftnsetup --na network.na --address 21:4/158.1 --hub 21:4/158 --dry-run

# Send AreaFix command (e.g. list areas, subscribe to LINUX)
./helper areafix --network fidonet --command "%LIST"

# Seed new echomail network (subscribe to all areas in message_areas.json)
./helper areafix --network fidonet --seed

# Subscribe to every file echo with a linked file area
./helper filefix --network fidonet --seed
```

## Technical Reference

> *The [Configuration Editor](configuration/configuration.md#configuration-editor-tui) (`./config`, section 4 — Echomail Networking → Echomail Networks and Echomail Links) manages FTN network and link settings interactively. This section is for hand-editing the files and for the command-line tools' flags and exit codes.*

### ftn.json

`configs/ftn.json` is the central configuration for the internal FTN tosser. It is
read by `v3mail toss`, `v3mail scan`, and `v3mail ftn-pack`.

**Global fields (top-level):**

| Field                 | Description                                                  |
| --------------------- | ------------------------------------------------------------ |
| `dupe_db_path`        | Path to the dupe detection database (relative to BBS root)   |
| `inbound_path`        | Unsecured inbound directory (binkd deposits bundles here)    |
| `secure_inbound_path` | Secure inbound for password-authenticated mailer sessions    |
| `outbound_path`       | Staging dir for outbound `.pkt` files (`v3mail scan` output) |
| `binkd_outbound_path` | Outbound bundles dir (binkd picks up ZIP archives from here); a network can override it with its own, see below |
| `temp_path`           | Temp dir for bundle extraction during toss                   |
| `bad_area_tag`        | Area tag for messages with unknown echo tags (e.g. `"BAD"`)  |
| `dupe_area_tag`       | Area tag for duplicate MSGIDs (e.g. `"DUPE"`)                |

### ftn.json binkd block (integrated mailer)

| Field                     | Default        | Description                                                    |
| ------------------------- | -------------- | ---------------------------------------------------------------|
| `enabled`                 | `false`        | Turn the integrated mailer on/off                               |
| `port`                    | `24554`        | BinkP listen port (synced to `binkd.conf`'s `iport`)            |
| `binary_path`             | `bin/binkd`    | Path to the binkd binary, relative to the BBS root              |
| `log_level`               | `4`            | binkd log verbosity (synced to `binkd.conf`'s `loglevel`)       |
| `export_interval_seconds` | `300`          | How often Vision/3 scans+packs outbound mail into binkd's outbound queue |
| `disable_cram_md5`        | `false`        | Launch binkd with `-m`, forcing plaintext binkp passwords in both directions |

These same fields appear in the Configuration Editor under **Server Setup** as "Binkd Mailer", "Binkd Port", "Binkd Binary", "Binkd Log Lvl", "Export Secs", and "No CRAM-MD5". Saving from the config editor also re-syncs identity fields, link passwords, `iport`, and `loglevel` into `binkd.conf`.

**Per-network fields (`networks.<key>`):**

| Field                     | Description                                         |
| ------------------------- | --------------------------------------------------- |
| `internal_tosser_enabled` | Set `true` to enable `v3mail` for this network      |
| `own_address`             | Your FTN address (e.g., `21:4/158.1`)               |
| `origin`                  | Origin line text (empty = board name)               |
| `binkd_outbound_path`     | Optional: this network's own BSO outbound directory (**Binkd Outbound** in the editor). Empty = the global one, but when several networks share the global one (empty, or set to the same path) all but one are given `<global>_<network>` automatically — see [Adding a Second Network](#adding-a-second-network). No dots in the name. |
| `nodelist`                | Optional: `{ "file_echo": "FSX_NODE", "file_pattern": "FSXNET.Z*" }` (**Nodelist Echo** / **Nodelist Files** in the editor). The file echo the network's nodelist arrives in; `v3mail toss` compiles each one for lookups. See [FTN Nodelists](messages/nodelists.md). |
| `auto_create`             | Optional: create a message area for echomail in an echo you don't carry, instead of sending it to the bad area (**Auto-Create** in the editor). See [Auto-creating echo areas](#auto-creating-echo-areas). |

Hub polling is controlled by the per-network `echomail_poll_<network>` event
under **Events**. The wizard creates it with a 15-minute cron schedule; edit
that schedule to change when the hub is contacted, or disable the event to
stop scheduled hub polls. See
[FTN mail polling](advanced/event-scheduler.md#ftn-mail-polling-binkd).

The former **Poll Seconds** setting (`poll_interval_seconds`) was unused by the
BBS and has been removed. Older `ftn.json` files still load; that field is ignored
and omitted the next time the configuration is saved. Existing event schedules
are unaffected. Inbound processing still runs through binkd's receive hook, and
the integrated mailer's `binkd.export_interval_seconds` still controls outbound
scan/pack frequency; neither is a hub poll schedule.

**Per-link fields (`networks.<key>.links[]`):**

> **Note:** Only one link (your uplink/hub) is supported per network at this time. Defining multiple links will cause all outbound echomail to be sent to each of them. Multi-link hub/downlink routing is planned for a future release.

| Field              | Description                                              |
| ------------------ | -------------------------------------------------------- |
| `address`          | Hub FTN address                                          |
| `packet_password`  | Packet password shared with hub                          |
| `session_password` | Optional BinkP session password, written to the `node` line in `binkd.conf` |
| `areafix_password` | Password for AreaFix netmail (subject line; set by hub)  |
| `tic_password`     | Password inbound file echo TICs from this link must carry; empty = accepted from the secure inbound only ([File Echoes](files/file-echoes.md)) |
| `filefix_password` | Password for FileFix netmail (subject line); empty = `tic_password` ([File Echoes](files/file-echoes.md)) |
| `filefix_name`     | Name of the hub's file echo robot: `FileFix` (default), `AllFix`, `Filemgr` |
| `name`             | Human-readable hub label                                 |
| `flavour`          | Delivery mode: `Normal`, `Crash`, `Hold`, `Direct`       |
| `hostname`         | Hub BinkP hostname or IP address; written to the binkd `node` line (an IPv6 address is bracketed for you) |
| `port`             | Hub BinkP port (empty = 24554)                           |
| `ip_family`        | Address family binkd calls the hub over: empty (auto), `ipv4` (binkd `-4`) or `ipv6` (binkd `-6`). **IP Family** under Echomail Links |

**Example:**

```json
{
    "dupe_db_path": "data/ftn/dupes.json",
    "inbound_path": "data/ftn/in",
    "secure_inbound_path": "data/ftn/secure_in",
    "outbound_path": "data/ftn/temp_out",
    "binkd_outbound_path": "data/ftn/out",
    "temp_path": "data/ftn/temp_in",
    "bad_area_tag": "BAD",
    "dupe_area_tag": "DUPE",
    "networks": {
        "fsxnet": {
            "internal_tosser_enabled": true,
            "own_address": "21:4/158.1",
            "origin": "",
            "links": [
                {
                    "address": "21:4/158",
                    "packet_password": "MYSECRET",
                    "areafix_password": "",
                    "name": "Hub 21:4/158",
                    "flavour": "Crash"
                }
            ]
        }
    }
}
```

### message_areas.json (Echomail Entries)

Each echomail area has these FTN-specific fields:

```json
{
    "id": 3,
    "tag": "FSX_GEN",
    "name": "General Chat + More..",
    "description": "General Chat + More..",
    "acs_read": "",
    "acs_write": "s10",
    "allow_anonymous": false,
    "real_name_only": false,
    "conference_id": 2,
    "base_path": "msgbases/fsx_gen",
    "area_type": "echomail",
    "echo_tag": "FSX_GEN",
    "origin_addr": "21:4/158.1",
    "network": "fsxnet"
}
```

| Field           | Description                                            |
| --------------- | ------------------------------------------------------ |
| `area_type`     | Must be `"echomail"` for FTN echo areas                |
| `echo_tag`      | The FTN echo tag (matches the AREA: kludge in packets) |
| `origin_addr`   | Your FTN address (appears in the Origin line)          |
| `network`       | Network key matching a key in `ftn.json` networks      |
| `base_path`     | Relative path (under `data/`) to the JAM base files    |
| `conference_id` | Groups this area under a conference for menu display   |

### conferences.json

Groups message areas for display in the BBS menu:

```json
[
    {
        "id": 1,
        "tag": "LOCAL",
        "name": "Local Areas",
        "description": "Local BBS discussion areas",
        "acs": ""
    },
    {
        "id": 2,
        "tag": "FSXNET",
        "name": "fsxNet",
        "description": "fsxNet message areas",
        "acs": ""
    }
]
```

### What goes out on the wire

- **Headers go out in the message's own character set.** From, To and
  Subject are stored as UTF-8 and encoded when a packet is written: in UTF-8
  when the message's `CHRS` kludge declares UTF-8, in Cyrillic when it names
  `CP866` (`+7_FIDO`), `CP1251`, `KOI8-R` or `KOI8-U`, so mail tossed in one
  of those sets is forwarded in it, and in CP437 for any other label or none.
  A character the set cannot hold becomes `?`. Encoding happens before the
  packet writer cuts the fields to their 36/72-byte limits, so a multibyte
  character is never split.
  The same applies to the netmail `helper areafix` and `helper filefix` write.
- **Imports are stored as received.** No MSGID is invented and no PID/TID is
  added to mail that arrives from a network (see
  [JAM Echomail](messages/jam-echomail.md#imported-mail-is-stored-as-received)).
- **The tearline** is always `--- ViSiON/3 vX.Y.Z/Platform`; the origin line
  is the network's `origin` text (or the board name) plus the area's
  `origin_addr`.
- **Own address changes follow into `binkd.conf`.** Saving a changed
  **Own Address** (wizard or Echomail Networks) replaces the `address` line
  that named the old one, and the network's `domain` line follows a zone
  change while it still carries the old zone. Other `address` lines are
  treated as your AKAs and left alone.

### How headers are read on import

From, To and Subject are decoded once, when the message is tossed, and stored
as UTF-8. The `CHRS` kludge decides how: `UTF-8` keeps the bytes as they are;
`CP866` (`+7_FIDO`), `CP1251`, `KOI8-R` and `KOI8-U` are decoded as Cyrillic,
by the same table the reader uses for bodies; anything else is CP437. Mail
tossed by an earlier version keeps the headers it was stored with, so a Russian
name it decoded as CP437 stays garbled.

### How message bodies are displayed

Bodies are stored as received, so the reader works out each body's character
set when it shows it:

- **A body that is valid UTF-8 is shown as UTF-8**, whatever its `CHRS`
  kludge says. Labels naming CP850 or LATIN-1 on text that is really UTF-8
  are common.
- **Otherwise the `CHRS` kludge decides.** `UTF-8` keeps the UTF-8 and reads
  any stray bytes (usually a quoted CP437 message) as CP437. `CP866`
  (`+7_FIDO`), `CP1251`, `KOI8-R` and `KOI8-U` are decoded as Cyrillic.
- **Everything else is CP437**, including messages with no `CHRS` and those
  labelled CP850, LATIN-1 and the like: ANSI art often carries whatever label
  its editor defaulted to, and those sets put letters where CP437 draws
  blocks and lines.

The whole body is decoded at once, so colour changes and line breaks can't
split a character. Callers on a CP437 terminal see `?` for anything CP437
can't draw, Cyrillic included.

### helper ftnsetup

```bash
./helper ftnsetup --na fsxnet.na --address 21:4/158.1 --hub 21:4/158 --hub-password MYSECRET --network fsxnet --acs-write s10
```

| Flag                   | Required | Description                                                      |
| ---------------------- | -------- | ---------------------------------------------------------------- |
| `--na <path>`          | Yes      | Path to the `.na` file                                           |
| `--address <addr>`     | Yes      | Your FTN address (e.g., `21:4/158.1`)                            |
| `--hub <addr>`         | Yes      | Your hub's FTN address (e.g., `21:4/158`)                        |
| `--hub-password <pw>`  | No       | Packet password shared with your hub                             |
| `--hub-name <name>`    | No       | Human-readable hub label (default: `Hub <addr>`)                 |
| `--network <name>`     | No       | Network name (default: derived from NA filename)                 |
| `--tag-prefix <pfx>`   | No       | Prefix for area tags and base paths (e.g. `fd_` for Fidonet)     |
| `--conference-id <id>` | No       | Use an existing conference instead of creating one               |
| `--acs-read <acs>`     | No       | ACS string for read access                                       |
| `--acs-write <acs>`    | No       | ACS string for write access (e.g., `s10` for security level 10+) |
| `--config <dir>`       | No       | Config directory (default: `configs`)                            |
| `--dry-run`            | No       | Preview changes without writing files                            |
| `--quiet`              | No       | Suppress detailed output                                         |


Exit status: `0` on success, `1` on any error (bad flags, unreadable `.na`
file, configuration that could not be read or written).

### helper areafix

```bash
./helper areafix --network fidonet --command "%LIST"
```

| Flag               | Required | Description                                                                 |
| ------------------ | -------- | --------------------------------------------------------------------------- |
| `--network`        | Yes      | FTN network name (e.g. `fidonet`)                                           |
| `--command`        | Yes*     | AreaFix command (e.g. `%LIST`, `+LINUX`, `-LINUX`); not required with `--seed` |
| `--seed`           | No       | Subscribe to all echomail areas in message_areas.json for this network      |
| `--seed-messages`  | No       | Number of old messages to request when using `--seed` (default: 25)         |
| `--link <addr>`    | No       | Hub address (default: first link in the network)                            |
| `--config`         | No       | Config directory (default: `configs`)                                       |


`helper filefix` takes the same flags for the hub's FileFix robot
([File Echoes](files/file-echoes.md#4-subscribe-at-your-hub)). Exit status:
`0` on success, `1` on any error.

### v3mail

`v3mail toss`, `scan`, `ftn-pack` and `poll` take `--config DIR`,
`--data DIR`, `--network NAME` and `-q`, and exit `1` on any error. See
[V3Mail](messages/v3mail.md#technical-reference).
