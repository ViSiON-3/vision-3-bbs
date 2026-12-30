# Exchange BRE game packets over V3Net

This experimental transport connects one private Barren Realms Elite 0.988
league per hub. It is off until the hub operator installs a roster. Each
board runs its own DOS game. Use trusted members and a disposable season
first. Back up all games before importing. A BRE packet can contain a
league reset. V3Net authenticates the sending board and next hop but cannot
inspect the game commands inside the file.

## Use the BRE League Setup wizard

Start with a running hub that supports BRE and an active
[V3Net subscription](v3net/configuration.md) on each participating board,
including the hub board. Verify the pinned hub key first. Save V3Net
settings before opening the wizard. Use separate, fresh game directories
and keep the game closed during setup.

### Create the league on the hub

1. Run `./config` and choose **7 Door Programs → 3 BRE League Setup**.
2. Select the subscription and press **C**. The wizard checks the local
   hub identity and requests the active subscribers from the running hub.
3. Enter a league number (1–999) and a positive season number. The
   defaults are 777 and 1. Use different numbers for unrelated games.
4. The hub is board 1. Move with the arrow keys and press **Space** to
   assign each invited board a number in selection order. Include at least
   one other board. Removing a selection renumbers subsequent boards.
5. Press **Enter** to review and **S** to write the roster. **Esc** goes
   back. Only invited nodes can retrieve it. The hub reads the roster
   on the next request.

### Join on each board, including board 1

1. Open the same wizard, select the subscription and press **J** or
   **Enter**. The signed reply supplies the roster, league, season and
   local assignment. If refused, check the subscription, invitation and
   hub version with the operator.
2. Choose a directory relative to the BBS root or an absolute path.
   For board 2 with the default home, install and unpack your own BRE
   distribution in `doors/bre/drive/2`. The wizard checks for `BRE.EXE`
   and `BRE.OVR`. It does not verify their version. Mount `drive` as
   the DOS C: drive, keeping the host configuration and spool outside it.
3. Press **Enter** to review. Choose **A** for automatic installation
   or **S** for files only. Both options save immediately. The wizard
   creates `board.json` in the BRE home, plus `BBS.CFG`, `BRNODES.DAT`,
   `IN`, `NET` and `OUTBOUND` inside the game directory. It uses Board1,
   Board2 and so on, private addresses starting at 1:1/1, placeholder
   locations, direct routing and mailer `NONE`. Keep the same address
   book on all boards.
4. For files only, mount the drive yourself, initialize the game, run
   `BRE TEST` and inspect `RESULTS.TXT`. From the BBS root,
   `./v3bre doors/bre/board.json` performs a real exchange. Keep the
   game closed during manual exchanges.

### Automatic installation

