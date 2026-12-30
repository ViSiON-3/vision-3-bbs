# LORD and Inter-LORD leagues

This setup uses LORD 4.07, Inter-LORD 3.00 and DOSBox Staging.
The native ViSiON/3 door runs one DOS session per installation. The
league transport uses the same v3interbbs binary as BRE. Choose one transport
per installation. Only wagon-wheel leagues with trusted peers are supported.

## Install the door

Build with `go build -o v3interbbs ./cmd/v3interbbs`. Create a dedicated
`doors/lord` working directory. Put the absolute path to DOSBox Staging
in `dosbox.path` or let automatic registration find `dosbox` on PATH. Supply your own DOS software. Nothing outside `drive`
should be accessible in the mounted C drive.

| Path under doors/lord | Contents |
| --- | --- |
| drive/LORD | Unpacked LORD including START.BAT and LORD.OVR |
| drive/LORD/IL | Inter-LORD including MAINTAIN.EXE |
| drive | BNU.COM FOSSIL driver, PKZIP.EXE and PKUNZIP.EXE |
| drive/FD/NETMAIL | Private DOS netmail for the adapter |
| drive/FD/INBOUND | Private DOS game inbox |

1. Mount `drive` as C in DOSBox. Run LORDCFG in C:\LORD. Set node 1 to
   DOOR.SYS in `C:\LORD\`, COM1, regular FOSSIL, locked 38400 baud and
   send open comport commands. Verify NODE1.DAT contains OPEN, FOSSIL,
   LOCKBAUD 38400 and COMPORT 1. The helper starts BNU before START.BAT.
   Internal serial routines can hang on return from the IGM.
2. In C:\LORD\IL run `INTRLORD CONFIG`, set the LORD directory to
   `C:\LORD\`, enter your assigned address and league tag, and set NetMailDir
   and InboundDir to `C:\FD\NETMAIL\` and `C:\FD\INBOUND\`. Choose Install
   and save. Keep other mail processors out of those directories.
3. Install the coordinator's INTERBBS.CFG and IGMINFO.DAT before first use.
   The coordinator uses `MAINTAIN UPDATEIGMS` to create IGMINFO.DAT.
   Use ordered LinkWith and LinkNumber pairs with full addresses.
   The first link is the routing hub. Board 1 coordinates the league.
4. Use the wizard below or register the door manually.

## InterBBS League Setup

Open **7 Door Programs → 3 InterBBS League Setup** in `./config` and
press **L**. Finish the DOS steps above first. The wizard checks the node,
utilities, address, tag and ordered routing roster. It leaves DOS programs,
player data and league files in place.

- **V3Net host** — Select the verified local hub subscription and press
  **C**. Choose a league and season. Select active subscribers with Space
  in DOS board number order, starting with board 2. Board 1 is local.
  Enter the installed LORD directory, review assignments and press **S**
  to publish `interlord.json`. Return to Join on the host too.
- **V3Net member** — Select the subscription and press **J**. Specify
  the LORD directory. The signed assignment must match the installed
  tag, board, hub and addresses.
- **FTN/binkd** — Press **F** and choose the saved network. Enter the
  agreed league, season and LORD directory. The network address must
  match ThisBBSAddress. A spoke needs an authenticated link to the first
  roster entry. The routing hub needs a link to every spoke. Configure
  binkd separately before setup.

Review the assignment. **S** saves just the host-side game configuration
(`lord.json` on a joining board). **A** on Unix also registers a
single-instance door such as LORD2 and the five-minute
`interlord_exchange` event. Use a directory below the BBS root. Backups
of edited registration files go in `before-install-*` in the LORD home.
Conflicting files, door codes or events stop setup. Restart the BBS and
choose **Doors → Games → Legend of the Red Dragon**, then **Other Places**.
Legacy menus use **L**. See [V3InterBBS status and commands](doors/doors.md#interbbs-leagues).

## Manual registration

Register a native door in doors.json with an absolute path to v3interbbs.
The helper writes a temporary DOOR.SYS from the caller's ASCII handle
(up to 25 characters) and remaining minutes. Keep handles unique in DOS.
Inside LORD choose Other Places, then Inter-LORD.

```json
{
  "code": "LORD",
  "category": "GAMES",
  "name": "Legend of the Red Dragon",
  "type": "native",
  "working_directory": "doors/lord",
  "commands": ["/srv/vision3/v3interbbs", "interlord", "play"],
  "single_instance": true
}
```

## V3Net

Put a file named interlord.json in the V3Net hub data directory.
Use active subscriber IDs for boards. One Inter-LORD roster per hub
can coexist with a BRE roster. Keep the numeric league (1–999) and
season (positive) consistent with the boards. The DOS tag is one to
three uppercase letters. Use link numbers 1–99.

```json
{
  "network": "pilot",
  "league": 118,
  "season": 1,
  "boards": {"1": "0123456789abcdef", "2": "fedcba9876543210"},
  "interlord": {
    "tag": "LAB",
    "hub_board": 1,
    "addresses": {"1": "21:400/101", "2": "21:400/102"}
  }
}
```

Copy the same JSON into doors/lord/lord.json on each board and add
three top-level fields. Set `hub` to the HTTPS hub origin, `pin` to the
hub's base64 public key, and `key` to that board's absolute V3Net key
path. Never distribute the private key. The hub authenticates each
hop. Its subscriber ID and the archive's FROMBBS.DAT must agree.
The existing signed request limit allows ZIPs up to 47 KiB.
Receipts indicate durable staging. Check actual import in the game.

## FTN with binkd

Use this alternate lord.json on board 2 of the same league. Set links
to the permitted next hops. Point bso at the domain's Binkley outbound.
Use a dedicated authenticated inbound with binkd's postfix rename style.
Keep secure inbound, DOS inbox and spool on the same filesystem with
hard links. Each league sharing inbound needs a unique DOS tag.

```json
{
  "league": 118,
  "season": 1,
  "interlord": {
    "tag": "LAB",
    "hub_board": 1,
    "addresses": {"1": "21:400/101", "2": "21:400/102"}
  },
  "ftn": {
    "board": 2,
    "links": {"1": true},
    "secure_inbound": "/srv/vision3/data/ftn/secure_in",
    "bso": "/srv/vision3/data/ftn/out"
  }
}
```

The adapter consumes matching DOS file attaches and publishes direct
.dlo flows. binkd removes the queued attachment on success. No echo
subscription is needed. A shared inbound cannot authenticate a sender
from FROMBBS.DAT alone. Only allow trusted mailer links.

## Scheduling and recovery

Run `v3interbbs interlord cycle` in doors/lord every few minutes with a scheduled
event. Use an absolute executable path and a timeout over three minutes.
Test it manually first. `v3interbbs interlord sync` exchanges files without running DOS.
The helper and door share lord.lock. Retry on a later tick if busy.
After an interruption verify DOSBox has stopped and inspect the game,
lord-spool and pending receipts before clearing a stale lock.

The cycle checks MAINDATE.DAT before daily maintenance. Other cycles
import deliveries and export queued actions. New players may only be
selectable after the next daily roster rebuild. Forwarded files and
same-name collisions may take additional cycles. Check MAINT000.LOG,
the mailer log and in-game messages. Never force daily processing twice
to accelerate a tournament.

Back up DOS data. Use isolated, trusted installations only. The adapter
accepts game data and league configuration, with a 4 MiB FTN archive
limit and an 8 MiB expanded limit. Executable updates, resets and
unknown members require operator intervention. Inspect rejected files
outside the live DOS drive. Drain queues before changing transport,
addresses, keys or season.
