# Generated door menus

The generated door menu draws a door list straight from `doors.json`: every
door the caller may run, grouped into the categories you define, numbered,
paged to fit their terminal and picked with a lightbar or a typed number.
Press **D** on the stock main menu to open it. New doors appear as soon as
they are visible to the caller in `doors.json`.

## Main menu binding

The stock `MAIN.CFG` binds **D** to `RUN:DOORMENU` with ACS `*`. Category and
door access rules still apply. Without categories the picker lists doors directly.

### Upgrading a customized Doors menu

An existing `menus.d/v3/cfg/MAIN.CFG` always controls **D**. If you use the
shipped v3 main menu and have a `DOORSM.CFG`, `DOORSM.MNU`, `DOORSM.ANS`
or `DOORSM.BAR` override in the corresponding `menus.d/v3/` directory,
**D** keeps opening your hand-drawn menu through `GOTO:DOORSM`.
The menu editor shows the same command. No files are rewritten on upgrade.

To switch to the picker, open `MAIN` in `./menuedit`, change the existing
**D** command to `RUN:DOORMENU` and save. This creates an explicit override.
The picker reads `doors.json`. If you still need custom `DOORSM` shortcuts,
bind another key to `GOTO:DOORSM`.

### Direct category entry

`RUN:DOORMENU GAMES` opens the `GAMES` category directly instead of the
category picker; `RUN:DOORMENU:GAMES` and `DOORMENU:GAMES` are the same
command. Direct entry checks the category's access. **Q** or **Esc** exits a
direct category menu; when entered through the category picker, it returns to
the category list. Returning from a door keeps that door selected and
recalculates the page for the current terminal size.

## Categories on a new board

The supplied configuration uses a two-column lightbar and sorts doors by name.
Only categories with a door the caller can see appear in the picker.

| Category | Code | Bundled doors |
| --- | --- | --- |
| Community | `COMMUNITY` | Voting Booth |
| Games | `GAMES` | Empty until you add a game |
| Stats & Info | `INFO` | Last 10 Callers, System Stats, User Stats |
| Examples | `EXAMPLES` | Hello World Example |

If you install ArtVu, assign it to **Community**. For Yankee Trader, choose
**Games**. Neither door ships with the board.

Upgrades preserve your configuration. To adopt these defaults on an existing
board, use **Door Programs → Door Categories** in `./config`, assign each
door under **Door Programs → Doors**, then set **Door Menu Cols** to **2**
under **System Setup → Default Settings**.

## Search

Press **/** on any generated page, type part of a door name, code,
description or category name and press **Enter**. Search ignores case and
covers every visible door the caller can access, even from a category or
statistics menu. Hidden doors and restricted categories stay out of results.

The results use the regular door templates, board sort order, paging and
selection keys. Launch a door by number or code, or press **Enter** on a
highlighted row. Returning from the door keeps the results open. Press **/**
to replace the search, or **Q** or **Esc** to return to the original selection.
The highlight follows the original door or category even if the list changes
order. If that entry disappears, the picker keeps the same row or moves to
the last entry if the list is shorter. Esc or an empty line at the search
prompt cancels the prompt.

Bind `DOORMENU:@SEARCH` or `RUN:DOORMENU @SEARCH` to a key to start at the
prompt. In this case leaving the results returns to the calling menu.
Edit `doorMenuSearchPrompt`, `doorMenuSearch` and `doorMenuNoMatches` in
`./strings` to change the prompt, heading and empty result message.

## A Stats category with built-in reports

In `./config`, open **Door Programs → Door Categories** and add code
`STATS` with the name **Stats**. Under **Doors**, insert a record, select
**Menu Command** as its type, choose the Stats category and enter a single
command. For example, add these records to the array in `configs/doors.json`
if you edit by hand.

```json
[
  {"code": "TOPPOSTERS", "name": "Top Ten Posters", "type": "menu_command", "command": "RUN:TOPTEN posts", "category": "STATS"},
  {"code": "POPULAR", "name": "Most Played", "type": "menu_command", "command": "RUN:DOORMENU @MOSTPLAYED 5", "category": "STATS"},
  {"code": "TERMINAL", "name": "Terminal Info", "type": "menu_command", "command": "RUN:TERMINFO", "category": "STATS"}
]
```

Open the category with `RUN:DOORMENU STATS` or select it in the picker.
A report returns to the same entry. In a statistics list, **Q** or **Esc**
returns to the outer picker. A caller can launch a game from that list.
Search inside the nested list cannot open another statistics picker.