Use a Unix host with DOSBox Staging (`dosbox` on the editor's PATH),
the standard `menus/v3` Doors menu, and the matching `v3bre` binary in
the BBS root. The development installer and build.sh build it. Remove or reconcile any DOORSM menu overrides before installation. Use a
fresh unpacked BRE 0.988 distribution including the GAME directory
below the BBS root. Use a local filesystem supporting hard links.
Reload the editor if another session changed doors or events. Save editor changes first and keep players out until setup completes.

**A** runs BRE RESET in a disposable copy, accepts defaults and declines
a league-wide reset. It checks for generated game data before installing
it. Existing DATA, conflicting settings, occupied menu key B, existing
door code or event ID block setup. If initialization fails, matching
control files can remain. Correct the error and retry. Never remove
existing game data to force installation.

The wizard backs up doors.json, events.json, DOORSM.CFG and DOORSM.MNU
under `before-install-*` in the BRE home. Restart the board after setup.
Use **Doors → B**. Each board has a single-instance native door named
BRE followed by its number. The launcher supplies a stable player ID
(V plus the base-36 BBS account number) and up to 30 minutes per visit.
Reserve account numbers for their original owners throughout the season.
The DOS serial bridge uses a temporary loopback socket. Run on a trusted
host. Only the game drive belongs inside the mount.

The enabled `bre_exchange` event runs every minute. It defers while
the game is busy. The first idle poll each local calendar day runs
BRE PLANETARY and records `last-day`. Other polls run INBOUND and
OUTBOUND after play or delivery. Each active cycle exchanges files
before and after processing. When the hub is unreachable or its queue is full, local maintenance
can still run. The event reports the transport failure and retains the export
request for retry. Unsafe staging errors stop the cycle. A reply can take several polls. Check
event logs, the spool and in-game reports. Hub receipts confirm staging
only. Do not schedule another maintenance job for the same game.

After an interruption inspect `cycle.lock`, `INUSE.FLG`, `needs-export`
and game reports. Confirm DOSBox has stopped and verify daily and import
status before clearing stale locks. To roll back, stop the board, save
current files and restore the four backed-up files, preserving later
edits. Archive the game and spool separately.

## Configure the hub manually

Build and run ViSiON/3 with the updated hub. Each participating board needs
an active [V3Net subscription](v3net/configuration.md) and a distinct node
key, including a board hosted on the hub machine. Put this example in
`bre.json` beside the hub's `hub.sqlite`, replacing the IDs with the
16-character node IDs. The keys inside `boards` are decimal BRE board numbers
from `BRNODES.DAT`. The hub reads this file on each exchange.

```json
{
  "network": "pilot",
  "league": 777,
  "season": 1,
  "boards": {
    "1": "1111111111111111",
    "2": "2222222222222222",
    "3": "3333333333333333"
  }
}
```

## Configure each board manually

Use the same roster and season on every board. Configure BRE with its own
address, a dedicated `IN` directory under the game directory, league 777
and mailer `NONE` in `BBS.CFG`. Create `IN` and `OUTBOUND` in uppercase.
Use direct routing for this pilot. Distribute the roster separately.
The command leaves `BRNODES.777` and unrelated files alone.

Build with `go build -o v3bre ./cmd/v3bre`. Save a board configuration
outside the DOS mount, for example `board.json`. Copy the existing node
keystore path and verified hub public key in standard base64. Use an HTTPS
origin without a trailing slash. HTTP is allowed only on 127.0.0.1 or ::1.
Paths are relative to the command's working directory unless absolute.

```json
{
  "network": "pilot",
  "league": 777,
  "season": 1,
  "boards": {
    "1": "1111111111111111",
    "2": "2222222222222222",
    "3": "3333333333333333"
  },
  "hub": "https://hub.example.org",
  "pin": "REPLACE_WITH_VERIFIED_HUB_PUBLIC_KEY",
  "key": "/srv/bbs/private/node.key",
  "game": "/srv/bbs/doors/bre",
  "spool": "/srv/bbs/private/bre-spool"
}
```

The spool must be private, outside the DOS mount and on the same filesystem
as the game. It needs hard links and atomic renames. Test while the door
is closed. Serialize the whole cycle with door launches and maintenance.
The helper reserves `INUSE.FLG` during its own run only. Do not rely on
DOS emulator directory caches to coordinate concurrent processes.

1. Run `./v3bre board.json` on the host to receive queued files.
2. Inside DOS run `BRE INBOUND /DETAILED` then `BRE OUTBOUND /DETAILED`.
   Check the import log. Responses can be generated with no player online.
3. Run `./v3bre board.json` again to submit completed files. Repeat on the
   peer and check the return path. Schedule daily BRE maintenance separately.

## Recovery and limits

A successful send means the hub stored the file. A receipt means the peer
published it in `IN`. Only BRE can confirm import and report game outcomes.
Retry a failed cycle after inspecting the error. Files moved to the spool
take priority over new outbound files. A name collision leaves the queued
packet at the hub. Automatic cycles let BRE import the earlier file and
retry delivery on the next exchange. With manual sync, run BRE INBOUND
before retrying. If a crash
leaves a lock or a `pending-` file, first stop all game and sync processes,
back up and compare the file with `IN` and the import log. Only remove a
stale lock after verifying the game is idle. If publication is confirmed,
rename the pending file to `received-` with the same ID. If definitely
unpublished, move it aside for a retry. Keep uncertain imports on hold.

Each invocation receives up to 64 packets. Files must match `777B0102.001`
in form and fit 47 KiB. Each sender can have 512 pending files and 100,000
distinct deliveries per season. The hub retains receipt metadata and the
board keeps received copies. Monitor disk use. Before a reset, drain all
queues, stop transfers, back up and clear old game traffic, then increment
the season on the hub and all boards together. Never reuse a season or
reassign a board number mid-season. Removing the hub roster disables
exchange without deleting queues.
