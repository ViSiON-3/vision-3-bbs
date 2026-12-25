# Login Sequence

The ViSiON/3 BBS includes a configurable login sequence that controls what
happens after a user authenticates but before they reach the main menu: the
"who called last, what's new, any mail?" parade that made logging on to a BBS
feel like arriving somewhere. Sysops can customize the order, content, and
visibility of each login step without modifying code, by editing
`configs/login.json` or from `./config` → **Login Sequence**.

The caller's time limit is counted from the moment they connect, so the login
sequence uses up their time; see
[Time Limits](users/user-management.md#time-limits).

## Overview

The login sequence provides:

- **Configurable item order**: Arrange login steps in any order
- **Built-in commands**: Last callers, oneliners, user stats, new mail scan, and more
- **ANSI file display**: Show bulletins, welcome screens, or news files
- **External scripts**: Run door programs or scripts during login
- **Security level gating**: Show or skip items based on user access level
- **Per-item options**: Clear screen before, pause after, or both

## Configuration

The login sequence is configured in `configs/login.json`. If the file is missing, a built-in default sequence is used (SysOp Notices, New Mail Scan, System News, Last Callers, Oneliners, User Stats, New User Validation).

### Item Order Matters

Items run top to bottom, and any item that returns a navigation action ends the
sequence — everything below it is skipped. `FASTLOGIN` is the common case: when
a caller picks a jump option, the rest of the sequence never runs.

Put anything the caller must not miss **above** `FASTLOGIN`. The shipped
template leads with `SYSOPNOTICES` and `NMAILSCAN` for exactly this reason:
queued sysop notices are cleared once delivered, and unread mail is otherwise
only discoverable by hand, so neither gets a second chance if it is skipped.

### Basic Structure

```json
[
    {
        "command": "LASTCALLS",
        "clear_screen": false,
        "pause_after": false,
        "sec_level": 0
    },
    {
        "command": "ONELINERS"
    },
    {
        "command": "USERSTATS"
    }
]
```

The file is a JSON array of login items. Items are executed in order from top to bottom. Fields with default values can be omitted; every field is described in the [Technical Reference](#configuration-fields).


## Built-in Commands

The full list of step names, and the `RUN:` commands they map to, is also in the [Menu Commands Reference](reference/menu-commands.md#login-sequence-steps).

### LASTCALLS

Displays the last callers list. `data` takes the same arguments as `RUN:LASTCALLERS`: a row count, and `--all` or `--network`.

The stock sequence uses `20 --all`, the same combined list as the main menu's `W`: this board's callers and those shared by [V3Net](v3net/central.md#whos-online-and-last-callers) boards together, each row flagged `local` or with its network's name, laid out by the `LASTNET` templates. While no network shares Last Callers (V3Net off, or the feature not offered), it is the local list from the `LASTCALL` templates (`LASTCALL.TOP`, `LASTCALL.MID`, `LASTCALL.BOT`), as before.

```json
{"command": "LASTCALLS", "data": "20 --all"}
```

Leave `data` out for this board's callers only. Boards installed before this change keep their own `login.json`; add the `data` line to switch.

### ONELINERS

Displays recent oneliners and prompts the user to add a new one. Uses templates from `menus/v3/templates/` (`ONELINER.TOP`, `ONELINER.MID`, `ONELINER.BOT`) with layout/colors. Data is stored in `data/oneliners.json` as object entries. Anonymous posts display using `strings.json` → `anonymousName` (for example, "Anonymous Coward") while preserving poster identity fields in JSON for sysop visibility.

```json
{"command": "ONELINERS"}
```

### USERSTATS

Displays user statistics using the `YOURSTAT.ANS` file from `menus/v3/ansi/`. Supports pipe code placeholders for user data (`|UH` for handle, `|UL` for level, etc.).

The screen uses account upload/download and post counts, unread private mail, and the most recent visible caller recorded before this session. Xfer Level uses the access level, matching file access checks. `|NU`/`|ND` are file counts; `|UK`/`|DK` are cumulative accepted-upload/successful-download sizes in KiB (bytes divided by 1024). Byte totals are recorded going forward; existing accounts start at zero because historical sizes were not stored. Missing call history or unavailable mail data displays `N/A`.

```json
{"command": "USERSTATS"}
```

### NMAILSCAN

Scans the PRIVMAIL message area for unread private mail addressed to the current user and displays a count. Requires a `PRIVMAIL` tagged message area to be configured in `configs/message_areas.json`. If the area is not configured, the item is silently skipped.

```json
{"command": "NMAILSCAN"}
```

**Example output:**
```text
You have 3 new private mail message(s).
```

When there is new mail, the caller is then asked **"Read it now?"** — answering
yes drops them straight into the private-mail reader (where each message can be
replied to with `R` or skipped with `N`), so they need not hunt for the mail
menu. Answering no leaves the count as the only notice.

### DISPLAYFILE

Displays an ANSI art file from the `menus/v3/ansi/` directory. The **data** field specifies the filename. Useful for bulletins, welcome screens, system news, or any custom display.

```json
{"command": "DISPLAYFILE", "data": "BULLETIN.ANS"}
```

If the file does not exist, a warning is logged and the sequence continues.

### RUNDOOR

Executes an external script or program during the login sequence. The **data** field contains the full path to the script. The node number is passed as the first command-line argument.

```json
{"command": "RUNDOOR", "data": "/opt/bbs/scripts/login_script.sh"}
```

**Script invocation:**
```bash
/opt/bbs/scripts/login_script.sh <node_number>
```

The script's stdin, stdout, and stderr are connected to the user's terminal session. If the script is not found or exits with an error, a warning is logged and the sequence continues.

### FASTLOGIN

Presents the fast login / quick login menu inline within the login sequence. This is **optional** — if not included in `login.json`, users go straight through the configured items without being offered a skip option.

Displays `FASTLOGN.ANS` and loads options from `menus/v3/cfg/FASTLOGN.CFG`. The user can choose to:

- Continue with the remaining login sequence items
- Skip directly to the main menu
- Jump to the file or message menu

```json
{"command": "FASTLOGIN"}
```

If the user selects a jump option (e.g., skip to MAIN), the remaining login items are skipped and the user goes directly to the chosen menu. Placing FASTLOGIN at the end lets users jump to a submenu instead of MAIN after seeing everything.

Placing FASTLOGIN first lets users skip the entire sequence upfront — including
any notice they would otherwise be shown. Keep `SYSOPNOTICES` and `NMAILSCAN`
above it (as the shipped template does) so a fast-login jump cannot skip a
queued sysop notice or an unread-mail alert.

### NEWUSERVAL

Tells a SysOp, or anyone whose [admin role](users/admin-roles.md) grants
`users.validate`, how many accounts are waiting for review and offers to open
the pending-validation queue. There a SysOp can view each user, validate them
(`G`) or set their access level (`F`); a role holder can only approve.

```json
{"command": "NEWUSERVAL", "sec_level": 255}
```

Silent for everyone else. The command checks for SysOp access or
`users.validate` itself, so a missing or too-low `sec_level` cannot leak the
pending count to an ordinary caller. `sec_level` decides who reaches the step
at all: the shipped 255 leaves role holders out until you lower it, and it
remains the way to remove the item for a SysOp who does not want it.
It is also silent when nothing is pending, so it costs a SysOp nothing on a
quiet day. Leave `clear_screen` off for the same reason: the sequence clears
before the command decides whether it has anything to say, so setting it would
blank the screen on every quiet login. Use `VALIDATEUSER` on a menu when you
want to open the queue deliberately — that one reports an empty queue and waits,
which is right when a keystroke would otherwise appear to have done nothing.

`NEWUSERVAL` only speaks up when something is **pending validation** — so with
`autoValidateNewUsers` on, where signups need no review, it stays silent and a
SysOp never learns a user joined. For a "somebody joined" notice that fires
regardless of validation state, see `SYSOPNOTICES` below.

### SYSOPNOTICES

Delivers any queued SysOp notices to a co-SysOp-or-above caller at login.
A plain notice leaves the queue once it has been shown; a V3Net area question
leaves it only once it is answered or no longer applies, so a question cut off
by a disconnect is asked again at the next login. There are two kinds:

- **New users.** When someone signs up, `notifySysopNewUser` pages each
  co-SysOp+ account that is online and queues the notice for each one that is
  not — so an offline co-SysOp is caught up here even when another SysOp was
  online and paged in real time. It is purely informational — with
  `autoValidateNewUsers` on there is nothing to do but perhaps view the user;
  with it off, `NEWUSERVAL` (above) is where the validation actually happens.
- **New V3Net areas.** When a hub adds areas to a V3Net network your BBS is on,
  each SysOp is asked about each one, for example
  `New Felonynet area: Music. Add?`. Yes subscribes the BBS and creates the
  local message area, as **Space** does in the V3Net area browser; No
  dismisses it for good and says how to add the area later from the area
  browser. See
  [New areas on your networks](v3net/message-areas.md#new-areas-on-your-networks).

```json
{"command": "SYSOPNOTICES"}
```

Place it **above `FASTLOGIN`** (the shipped template puts it first). Skipping the
step does not lose a notice — the queue is only cleared once the notice is
actually written — but a SysOp who habitually takes the fast-login jump never
reaches the step, so a signup can sit unseen in `data/sysop_notices.json`
indefinitely.

The wording comes from `newUserSysopNotice`, which is separate from the
`newUserSysopPage` used for the live page: a page is read as it arrives, so it
says "just signed up", while a queued notice may be read days later and states
the age instead — "signed up 9 hours ago from node 1". The age is computed when
the notice is displayed, not when it is queued.

Silent for ordinary users and when the queue is empty — it checks co-SysOp
access itself, so no `sec_level` is required (though you may set one to remove
it for a SysOp who does not want it). This is the asynchronous half of
`notifySysopNewUser`: online SysOps are paged in real time, offline ones catch
up here. See `notifySysopNewUser` in
[Configuration](configuration/configuration.md).

### CHECKNUV

Checks whether the current user is eligible to vote in the New User Voting system (`useNuv` enabled and access level `>= nuvUseLevel`). If there are candidates they haven't voted on, a brief notification is shown with a Y/N prompt to vote immediately. If there are no unvoted candidates, this step is completely silent.

```json
{"command": "CHECKNUV"}
```

Place this after `VOTEMANDATORY` so standard voting and NUV both run in the same login pass. See [New User Voting](users/nuv.md) for configuration details.

### PRINTNEWS

Displays system news items the user has not seen yet, plus any flagged as `always` (shown every login). Items are filtered by the user's access level. Which items a user has seen is tracked per-item on the user record, so an item is not lost if the caller drops before it is displayed. Each item is displayed using the `NEWSHDR.ANS` header template, followed by its body text. The user presses a key after each item to continue.

```json
{"command": "PRINTNEWS"}
```

If no new news items exist, this step is silently skipped. `NEWSHDR.ANS` starts
with `|CL`, so each item clears the screen itself — do not set `clear_screen` on
this item, or the screen is wiped even when there is no news to show.

`PRINTNEWS` is part of the shipped `configs/login.json` and of the built-in
default sequence. Installs created before it was added still have the old
`login.json`; add the item by hand to enable news at login.

See [News](menus/news.md) for details on creating and managing news items.

### VOTEMANDATORY

Makes the caller answer any voting-booth topics marked mandatory that they have
not voted on yet. Silent when there are none.

```json
{"command": "VOTEMANDATORY"}
```

### RANDOMRUMOR

Shows one random rumor the caller is allowed to see, centred in brackets. See
[Rumors](menus/rumors.md#random-rumor-runrandomrumor).

```json
{"command": "RANDOMRUMOR"}
```

### INFOFORMREQUIRED

Makes the caller complete any required InfoForms they have not filled in, and
disconnects them if a required form is not completed. See
[Required Forms at Login](menus/infoforms.md#required-forms-at-login-infoformrequired).

```json
{"command": "INFOFORMREQUIRED", "clear_screen": true}
```

### WHOISONLINE

Prompts the user with a YES/NO lightbar: "View users on other nodes?" If the user selects YES, the Who's Online display is shown using the `WHOONLN.TOP`, `WHOONLN.MID`, and `WHOONLN.BOT` templates. If the user selects NO, this item is skipped silently.

```json
{"command": "WHOISONLINE"}
```

The display shows all active nodes with their username, current activity, time online, and idle time. Invisible sessions are hidden from non-CoSysOp users.

## Security Level Gating

Each item can require a minimum security level. If the user's access level is below the threshold, the item is silently skipped.

```json
[
    {"command": "LASTCALLS"},
    {"command": "ONELINERS"},
    {"command": "USERSTATS"},
    {"command": "DISPLAYFILE", "data": "SYSOP_NEWS.ANS", "sec_level": 200}
]
```

In this example, `SYSOP_NEWS.ANS` is only shown to users with access level 200 or higher.

## Examples

### Default (Used When `login.json` Is Missing)

```json
[
    {"command": "SYSOPNOTICES"},
    {"command": "NMAILSCAN"},
    {"command": "PRINTNEWS"},
    {"command": "LASTCALLS", "data": "20 --all"},
    {"command": "ONELINERS"},
    {"command": "USERSTATS"},
    {"command": "NEWUSERVAL"}
]
```

`SYSOPNOTICES` is silent for non-SysOps, `NEWUSERVAL` for anyone without
`users.validate`, `NMAILSCAN` without a PRIVMAIL area, and `PRINTNEWS` when
the user has no unread news — so on a quiet system this still behaves like the legacy three-item
sequence.

### Full-Featured Login

```json
[
    {"command": "DISPLAYFILE", "data": "WELCOME.ANS", "clear_screen": true},
    {"command": "NMAILSCAN"},
    {"command": "LASTCALLS"},
    {"command": "ONELINERS"},
    {"command": "DISPLAYFILE", "data": "BULLETIN.ANS", "clear_screen": true, "pause_after": true},
    {"command": "USERSTATS"},
    {"command": "FASTLOGIN"}
]
```

This sequence:
1. Clears the screen and shows a welcome ANSI
2. Scans for new private mail
3. Shows last callers
4. Shows oneliners (with add prompt)
5. Clears screen, shows a bulletin, and pauses
6. Shows user statistics
7. Offers the fast login menu to skip or jump

### Minimal Login

```json
[
    {"command": "NMAILSCAN"},
    {"command": "FASTLOGIN"}
]
```

Scans for mail, then immediately offers the fast login menu.

### With External Script

```json
[
    {"command": "LASTCALLS"},
    {"command": "RUNDOOR", "data": "/opt/bbs/scripts/weather.sh"},
    {"command": "USERSTATS", "pause_after": true}
]
```

Runs a weather display script between last callers and user stats.

### Tiered Access

```json
[
    {"command": "LASTCALLS"},
    {"command": "ONELINERS"},
    {"command": "USERSTATS"},
    {"command": "DISPLAYFILE", "data": "COSYSOP.ANS", "sec_level": 100},
    {"command": "DISPLAYFILE", "data": "SYSOP.ANS", "sec_level": 200}
]
```

Co-sysops (level 100+) see `COSYSOP.ANS`. Sysops (level 200+) see both `COSYSOP.ANS` and `SYSOP.ANS`.

## Technical Reference

### Configuration Fields

Each item in `configs/login.json` is an object with these fields:

| Field            | Type    | Required | Default | Description                                                     |
| ---------------- | ------- | -------- | ------- | --------------------------------------------------------------- |
| **command**      | string  | Yes      | —       | The login command to execute (see Built-in Commands below)      |
| **data**         | string  | No       | —       | Command-specific data (filename, script path, etc.)             |
| **clear_screen** | boolean | No       | `false` | Clear the screen before executing this item                     |
| **pause_after**  | boolean | No       | `false` | Show a "Press [ENTER] to continue" prompt after this item       |
| **sec_level**    | integer | No       | `0`     | Minimum security level required to see this item (0 = everyone) |

A `DOOR:CODE` command also works as a step. Any unknown `command` is logged
as `unknown login sequence command` and skipped. The full list of step names
is in the [Menu Commands Reference](reference/menu-commands.md#login-sequence-steps).

### How It Works

The login sequence is loaded at BBS startup from `configs/login.json` and stored in the menu executor. After authentication, the sequence runs directly for both SSH and telnet users — there is no intermediary menu. Each item in the array is executed in order:

1. For each item in the array (in order):
   - Check `sec_level` against the user's access level — skip if too low
   - Clear the screen if `clear_screen` is `true`
   - Execute the command handler; if it returns an updated user record (e.g. `NEWUSERVAL` promoting access level), that updated record is used for all remaining steps
   - Show pause prompt if `pause_after` is `true`
   - If any handler returns a navigation action (GOTO or LOGOFF), the sequence ends immediately
2. After all items complete, the user transitions to the MAIN menu

#### Error Handling

- **Missing files**: DISPLAYFILE and RUNDOOR log warnings but continue the sequence
- **Missing PRIVMAIL area**: NMAILSCAN silently skips if the area is not configured
- **User disconnect**: Detected via EOF and properly handled (session ends)
- **Script errors**: RUNDOOR logs the error but continues with the next item
- **Missing login.json**: The built-in default sequence (SYSOPNOTICES, NMAILSCAN, PRINTNEWS, LASTCALLS, ONELINERS, USERSTATS, NEWUSERVAL) is used

### Menu System Integration

All login sequence commands are also registered as menu runnables and can be used from any menu via `RUN:` commands:

| Command     | Menu Usage                   |
| ----------- | ---------------------------- |
| LASTCALLS   | `RUN:LASTCALLERS` (existing) |
| ONELINERS   | `RUN:ONELINER` (existing)    |
| USERSTATS   | `RUN:SHOWSTATS` (existing)   |
| NMAILSCAN   | `RUN:NMAILSCAN`              |
| DISPLAYFILE | `RUN:DISPLAYFILE <filename>` |
| RUNDOOR     | `RUN:RUNDOOR <script_path>`  |
| FASTLOGIN      | `RUN:FASTLOGIN`              |
| WHOISONLINE    | `RUN:WHOISONLINE` (existing) |
| PRINTNEWS      | `RUN:PRINTNEWS`              |
| VOTEMANDATORY  | `RUN:VOTEMANDATORY`          |
| CHECKNUV       | `RUN:CHECKNUV`               |
| SYSOPNOTICES   | `RUN:SYSOPNOTICES`           |
| NEWUSERVAL     | `RUN:NEWUSERVAL`             |
| RANDOMRUMOR    | `RUN:RANDOMRUMOR`            |
| INFOFORMREQUIRED | `RUN:INFOFORMREQUIRED`     |

### File Locations

| File                            | Purpose                                |
| ------------------------------- | -------------------------------------- |
| `configs/login.json`            | Active login sequence configuration    |
| `templates/configs/login.json`  | Default template for new installations |
| `menus/v3/ansi/FASTLOGN.ANS`    | Fast login menu ANSI art               |
| `menus/v3/cfg/FASTLOGN.CFG`     | Fast login menu command definitions    |
| `menus/v3/ansi/YOURSTAT.ANS`    | User statistics ANSI art               |
| `menus/v3/templates/LASTCALL.*` | Last callers display templates         |
| `menus/v3/templates/ONELINER.*` | Oneliners display templates            |
| `menus/v3/templates/WHOONLN.*`  | Who's online display templates         |

## Toasts

Node pages reach a caller as toasts: a line drawn over the screen while it waits
for a key, which clears on the next key or after 5 seconds. A sysop's chat
request or a change of window size clears it at once. Clearing redraws only the
row the toast covered, so a slow link does not see the whole screen repainted;
a screen the BBS cannot redraw that way is replayed whole. A page
for a caller who has left is kept in `data/toasts.json` and shown once, at the
end of their next login. This happens on every install and is not a
`login.json` step. A page too long for the row shows as much as fits, and all of
it appears at the caller's next menu. In teleconference a toast appears as a line
in the room, held while the caller has paged back through the scrollback. Toasts
wait while a caller is in a door, a file transfer or sysop chat, then show at
their next menu prompt.

The string `toastOverlayFormat` sets how a toast looks.

Logon and logoff announcements are also toasts. They are off by default: turn
them on with `toastLogons`, `toastLogoffs` and `toastAnnounceLevel`, and word
them with `toastLogon` and `toastLogoff`. They go only to callers online at the
time, and are dropped if they cannot be shown within a minute. Invisible callers
are never announced.

Post announcements are toasts too, for callers on this board. Turn them on with
`toastPosts` (**Toast Posts** on the config editor's Toasts screen) and word
them with `toastPost` (the poster as the post names them, which is the real
name in an area that requires one, then the area's name). They follow the same
rules as logon announcements: callers at or above `toastAnnounceLevel`, live
only, dropped after a minute, never the poster's own sessions or an invisible
poster. On top of that a caller sees one only for an area they may read, its
read ACS and its conference's both checked, and not when their Twit List names
the poster's handle or the name the post carries. A post or reply saved in the message editor is announced, in any public
area: local, echomail such as Fidonet or fsxNet, QWK network or V3Net. Private
mail, netmail and anonymous posts are not, and neither are messages that arrive
by import (an FTN toss, a QWK or V3Net poll), QWK reply uploads, `helper post` or
scripts.

Callers can turn logon, logoff and post announcements off for themselves, each
on its own, under **Announcements** in
[User Konfig](users/user-management.md#what-callers-can-change-themselves). They
are on until the caller turns them off. The item lists only the kinds the board
sends, and is hidden when there are none or the caller is below
`toastAnnounceLevel`. Node pages always arrive, and network activity alerts have
their own choices. Set a switch to `N` to turn that kind off for everyone.

A post here in a V3Net area reaches each caller once: callers on this board get
this toast, and callers on other boards get the network's
[activity alert](v3net/central.md#activity-alerts) if they asked for it, which
is never shown on the board it came from.

[V3Net Central activity alerts](v3net/central.md#activity-alerts) are toasts
too: logons, logoffs, chat joins and posts on other boards of a network, for
callers who ask for them. Like announcements they are live only, dropped if
they cannot be shown within a minute, and never kept for a later login.

A toast drawn over the screen can fade in and out instead of appearing and
vanishing at once. Turn it on with `toastFade` (**Toast Fade** on **System Setup
→ Toasts**). The toast then comes in through the theme's colour ramp, shows in
its own colours, and goes out through the ramp reversed before the row is put
back. The ramp is `toastFadeColors` in the menu set's `theme.json`: dark gray,
light gray, white (`8,7,15`) unless the set chooses otherwise. Edit it under
**Theme → Toasts → Fade Colors**, where Enter opens the ramp with the same
colour picker the string editor uses, plays a preview, and lets you add, remove
and reorder steps. `toastFadeMs` (**Fade Step ms**) sets how long each colour
shows. The fade comes out of the toast's usual 5 seconds, not on top of them,
and a toast with too little time for it just appears. A key pressed during the
fade stops it, puts the row back at once, and reaches the screen as usual.
Toasts written as lines (teleconference) or inline (at a prompt or login) never
fade.

`toastEdge`, `toastOffset`, `toastCenter` and `toastCol` set where a toast is drawn, for the
whole board; in `./config` they are on **System Setup → Toasts**. The offset
counts rows in from the top or bottom edge, so the default of `bottom` and `0` is
the bottom row on any terminal height. An offset too big for the terminal stops
at the opposite edge, and a column too far right moves left so at least 20
characters fit. With `toastCenter` on, a toast is centered on the caller's Screen
Width from Konfig, or on the terminal's width if that is unset or wider than the
terminal, and `toastCol` is ignored. Toasts written at a menu prompt or at login appear at the cursor.

A menu can place toasts itself: put the coordinate code `~TO` (or `|TO`) in its
art, and toasts go there while that menu waits for input. It overrides those
settings, which still apply to every other screen and to menus without the
code. A toast at the code writes only its own characters, so art to its right
stays; at the configured position the rest of the row is cleared. The menu must
have Clear Screen on, because art coordinates count from the top of the art,
and the code is ignored when the art scrolls the screen or puts it on a row the
caller's terminal does not have: the configured position is used instead.