The normal visibility, search, sort and access rules apply. A hand-built
menu can use `DOOR:TOPPOSTERS` directly. Set restrictions on the entry
itself if they must also apply outside the picker. See
[Menu command doors](doors/doors.md#menu-command-doors) for accepted commands.

## Most played, recent and longest

The board counts door launches from `DOOR:CODE`, the generated menu and
`OPENDOOR`. Menu commands never count as plays or appear in the rankings,
even if their code once belonged to a game. `DOORMENU` offers these lists.

| Command | Lists |
| --- | --- |
| `RUN:DOORMENU @MOSTPLAYED` | The doors launched most often |
| `RUN:DOORMENU @RECENT` | The doors anyone launched last |
| `RUN:DOORMENU @MYRECENT` | The doors this caller launched last |
| `RUN:DOORMENU @LONGEST` | The doors with the most play time in all |

Each lists up to **Door Stats Max** doors (10 unless changed). A number after
the name sets it for that command: `RUN:DOORMENU @MOSTPLAYED 5`, from 1 to
100. `DOORMENU:@MOSTPLAYED 5` and `RUN:DOORMENU:@MOSTPLAYED 5` are the same
command. An unknown name or a bad number shows the access-denied string and
logs a warning.

These menus list only doors the caller would find in the normal generated
menu, whatever their category: hidden doors and doors or categories the caller
has no access to are left out. Input, paging and columns work the same.

Play time excludes setup, remote dialing and post-door cleanup.
A launch counts once the door has run, including when the caller hung up,
idled or ran out of time in it. A door that was busy, or that ended in an
error such as a failed connection, is not counted; a native door's nonzero
exit status is not an error. Doors the board runs itself (from the login
sequence, string scripts, menu scripts and viewer doors) are not counted. A
door on a menu's auto-run key (`//`) is; mark it **Hidden** to keep it off the
lists.

The numbers are kept in `door_stats.json` in the data directory: totals per
door, totals per user and door, and the latest 500 launches with user, node,
start time and seconds. Removing a door from `doors.json` removes its
statistics at the next reload or start, and changing a door's code counts as
removing it. If `doors.json` is missing or lists no doors, nothing is removed.

## Setting it up in the config editor

Run `./config`. Three places matter:

- **System Setup → Default Settings** has **Door Menu Mode** (`lightbar` or
  `list`), **Door Menu Sort** (the default ordering), **Door Menu Cols**
  (1 to 4 columns) and **Door Stats Max** (how many doors the
  [statistics menus](#most-played-recent-and-longest) list).
- **Door Programs → Door Categories** adds, edits and deletes categories. Each has a
  **Code**, **Name**, **Description**, **Min Access Level**, **ACS**, **Sort
  Order**, a **Door Sort** that overrides the default inside that category,
  and a **Columns** count that overrides the global one for its door list.
  Renaming a category updates the doors that reference it; deleting one moves
  those doors to Other.
- **Door Programs → Doors** has, on every door, a **Category** picker, a
  **Description** (shown by the `^DS` row placeholder), a **Hidden** flag and a
  manual **Sort Order**. Saving preserves the original order of `doors.json`.

A door has one category. Doors without a category, or referencing an unknown
one, appear under **Other**. Inaccessible doors and categories are omitted, as
are empty categories. A door is inaccessible when the caller fails its own
**Min Access Level** or **ACS** ([Access Control](doors/doors.md#access-control)).
**Hidden** hides a door only from the generated picker; it is not an access
rule, and an explicit `DOOR:CODE` command still runs a hidden door for a
caller who passes its rules. Category access (**Min Access Level** and
**ACS** on the category) governs this picker only: a door in a category the
caller can't see still runs from a `DOOR:CODE` command when its own rules
pass. Launches always check the door's own rules. The picker works out which
doors and categories a caller passes when it opens, when the caller searches
and after each door the caller runs. Changing pages reuses those checks.

No restart is needed. The board checks `config.json` and `doors.json` every
couple of seconds and reloads them, even with callers online, and the menu
reads its settings, `DOORMENU.MNU` and its templates each time it draws.

## Sorting and columns

The default sort is `name`; the alternatives are `code`, `config` (the order
in `doors.json`) and `manual` (ascending **Sort Order**, then code). A
category's own **Door Sort** overrides the default. Categories themselves sort
by **Sort Order**, then name and code. Category codes use the same 1–16
character uppercase slug rules as door codes; `OTHER` is reserved.

**Door Menu Cols** lays the list out in 1 to 4 columns (2 on new boards), and a
category's **Columns** overrides it for that category's door list; the
category picker uses the global setting. Entries are numbered down each
column, and a page that is not full is split evenly across the columns. A
terminal too narrow for the setting gets as many columns as fit, at least 19
characters each, and a row template that spans more than one line always gets
one column.

## Input

Both modes accept the displayed number or a door/category code followed by
Enter. Numbers are global across pages. `[` / `]` or PgUp/PgDn change pages;
Home/End jump to the beginning/end. Press `/` to [search](#search) from any
page. Q or Esc goes back. Q is reserved when the
input is empty; select a code starting with Q using its displayed number.

Lightbar mode also accepts Up/Down and Enter to launch the highlighted entry,
and Left/Right to move between columns. Moving within a page repaints only the
entries involved when the MNU clears the screen (`CLR`); with `CLR` off, or
with multi-line rows, each move redraws the page.
List mode waits for a typed selection followed by Enter. There is no per-user
mode override in this version.

## Menu art and prompts

Customize files in `menus.d/v3/` to preserve changes across upgrades. Each
file resolves through the usual menu-set overlay before shipped files.

- `mnu/DOORMENU.MNU`: `TITLE`, `PROMPT1`, `PROMPT2`, `USEPROMPT`, `CLR`/`CLS`,
  `ACS`, and access-denied `FALLBACK`. Prompts use the normal MCI pipeline.
  `menuedit` lists it with the other menus and edits these fields, saving to
  the overlay. It has no `.CFG`: the entries come from `doors.json`, so
  commands added under F10 are never read.
- `bar/DOORMENUHI.BAR` sets the selected row to bright white on dark cyan
  (DOS attribute 63) and other rows to light gray on black (7). Only the
  first record's colors matter. To use the caller or theme highlight and
  restore template row colors, put an [inherit marker](menus/menu-system.md#per-screen-lightbar-colors)
  in `menus.d/v3/bar/DOORMENUHI.BAR`.
- `templates/DOORMENU.TOP`, `.MID`, `.BOT`: door header, repeated row, footer,
  used for any list without its own per-category art, including **Other** and
  a flat menu.
- `templates/DOORMENU_GAMES.TOP`, `.MID`, `.BOT`: optional per-category art.
  Each missing part independently falls back to the generic file.
- `templates/DOORCAT.TOP`, `.MID`, `.BOT`: category picker art. The shipped
  row shows the number and name; a category's code is not shown but can
  still be typed.
- `templates/DOORMENU.HDR`, `.CHD` (and `DOORMENU_GAMES.*`, `DOORCAT.*`): the
  column heading drawn between the header and the rows, so it matches the
  layout. `.HDR` is used above a one-column list; the first line of `.CHD` is
  repeated over each column of a column layout and cut to the column width.
  Both are optional, and are left out when the list is empty.
- `templates/DOORMENU.COL`, `DOORMENU_GAMES.COL`, `DOORCAT.COL`: the row used
  in a column layout, falling back to `.MID`. Each cell is cut and padded to
  its column, so keep it narrow; the shipped one shows the number and name.
  Keep column titles out of TOP, which is the same in every layout, and put
  them in `.HDR` and `.CHD` instead.

- `templates/DOORSTAT.TOP`, `.MID`, `.BOT`, `.HDR`, `.CHD`, `.COL`: the
  statistics menus. Each missing part falls back to the `DOORMENU` file; the
  shipped set has `.MID` and `.HDR`, which show the numbers. One menu can
  have its own part, such as `DOORSTAT_MOSTPLAYED.TOP`.

Template filenames may also have `.ANS` or `.ans` suffixes. To override a
shipped template, give the overlay copy the same name: an overlay
`DOORMENU.TOP` replaces the shipped `DOORMENU.TOP`, but an overlay
`DOORMENU.TOP.ans` does not (issue #612). Per-category templates are the
exception and prefer the overlay under any suffix. SAUCE metadata is
removed through the shared template reader. Keep these templates as flowing
rows; absolute cursor positioning is unsuitable for a generated list. Avoid
filling the final terminal column to prevent terminal-dependent autowrap.
Header/footer and expanded row heights determine how many entries fit. Very
small screens or art taller than the screen still show at least one entry.

The stock six-line header spans 79 columns. It shows `Main > ^CN` in green
with a bright cyan separator. The category picker uses the menu title for
`^CN`. Inside a category it shows the category name. The Back hint begins
at column 63, leaving 28 columns for the name with a space before the hint.
Keep longer labels in mind when customizing the art.

The stock footers show paging controls only on multi-page lists. If you
override a header, include `[Q/ESC] Back` in your art or add it to the
corresponding footer. Check existing footer overrides for duplicate hints.
The shipped `EXAMPLES` header uses the same design as the generic header.

Per-door custom hotkeys, dimmed locked entries and favourites are not part of this version.

## Technical Reference

### config.json

The menu's global settings and the category list live in `config.json`:

```json
{
  "doorMenuMode": "lightbar",
  "doorMenuSort": "name",
  "doorMenuColumns": 2,
  "doorMenuStatsLimit": 10,
  "doorCategories": [
    {"code": "COMMUNITY", "name": "Community", "description": "Talk with other callers"},
    {"code": "GAMES", "name": "Games", "description": "Door games"},
    {"code": "INFO", "name": "Stats & Info", "description": "Callers and system statistics", "sort_order": 10},
    {"code": "EXAMPLES", "name": "Examples", "description": "Bundled example scripts", "sort_order": 20}
  ]
}
```

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `doorMenuMode` | string | `lightbar` | `lightbar` or `list` |
| `doorMenuSort` | string | `name` | Default door ordering: `name`, `code`, `config` (order in `doors.json`) or `manual` (ascending `sort_order`, then code) |
| `doorMenuColumns` | int | `2` on new boards, `1` if omitted | Columns in a door list and the category picker, 1 to 4 |
| `doorMenuStatsLimit` | int | `10` | Doors listed by a [statistics menu](#most-played-recent-and-longest), 1 to 100 |
| `doorCategories` | array | Four on new boards, none if omitted | The categories, in the shape below. With none defined the menu is flat |

Each entry of `doorCategories`:

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `code` | string | required | 1–16 characters, A-Z, 0-9, `_`, `-`; stored upper case. `OTHER` is reserved and codes must be unique |
| `name` | string | required | Shown by `^NA` in the category picker |
| `description` | string | blank | Shown by `^DS` |
| `min_access_level` | int | `0` | Minimum access level to see the category |
| `acs` | string | blank | ACS string the caller must pass to see the category |
| `sort_order` | int | `0` | Category position in the picker (lower comes first), then name and code |
| `sort` | string | blank (global) | Door ordering inside this category; same values as `doorMenuSort` |
| `columns` | int | `0` (global) | Columns for this category's door list, 1 to 4 |

An invalid value in a hand-edited file does not stop the BBS from starting.
At load, a bad mode, sort, column count or statistics limit falls back to its default; a
category with a bad, reserved or repeated code is dropped; and a door whose
`category` is not a valid code is listed under Other. Each repair is logged
as a warning. The config editor still refuses to save invalid values.

### doors.json

A door can have these additional fields, which supplement its launch
configuration and are documented with the other keys in the
[Door Programs reference](doors/doors.md#generated-menu-fields):

```json
{
  "code": "LORD",
  "name": "Legend of the Red Dragon",
  "category": "GAMES",
  "description": "A fantasy adventure",
  "sort_order": 10,
  "hidden": false
}
```

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `category` | string | blank (Other) | Code of one of `doorCategories` |
| `description` | string | blank | Shown by `^DS` |
| `sort_order` | int | `0` | Position under the `manual` sort |
| `hidden` | bool | `false` | Left out of the generated menu; `DOOR:CODE` still works |

### Menu commands

| CFG command | Effect |
| --- | --- |
| `RUN:DOORMENU` | Opens the category picker, or the flat list when no categories are defined |
| `RUN:DOORMENU GAMES`, `RUN:DOORMENU:GAMES`, `DOORMENU:GAMES` | Opens the `GAMES` category directly; the caller must pass its access |
| `DOORMENU:@SEARCH` | [Search](#search) all doors available to the caller |
| `RUN:DOORMENU @MOSTPLAYED`, `@RECENT`, `@MYRECENT`, `@LONGEST` | Opens a [statistics menu](#most-played-recent-and-longest); a number after the name limits the list |

A hand-written entry in a menu's CFG file looks like:

```json
{"KEYS":"D", "CMD":"RUN:DOORMENU", "ACS":""}
```

### Template placeholders

Row placeholders are `^ID` (number), `^CO` (code), `^NA` (name), `^TY` (door
runtime type), `^DS` (description), and `^CN` (current category name).
`^TI` is the MNU title; `^PG` and `^PT` are current/total pages. Page and title
placeholders work in TOP/MID/BOT; common menu template tokens also work.
When every entry fits on one page, any TOP or BOT line containing `^PG` or
`^PT` is left out, so paging help appears only when there is more than one
page.
Category rows use `^ID`, `^CO`, `^NA`, and `^DS`.

Door rows, in any `DOORMENU` or `DOORSTAT` template, can also show `^LC`
(number of launches), `^TT` (total play time, such as `2h 05m`) and `^LP`
(date last played). They count everyone's launches, except in `@MYRECENT`,
where they are the caller's own.

### Strings

The string table supplies `doorMenuEmpty` (no doors to show), `doorMenuDenied`
(the caller may not see the menu or category) and `doorMenuOther` (the name of
the **Other** category). The statistics menus use `doorMenuMostPlayed`,
`doorMenuRecent`, `doorMenuMyRecent` and `doorMenuLongest` (their headings),
`doorMenuNoStats` (nothing played yet) and `doorMenuNeverPlayed` (`^LP` for a
door nobody has launched). Search uses `doorMenuSearchPrompt` (prompt),
`doorMenuSearch` (heading) and `doorMenuNoMatches` (empty results). Existing
installations get defaults for missing entries.
