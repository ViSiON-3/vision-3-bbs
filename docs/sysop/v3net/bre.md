# Barren Realms Elite league setup

In `./config`, choose **7 Door Programs → 3 InterBBS League Setup** and press **B**.
Choose **F** to create or join an FTN league, or select a V3Net
subscription to create or join a private V3Net league. Use trusted peers
and back up the game. BRE packets can contain a league reset.

For status and manual operations see [V3InterBBS](doors/doors.md#interbbs-leagues).
The wizard can still use `v3bre` if the shared helper is absent.

## Create or update an FTN league

The coordinator builds the league roster in the wizard. No V3Net
subscription is needed.

1. Set up [FTN and binkd](messages/ftn-echomail.md) and save your local
   address. Press **F**, highlight the network and press **C**. Enter a
   league number from 1 to 999 and keep it for the life of the league.
   Then confirm the league home, `doors/bre` by default. The roster is
   kept there and the game installs there.
2. The roster starts with your board as number 1, the board BRE treats as
   league manager. Press **A** to add a board and type its line as
   `board; name; address; city; state; country; hosted boards`. Only the
   first three are required. The wizard suggests the lowest free number.
   Use full addresses such as `21:1/102`. **E** edits the highlighted
   board and **D** removes it. The wizard refuses repeated numbers or
   addresses, and names that BRE's roster layout cannot hold.
3. Leave **hosted boards** empty for a league where every board exchanges
   files with every other. For hub routing, list on the hub's line the
   boards that send everything through it, for example `2; Hub; 21:1/102;
   ; ; ; 3 4`. This writes BRE's `HOST` line. A board can have one host,
   and hosts can be chained. BRE works out every route from the roster, so
   no board needs a **ROUTE.CFG**.
4. Press **Enter** to export `BRNODES.DAT` in the league home. It holds numbers,
   names and addresses only. Send it and the league number to every board,
   and exchange binkd session passwords privately with the boards you link
   to directly.
5. The export screen lists the boards yours exchanges files with and
   names any that lack a password-protected binkd link. Add those links
   in FTN setup, then return. The list follows the roster's HOST
   routing. If you override it with your own **ROUTE.CFG**, check those
   links yourself. Once none are missing, **Enter** continues
   with step 3 of the join instructions below to install your own board.

### Changing the roster later

Repeat the steps above with the same league number and home. The wizard
reloads the roster from that home. Existing boards keep their numbers, so add new
boards rather than renumbering. On export, an installed game receives the
new roster and `board.json` accepts the new boards, without a reset. Game
data and BBS.CFG are untouched. If a caller is playing or the exchange is
running, the wizard says the game is busy. Try again a minute later.
Your own board keeps its number and address. To remove a board or give
its number a new address, wait until packets queued for it are delivered.

If the new roster makes your board exchange files with a board it has no
password-protected binkd link for, the file is still exported but the
installed game keeps its old roster. Add the link and export again.

Send the new file to every board. A member replaces the `BRNODES.DAT`
in its league home with it and follows the same steps: **F**, **C**,
the league number, then **Enter** to export. That applies the roster to
the member's installed game. A member must not edit the roster.

## Join an FTN league with binkd

BRE 0.988 exchanges files directly. Subscribing to a discussion echo
alone does not move game packets. No V3Net membership is needed.

1. Ask the coordinator for your assignment, league number, **BRNODES.DAT**
   and any **ROUTE.CFG**. Confirm which systems exchange files with you.
   Set up [FTN and binkd](messages/ftn-echomail.md) first. Save your local
   address and authenticated links for the game's next hops. Check that
   binkd is running and the secure inbound and domain outbound directories
   exist. Use a dedicated trusted inbound or ensure every authenticated
   peer sharing it is trusted to send game files.
2. Place the supplied roster at `doors/bre/BRNODES.DAT` or browse by typing
   another path. Press **F**, choose the network, enter the league number
   (1–999) and confirm the roster path. The wizard finds your board by
   matching its address. Addresses without a zone use your local zone.
   Board numbers can have gaps. The wizard preserves HOST lines.
3. Unpack the original game into the numbered directory shown on screen.
   For board 10 the default is `doors/bre/drive/10`. Put any coordinator
   routing override beside BRE.EXE. BRE determines the next hop.
4. Review the league, board, link count and paths. Check all next hops
   have matching password-protected links. Choose **A** for automatic
   installation or **S** for files only. The wizard writes the real board
   name and address, DOS paths and mailer `NONE` in BBS.CFG. It leaves
   binkd.conf, FTN credentials and echo subscriptions alone.
5. Restart the board after automatic installation. Send a test message
   under InterPlanetary Ops and ask a peer to check **Play Game**.

### Checking delivery

The minute event moves complete game packets out of OUTBOUND into
`spool/ftn-NNN` and publishes a Binkley-style direct flow (`.dlo`) per
destination. Run binkd with access to the same absolute paths. Each
`^` entry asks binkd to remove the attachment after transfer. An existing
flow or busy marker defers that destination. The next cycle retries.
Look for a GOT response for the filename in the binkd log. This confirms
file delivery. Check BRE itself for the game result.

The importer looks only in secure inbound for league-numbered BRE files
to this board from configured roster links. It leaves unrelated mail,
other leagues and occupied filenames alone. Keep secure inbound separate
from the game's IN directory. Use binkd's default postfix rename style.
The importer removes numeric suffixes such as .1 when staging a packet
and retries occupied names on later cycles. Reused outbound names wait
in OUTBOUND until binkd clears the older attachment. The source number comes from
the filename. A shared inbound cannot prove which peer supplied it.
Keep the game, spool and inbound on one filesystem supporting hard links.
Use a unique league number for each game sharing the inbound. Only game
packets are exchanged. Obtain roster changes from the coordinator and
review saved addresses and paths before changing networks or links.
Stop exchange before replacing any live configuration. Do not clear a
mailer busy file while binkd is running.

## Use the V3Net wizard

One private league is supported per V3Net hub.
Start with a running hub that supports BRE and an active
[V3Net subscription](v3net/configuration.md) on each participating board,
including the hub board. Verify the pinned hub key first. Save V3Net
settings before opening the wizard. Use separate, fresh game directories
and keep the game closed during setup.

### Create the league on the hub

1. Run `./config` and choose **7 Door Programs → 3 InterBBS League Setup** and press **B**.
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

## Automatic installation for either transport

Use a Unix host with DOSBox Staging (`dosbox` on the editor's PATH),
the standard `menus/v3` Doors menu, and the matching `v3interbbs` binary in
the BBS root. The development installer and build.sh build it. For legacy shortcuts, reconcile DOORSM menu overrides first. Use a
fresh unpacked BRE 0.988 distribution including the GAME directory
below the BBS root. Use a local filesystem supporting hard links.
Reload the editor if another session changed doors or events. Save editor changes first and keep players out until setup completes.

**A** runs BRE RESET in a disposable copy, accepts defaults and declines
a league-wide reset. It checks for generated game data before installing
it. Existing DATA, conflicting settings, occupied legacy menu key B, existing
door code or event ID block setup. If initialization fails, matching
control files can remain. Correct the error and retry. Never remove
existing game data to force installation.

The wizard backs up doors.json and events.json, plus DOORSM.CFG and
DOORSM.MNU when adding a legacy shortcut,
under `before-install-*` in the BRE home. Restart the board after setup.
Use **Doors → Games → Barren Realms Elite** (Other if there is no Games category).
On a legacy DOORSM menu use **Doors → B**. Each board has a single-instance native door named
BRE followed by its number. The launcher supplies a stable player ID
(V plus the base-36 BBS account number) and up to 30 minutes per visit.
Reserve account numbers for their original owners throughout the season.
The DOS serial bridge uses a temporary loopback socket. Run on a trusted
host. Only the game drive belongs inside the mount.

The enabled `bre_exchange` event runs every minute. It defers while
the game is busy. The first idle poll each local calendar day runs
BRE PLANETARY and records `last-day`. Other polls run INBOUND and
OUTBOUND after play or delivery. Each active cycle exchanges files
before and after processing. When the V3Net hub is unreachable or its queue is full, local maintenance
can still run. The event reports the transport failure and retains the export
request for retry. Unsafe staging errors stop the cycle. A reply can take several polls. Check
event logs, the spool and in-game reports. Hub receipts confirm staging
only. Do not schedule another maintenance job for the same game.

After an interruption inspect `cycle.lock`, `INUSE.FLG`, `needs-export`
and game reports. Confirm DOSBox has stopped and verify daily and import
status before clearing stale locks. To roll back, stop the board, save
current files and restore the backed-up files, preserving later
edits. Archive the game and spool separately.

## Announce the league

Once a BRE league is installed, the wizard drafts a public announcement
for you to post. From **Door Programs → InterBBS League Setup** press
**A**, confirm the BRE home, then enter an optional public contact and an
optional note such as rules or a deadline.

The preview starts with the draft for players on your board. **T**
switches to the draft for SysOps of other boards, which lists the steps
to join over the league's transport. **C** asks your terminal to copy the
draft to its clipboard. **X** writes `ANNOUNCE-PLAYERS.TXT` or
`ANNOUNCE-BOARDS.TXT` in the BRE home. Edit the file as you like. A
second **X** is needed before a changed file is replaced.

The wizard never posts or sends anything. A draft carries the game,
league number, season, transport, network name, your board's name and
number, the board count and what you typed. It leaves out member
addresses, the roster, hub keys and local paths. Keep passwords and
league secrets out of the contact and note.

### Build a setup kit

From the announcement preview press **K** to preview a setup kit for
SysOps joining the league. It is one ZIP per league and season, named
like `BRE007.ZIP`, or `BRE00702.ZIP` for season 2 (seasons 1 to 99), and
holds three files.

| File | Contents |
|------|----------|
| `FILE_ID.DIZ` | A short description for file listings |
| `README.TXT` | The board-facing announcement, prerequisites, where files go, and how to check the first exchange |
| `MANIFEST.JSON` | Format version, game, transport, network, league, season and your board's name |

The preview shows every file in full. **X** writes the ZIP in the BRE
home. An existing kit needs a second **X** before it is replaced.

### Publish the kit to Files

From the kit preview press **P** to list the kit in a file area so
callers can download it. The list shows the local file areas as saved on
disk, and the full access needed to list and to download the selected
one. File echo areas are left out. Choose an area and press **Enter**.

- The kit appears in the area at once, with its `FILE_ID.DIZ` text as
  the description. It is marked reviewed, since you built and previewed
  it, and does not enter the upload review queue.
- The board-facing announcement then names the file and the area. Export
  or copy the draft again after publishing.
- Publishing again to the same area needs a second **Enter** and replaces
  the kit in place. Its listing and download count are kept.
- **R**, pressed twice, retires the kit: it is unlisted and then deleted.
  Update any announcement you have already posted.
- The wizard only replaces or retires a kit it published. A file of the
  same name from anyone else blocks publishing and is left alone.
- An area added or changed in this session is not offered until it is
  saved. A running BBS serves a new area after its next restart.
- If another listing in the area has the kit's filename, retire is
  refused until that listing is removed.

The kit never includes the game, the roster, addresses, passwords, keys
or league secrets. Send a joining board its number and anything private
directly.

### Invite a board privately

From the announcement preview press **I** to send one SysOp a private
invitation. Enter either of these.

| You type | Delivery |
|----------|----------|
| A local handle, such as `Bob` | Private mail to that account on this board |
| `Name@zone:net/node`, such as `Carol Jones@21:400/103` | FTN netmail through the netmail area for that zone |

The next screen shows the delivery, the sender, the subject and the whole
message, which is the board-facing announcement with a short greeting.
Nothing is sent until you press **S**. **Esc** cancels. To change the
wording, go back and edit the contact or note.

- An invitation is never posted to an echo or any public area. It is
  refused if no netmail area covers the address's zone, or if `PRIVMAIL`
  is not a local area.
- A local recipient must be an existing account that is not deleted. A
  netmail name holds 35 characters at most.
- When two netmail areas share a zone, the one on the league's own FTN
  network is used.
- Netmail leaves with your next mail run, like any other netmail.
- Sending does not change the roster or reserve a board number.
- The invitation carries no password, key or roster. Send those, and the
  board's number, separately.

V3Net boards cannot be invited from here yet. Use the exported
announcement for them.

#### From a BBS session

To edit the invitation freely before it goes, send it from inside the
BBS instead. Add the `LEAGUEINVITE` command to a SysOp menu, for example
in a menu `.CFG` file:

```json
{
    "KEYS": "I",
    "CMD": "RUN:LEAGUEINVITE",
    "ACS": "SYSOP",
    "HIDDEN": false,
    "NODE_ACTIVITY": "Inviting a Board"
}
```

The command asks for the same recipient, shows the delivery, and opens
the message editor with the invitation already written. Change what you
like, save, and answer **Yes** to send. Aborting the editor or answering
**No** sends nothing. It reads the league in `doors/bre`; give another
BRE home after the command name, as in `RUN:LEAGUEINVITE doors/bre2`.
Only a SysOp can run it, whatever the menu's ACS says. It does not name
a published setup kit; add that line yourself if you want it.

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
origin without a trailing slash. HTTP is allowed only on `localhost`,
`127.0.0.1` or `::1`.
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
