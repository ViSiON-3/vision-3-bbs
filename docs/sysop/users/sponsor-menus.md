# ViSiON/3 Sponsor Menus

Sponsor Menus give a designated user (the **sponsor**) elevated moderation access to a specific message area. This follows the Vision/2 tradition of per-area sponsors/moderators, extended in Vision/3 with an in-BBS area editor accessible via the `%` key. A sponsor can rename their area, tighten who may read or post, set a retention limit and keep the area list tidy, which lets a busy board share the housekeeping with the regulars who care about each subject.

## Overview

Each message area in `configs/message_areas.json` can have a `"sponsor"` field containing the handle of its sponsor. A sponsor can enter the Sponsor Menu for their area, where they can edit area settings directly from the BBS without sysop intervention.

Sysops and co-sysops automatically have sponsor access to all areas.

A sponsor also moderates their area's messages from the message reader: they can delete any message in it, edit one in a local area, or move one to another local area. See [Moderating Messages](#moderating-messages).

File areas have sponsors too. They have no menu of their own: see [Sponsors](files/file-areas.md#sponsors) under File Areas.

## Access Levels

The Sponsor Menu (`%` in the Messages Menu) is accessible to:

| Who | Condition |
|-----|-----------|
| SysOp | `accessLevel >= sysOpLevel` (default 255) |
| Co-SysOp | `accessLevel >= coSysOpLevel` (default 250) |
| Area Sponsor | the caller's account is the area's sponsor (`"sponsor_id"`, see [Configuring a Sponsor](#configuring-a-sponsor)) |

All other users are silently refused — the `%` key does nothing for them, and no error is displayed.

## Configuring a Sponsor

The easiest way is from within the BBS: as a SysOp or Co-SysOp, enter the Sponsor Menu for the area (`%` from Messages Menu) and press `E` → `S` to set the Sponsor field. See [Edit Area Screen](#edit-area-screen) below.

Alternatively, set the `"sponsor"` field directly in `configs/message_areas.json`:

```json
{
  "id": 3,
  "tag": "TECH",
  "name": "Tech Talk",
  "description": "Technology discussion",
  "acs_read": "S10",
  "acs_write": "S10",
  "base_path": "msgbases/tech",
  "area_type": "local",
  "sponsor": "TechGuru"
}
```

### The sponsor is an account, not a name

The sponsor is the account that held the handle when it was set, stored as
`"sponsor_id"` beside the name. Someone who later registers that handle
gets nothing, whether the old account was purged or renamed. A sponsor who
is renamed keeps the area.

- **Sponsor Menu:** setting the sponsor stores the account directly.
- **Config editor, `helper areas set --sponsor`, or `"sponsor"` written by
  hand without `"sponsor_id"`:** the BBS binds the name to the account that
  holds it when it next loads the areas, at startup or after the file
  changes, and saves the ID. The handle is matched without regard to case.
- **A name that matches no account** then is bound to nobody
  (`"sponsor_id": -1`), so the area has no sponsor until you set it again.
  Doctor warns about it.
- **Entering the same name** in the Sponsor Menu, the config editor or the
  helper keeps the sponsor's account, even if it was renamed and someone
  else now has the old handle, so pressing Enter on the field changes
  nothing. An area bound to nobody is the exception: entering the name
  again binds it, which is how it's put right once the account exists.
- **To hand an area to whoever holds the name now**, clear the sponsor
  (`-` in the Sponsor Menu), then set it again.
- **Changing `"sponsor"` by hand:** delete `"sponsor_id"` too, or the old
  account stays the sponsor. Doctor warns when the two disagree.
- **A renamed sponsor** keeps the area. The Sponsor Menu shows their new
  handle at once, and the BBS updates `"sponsor"` in `message_areas.json`
  the next time it loads the areas.
- **A name that a purged or renamed account had** (a retired handle) is
  bound to nobody while it stays retired: the name meant the old account.

User IDs are never reused: the BBS keeps the next ID in
`data/users/next_user_id`, so a purged account's ID isn't given to a new
caller. The mark is stored before an account is created and before a purge
removes any; if that fails, the account isn't created and nothing is
purged. If the file can't be read or doesn't hold a number, the BBS refuses
new accounts until it is fixed, and doctor reports it.

## Using the Sponsor Menu

From the **Messages Menu**, press `%` to enter the Sponsor Menu for the currently selected message area. The shipped `MSGMENU.ANS` shows `[%] Sponsor Menu` on its own row, under the other options, only to callers who can use it; everyone else sees a blank row in its place, so the layout is the same for all (the row is wrapped in a `{{SPONSOR}}` [conditional region](menus/menu-system.md#keyword-conditions)).

The `SPONSORM.ANS` header is displayed, followed by a prompt:

```text
[TECH] Sponsor: E=Edit  P=Position  [/]=Prev/Next  Q=Quit:
```

### Sponsor Menu Keys

| Key | Action |
|-----|--------|
| `E` | Edit the current area's settings |
| `P` | Reorder area positions within the current conference |
| `[` / `]` | Navigate to previous / next area |
| `Q` | Return to the Messages Menu |

## Moderating Messages

In the message reader, an area's sponsor can delete any message in that area, as a co-sysop can in every area. `Del` is on the reader's bar for them there, and `D` asks `Delete this message? [Y/N]` before deleting. A deleted message is gone for good: the base is packed at once.

`V` moves a message out of the area, into another local area the sponsor may read and post in ([Moving a message](messages/message-areas.md#moving-a-message)).

`E` edits a message in the area, if the area is local (not echomail, netmail, QWK network or V3Net, and not bound by a V3Net leaf): its subject and text, signed with a last line naming the sponsor as editor. Private messages aren't edited, nor a message longer than the editor holds (100 lines) or with a line wider than it shows (79 columns). See [Editing a posted message](messages/message-areas.md#editing-a-posted-message).

This is per area: sponsoring one area gives nothing in another. Sponsorship is checked again when a delete or move is confirmed or an edit saved, so a sponsor the sysop removes meanwhile deletes, moves or changes nothing. The `PRIVMAIL` area has no moderator: a sponsor set on it doesn't let anyone delete other callers' mail.

To let someone moderate without making them an area's sponsor, or across a
whole conference, give them an [admin role](users/admin-roles.md) with
`messages.moderate`.

## Edit Area Screen

Press `E` from the Sponsor Menu to open the area editor. The current field values are displayed:

```text
Edit Area: TECH (ID 3)
────────────────────────────────────────────────────
T) Tag           : TECH
N) Name          : Tech Talk
D) Description   : Technology discussion
R) ACS Read      : S10
W) ACS Write     : S10
S) Sponsor       : TechGuru
M) Max Messages  : 0
G) Max Age (days): 0
A) Allow Anon    : default
L) Real Name Only: false
J) Auto Join     : false
C) Conference ID : 0
B) Base Path     : msgbases/tech
Y) Area Type     : local
E) Echo Tag      :
O) Origin Addr   :
K) Network       :
────────────────────────────────────────────────────
Edit (T N D R W S M G A L J C B Y E O K)  Q=Save/Quit  ESC=Cancel:
```

### Field Reference

| Key | Field | Max Length | Access | Notes |
|-----|-------|-----------|--------|-------|
| `T` | Tag | 32 chars | Co-SysOp+ | Area tag used in routing; changing may break FTN echomail references |
| `N` | Name | 60 chars | Sponsor | Display name shown in area lists |
| `D` | Description | 80 chars | Sponsor | Longer description; enter `-` to clear |
| `R` | ACS Read | 40 chars | Sponsor | ACS string required to read (empty = public); enter `-` to clear |
| `W` | ACS Write | 40 chars | Sponsor | ACS string required to post (empty = all); enter `-` to clear |
| `S` | Sponsor | 30 chars | Co-SysOp+ | Handle of area sponsor; enter `-` to clear; validated against user database |
| `M` | Max Messages | integer | Sponsor | Maximum messages to retain (0 = unlimited) |
| `G` | Max Age (days) | integer | Sponsor | Purge messages older than N days (0 = unlimited) |
| `A` | Allow Anon | yes/no/default | Sponsor | Allow anonymous posts; `default` inherits system setting |
| `L` | Real Name Only | yes/no | Sponsor | Require users to post under their real name |
| `J` | Auto Join | yes/no | Sponsor | Automatically add new users to this area |
| `C` | Conference ID | integer | Co-SysOp+ | Groups area under a conference (0 = ungrouped); must be an existing conference |
| `B` | Base Path | 80 chars | Co-SysOp+ | Filesystem path for message storage |
| `Y` | Area Type | 16 chars | Co-SysOp+ | `local`, `echomail`, `netmail`, `v3net` or `qwknet`; anything else is rejected |
| `E` | Echo Tag | 32 chars | Co-SysOp+ | FTN echomail tag for routing; enter `-` to clear |
| `O` | Origin Address | 32 chars | Co-SysOp+ | FTN origin address; enter `-` to clear |
| `K` | Network | 32 chars | Co-SysOp+ | FTN network name; enter `-` to clear |

### Editing a Field

Press the field's letter. The current value is shown in brackets:

```text
Name [Tech Talk]:
```

- Type a new value and press **Enter** to apply it.
- Press **Enter** with no input to keep the current value.
- Enter a single dash (`-`) to clear an optional text field (those marked "enter `-` to clear" above). Tag, Name and Base Path cannot be cleared.
- Input is truncated to the field's maximum length automatically.

### Sponsor Field Validation

When editing the Sponsor (`S`) field, the entered handle is validated against the user database. If no user with that handle exists, the change is rejected:

```text
User 'Nobody' not found — sponsor unchanged.
```

To remove the sponsor (leave the area with no designated sponsor), enter a single dash (`-`).

### Navigating Between Areas

Co-SysOps and SysOps can press `[` or `]` in the area editor to move to the previous or next area within the conference. If there are unsaved changes, a prompt asks whether to save before switching:

```text
Save changes before switching? (Y/N/ESC=Cancel):
```

This allows editing multiple areas in sequence without returning to the Sponsor Menu each time.

### Saving and Cancelling

| Key | Action |
|-----|--------|
| `Q` | Save all changes to `configs/message_areas.json` and return |
| `ESC` | Discard all changes and return |

Changes are written atomically using a temporary file rename, so a crash or disconnect during save cannot corrupt `message_areas.json`.

## Area Position (Reorder)

Press `P` from the Sponsor Menu to reorder area positions within the current conference. This controls the display order of areas in area lists, newscan, and conference menus.

### How It Works

1. A numbered list of all areas in the current conference is displayed with their current positions.
2. **Select** the area to move by entering its number (1-N).
3. **Place** it by entering the destination position number, or `E` to move it to the end.
4. The area list is renumbered and saved automatically.
5. The menu loops — continue repositioning or press `Q` to return.

```text
-- Area Positions: fsxNet --

 1. FSX_GEN       fsxNet General Chat
 2. FSX_MYS       Mystic BBS Support
 3. FSX_BBS       BBS Discussion

Select area to move (1-3, Q=Quit): 3
Place before (1-3) or E=End: 1

Moved! New order:
 1. FSX_BBS       BBS Discussion
 2. FSX_GEN       fsxNet General Chat
 3. FSX_MYS       Mystic BBS Support

Select area to move (1-3, Q=Quit): Q
```

Position changes are saved to `configs/message_areas.json` immediately after each move. The `position` field on each area record controls display order within its conference.

## ANSI File

The Sponsor Menu header is loaded from:

```text
menus/v3/ansi/SPONSORM.ANS
```

If the file cannot be displayed (missing or read error), the menu continues without the header — a text prompt is always shown.

## Technical Reference

The `sponsor` field and the area's other settings are in
`configs/message_areas.json`; see [Message Areas](messages/message-areas.md)
for the full schema.

### Menu Configuration

The `%` key is wired in `menus/v3/cfg/MSGMENU.CFG`:

```json
{
  "KEYS": "%",
  "CMD": "RUN:SPONSORMENU",
  "ACS": "*",
  "HIDDEN": true,
  "NODE_ACTIVITY": "Sponsor Menu"
}
```

The entry is `"HIDDEN": true` so it does not appear in the menu's command listing; the shipped `MSGMENU.ANS` advertises it instead, inside a `{{SPONSOR}}` region that only sponsors, co-sysops and sysops see.

The sponsor sub-menu is defined in `menus/v3/cfg/SPONSORM.CFG`:

```json
[
  {
    "KEYS": "E",
    "CMD": "RUN:SPONSOREDITAREA",
    "ACS": "*",
    "HIDDEN": false,
    "NODE_ACTIVITY": "Editing Message Area"
  },
  {
    "KEYS": "Q",
    "CMD": "QUIT",
    "ACS": "*",
    "HIDDEN": false
  }
]
```

The `[` (previous area) and `]` (next area) navigation keys are handled internally by `runSponsorMenu` and do not need CFG entries. They are always active within the Sponsor Menu regardless of `SPONSORM.CFG`.

### Implementation Notes

#### Access Check

`CanAccessSponsorMenu(user, area, serverConfig)` in `internal/menu/sponsor_access.go` performs the three-way check, matching the sponsor by account ID (`MessageArea.SponsoredBy`). It is called by both `runSponsorMenu` and `runSponsorEditArea` so neither handler can be reached without passing the gate.

#### Persistence

`MessageManager.SaveAreas()` (`internal/message/manager.go`) serialises all areas to a temp file in the same directory as `message_areas.json`, then renames it into place. This is the same atomic-write pattern used elsewhere in Vision/3 for JSON data files.

#### Vision/2 Lineage

In Vision/2, the `BoardRec.Sponsor` (message areas) and `AreaRec.Sponsor` (file areas) fields stored a sponsor username. The `sponsoron()` function checked `match(curboard.sponsor, unam) OR tempsysop`. Vision/3's `CanAccessSponsorMenu` mirrors this logic, but matches the sponsor's account ID rather than the name (#1020), with `accessLevel` thresholds for sysop/co-sysop.

Vision/2 had no dedicated sponsor menu — sponsor status conferred only the ability to delete and edit others' messages, plus exemption from upload/download ratios. The Sponsor Menu with Edit Area is a Vision/3 enhancement.
