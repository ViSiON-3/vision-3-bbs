# Door Programs

Doors are external programs launched from the BBS: games, utilities, anything that talks to a terminal. When a caller picks one, ViSiON/3 writes a dropfile that tells the program who is calling, hands the caller's terminal to it, and takes the session back when the program exits. Doors are how a board gets Legend of the Red Dragon, TradeWars and the rest of the classics, along with modern games written for today's systems.

This page explains every door setting and how doors behave while they run. **Setting up your first door?** Start with [Setting Up Doors](how-to-guides/doors.md), which walks through a DOS door, a native door, a Synchronet JS door and a VPL script step by step. The hand-edited `configs/doors.json` file, the dropfile formats, placeholders and environment variables are in the [Technical Reference](#technical-reference) at the bottom.

## InterBBS leagues

In `./config`, choose **7 Door Programs → 3 InterBBS League Setup**.
The first screen lists all supported games. Select a league game to
see which files to prepare and where to put them. Supply the game files
yourself. Choose **Install** in this wizard to register the door without
adding it to Door Programs first. Saving files alone skips registration.
For The Pit and Solar Realms Elite, only the host needs the game files.
Joining boards use the host’s invitation instead of a V3Net subscription.

Press **G** or **W** for [Global War](#global-war), **S** for [Solar Realms Elite](#solar-realms-elite), **E** for [Falcon’s Eye](#falcons-eye-106), **P** for [The Pit shared sessions](#the-pit-shared-sessions),
**R**, **U** or **O** for [Iron Ox](#iron-ox-310), **B** for [Barren Realms Elite](v3net/bre.md) or **L** for
[LORD with Inter-LORD](v3net/interlord.md). Use a separate working
directory for each game. BRE and Inter-LORD can share a V3Net
subscription or binkd domain. On V3Net, **C** creates a roster on the local hub and **J** joins
it on each board. **F** uses the FTN network and coordinator files already
on disk. FTN roles come from the game's roster.

For Falcon’s Eye, BRE, Iron Ox and Inter-LORD, choose **D** and enter the game directory to inspect its lock,
daily marker, last inbound pass, last cycle result and pending files.
The list includes older spool directories, Inter-LORD exports awaiting
netmail and matching FTN packets still in secure inbound. Inbound names
identify candidates. The cycle validates the sender inside Inter-LORD
archives before staging them. An inbound pass means
the DOS command ran with files waiting. Verify individual game results
inside the game. A transport receipt alone only confirms staging.

### Global War

Use this for a **fresh league** of trusted ViSiON/3 boards running Global War
3.0 beta 6. Every member needs the adapter. A stock GWIBBS mailer cannot
read the additional V3InterBBS envelope.

1. Build `v3interbbs` in the BBS root and install DOSBox-X on Unix or DOSEMU2 on Linux. Put
   the unpacked uppercase game files, your configured `WAR.CFG`, matching
   `GWIBBS.EXE` and DOS PKZIP and PKUNZIP 2.04g in
   `doors/globalwar/source/`. Keep registration details private.
2. On the coordinator, create a private random secret with
   `(umask 077 && openssl rand -hex 32 > doors/globalwar/league.secret)`
   **once**. Give each member the same file privately. Keep the game
   directory and backups private. Use a different secret for each league.
3. Select **G** for DOSBox-X or **W** for Linux DOSEMU2. The latter uses
   the BBS DOSEMU2 binary path (default `/usr/libexec/dosemu2/dosemu2.bin`).
   The wizard installs lowercase DOS filenames. The launcher selects the
   CPU interpreter for this game to avoid Turbo Pascal runtime error 200.
   Keep the original files in `source/` uppercase for both choices.
   On V3Net, use **C** on the hub, pick the league and season,
   include the subscribers and save. Use **J** on every board including the
   coordinator. For FTN choose **F**, the binkd domain, league and season.
   All boards enter the same ordered list, for example
   `1:100/1,1:100/2,1:100/3`. Board 1 coordinates. Configure authenticated
   links between each member and board 1 and a separate secure inbound.
4. Use the home directory containing `source/`. **A** installs a fresh
   `game/`, a GWAR door and a one-minute exchange event. Restart each BBS.
   The wizard assigns virtual DOS addresses by board number. Keep the
   roster order fixed. Use handles of 1–30 ASCII letters, digits, spaces,
   underscores or hyphens.

Choose **D** for queue counts and the last cycle result. **Awaiting
transport** counts outgoing packets already moved to transport queues
but still waiting for V3Net or binkd delivery. The exchange uses a shared
45-second budget so the event has time to release the game lock.
A network outage can defer sends while staged packets still import. Run
`../../v3interbbs globalwar cycle` from the game home for a manual pass.
Busy doors defer the event. Allow several passes for a round trip.
GWIBBS handles game snapshots and board 1 assigns new game numbers.
V3InterBBS sends message additions separately, even outside a turn.
Reading or deleting mail stays local. Members share the league secret,
so treat every member as trusted with league data.

Back up the entire home together. Preserve `spool/done`, `pending.json`
and `before.json` when present. After a crash verify the door and DOSBox-X
have exited before removing a stale `globalwar.lock` directory and running
the cycle again. Failed imports remain in `spool/in`. The limit is 47 KiB
per encrypted packet. This mode excludes HUBINIT, arbitrary attachments
and direct exchanges with legacy nodes.

### Falcon's Eye 1.06

Install `v3interbbs` in the BBS root and DOSBox Staging as `dosbox` on
Unix. Select **E** in InterBBS League Setup before choosing the transport.

- **V3Net** — On the subscribed hub, press **C**, choose the league number
  and season, select active members with Space and save with **S**. The
  coordinator is board 1. The hub stores `falconseye.json` and uses a
  separate queue from BRE. On every board including the coordinator,
  select that subscription and press **J**.
- **FTN/binkd** — Press **F**, choose the configured domain and enter the
  league number. Supply the coordinator's `FENODES.DAT` on every board.
  The local address identifies the board. Board 1 hosts. Use a unique FE
  league number per secure inbound, configure direct links or the league's
  `ROUTE.CFG`, and keep secure inbound, BSO and game files on one volume.
  Only join trusted leagues. Game packets can reset the league.

Copy the unpacked `FE.EXE`, `FE.OVR` and `GAME/` into
`doors/fe/drive/N/` where N is the assigned decimal board number. Review
the directory and press **A** to initialize a fresh local game, register
the door and schedule `fe_exchange`. Restart the BBS. **S** on the board
preview writes configuration only. Back up existing games separately.

The event polls every minute. Keep clocks synchronized. Boards start
four seconds apart in board-number order, rotating groups of eight each
minute. Slots start at second 2 of the minute. A busy door or late
scheduler skips that invocation. Make sure the scheduler has capacity
before the assigned slot. The adapter starts PLANETARY or OUTBOUND
ten seconds after the assigned start. If preparation overruns that
second, the cycle reports a missed export and retains pending work for
the next eligible invocation. The first idle cycle each local day
runs PLANETARY. Player sessions trigger recon and export. Use
`../../v3interbbs fe status` from `doors/fe` to check progress.
`fe sync` transfers files only.

FE can discard distinct packets sharing the first 12 bytes. The cycle
archives inbound bytes under `fe-packets/` before import. Monitor disk
space and keep this private archive for the season. On a header collision,
the cycle stops before import. Preserve the archive and IN, compare the
reported files, and coordinate regeneration with the sender before
moving the conflicting packet out of IN. Delaying delivery cannot change
a header that FE already generated. Never edit packet bytes.

### Iron Ox 3.10

Each board chooses its own engine. A native colony and a DOS colony
can exchange packets in the same league. Put `v3interbbs` in the BBS
root and start with a fresh directory on each Unix board. Choose one
of these keys in InterBBS League Setup before creating or joining.

* **R — Native Rust.** Build [RealDeuce/IronOx](https://github.com/RealDeuce/IronOx)
  following its README. Copy the release executable to
  `doors/ironox/ironox` and the upstream `data/` directory to
  `doors/ironox/data/`. The wizard prepares `doors/ironox/colony/`.
  The door uses the BBS byte stream and a temporary `DOOR.SYS`.
* **U — DOSEMU2 on Linux x86-64.** Use the BBS DOSEMU2 executable setting
  or the default `/usr/libexec/dosemu2/dosemu2.bin`. The adapter creates
  a private C drive configuration and uses virtual COM1 for callers.
* **O — DOSBox-X.** Install `dosbox-x` on PATH. Existing installations
  without an engine setting continue using DOSBox-X.

Both DOS choices require the original 3.10 files under
`doors/ironox/drive/OX` with uppercase names, including `IRONOX.EXE`,
`IRONOX.SAM` and `TEXT.OVR`. Use only trusted peers. The game accepts
remote resets. Keep its private `MAIL` directory separate from your mailer.
The wizard does not migrate existing saves between engines.

* **V3Net** — On the subscribed hub, select **C**, choose league and
  season, include subscribers with Space, then Enter and **S**. On each
  board including the hub select its engine, then **J**. Board 1 coordinates.
  The wizard generates matching colony names and internal addresses.
  Keep the roster fixed for the season. Each archive must fit 47 KiB.
* **FTN/binkd** — Use **F**, select the network, enter the league number
  and supply the same coordinator-issued `OXNODES.DAT` on each board.
  For a new league the coordinator prepares seven lines per colony
  (number, name, FTN address, UUCP address, town, state, country).
  Use `NONE` for an unused UUCP address. Assign 1 to the coordinator. The local
  address selects the role. Configure authenticated direct links to every
  peer, separate secure inbound and BSO outbound, and run binkd. Keep
  spool, game and secure inbound on the same filesystem. Use a unique
  league number on a shared inbound.

Confirm the directory and press **A**. The wizard backs up registration
files, adds the door and schedules a minute event. Board 1 initializes
a new league with zero protection turns in a temporary copy. Members
wait for its reset. Restart the boards and allow several cycles before
playing. Only one caller or cycle runs per installation. Busy cycles defer.

From `doors/ironox`, run `../../v3interbbs ironox status` for diagnostics.
`sync` moves archives only. `cycle` runs daily MAINT at the first idle
poll and PLANETARY for the daily roster, inbound files and queued actions.
If the initial exchange fails, maintenance waits for the next successful poll.
For FTN, invalid or oversized incoming archives stay in secure inbound.
The poll logs and skips them. Inspect and move them out of secure inbound
to stop repeated warnings. Invalid outbound archives stop exchange.
New players may need the next daily roster before remote mail works.
Keep the hexadecimal packet sequence intact, including the transition
from `.009` to `.00A`. Check the game log (`colony/OX0.LOG` for Rust,
`drive/OX/ox0.log` for DOSEMU2 or `drive/OX/OX0.LOG` for DOSBox-X)
for maintenance exit code 10 and verify results
in the game. After an interruption check for a running DOS session and
back up the game before investigating stale locks or pending deliveries.

### Solar Realms Elite

Three boards can take turns in one Solar Realms Elite 0.994b galaxy.
The host runs the game. Guests need only the ViSiON/3 helper and their
own private invitation. The helper uses a direct TLS connection, so you
don't need an FTN or V3Net subscription.

1. Put `v3interbbs` in each BBS root. On the host, unpack the game and
   its data under `doors/sre/game`. Use a dedicated directory. Back up an
   existing galaxy before copying it, and never run a second writer.
2. Choose an engine and prepare a reset galaxy before running the wizard.
   Keep the original uppercase DOS filenames, including `DATA/SYSTEM.II`,
   `DATA/GALAXY.II` and `DATA/EMPIRE.II`. Create `NEWS` and `BACKUP`
   if missing. **Reset erases a galaxy. Only reset a fresh installation.**
   - **N** selects the [native C++ reconstruction](https://github.com/joeshaw/sre-reconstructed).
     Build it separately and copy the executable to `doors/sre/sre-native`.
     From the game directory, run `../sre-native reset` for a new game.
   - **H** selects DOSBox-X. Put `dosbox-x` on the host's PATH and
     `SRE.EXE` in the game directory. For a new game, mount that directory
     as C:, set the DOS guest date to today **minus 44 years**, and run
     `SRE RESET`. Leave COM1 available for direct serial I/O.
   - Both adapters use that shifted year because of the game's calendar.
     This supports host dates through December 11, 2043. Keep the same
     calendar when importing saves. Test engine changes on an offline copy.
     Check the galaxy start time during reset. Players can join and read
     mail before the first turn becomes available.
3. In **7 → 3 → S**, select **N** or **H**. Enter a host IP and TCP port
   reachable by all three boards. The default `127.0.0.1:35791` works
   only on one machine. Allow guest boards through the firewall.
4. From `doors/sre`, run `../../v3interbbs sre host` continuously.
   Keep `host.json` and `play.json` private. Securely send `invite2.json`
   to one guest and `invite3.json` to the other. On each guest select
   **7 → 3 → S → J** and enter its invitation path. Keep board assignments
   stable. SRE identifies players by board number and BBS user ID.
5. Restart each BBS and select **Solar Realms Elite** in Doors.
   Only one caller can enter at a time. After a dropped connection the
   same caller can reopen the door within 90 seconds, subject to their
   original time limit. After expiry the process ends and unsaved progress
   may be lost.

The host checks at startup and every minute for daily maintenance.
It waits for an idle galaxy, runs `SRE MAINTENANCE` and records the
successful local date in `maintenance.date`. Failures go to the host log
and retry on the next idle check. No separate BBS event is needed.
For connection or invitation errors, check `doors/sre/sre-play.log` on the calling board.
If a crash leaves `sre.lock` or `game/INUSE.SR`, stop the host, confirm
no game or maintenance process remains and back up the galaxy before
clearing stale locks.

### The Pit shared sessions

Press **P** under **7 Door Programs → 3 InterBBS League Setup**.
One host runs the game for up to three simultaneous callers from three
boards. The host can run RealDeuce's native The PIT 4.21 on Linux or
macOS, or use DOSBox-X for the DOS game. Joining boards use the same
client with either host. Chat and combat need a live connection.
There are no exchange events, V3Net subscriptions or binkd files.

#### Host a game

Put `v3interbbs` in the BBS root on every board. Use a local filesystem
supporting file locks on the host. Back up the game and stop all callers
before using CONTROL. Choose one of these host options.

**N — Native The PIT 4.21** (Linux or macOS)

1. Install [RealDeuce's 4.21 release](https://github.com/RealDeuce/ThePIT/releases/tag/v4.21)
   in `doors/pit/native`. Extract the matching macOS archive or follow the
   [upstream Linux build instructions](https://github.com/RealDeuce/ThePIT/tree/v4.21#freebsd-and-linux)
   and set the CMake install prefix to this directory. The BBS account
   needs permission to run `native/pit` and create temporary caller
   directories in the game directory. `native` can be a symlink to a
   writable installation.
2. From that directory run `./control`. Enable multiline play and set
   the node count to three. Activate nodes 1, 2 and 3 and assign
   `DEFAULT.CFG` to each. Under **Door File Settings** choose
   `DOOR.SYS` and use `%P` for the drop directory. The stock blank
   directory also works. Save and exit CONTROL.
3. Choose **P → N**. The wizard checks the executable, node table and
   drop settings without editing them. For the node table, CONFIG
   directory and configuration files, it uses the exact spelling first
   and otherwise requires a single case-insensitive match.
   Each caller gets a separate
   native process with a private drop directory and an inherited socket.
   The three processes share the installed game data.

**H — DOSBox-X**

Put `dosbox-x` on the service account's PATH. Install the DOS game in
`doors/pit/drive/PIT4` with `PIT.EXE` and `PITNODE.LST`. In CONTROL enable
multiline, three active nodes, Network/Share and generic `DOOR.SYS` in
`C:\` for all three nodes. Use COM1 at 38400. Choose **P → H**. Each
caller gets a private C drive and shares the same D drive. Existing host
configurations continue to use DOSBox-X.

**Start either host**

1. Enter the host's reachable listen address and TCP
   port. The wizard checks that it can bind the address before saving.
   The default `127.0.0.1:35790` works only on the same machine.
   For remote boards use a private network address reachable from all
   three boards and restrict access to those boards.
2. From the BBS root start the host in a separate terminal or under a
   service manager. Keep it running while players are connected.

   ```sh
   cd doors/pit
   ../../v3interbbs pit host
   ```

3. Keep `host.json` and the local `play.json` private. Deliver
   `invite2.json` and `invite3.json` separately over a private channel,
   one file per trusted SysOp. Each file contains the host certificate
   and a secret that authorizes the board to identify its callers.
   Reusing a file on two boards can give players access to each other's
   characters.

#### Join and play

Choose **P → J** and enter the invitation filename, absolute or relative
to the BBS root. Joining requires only the native client. The wizard
validates the file locally and saves it as `doors/pit/play.json`.
The registered command is `v3interbbs pit play`. The first door launch
tests connectivity over TLS 1.3.

Both options back up the door list to `doors/pit/doors.before.json` and
register `PIT`. Restart each board. Open **Doors → Games → The Pit**
in the generated picker. For custom menus, add a shortcut to `PIT`.
Wait for the graphics prompt before typing. Native callers can start together.
DOSBox-X starts one caller at a time until the multiline menu appears,
with a two-minute limit per startup. At the
main menu press **!** to chat or challenge another player. Characters use
the board number and numeric BBS user ID, independent of the game node.
Callers can edit their displayed alias.

#### Recover a connection

After a drop, sign in on the same board as the same user and reopen the
door within 90 seconds. The host keeps the original process and replays
up to 64 KiB of recent output. The game clock keeps running. An active
connection cannot be taken over. An expired session or host restart loses
the live process and can leave a battle file in the game’s `BATTLE` directory. The adapter
leaves game-owned files untouched. Check the game before resuming a
disrupted match. Normal exits through **Q** from chat and **X** from the
main menu let the game save.

Stop the host with Ctrl+C after all callers leave. If a crash leaves
`doors/pit/pit.lock`, confirm the host and its game processes have
stopped before removing that empty directory. Never run two hosts or
synchronize live game directories between machines.

### Running V3InterBBS manually

Build with `go build -o v3interbbs ./cmd/v3interbbs`. Run the helper from
the game's working directory, using its absolute executable path.

| Action | BRE | Inter-LORD |
| --- | --- | --- |
| Read local status | `v3interbbs bre status` | `v3interbbs interlord status` |
| Exchange only | `v3interbbs bre sync` | `v3interbbs interlord sync` |
| Exchange and run due DOS work | `v3interbbs bre cycle` | `v3interbbs interlord cycle` |
| Native BBS door | `v3interbbs bre play` | `v3interbbs interlord play` |

An occupied lock defers a scheduled cycle. After a crash check that the
launcher and DOSBox have both exited before investigating a stale lock.
Existing `v3bre` commands, registration and data paths still work.
Keep just one scheduled exchange per installation.

Doors that live on another machine are set up differently: see [Door Servers](doors/door-servers.md) for connecting out to a shared door server over RLogin or Telnet.

## Door Types

ViSiON/3 runs seven kinds of door. The **Type** field in the config editor picks one, and decides which other fields the editor shows.

| Type (config editor) | What it runs | How it is stored in `doors.json` | Walkthrough |
| --- | --- | --- | --- |
| Native | A program built for the machine the BBS runs on: a Linux or macOS binary, a Windows program on a Windows BBS, or a shell script | `type` blank, `is_dos` false | [Set up a native door](how-to-guides/door-native.md) |
| DOS | A 16-bit DOS program under dosemu2 (Linux x86 only) | `type` blank, `"is_dos": true` | [Set up a DOS door](how-to-guides/door-dos.md) |
| Synchronet JS | A Synchronet BBS JavaScript door game, run by the built-in JS engine | `"type": "synchronet_js"` | [Set up a Synchronet JS door](how-to-guides/door-synchronet-js.md) |
| VPL Script | A ViSiON/3 script with access to the BBS itself | `"type": "v3_script"` | [Set up a VPL script door](how-to-guides/door-vpl.md) |
| Menu Command | A built-in report | `"type": "menu_command"` | [Stats category example](doors/generated-menu.md#a-stats-category-with-built-in-reports) |
| RLogin | An outbound connection to a door server that speaks RLogin | `"type": "rlogin"` | [Set up a door server connection](how-to-guides/door-rlogin.md) |
| Telnet | An outbound connection to a door server, or another BBS, that answers Telnet | `"type": "telnet"` | [Door Servers — Telnet](doors/door-servers.md#telnet) |

## Configuration

Use the [Configuration Editor](configuration/configuration.md#configuration-editor-tui) (`./config`, section **7 — Door Programs → 1 — Doors**) to add, edit, and remove door definitions interactively. Press **I** to insert a record, fill in the fields, press **Esc** to leave the record, then **Q** and **Y** to save. The editor writes `configs/doors.json`; the running board notices the change within a couple of seconds, so no restart is needed.

**Door Programs → 2 — Door Categories** groups doors for the [generated door menu](doors/generated-menu.md). Doors without a category still work; they are listed under **Other**.

### Required Fields by Door Type

| Type | Minimum fields to set |
| --- | --- |
| Native external door | `Code`, `Name`, `Type=Native`, `Commands`, `Dropfile Type` if the door reads one (see [Supported Dropfile Types](#supported-dropfile-types)) |
| DOS door (dosemu2) | `Code`, `Name`, `Type=DOS`, `Commands`, `Dropfile Type` (usually `DOOR.SYS`), `Drive C Path`, optional `FOSSIL Driver` |
| Synchronet JS door | `Code`, `Name`, `Type=Synchronet JS`, `Script`, `Working Dir`, `Exec Dir`, `Library Paths` |
| VPL script door | `Code`, `Name`, `Type=VPL Script`, `Script`, `Working Dir` |
| Menu Command | `Code`, `Name`, `Type=Menu Command`, `Command` |
| RLogin door server | `Code`, `Name`, `Type=RLogin`, `Host`, usually `Terminal Type` (see [Door Servers](doors/door-servers.md)) |
| Telnet door server | `Code`, `Name`, `Type=Telnet`, `Host` (see [Door Servers — Telnet](doors/door-servers.md#telnet)) |

**Code** is the name you use in menus (`DOOR:CODE`). It is stored in upper case and may use A-Z, 0-9, `_` and `-`, up to 16 characters. **Name** is what callers see and can be anything.

### Menu command doors

Choose **Menu Command** in `./config` to put a report in the door picker.
For example, create category `STATS` named **Stats**, then add this record
to `configs/doors.json` for a [Stats category](doors/generated-menu.md#a-stats-category-with-built-in-reports).

```json
{"code": "TOPPOSTERS", "name": "Top Ten Posters", "category": "STATS",
 "type": "menu_command", "command": "RUN:TOPTEN posts"}
```

The **Command** field accepts one of the following.

- `RUN:TOPTEN` with an optional list name (`posts`, `calls`, `uploads`,
  `downloads`, `uploaded` or `downloaded`). The default is `posts`.
- `RUN:TERMINFO` with no arguments.
- `RUN:DOORMENU` followed by `@MOSTPLAYED`, `@RECENT`, `@MYRECENT` or
  `@LONGEST`, optionally followed by a limit from 1 to 100.

Other commands, including `GOTO:`, logoff and unrestricted picker calls,
are rejected. Run `./vision3 --doctor` to check the command and its arguments.
The BBS checks the door's access rules and runs the report in the caller's
session. It skips program settings, dropfiles, single-instance locks, I/O
modes and cleanup. Opening a report never records a play.

### Supported Dropfile Types

A dropfile is a small text file the BBS writes just before the door starts. It tells the door who is connected, how much time they have, and which node they are on. Pick the format your door's documentation asks for in the **Dropfile Type** field (`dropfile_type` in JSON).

| Dropfile Type | Origin | Lines | Filename written | Typically used by |
| --- | --- | --- | --- | --- |
| `DOOR.SYS` | PCBoard / GAP | 52 | `DOOR.SYS` | Most DOS door games (LORD, TradeWars, Usurper), many modern doors |
| `DOOR32.SYS` | Mystic / Synchronet | 11 | `DOOR32.SYS` | 32-bit and modern doors, Synchronet-style doors |
| `DORINFO1.DEF` | RBBS-PC / QuickBBS | 13 | `DORINFO1.DEF` | Older RBBS, QuickBBS, and RemoteAccess doors |
| `CHAIN.TXT` | WWIV | 30 | `CHAIN.TXT` | WWIV chain programs |
| `DOORDROP.INI` | Synchronet (v1.0) | named keys | `DOORDROP.INI` | Doors written for the named-value format. See [DOORDROP.INI](#doordropini) |
| `(none)` | — | — | nothing | Doors that only need environment variables or command-line placeholders |

All five formats carry the same core session data: node number, the caller's handle and real name, their access level and user record number, the time they have left and the board's name. Fields the BBS does not track, such as phone numbers and passwords, are filled with safe placeholders, so doors that key their save data on the user record number, real name, or handle work as expected. Users with no time limit, and CoSysOps and above, are reported as having 540 minutes left. The exact contents of each format are in [Dropfile Formats](#dropfile-formats).

**How each door type handles dropfiles:**

- **Native doors** (Linux, macOS, Windows) write only the selected format. With `(none)` no file is written and `{DROPFILE}` expands to an empty string. The file is deleted when the door exits.
- **DOS doors** always write every format to the per-node directory (`C:\NODES\TEMPn\`). `Dropfile Type` decides which file the `{DROPFILE}` and `{DOSDROPFILE}` placeholders point at; it defaults to `DOOR.SYS`. Selecting `DOORDROP.INI` also sets `DOORDROP_INI` inside DOS. `Dropfile Location` and `Dropfile Case` do not apply to DOS doors and the editor does not show them.
- **Synchronet JS and VPL script doors** do not use dropfiles. The script runtime gets the session data directly. See [Synchronet JS Doors](doors/synchronet-js-doors.md).
- **RLogin and Telnet doors** do not use dropfiles. There is no local process to read one; over RLogin the user is identified to the door server through the handshake instead, and over Telnet by whatever **Send On Connect** types for them. See [Door Servers](doors/door-servers.md).

**DOORDROP.INI** is the named-value format [specified by Synchronet](https://github.com/SynchronetBBS/sbbs/blob/master/docs/doordrop_ini.md). Instead of giving a value its meaning by line number, it writes `KEY=value` lines under INI sections, so a door reads only the keys it needs. It also carries things the positional formats cannot, such as the caller's IP address, terminal size and encoding, and the BBS's idle timeout. The door finds the file through the `DOORDROP_INI` environment variable or the `{DROPFILE}` placeholder. Every key ViSiON/3 writes is listed under [DOORDROP.INI](#doordropini) in the Technical Reference.

**Personal details.** Some doors are closed source, or send what they read to other systems. Set **Hide Personal** (`dropfile_hide_personal`) on such a door to leave the user's real name, location and IP address out of its `DOORDROP.INI`. The other dropfile formats are not affected.

**Filename case.** Native doors on case-sensitive filesystems sometimes look for `door32.sys` rather than `DOOR32.SYS`. Set **Dropfile Case** (`dropfile_case`) to `lower` for those doors. The default, `upper`, writes the conventional uppercase name.

**Where the file goes.** See [Dropfile Location](#dropfile-location) below. The short version: `startup` (the default) writes into the door's working directory, or into a per-node temporary directory if the door has none; `node` always writes into a fresh per-node temporary directory so several nodes can run the same door at once.

### Door Command Line

The **Commands** field (`commands` in JSON) is the command line the BBS runs when a user opens the door. It is entered differently depending on the door type:

| Door type | How to enter Commands in the config editor | Stored in JSON as |
| --- | --- | --- |
| Native | Executable followed by its arguments, separated by spaces: `/opt/doors/tw2002/tw2002 -n {NODE} -d {DROPFILE}` | `["/opt/doors/tw2002/tw2002", "-n", "{NODE}", "-d", "{DROPFILE}"]` |
| Native, an argument containing spaces | Separate the arguments with commas instead: `/opt/doors/game/game -title, My Game` | `["/opt/doors/game/game", "-title", "My Game"]` |
| DOS | Comma-separated DOS batch lines: `START.BAT {NODE}, EXIT` | `["START.BAT {NODE}", "EXIT"]` |
| Synchronet JS / VPL | Not used. Set **Script** and **Script Args** instead | `script`, `args` |
| RLogin | Not used. Set **Host** and the handshake fields instead | `host`, `terminal_type` |
| Telnet | Not used. Set **Host** and, if the server wants a login, **Send On Connect** | `host`, `send_on_connect` |

For native doors the first word is the executable and the rest are its arguments. When the text after the executable contains a comma, it is split on commas and each entry becomes exactly one argument, so an argument may contain spaces; otherwise it is split on whitespace, as a shell would. A flag and its value are two arguments (`-n {NODE}`) unless the door wants them joined (`-n{NODE}`). A single argument that contains spaces is shown with a trailing comma so it reads back the same way. **Cleanup Command** follows the same rule. Set **Use Shell** to `Yes` for a `.sh` / `.bat` script or a program that must start through the shell; the field does not interpret pipes, redirects or globs.

For DOS doors each entry becomes a line in the generated `EXTERNAL.BAT`, run after the FOSSIL driver loads, the screen clears, and the BBS changes into **Working Dir**. A line that starts a `.BAT` file is prefixed with `CALL` so control returns to the BBS afterwards.

Placeholders such as `{NODE}`, `{DROPFILE}` and `{NODEDIR}` are replaced when the door starts, in **Commands**, **Cleanup Command** arguments and **Env Vars**, and in the handshake and login fields of RLogin and Telnet doors. The full list is under [Placeholders](#placeholders) in the Technical Reference.

#### Menu commands

The menu commands that launch doors take no flags of their own. `DOOR:CODE` runs the door with that code, and `LISTDOORS`, `OPENDOOR`, and `DOORINFO` ignore anything after the command name. Anything the door needs on its command line goes in **Commands**. See [Menu Integration](#menu-integration).

## Dropfile Location

By default (**Dropfile Location** `startup`, or `dropfile_location` blank), the dropfile is written to the door's **Working Dir**. A door with no working directory is treated as if it had `node`, so nodes running it at once never share a dropfile. Set `node` to write it to a fresh per-node temporary directory (named like `vision3_node1_XXXXXX` under the system temp directory) instead. The directory is removed when the door exits. This is useful for multi-instance doors where multiple nodes may run simultaneously and need isolated dropfiles. A `DOORDROP.INI` door that is not **Single Instance** always uses a per-node directory, whatever this setting says.

For DOS doors the setting does not exist: every dropfile format is always written to the per-node directory inside `drive_c` (at `C:\NODES\TEMPn\`, which is `doors/drive_c/nodes/tempn/` on the host). The config editor does not show **Dropfile Location** for a DOS door, and `DOORINFO` shows a DOS door's dropfile type with no location. Point the door game at that directory using the `{DOSNODEDIR}` or `{DOSDROPFILE}` placeholder on its command line, or in the game's own configuration. A `dropfile_location` left in an older DOS door's record is ignored.

## Access Control

A door has two rules of its own, and a caller must pass both to list it, see its details or run it:

- **Min Access Level** (`min_access_level`): the lowest access level allowed. `0` (default) is no restriction.
- **ACS** (`acs`): an [Access Control String](reference/acs.md), such as `fG` (flag G) or `s20&Y18:00/23:59` (level 20 and up, in the evening). Blank (default), or only spaces, adds no restriction.

They combine with AND. A blank or `*` ACS never lifts the minimum level, and neither rule has a sysop exception: a sysop the rules exclude is excluded like anyone else (use `SYSOP` in the ACS to let sysops in).

A door's ACS follows the same rule as every other ACS string: one with any problem `vision3 doctor` reports denies the door to everyone, sysops included. That covers a string that can't be read as a whole (`S20&`, `(S20`), an unknown or bad term (`Q`, `H25`) and a character the parser doesn't allow (`S@20`), so `!Q` passes no one. The config editor refuses such a string in the door's **ACS** field and says which column is wrong, and `vision3 doctor` and the startup check report it as a failure; see [Problems and missing context](reference/acs.md#problems-and-missing-context).

A caller who fails either rule sees "access denied", and the door's details are not shown. `DOORINFO` never shows the ACS itself, even to a caller who passes it, since it can name flags or a time window. Doors a caller fails are left out of `LISTDOORS` and the [generated door menu](doors/generated-menu.md). The rules are checked again when the door is launched, before any dropfile is written or anything is started, so a door listed a moment earlier is refused if a flag was taken away or an ACS time window closed in between.

They apply on every way into a door: a `DOOR:CODE` menu command or login step, the generated door menu, `OPENDOOR`, `DOORINFO`, `LISTDOORS`, and a `!CODE` [string script](advanced/string-editor.md). The menu command that launches the door can carry an ACS of its own as well; see [Menus & ACS](menus/menu-system.md). A door category's **Min Access Level** and **ACS** are different: they only decide what the generated menu shows, not who may run the door.

## Single Instance Locking

Set **Single Instance** (`single_instance`) to `Yes` for doors that should not run concurrently on multiple nodes (e.g., single-player games with shared save files). When a second node tries to launch the same door, they will see a "door is in use" error message. The lock is freed the moment the door ends, including when the BBS ends it because the caller hung up.

## Cleanup Command

**Cleanup Command** (`cleanup_command` and `cleanup_args`) names an optional program to run after the door exits. This is useful for:

- Removing temporary files or lock files left by the door
- Processing score files or game results
- Resetting door state between sessions

In the config editor it is entered like **Commands**: the program, then its arguments separated by spaces, or by commas when an argument contains spaces. Placeholders are replaced in the arguments; the program path itself is used as written. Cleanup failures are logged but do not affect the user's session.

## Use Shell

Set **Use Shell** (`use_shell`) to `Yes` to start the door through a shell (`/bin/sh` on Linux and macOS, `cmd` on Windows). The command and its arguments are passed through unchanged, so pipes, redirects and globs in the command line are not interpreted; put those in a wrapper script. Required for launching shell scripts (`.sh`, `.bat`, `.cmd` files) directly.

## I/O Modes

Native doors only. **I/O Mode** (`io_mode`) picks how the door's input and output are wired to the caller.

### STDIO (default)

Standard I/O redirection: the door's stdin/stdout/stderr are connected directly to the user's session. When **Raw Terminal** (`requires_raw_terminal`) is `Yes`, a PTY (pseudo-terminal) is allocated for full raw terminal passthrough, which is what most interactive, full-screen doors want.

### SOCKET

Creates a Unix socketpair and passes one end to the door process as file descriptor 3. The environment variable `DOOR_SOCKET_FD=3` is set automatically. The BBS bridges the other end bidirectionally to the user's session. Use this for doors that expect a raw socket handle rather than STDIO. Socket mode is not available on Windows.

## Menu Integration

Doors are launched via menu commands:

- `DOOR:CODE` — Launch a specific door by its internal code
- `DOORMENU` — Show the [generated door menu](doors/generated-menu.md) built from `doors.json`, with categories, paging and lightbar or numbered input; `RUN:DOORMENU CODE` opens one category directly
- `LISTDOORS` — Display the list of available doors
- `OPENDOOR` — Prompt the user to enter a door code (supports `?` to list)
- `DOORINFO` — Show configuration details for a specific door

The stock main menu opens the [generated door menu](doors/generated-menu.md) with **D**. It lists visible doors from `doors.json`. For hand-drawn art and individual `DOOR:CODE` keys, bind **D** to `GOTO:DOORSM`. See [Menus & ACS](menus/menu-system.md) for the menu editor and [Menu Commands Reference](reference/menu-commands.md) for the commands.

## Running Synchronet JavaScript Doors

ViSiON/3 can run Synchronet BBS JavaScript door games natively using a built-in JS engine. The required JS libraries and LORD/LORD II example doors are included in the bundle under `doors/sbbs/`. Set **Type** to `Synchronet JS` (`"type": "synchronet_js"`) in the door configuration.

See [Synchronet JS Doors](doors/synchronet-js-doors.md) for full setup instructions.

## Running DOS Doors

DOS doors are supported on Linux x86/x86-64 via dosemu2. ViSiON/3 uses dosemu2's terminal translator (`$_term_color`, `$_term_esc_char`) to convert DOS INT 10h screen output to ANSI escape sequences, which are bridged to the user's SSH session via a PTY.

### How It Works

1. ViSiON/3 generates a per-node `dosemurc` config that maps `drive_c_path` as the DOS C: drive
2. An `EXTERNAL.BAT` batch file is generated containing: FOSSIL driver loading (if configured), `cls` (plus a screen clear echoed to COM1 in serial mode), `cd` to working directory (if set), and the user's `commands`
3. dosemu2 boots DOS, executes EXTERNAL.BAT, and exits via `exitemu`
4. The PTY output bridge suppresses DOS boot text: in terminal mode it waits for the `cls` clear screen sequence (`ESC[2J`), and in serial mode for the same screen clear echoed to COM1 (see [Boot Text Suppression](#boot-text-suppression))
5. After the door exits, the BBS session resumes

The generated files are described under [Generated dosemu2 Configuration](#generated-dosemu2-configuration) in the Technical Reference.

### FOSSIL Driver

Most DOS BBS door games communicate via COM1 serial I/O using the FOSSIL (Fido/Opus/SEAdog Standard Interface Layer, INT 14h) interface. Configure the **FOSSIL Driver** field (`fossil_driver`) to load a FOSSIL driver (such as X00.EXE) before the door runs:

```json
"fossil_driver": "C:\\UTILS\\X00.EXE eliminate"
```

The FOSSIL driver is loaded in EXTERNAL.BAT before `cls` and the door commands. The `eliminate` parameter tells X00.EXE to remove any previous instance before installing.

dosemu2's `$_com1 = "virtual"` maps COM1 to the controlling PTY, enabling FOSSIL-based door games to communicate with the SSH session. ViSiON/3 adds it to the per-node `dosemurc`, along with `$_video = "none"`, and runs dosemu2 without `-t`, so the door's output reaches the caller only through COM1.

A door that loads its own FOSSIL driver from **Commands**, or drives the serial port itself, can leave **FOSSIL Driver** blank and set `$_com1 = "virtual"` in its own **DOSemu Config** file (`dosemu_config`) instead. That puts the door in the same serial mode. Any other `$_com1` line in the base config is dropped, and the door runs in terminal mode. This includes the `$_com1 = "virtual"` in the shared `~/.dosemu/.dosemurc`, which the installed template sets for all doors: only a door's own config file counts.

### Boot Text Suppression

dosemu2 outputs boot text (FreeDOS/comcom64 startup messages) before EXTERNAL.BAT starts. ViSiON/3 suppresses this by buffering PTY output until the door's output begins, then forwarding everything from that point on, so the user gets a clean screen when the door starts. How it finds that point depends on the mode:

- **Terminal mode** (no COM1): output is held until the `cls` command in EXTERNAL.BAT produces an `ESC[2J` clear screen sequence.
- **Serial mode** (**FOSSIL Driver** set, or a virtual COM1 in the door's `dosemu_config`): `$_video = "none"` keeps the DOS screen off the PTY, but dosemu2 still writes plain-ASCII boot text there. EXTERNAL.BAT echoes a screen clear (`ESC[2J ESC[H`) to COM1 right before the door commands, and output is held until it arrives.

If 32 KB of output builds up without the marker, the BBS gives up waiting and forwards it all, so a door whose batch file never clears the screen still appears, boot text and all. If dosemu2 exits before the marker, the held output is dropped.

### Platform Support

| Platform | DOS Door Support | Native Door Support |
| --- | --- | --- |
| Linux x86 / x86-64 | Yes (dosemu2) | Yes (STDIO/PTY/Socket) |
| Linux ARM / ARM64 | No | Yes (STDIO/PTY/Socket) |
| macOS | No | Yes (STDIO/PTY/Socket) |
| Windows 32-bit | Not yet (NTVDM planned) | Yes (STDIO only) |
| Windows 64-bit | No | Yes (STDIO only) |

A complete LORD configuration is under [doors.json](#doorsjson) in the Technical Reference, and the step-by-step install is [Set up a DOS door](how-to-guides/door-dos.md).

## Ending a Door

A door reads the caller's connection directly, so the BBS watches it on the door's behalf and ends the door, then logs the caller off, when:

- the caller sends nothing for their [idle timeout](#idle-timeout);
- the caller's [time limit](#time-limit) runs out;
- the caller [hangs up](#hang-up).

### Idle Timeout

The session **Idle Timeout** (`sessionIdleTimeoutMinutes` in `config.json`) applies inside doors as it does in the menus. When a caller sends nothing for that long, the BBS ends the door, shows the idle timeout message and logs the caller off. Every key the caller presses restarts the countdown, as does anything else their terminal sends, such as a reply to a door's terminal query. Output from the door doesn't count. CoSysOps and above are exempt here too.

Many doors have their own inactivity timer. If a door's timer is shorter, it ends the session first, as it always has. A door that reads `DOORDROP.INI` can use `IDLE_LIMIT` to match the BBS's timer or to warn the user.

### Time Limit

A caller's per-call **time limit** (`timeLimit`; see [Time Limits](users/user-management.md#time-limits)) runs out inside a door as it does in the menus: the BBS ends the door, shows the time limit message and logs the caller off. A caller with no time left isn't let into a door at all. Doors are still told the time left through their dropfile (`TIME_LEFT` and the equivalents), so a well-behaved door can wrap up first.

CoSysOps and above have no time limit in doors, whatever their account says, so a sysop is never cut off mid-game. A caller whose `timeLimit` is `0` (unlimited) is reported to doors as having 540 minutes rather than none, and VPL and Synchronet JS scripts see a steady hour, so no door mistakes an unlimited caller for one who is out of time.

### Hang-up

When a caller drops their connection inside a door, the door is ended at once, rather than left running until it notices on its own or its own timer ends it. The node and, for a **Single Instance** door, the door lock are freed straight away.

### How a door is ended

- **Native and DOS doors** are hung up on: the BBS sends `SIGHUP` to the door and any programs it started, as a modem dropping carrier would, and `SIGKILL` to anything still running 5 seconds later. On Windows the door process is killed.
- **RLogin and Telnet doors** have their connection to the door server closed, including while it is still being made.
- **Synchronet JavaScript and V3 script doors** are stopped as if the caller had disconnected.

## When a Door Fails

A native door that exits with a nonzero status, or is ended by a signal, has still run: whatever it had to say it has already shown the caller, and plenty of doors exit nonzero as a matter of course. The caller is returned to the menu and the exit is logged as a warning in `data/logs/vision3.log`. A door that is misconfigured and quits immediately is therefore only visible in the log, so check there first when a door "does nothing".

A door that cannot be started at all, such as a missing executable or a DOS door whose dosemu2 did not start, shows the caller an error followed by `Press Enter to continue...`. The BBS waits for that Enter before returning to the menu, so the key never reaches the menu and relaunches the door. A caller who idles at that prompt for their idle timeout, or hangs up, is logged off as they would be anywhere else.

Other messages a caller can see: **access denied** when they fail the door's **Min Access Level** or **ACS**, **door is in use** when a **Single Instance** door is running on another node, and **not found** when a `DOOR:CODE` command names a code that is not in `doors.json`. The wording of each is in `strings.json` (`doorAccessDenied`, `doorBusyFormat`, `doorErrorFormat`, `doorNotFoundFormat` and their neighbours).

The door setup guide has a [troubleshooting list](how-to-guides/doors.md#troubleshooting) for doors that start but misbehave.

## Technical Reference

Everything below is for hand-editing `configs/doors.json` and for door authors who need the exact file formats. The config editor writes all of it for you.

### doors.json

Door programs are stored in `configs/doors.json` as an array. The running BBS reloads the file within a couple of seconds of a change. A malformed file, or a door with an invalid or duplicate `code`, is logged and the previous set of doors stays in use until it is fixed; at startup the same mistake stops the BBS, so keep a copy before editing by hand.

> **Note:** The template `doors.json` ships with seven VPL script doors from `scripts/examples/`. The Synchronet JS runtime and the LORD and LORD II JavaScript games are included in the release bundle under `doors/sbbs/` but are not defined in the template; see [Set up a Synchronet JS door](how-to-guides/door-synchronet-js.md). DOS door games must be obtained separately from BBS archives; the LORD entry below is an example.

```json
[
  {
    "code": "LORD",
    "name": "Legend of the Red Dragon",
    "commands": [
      "START.BAT {NODE}"
    ],
    "working_directory": "C:\\DOORS\\LORD",
    "dropfile_type": "DOOR.SYS",
    "dropfile_location": "node",
    "io_mode": "",
    "requires_raw_terminal": false,
    "use_shell": false,
    "single_instance": true,
    "min_access_level": 0,
    "cleanup_command": "",
    "cleanup_args": [],
    "environment_variables": {},
    "is_dos": true,
    "drive_c_path": "doors/drive_c",
    "dos_emulator": "dosemu",
    "fossil_driver": "C:\\UTILS\\X00.EXE eliminate",
    "dosemu_config": ""
  }
]
```

This configuration:

- Sets the DOS working directory to `C:\DOORS\LORD` (auto `cd` before commands)
- Generates a `DOOR.SYS` dropfile in the per-node directory (`C:\NODES\TEMPn\`)
- Loads the X00.EXE FOSSIL driver for COM1 serial I/O
- Runs `START.BAT` with the node number
- Prevents multiple nodes from running LORD simultaneously (`single_instance`)

A native door with a cleanup step:

```json
{
  "code": "TW2002",
  "name": "TradeWars 2002",
  "working_directory": "doors/tw2002",
  "commands": ["./tw2002", "-n", "{NODE}", "-d", "{DROPFILE}"],
  "dropfile_type": "DOOR.SYS",
  "dropfile_location": "node",
  "requires_raw_terminal": true,
  "cleanup_command": "/opt/bbs/scripts/tw-cleanup.sh",
  "cleanup_args": ["{NODEDIR}", "{NODE}"]
}
```

Set `code` and `name` on every door and include the [fields required by its type](#required-fields-by-door-type). Other keys take the defaults below.

#### Common Fields

These fields apply to every door type unless the table says otherwise.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `code` | string | required | Unique internal code (used in `DOOR:CODE` menu commands). Uppercase; A-Z, 0-9, `_`, `-`; max 16 chars |
| `name` | string | required | Display name shown to users (free-form, case preserved) |
| `command` | string | required for `menu_command` | One [built-in report](#menu-command-doors) |
| `type` | string | blank | `menu_command`, `synchronet_js`, `v3_script`, `rlogin`, `telnet`, or blank for a native or DOS door (DOS is `is_dos`) |
| `working_directory` | string | blank | Native: directory to run the command in, absolute or relative to the directory the BBS was started from (normally the BBS root). DOS: DOS path to `cd` into before running commands (e.g., `C:\DOORS\LORD`). Script doors: the game's directory |
| `commands` | []string | none | Native: `[0]`=executable, `[1:]`=args. DOS: each entry is a batch command line. Ignored by script, remote and menu command doors |
| `dropfile_type` | string | blank (none) | `DOOR.SYS`, `DOOR32.SYS`, `CHAIN.TXT`, `DORINFO1.DEF`, `DOORDROP.INI`, or blank for none. See [Supported Dropfile Types](#supported-dropfile-types). Native and DOS doors |
| `dropfile_location` | string | `startup` | `startup` (working dir; per-node temp dir if there is no working dir) or `node` (per-node temp dir). Native doors only; ignored for DOS |
| `dropfile_case` | string | `upper` | `upper` (`DOOR32.SYS`) or `lower` (`door32.sys`). Native doors only |
| `dropfile_hide_personal` | bool | `false` | Leave the user's real name, location and IP address out of `DOORDROP.INI`. See [DOORDROP.INI](#doordropini) |
| `min_access_level` | int | `0` | Minimum user access level required (0 = no restriction) |
| `acs` | string | blank | ACS string the caller must also pass (blank = no further restriction). One that doesn't read cleanly denies the door to everyone. See [Access Control](#access-control) |
| `single_instance` | bool | `false` | Only allow one node to run this door at a time. Ignored for menu commands |
| `cleanup_command` | string | blank | Program to run after the door exits. Native and DOS doors |
| `cleanup_args` | []string | none | Arguments for the cleanup program (supports placeholders) |
| `environment_variables` | map | none | Additional environment variables, `{"KEY": "VALUE"}` (supports placeholders). Native doors only |

#### Native Door Fields

Used when `type` is blank and `is_dos` is `false`.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `io_mode` | string | `STDIO` | `STDIO` or `SOCKET`. See [I/O Modes](#io-modes) |
| `requires_raw_terminal` | bool | `false` | Allocate a PTY for raw terminal I/O |
| `use_shell` | bool | `false` | Wrap command in `/bin/sh -c` (Linux, macOS) or `cmd /c` (Windows) |

#### DOS Door Fields

Set `is_dos: true` to run a 16-bit DOS door game via dosemu2.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `is_dos` | bool | `false` | `true` = DOS door launched via dosemu2 |
| `drive_c_path` | string | `~/.dosemu/drive_c` | Host path mounted as DOS C: drive. Relative paths are resolved against the BBS root directory; the installer creates `doors/drive_c` |
| `dos_emulator` | string | `auto` | `auto` or `dosemu`. Only dosemu2 is supported today |
| `fossil_driver` | string | blank | DOS FOSSIL driver command to load before the door (e.g., `C:\UTILS\X00.EXE eliminate`). Setting it puts the door in serial mode |
| `dosemu_config` | string | blank | Host path to a custom `.dosemurc` used as the base config. If blank, `~/.dosemu/.dosemurc` is the base. A custom config that sets `$_com1 = "virtual"` runs the door in serial mode even with `fossil_driver` blank |

#### Script Door Fields

Used when `type` is `synchronet_js` or `v3_script`. Only `script`, `args`, `max_run_minutes`, `all_message_areas`, `data_folder` and `allowed_hosts` apply to a VPL script; see [Synchronet JS Doors](doors/synchronet-js-doors.md) and [VPL Scripting](scripting/vpl-scripting.md).

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `script` | string | required | Main JS file to execute, relative to `working_directory` |
| `args` | []string | none | Arguments passed to the script (`argv` in Synchronet JS, `v3.args` in VPL). Placeholders are not substituted |
| `exec_dir` | string | required (JS) | Synchronet's `exec/` directory (`system.exec_dir`) |
| `library_paths` | []string | required (JS) | Search paths for `load()` and `require()` |
| `max_run_minutes` | int | `0` (30 minutes) | VPL only. Wall-clock limit on one run; `-1` for none. See [Run Time Limit](scripting/vpl-scripting.md#run-time-limit) |
| `all_message_areas` | bool | `false` | VPL only. `true` lets the script use every message area, not only the caller's. See [Message Area Access](scripting/vpl-scripting.md#message-area-access) |
| `data_folder` | string | blank (`scripts/data/`) | VPL only. The door's own folder in `scripts/door-data/` for what its script saves. See [Data Folder](scripting/vpl-scripting.md#data-folder) |
| `allowed_hosts` | []object | none | VPL only. Servers the script may connect to: `url`, and optional `headers` added to every request. See [Allowed Hosts](scripting/vpl-scripting.md#allowed-hosts) |

#### Remote Door Fields

Used when `type` is `rlogin` or `telnet`. See [Door Servers](doors/door-servers.md) for what to put in them.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `host` | string | required | Door server hostname or IP address |
| `port` | int | `513` (rlogin), `23` (telnet) | TCP port; `0` means the default |
| `client_username` | string | `{USERHANDLE}` | RLogin client-user-name field; carries the password on servers that authenticate. Placeholders supported |
| `server_username` | string | `{USERHANDLE}` | RLogin server-user-name field, e.g. `[TAG]{USERHANDLE}`. Placeholders supported |
| `terminal_type` | string | `ANSI/38400` (rlogin), `ANSI` (telnet) | RLogin: terminal-type field, where door servers read the door code (`xtrn=LORD`). Telnet: the terminal type reported to the server. Placeholders supported |
| `send_on_connect` | string | blank | Telnet only. Typed into the session as soon as it connects; `\r` is Enter. Placeholders supported |
| `raw_tcp` | bool | `false` | Telnet only. `true` turns the Telnet protocol off for a server that speaks plain TCP |
| `connect_timeout` | int | `10` | Seconds to wait for the server; `0` means the default |
| `disconnect_key` | string | `^]` | Key that hangs up the session, in `^X` notation; `none` passes every key through |

#### Generated Menu Fields

Used by the [generated door menu](doors/generated-menu.md) only; a door's launch configuration is unaffected.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `category` | string | blank (Other) | Code of a category defined in `doorCategories` in `config.json`. An unknown code lists the door under Other |
| `description` | string | blank | Shown by the `^DS` row placeholder |
| `hidden` | bool | `false` | Hide the door from the generated menu; `DOOR:CODE` still works |
| `sort_order` | int | `0` | Position when the menu sort is `manual` |

### Global DOS Settings

The dosemu2 binary path is configured globally in `config.json` (**System Setup → DOS Emulation** in the config editor), not per-door:

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `dosemuPath` | string | `/usr/libexec/dosemu2/dosemu2.bin` | Path to the dosemu2 binary. ViSiON/3 calls the binary directly, bypassing the bash wrapper at `/usr/bin/dosemu`, which mangles backslash arguments |

### Placeholders

These placeholders are substituted at runtime wherever they appear in **Commands**, the arguments of **Cleanup Command**, and **Env Vars** (`commands`, `cleanup_args`, `environment_variables`). The cleanup program path itself is not substituted. They are not substituted in **Script Args** for JS or VPL doors.

| Placeholder | Value | Available for |
| --- | --- | --- |
| `{NODE}` | Node number | All |
| `{PORT}` | Port number (same as node number) | All |
| `{TIMELEFT}` | Minutes remaining in the session | All |
| `{BAUD}` | Baud rate (simulated, always `38400`) | All |
| `{USERHANDLE}` | User's handle | All |
| `{USERID}` | User record number | All |
| `{REALNAME}` | User's real name | All |
| `{LEVEL}` | User's access level | All |
| `{USERIP}` | Caller's IP address (IPv4 or IPv6 without brackets; empty when the session has no remote address) | All |
| `{STARTUPDIR}` | Resolved working directory (`.` when **Working Dir** is blank) | All |
| `{DROPFILE}` | Host path to the generated dropfile (empty when **Dropfile Type** is `(none)`) | Native, DOS |
| `{NODEDIR}` | Host directory containing the dropfile | Native, DOS |
| `{DOSDROPFILE}` | DOS path to the dropfile, e.g. `C:\NODES\TEMP1\DOOR.SYS` | DOS only |
| `{DOSNODEDIR}` | DOS path to the node directory, e.g. `C:\NODES\TEMP1` | DOS only |

For RLogin doors the placeholders above marked *All* are also substituted in **Client User**, **Server User**, and **Terminal Type**; for Telnet doors in **Terminal Type** and **Send On Connect**. Dropfile and DOS placeholders do not apply, since no local process runs.

Placeholders are plain text replacement, so add any separator the door needs yourself. A door that wants a trailing slash on a directory takes `{NODEDIR}/`.

Examples:

```json
"commands": ["/opt/doors/lord/lord", "-n{NODE}", "-p{NODEDIR}"]
```

```json
"commands": ["START.BAT {NODE} {DOSNODEDIR}"]
```

```json
"cleanup_command": "/opt/bbs/scripts/lord-cleanup.sh",
"cleanup_args": ["{NODEDIR}", "{NODE}"]
```

### Environment Variables

The following environment variables are automatically set for native and Windows door processes. DOS doors receive only `DOSEMU_QUIET`, plus `DOORDROP_INI` inside DOS when **Dropfile Type** is `DOORDROP.INI`:

| Variable | Value |
| --- | --- |
| `BBS_USERHANDLE` | User's handle |
| `BBS_USERID` | User ID number |
| `BBS_NODE` | Node number |
| `BBS_TIMELEFT` | Minutes remaining |
| `BBS_CHARSET` | Native door terminal encoding, `UTF-8` or `CP437` |
| `BBS_USERIP` | Caller's IP address |
| `LINES` | Terminal height (Linux and macOS) |
| `COLUMNS` | Terminal width (Linux and macOS) |
| `DOOR_SOCKET_FD` | Socket FD (SOCKET mode only) |
| `DOORDROP_INI` | Absolute path to the dropfile (**Dropfile Type** `DOORDROP.INI` only) |
| `DOSEMU_QUIET` | `1` (DOS doors only, suppresses dosemu startup messages) |

A `BBS_*` or `DOORDROP_INI` variable you set yourself in **Env Vars** wins over the automatic value. Additional variables can be configured per-door via the `environment_variables` field (**Env Vars** in the config editor, entered as `KEY=VALUE, KEY2=VALUE2`). These are set in the OS environment before a native door process is launched. Placeholders are substituted at runtime. DOS doors receive only `DOSEMU_QUIET`; pass session data to a DOS door through the dropfile or the batch command line instead.

Example:

```json
{
  "environment_variables": {
    "TERM": "ansi",
    "DSZLOG": "/tmp/node{NODE}_dsz.log",
    "GAME_DATA": "/opt/bbs/doors/lord/data"
  }
}
```

### Dropfile Formats

The four positional formats carry the same core session data:

| Value | Source |
| --- | --- |
| Node number | Current node |
| Baud rate | Always `38400` (`115200` in `DORINFO1.DEF`, `9600` in `CHAIN.TXT`) |
| Real name and handle | User record |
| Security level | User access level |
| Time remaining | Session time left, in minutes or seconds depending on the format. Users with no time limit, and CoSysOps and above, are reported as 540 minutes. |
| User record number | User ID |
| BBS name | `boardName` from `config.json` |
| Screen size | User's saved screen height (and width in `CHAIN.TXT`), default 25 rows / 80 columns |
| Graphics | Always ANSI |

Fields the BBS does not track are filled with safe placeholders: phone numbers are `00-0000-0000`, the password is `SECRET`, dates are `01-01-1971`, and the sysop name in `DORINFO1.DEF` and `CHAIN.TXT` is `Sysop`. Doors that key their save data on the user record number, real name, or handle work as expected.

#### DOORDROP.INI

`DOORDROP.INI` is the named-value drop file [specified by Synchronet](https://github.com/SynchronetBBS/sbbs/blob/master/docs/doordrop_ini.md), version 1.0. Instead of giving a value its meaning by line number, it writes `KEY=value` lines under INI sections, so a door reads only the keys it needs.

ViSiON/3 writes these keys:

| Section | Keys |
| --- | --- |
| `[file]` | `FILE_TIME` |
| `[system]` | `SYS_SOFTWARE`, `SYS_VENDOR` (`VISION3`), `SYS_VERSION`, `SYS_NAME`, `SYS_OP`, `SYS_NODE_NUM`, `SYS_NODE_COUNT`, `SYS_QWKID`, `SYS_LOCATION`, `SYS_DATE_FORMAT` (`mdy`) |
| `[comm]` | `COMM_TYPE`, `COMM_CHARSET`, plus `COMM_HANDLE` or `COMM_PORT` where the type needs one |
| `[user]` | `USER_ALIAS`, `USER_NUMBER`, `USER_KEY`, `USER_ROLE`, `USER_REALNAME`, `USER_LOCATION`, `USER_IP`, `USER_PROTOCOL` |
| `[terminal]` | `TERM_COLS`, `TERM_ROWS`, `TERM_TYPE` (`ansi`), `TERM_CHARSET`, `TERM_TERMINFO`, plus the detected capabilities below |
| `[session]` | `TIME_LEFT` (seconds), `TEMP_DIR`, `LOCAL_DISPLAY` (`0`), `IDLE_LIMIT` (seconds) |
| `[door]` | `DOOR_CODE`, `DOOR_NAME` (the door's **Code** and **Name**) |
| `[preferences]` | `PREF_PAUSE`, `PREF_QUIET` |
| `[x-vision3]` | `X_VISION3_LEVEL` (the user's access level) |

**Terminal detection.** At login ViSiON/3 queries Telnet callers and SSH callers with a PTY. It waits up to 750 ms for replies, saves the results for that connection, and reuses them for each door. No board settings are required. The terminal name alone never enables a feature. Clients that identify as CTerm receive a second set of queries for CTerm and SyncTERM features, with up to 1.5 seconds more to answer on a slow connection.

These optional keys appear in `[terminal]` when detected for native and serial DOS doors. DOS terminal mode omits them because dosemu redraws a text screen. A missing key means the door should use the format's default.

For `TERM_JXL` and `TERM_SNDFILE`, `1` means the terminal confirmed support and `0` means it explicitly reported the feature unavailable. ViSiON/3 omits the key when it received no valid answer. A door can check whether the key exists to distinguish those cases. Features missing from a list of supported capabilities remain omitted.

| Feature | Keys |
| --- | --- |
| Terminal program and version | `TERM_NAME` from the SyncTERM version reply, separate from the SSH or Telnet terminal type |
| Backspace and keyboard | `TERM_BACKSPACE` (8 for BS, 127 for DEL), `TERM_KEYS_KITTY` (a reply confirms protocol support even when the active flags are zero) |
| Status line | `TERM_STATUS_CONTROL` indicates support for the status display type query |
| Sixel area in pixels | `TERM_PIXEL_COLS`, `TERM_PIXEL_ROWS` from the terminal, independent of text rows and columns |
| CTerm revision and DoorWay support | `TERM_CTERM`, `TERM_DOORWAY` |
| RIPscrip version | `TERM_RIP` (for example `1.54` or `3.00`). `TERM_TYPE` stays `ansi` |
| Graphics | `TERM_SIXEL`, `TERM_PPM` (CTerm pixel support from 1.316), `TERM_JXL` |
| Fonts and colors | `TERM_FONTS_LOADABLE`, `TERM_FONT_SELECT`, `TERM_BRIGHT_BG`, `TERM_PALETTE`, `TERM_PALETTE_EXT` |
| Input | `TERM_MOUSE` (`1` for cells, `2` for pixels too), `TERM_KEYS_EVDEV` |
| Character size in pixels | `TERM_CELL_WIDTH`, `TERM_CELL_HEIGHT` |
| Audio file playback | `TERM_SNDFILE` |

The Kitty keyboard query goes to all interactive terminals. Only CTerm clients receive the version, Backspace, status and pixel queries. None of these queries enables graphics or changes the active keyboard mode. The measurements apply at login. Reconnect after changing terminal settings to refresh them.

Use `RUN:TERMINFO` on a menu to inspect the optional fields without launching a door. A dash marks a missing value. A caller can report arbitrary capabilities, so use them to select presentation only.

For RIPscrip, enable the desired RIP mode in the client's connection settings before connecting. A client with RIP disabled can still report Sixel or JPEG XL support. The door chooses what to display.

Optional keys with nothing to report are left out: `SYS_QWKID` needs an explicit `qwkID` in `config.json`, `TERM_TERMINFO` is written only when the caller's client sent a terminal type, and `TEMP_DIR` is written only when the file is in a per-node directory (any DOS door, or a native door as described below).

`IDLE_LIMIT` is the [idle timeout](#idle-timeout) in seconds, so a door can warn the user before it runs out; it is left out for CoSysOps and above, who are exempt. ViSiON/3 omits `SYS_FTN_ADDR` because the format requires a primary FTN address and the board has no primary network.

When a caller turns off **More Prompts**, ViSiON/3 writes `PREF_PAUSE=0`. For an invisible login it writes `PREF_QUIET=1` to ask the door to suppress activity announcements. The door decides whether to honor these preferences. With both defaults in effect, ViSiON/3 omits the section.

ViSiON/3 passes on the terminal type without inferring graphics capabilities such as Sixel or JPEG XL from its name.

- **`COMM_TYPE`** is `stdio` for a native door, `socket` with `COMM_HANDLE=3` in [SOCKET](#socket) I/O mode, and `fossil` with `COMM_PORT=1` for a DOS door with a **FOSSIL Driver** or a `dosemu_config` that sets `$_com1 = "virtual"`. A DOS door without one reads and writes the DOS console, which is reported as `stdio`.
- **`COMM_CHARSET`** is the caller's terminal encoding, `CP437` or `UTF-8`, because the BBS relays a door's bytes untranslated. A DOS door in terminal mode (no **FOSSIL Driver** and no virtual COM1 in its `dosemu_config`) always gets `CP437`, since dosemu2 translates its screen.
- **`USER_KEY`** is the key a door should store per-user data under. It is the user number joined to the account's creation time, such as `42-1693526400`, so it stays the same for the life of the account and is never handed to another one; an account with no recorded creation time gets the number alone.
- **`USER_ROLE`** is `sysop` or `cosysop` when the user's access level reaches `sysOpLevel` or `coSysOpLevel`, otherwise `user`.
- **`TERM_TERMINFO`** is the terminal type the caller's client sent, through Telnet TERMINAL-TYPE or the SSH pty request, such as `xterm-256color`, for doors that use curses or terminfo.
- **Text values** are written in CP437; `FILE_UTF8` is never set. Control characters in a value become `?`, and values are cut to the 255-byte line limit.
- **`TEMP_DIR`** is a path, written exactly as the file system gives it. A path that would need changing to fit the file, because it is too long or contains a control character, is left out rather than cut short. On Windows a path with non-ASCII characters is left out as well, since a door there reads paths in the system ANSI code page.
- **Hide Personal** (`dropfile_hide_personal`) leaves out `USER_REALNAME`, `USER_LOCATION` and `USER_IP`.

The door finds the file through the `DOORDROP_INI` environment variable, which holds its absolute path, or through `{DROPFILE}` on the command line. For a DOS door the BBS adds `SET DOORDROP_INI=C:\NODES\TEMPn\DOORDROP.INI` to the generated batch file when **Dropfile Type** is `DOORDROP.INI`; `{DOSDROPFILE}` gives the same path for the command line. No two nodes' files may share a path, so a native door always gets a per-node directory for `DOORDROP.INI`, as with **Dropfile Location** `node`, unless it is marked **Single Instance**. Only a single-instance door can have the file written to its working directory with `startup`.

### Generated dosemu2 Configuration

For every DOS door launch, ViSiON/3 writes two files into the node directory (`doors/drive_c/nodes/tempn/`, `C:\NODES\TEMPn` in DOS): a `dosemurc` and `EXTERNAL.BAT`. dosemu2's own boot log for the launch is `dosemu_boot.log` in the same directory.

The per-node `dosemurc` starts from a base config: the door's `dosemu_config` if set, otherwise `~/.dosemu/.dosemurc` if it exists. Its `$_com1`, `$_hdimage`, `$_video` and `$_vga` lines are removed, and these settings are appended:

| Setting | Value | Purpose |
| --- | --- | --- |
| `$_lredir_paths` | `"<node_path>"` | Allows access to the per-node directory |
| `$_com1` | `"virtual"` | Serial mode only: maps COM1 to the caller's PTY |
| `$_video` | `"none"` | Serial mode only: keeps the DOS screen off the PTY |
| `$_term_color` | `(on)` | Terminal mode only: enables ANSI terminal color translation |
| `$_term_esc_char` | `(27)` | Terminal mode only: sets ESC as the ANSI escape character |

The C: drive is passed to dosemu2 on its command line rather than through `$_hdimage`, and terminal mode adds dosemu2's `-t` flag. Settings the BBS does not manage, such as the CP437 character set configuration, belong in the base dosemurc.

**Serial mode** is on when **FOSSIL Driver** is set, or when the door's own `dosemu_config` sets `$_com1 = "virtual"`. The check reads the config file line by line: the setting name must be exactly `$_com1` (so `$_com10` does not count), the value is compared without regard to case after stripping surrounding single or double quotes, a trailing `;` and any `#` comment, and the last `$_com1` line wins, as it does in dosemu2. A virtual COM1 in the shared `~/.dosemu/.dosemurc` is not counted, because the installed template sets one for every door.

`EXTERNAL.BAT` is generated in this order:

1. `@echo off`, `SET PATH=%PATH%;D:\dosemu` and `c:`
2. The **FOSSIL Driver** line, if set
3. `SET DOORDROP_INI=C:\NODES\TEMPn\DOORDROP.INI`, when **Dropfile Type** is `DOORDROP.INI`
4. `cls`, and in serial mode `echo ESC[2J ESC[H >COM1` (the marker the output gate waits for)
5. The drive letter and `cd` into **Working Dir**, if set
6. Each line of **Commands**, with placeholders replaced and `CALL` added in front of a `.BAT`
7. `exitemu`

### dosemurc Template

The installer writes this base `~/.dosemu/.dosemurc` from `templates/configs/dosemurc`:

```dosemu
$_cpu = "80486"
$_cpu_vm = "auto"
$_xms = (1024)
$_ems = (1024)
$_ems_frame = (0xe000)
$_external_char_set = "cp437"
$_internal_char_set = "cp437"
$_term_updfreq = (8)
$_layout = "us"
$_rawkeyboard = (auto)
$_mouse_internal = (on)
$_sound = (off)
```

The `$_external_char_set` and `$_internal_char_set` must be `"cp437"` for DOS door ANSI art to render correctly. A `$_com1` line here has no effect, because the BBS sets COM1 for each door: set **FOSSIL Driver** on the door, or give it a `dosemu_config` with `$_com1 = "virtual"`.
