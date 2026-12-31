# VPL Scripting

VPL (Vision Programming Language) is ViSiON/3's built-in scripting system. It lets sysops write custom doors, utilities, and interactive features in JavaScript using a BBS-specific API — without external programs, compilers, or dependencies.

## What It Is

VPL scripts are JavaScript files that run inside the BBS process using the `v3.*` API. The engine is powered by [goja](https://github.com/dop251/goja), the same pure-Go JavaScript engine used for [Synchronet JS doors](doors/synchronet-js-doors.md), but with a clean Vision/3-native API instead of Synchronet's compatibility surface.

Each user who runs a VPL script gets their own isolated runtime. Scripts have access to terminal I/O, the user database, message areas, file areas, and persistent storage — all through the `v3.*` namespace.

### VPL vs. Synchronet JS Doors

| | VPL Scripts | Synchronet JS Doors |
|---|---|---|
| API namespace | `v3.*` | `console.*`, `bbs.*`, `user.*` |
| Purpose | Custom Vision/3 features | Run existing Synchronet games |
| Color codes | Vision/3 pipe codes (`\|07`, `\|15`) | Synchronet Ctrl-A codes |
| Door type | `v3_script` | `synchronet_js` |
| External files needed | None | Synchronet exec/load libraries |

Both use the same underlying JavaScript engine (goja) and the same session isolation model.

## Why It's Useful

- **No external tools** — scripts run inside the BBS process, no compilation or external runtime needed
- **Full BBS access** — read/write users, post messages, search files, persist data
- **Familiar language** — JavaScript (ES5.1+ with classes, arrow functions, template literals)
- **Per-user isolation** — each session gets its own runtime, no shared state leaks
- **Hot reload** — edit a script file, run it again immediately. No restart required
- **Persistent storage** — built-in key-value store for script data

### Common Use Cases

- Oneliners wall
- Voting booths
- Auto-message of the day
- System statistics displays
- Top callers / top posters
- Last 10 callers
- Custom user surveys
- BBS-specific mini-games
- Automated maintenance tasks

## Directory Structure

```
scripts/                       Root for all VPL scripts
├── data/                      Persistent data (v3.data storage)
│   ├── hello.json             Auto-created per-script JSON stores
│   └── voting.json
├── door-data/                 Data of doors that have their own folder
│   └── vote/
│       └── voting.json
└── examples/                  Shipped example scripts
    └── hello.js
```

| Path | Purpose |
|------|---------|
| `scripts/` | Place your `.js` script files here. Organize freely with subdirectories. |
| `scripts/data/` | Automatic storage for `v3.data` and the sandbox for `v3.fs`. Each script gets a JSON file named after the script (e.g., `voting.json` for `voting.js`). Do not edit these manually while the BBS is running. See [How the store is kept on disk](#how-the-store-is-kept-on-disk) for what happens to a damaged or read-only store. |
| `scripts/door-data/` | One folder for each door with a **Data Folder**. See [Data Folder](#data-folder). |
| `scripts/examples/` | Shipped example scripts for reference. |

## Adding a VPL Script

### 1. Write the Script

Create a `.js` file in `scripts/` (or a subdirectory):

```javascript
// scripts/greeting.js
v3.console.clear();
v3.console.println("|11Welcome, |15" + v3.user.handle + "|11!");
v3.console.println("|07You have called |15" + v3.user.timesCalled + "|07 times.");
v3.console.println("|07There are |15" + v3.users.count() + "|07 users registered.");
v3.console.pause();
```

### 2. Add to doors.json

Add an entry to `configs/doors.json`:

```json
{
    "code": "GREETING",
    "name": "Greeting Script",
    "type": "v3_script",
    "script": "greeting.js",
    "working_directory": "scripts"
}
```

Or use the **Configuration Editor** (`./config`, section 7 — Door Programs → Doors) and select "VPL Script" as the door type.

#### Door Config Fields

| Field | Required | Description |
|-------|----------|-------------|
| `code` | Yes | Unique internal code used in `DOOR:CODE` menu commands (uppercase; A-Z, 0-9, `_`, `-`; max 16 chars) |
| `name` | Yes | Display name shown to users (free-form, case preserved) |
| `type` | Yes | Must be `"v3_script"` |
| `script` | Yes | Script filename, relative to `working_directory` |
| `working_directory` | Yes | Directory containing the script |
| `args` | No | Array of arguments available as `v3.args` in the script |
| `single_instance` | No | If `true`, only one node can run this door at a time |
| `min_access_level` | No | Minimum user access level required (0 = no restriction) |
| `acs` | No | ACS string the caller must also pass. See [Access Control](doors/doors.md#access-control) |
| `max_run_minutes` | No | Wall-clock limit on one run, in minutes. `0` (default) is 30 minutes; `-1` is no limit. See [Run Time Limit](#run-time-limit) |
| `all_message_areas` | No | If `true`, the script reads and posts in every message area. Off, it has the caller's own access. See [Message Area Access](#message-area-access) |
| `data_folder` | No | The door's own folder for what its script saves. Blank (default) is `scripts/data/`, which scripts share. See [Data Folder](#data-folder) |
| `allowed_hosts` | No | Servers the script may connect to with `v3.http` and `v3.ws`, and headers to add for each. Off unless set. See [Allowed Hosts](#allowed-hosts) |

#### Message Area Access

A script acts for the caller who runs it, so `v3.message` gives it the message
areas that caller may use in the menus: it reads where they pass the area's
**ACS Read** and posts where they pass its **ACS Write**. Private mail in
`PRIVMAIL` needs neither, as on the Email Menu.

Some scripts work for the board instead, such as a game that posts its scores
in an announcements area callers can only read. Give such a door
`"all_message_areas": true` (**All Msg Areas** in the Configuration Editor).
It then uses every area, whoever the caller is, so don't let it show callers
messages from areas they can't read. Other callers' private mail stays hidden
from it all the same.

#### Data Folder

Scripts normally save in `scripts/data/`, and share it. Any of them can read, change or delete the files there with `v3.fs`, and two scripts with the same file name use the same `v3.data` store, even if they are in different directories.

Give a door `"data_folder": "vote"` (**Data Folder** in the Configuration Editor) and its script saves in `scripts/door-data/vote/` instead, both `v3.data` and `v3.fs`. The script itself doesn't change. Scripts in other folders, and scripts with none, can't open what is in there through the `v3` functions, and this script can't open anything in `scripts/data/`.

- The name is up to 32 letters, digits, `-` and `_`, starting with a letter or digit. It is used in lower case. A door with a name that can't be used doesn't run, and the log says why.
- Doors with the same data folder share it. Use this for doors that belong together, such as a game and its score list.
- Leave it blank for a script that reads another script's files, or files you keep in `scripts/data/` for it.
- Back up `scripts/door-data/` along with `scripts/data/`.

**Moving a door that already has data:** the BBS doesn't move anything, as it can't tell which files in `scripts/data/` belong to which script. With nobody in the door:

1. Create `scripts/door-data/<folder>/`.
2. Copy the script's store into it: `scripts/data/voting.json` for `voting.js`. Copy any files the script reads or writes with `v3.fs` too, with their subdirectories.
3. Set **Data Folder** and run the door to check it.

If you skip step 2 the script starts with no data. Its old store is left as it was, and the log says `script data folder has no store yet` with both paths each time the script runs, until it saves something.

Scripts in one BBS process are not walled off from each other's memory or from the machine as separate programs would be, so a data folder keeps scripts from mixing up their data. It isn't a reason to run a script you don't trust.

#### Allowed Hosts

A script can reach a remote API with [`v3.http`](#v3http), or hold a live connection with [`v3.ws`](#v3ws), but only on the servers its door lists in `allowed_hosts`:

```json
{
    "code": "WEATHER",
    "name": "Local Weather",
    "type": "v3_script",
    "script": "weather.js",
    "working_directory": "scripts",
    "allowed_hosts": [
        {
            "url": "https://api.example.com",
            "headers": { "Authorization": "Bearer YOUR-KEY" }
        },
        { "url": "http://10.0.0.5:7878" }
    ]
}
```

- `url` is `http://` or `https://`, the host, and a port if it isn't the usual 80 or 443. An international name is written in its `xn--` form. It takes no path and no wildcards: `https://api.example.com` does not allow `http://api.example.com` or `https://www.example.com`. An entry that isn't valid is ignored, with a warning in the log.
- The same entry allows WebSocket connections: `https://` covers `wss://`, and `http://` covers `ws://`.
- `headers` are added to every request to that server, over any the script sets. The script can't read them, so keep API keys and passwords here instead of in the script. A server that repeats request headers in its answer would still show them to the script.
- A server on your own network is reachable once it is listed. List only what the script needs.

**Allowed Hosts** in the Configuration Editor edits the list of servers. Headers are set in `configs/doors.json`, and a server that stays on the list keeps them. When the file holds a key or password, let only the BBS user read it (`chmod 600 configs/doors.json`). Use `https://` for any server outside your own network, since `http://` sends the headers unencrypted.

#### Run Time Limit

A script is stopped once it has run for **max_run_minutes** (**Max Run Mins** in the Configuration Editor), 30 minutes unless set. The limit is wall-clock time from the moment the script starts, not CPU time: a script waiting for the caller to press a key uses it up just as a busy one does. It is there to end a script that has gone wrong, such as one stuck in a loop.

Raise it for a script callers stay in for a long time, such as a reader or a game. Set it to `-1` for no limit. Whatever the setting, the script still ends when the caller is idle for their idle timeout, runs out of time, or hangs up, as every door does. CoSysOps and above have no idle timeout or time limit, so with `-1` a sysop's script runs until it ends or the sysop hangs up.

```json
{
    "code": "READER",
    "name": "Text Reader",
    "type": "v3_script",
    "script": "reader.js",
    "working_directory": "scripts",
    "max_run_minutes": 240
}
```

A change takes effect the next time the script is run.

### 3. Add to a Menu

Add a command entry to your menu's `.CFG` file (e.g., `menus/v3/cfg/DOORSM.CFG`):

```json
{
    "KEYS": "G",
    "CMD": "DOOR:GREETING",
    "ACS": "*",
    "HIDDEN": false,
    "NODE_ACTIVITY": "Running Greeting Script"
}
```

The user presses `G` from the doors menu, the script runs, and when it exits the menu redisplays automatically.

### 4. Test It

Connect to the BBS, navigate to the doors menu, and select the key you assigned. The script runs immediately — no restart needed. Edit the `.js` file and run it again to see changes.

## Terminal capabilities

VPL reads `v3.session.terminal`. Synchronet JavaScript doors read the ViSiON/3 extension `console.v3_terminal`. Both objects contain the optional [terminal detection fields](doors/doors.md#doordropini) for this connection. Values are strings and an absent field is `undefined`. Compare with `"1"` explicitly because JavaScript treats `"0"` as true. Changing the script object has no effect on the session.

```js
var terminal = v3.session.terminal;
if (terminal.TERM_SIXEL === "1" && Number(terminal.TERM_PIXEL_COLS) >= 640) {
    v3.console.println("Sixel graphics available at 640 pixels or wider.");
}
```

## Script Arguments

Pass arguments to scripts via the `args` field in `doors.json`:

```json
{
    "name": "VOTING",
    "type": "v3_script",
    "script": "voting.js",
    "working_directory": "scripts",
    "args": ["topic1", "Best BBS Software"]
}
```

Access them in the script:

```javascript
var topic = v3.args[0];   // "topic1"
var title = v3.args[1];   // "Best BBS Software"
```

A script can also run in place of a string from `strings.json`, by setting the string's value to
`!door`. Its `v3.args` then carry the string's words and values after the door's own `args`; see
[Scripts and files in place of text](advanced/string-editor.md#scripts-and-files-in-place-of-text).

## Example: hello.js

The shipped example script demonstrates all major API areas:

```javascript
v3.console.clear();
v3.console.println("|09========================================");
v3.console.println("|11  Welcome to Vision/3 VPL Scripting!");
v3.console.println("|09========================================");

// Session info
v3.console.println("|07BBS Name:     |15" + v3.session.bbs.name);
v3.console.println("|07Node:         |15" + v3.session.node);

// Current user info
v3.console.println("|07Hello, |15" + v3.user.handle + "|07!");
v3.console.println("|07Access Level: |15" + v3.user.accessLevel);

// User database
v3.console.println("|07Total Users:  |15" + v3.users.count());

// Persistent storage
var visits = v3.data.update("visitCount", function (count) {
    return (count || 0) + 1;
});
v3.console.println("|07Visit #|15" + visits);

// Interactive input
if (v3.console.yesno("|07Leave a message")) {
    v3.console.print("|07Message: |15");
    var msg = v3.console.getstr(60);
    v3.console.println("|10You said: |15" + msg);
}

v3.console.pause();
```

## Programming Reference

All VPL APIs are accessed through the `v3` global object. Functions that fail silently return `null`, `undefined`, `0`, or an empty string/array as noted. Functions that encounter serious errors (e.g., database write failures) throw a JavaScript error that can be caught with `try/catch`. An error the script does not catch ends the script: the caller sees the door error message and the log records `V3 script error` with the reason.

### Limits

Calls that move data between a script and the BBS have size limits, so a script that has gone wrong cannot fill the disk, the data store or other callers' screens, or build a huge string in memory. A call over a limit throws an error naming the call, the size and the limit, such as `v3.fs.write: content is 5.2 MB, over the 4 MB limit`; nothing is cut short without the script knowing. Like any error, it can be caught with `try/catch`.

| Call | Limit |
|------|-------|
| `v3.fs.read` | A file of up to 4 MB |
| `v3.fs.write`, `v3.fs.append` | Up to 4 MB a call; `append` also refuses to grow a file past 4 MB. The file is left as it was. Two nodes appending to the same file at the same moment can take it a little past 4 MB |
| `v3.fs.list` | Up to 10,000 entries in one directory |
| `v3.data.set`, `v3.data.update`, `v3.data.delete` | The store file may be up to 4 MB. A change that would leave it larger is refused and the previous store is kept. A store already over 4 MB (from before this limit, or edited by hand) can still be read and made smaller |
| `v3.message.post`, `v3.message.postPrivate` | `to` up to 35 characters, `subject` up to 71, `body` up to 64 KB. The FidoNet packet header holds To and subject in 36 and 72 bytes that end in a NUL, so a post within these limits can travel to an echo or netmail area without being cut. In a netmail area, a `to` of `Name@zone:net/node` counts only `Name`, since the address is split off when it is sent; anywhere else the whole `to` counts |
| `v3.nodes.send`, `v3.nodes.broadcast` | A page of up to 255 characters |
| `v3.util.padLeft`, `padRight`, `center` | A width of up to 4096 |
| `v3.http` calls | A request body of up to 1 MB, a response of up to 4 MB once decompressed, and a `timeout` of up to 60 seconds. The sysop can change these |
| `v3.ws` connections | 4 open at once, messages of up to 256 KB each way, and 32 messages waiting to be received on each. The sysop can change these |

The limits on `v3.http` and `v3.ws` are the defaults. They are set for the whole board in [System Setup → Script Networking](configuration/configuration.md#field-reference), which also explains how much memory they allow.

There is no limit on the total size of `scripts/data/` or of a door's [data folder](#data-folder).

#### What these limits don't cover

- **Memory.** Scripts run inside the BBS process, and there is no per-script memory limit. The limits above stop the BBS from handing a script, or taking from it, more than it should, but a script can still build large values of its own (`"x".repeat(1e9)`). Trust the scripts you install as you would any door.
- **Waiting inside a call.** The [run time limit](#run-time-limit), the caller's idle timeout and time limit, and a hang-up stop a script between its own steps, and interrupt `v3.console` input, `v3.util.sleep`, `v3.http` requests and `v3.ws` calls at once. A call that is busy inside the BBS finishes first. These can take a while:
  - `v3.data` calls wait their turn while another node saves the same store, and read and write the whole file.
  - `v3.file.search` reads every file area; `v3.file.list` and `v3.users.list` read every record they return.
  - `v3.message.post` waits for the message base's lock.
  - `v3.fs` calls on a slow or network disk.

  A hang-up is noticed by reading the caller's input. A script that stands in for a prompt reads only when it asks for a key, so there a hang-up during a `v3.http` or `v3.ws` call goes unnoticed until the call returns. Keep timeouts short in those.

### v3.args

Array of string arguments passed via the `args` field in `doors.json`.

```javascript
v3.args[0]   // first argument
v3.args[1]   // second argument
v3.args.length
```

### exit()

`exit()` is the one global function outside the `v3` object. It ends the script at once and returns the caller to the menu as a normal door exit.

| Function | Description |
|----------|-------------|
| `exit()` | Stop the script. The door returns to the menu as if the script had run to its end |
| `exit(code)` | Same, with a numeric code. A non-zero code is written to the log as `V3 script exited with non-zero code`; the caller sees no difference |

`exit()` cannot be caught: `try`/`catch`/`finally` blocks do not run, and calling it from inside a nested function still stops the whole script. Scripts also stop when they reach their [run time limit](#run-time-limit) (30 minutes unless the door sets `max_run_minutes`), and when the caller disconnects; neither counts as an error.

---

### v3.console

Terminal input/output. Output functions accept Vision/3 pipe codes (`|07`, `|15`, `|B0`, etc.) where noted.

#### Output

| Function | Description |
|----------|-------------|
| `write(text)` | Raw output, no pipe-code processing |
| `writeln(text)` | Raw output + newline, no pipe-code processing |
| `print(text)` | Output with pipe-code processing |
| `println(text)` | Output with pipe-code processing + newline |
| `clear()` | Clear screen and move cursor to top-left |
| `cls()` | Alias for `clear()` |
| `gotoxy(x, y)` | Move cursor to column `x`, row `y` (1-based) |
| `color(fg)` | Set foreground color by pipe-code number (0–15) |
| `color(fg, bg)` | Set foreground and background color |
| `reset()` | Reset all terminal color/style attributes |
| `center(text)` | Print text centered on screen (pipe-code aware) + newline |

Text is sent in the caller's encoding: UTF-8 terminals receive UTF-8, and CP437 terminals receive the CP437 character for each one (`─` becomes byte `0xC4`). A character CP437 has no equivalent for, such as `€`, is shown as `?`.

#### Input

| Function | Returns | Description |
|----------|---------|-------------|
| `getkey()` | `string` | Wait for a single keypress, returns the character |
| `getkey(timeout_ms)` | `string` | Wait up to `timeout_ms` milliseconds. Returns `""` on timeout |
| `readkey()` | `string` | Like `getkey()`, but arrows, paging and function keys come back by name (`"UP"`, `"PGDN"` ...) instead of being discarded. See [Reading special keys](#reading-special-keys) |
| `readkey(timeout_ms)` | `string` | Wait up to `timeout_ms` milliseconds for a key to start. Returns `""` on timeout |
| `getstr(maxlen)` | `string` | Read a line of input up to `maxlen` characters |
| `getstr(maxlen, opts)` | `string` | Read with options object (see below) |
| `getnum(max)` | `number` | Read a number. Clamps to `max` if exceeded. Returns `0` on empty input |
| `yesno(prompt)` | `boolean` | Display prompt with `(Y/n)?` — returns `true` unless user presses N |
| `noyes(prompt)` | `boolean` | Display prompt with `(N/y)?` — returns `true` (No) unless user presses Y |
| `pauseAfter()` | — | Request the board’s configured pause once the door finishes successfully. The script continues until it returns. Available in ordinary VPL doors, including login doors. Check for this method before use on older builds or in prompt and menu scripts. |
| `pause()` | — | Display `[Press any key]` and wait for keypress |

**getstr options object:**

```javascript
v3.console.getstr(40, { echo: false });    // hidden input (passwords)
v3.console.getstr(20, { upper: true });    // force uppercase
v3.console.getstr(5, { number: true });    // digits only
```

| Option | Type | Default | Description |
|--------|------|---------|-------------|
| `echo` | boolean | `true` | Set to `false` to hide input (password entry) |
| `upper` | boolean | `false` | Force input to uppercase |
| `number` | boolean | `false` | Accept digits only |

`getnum()` with no `max` accepts up to ten digits. `getstr()` with no `maxlen` accepts 128 characters.

**Typed characters are decoded for you.** Scripts always see Unicode strings, whatever the caller's terminal sends. On a CP437 terminal each typed byte is mapped to its Unicode character (`0xAB` becomes `½`), and on a UTF-8 terminal the bytes of one character are assembled into it even when they arrive in separate reads. The echo goes back in the caller's own encoding, `maxlen` counts characters rather than bytes, and backspace removes a whole character. A malformed UTF-8 sequence, or a CP437 byte with no Unicode equivalent, is dropped. `getkey()` returns `""` for an escape sequence it discards (arrow keys and the like) and on timeout or disconnect.

#### Reading special keys

`getkey()` swallows the escape sequences terminals send for arrows and the
like, which suits a script that only wants typed characters. For a lightbar,
a pager or a game, use `readkey()`, which returns those keys by name:

| Key | `readkey()` returns |
|-----|---------------------|
| Arrows | `"UP"`, `"DOWN"`, `"LEFT"`, `"RIGHT"` |
| Home, End | `"HOME"`, `"END"` |
| Page Up, Page Down | `"PGUP"`, `"PGDN"` |
| Insert, Delete | `"INS"`, `"DEL"` |
| F1 to F12 | `"F1"` ... `"F12"` |
| Shift-Tab | `"BACKTAB"` |
| Esc | `"ESC"` |
| Enter | `"\r"` |
| Backspace | `"\x08"` or `"\x7f"`, as the terminal sends it |
| Anything else | the character, as from `getkey()` |

`readkey()` reads keys with the same table as the message editor, so the
two always agree: the common sequences from xterm, VT100/VT220, rxvt and
SyncTERM, including cursor keys in application mode. Shift, Ctrl and Alt held
with an arrow are ignored (Ctrl-Up is `"UP"`). A sequence that is not a key is
skipped. Because Esc is also the first byte of every sequence, a lone Esc is
held for half a second, as in the editor, in case the rest is still on its
way over a slow link, so Esc reads a little slower than other keys. A key
pressed right after Esc that is not part of a sequence is the next key, as
in the editor: Esc then Q reads as `"ESC"`, then `"Q"`. An escape sequence
cut short, or one that never ends, also reads as `"ESC"`. With a timeout, the
hold ends at the timeout too, so `readkey(timeout_ms)` returns within
`timeout_ms`; a lone Esc that arrives just before it reads as `"ESC"`.

```javascript
var row = 0;
for (;;) {
    var k = v3.console.readkey();
    if (k === "UP" && row > 0) row--;
    else if (k === "DOWN") row++;
    else if (k === "\r") break;           // Enter picks the row
    else if (k === "ESC" || k === "q") exit();
    // ... redraw the bar at row
}
```

#### Properties

| Property | Type | Description |
|----------|------|-------------|
| `width` | number | Terminal width in columns |
| `height` | number | Terminal height in rows |

---

### v3.session

Read-only session and BBS information.

| Property | Type | Description |
|----------|------|-------------|
| `node` | number | Current node number |
| `startTime` | number | Session start time (Unix timestamp) |
| `timeLeft` | number | Seconds remaining in session (dynamic, recalculated on each access) |
| `online` | boolean | `true` if user is still connected (dynamic) |

#### v3.session.bbs

| Property | Type | Description |
|----------|------|-------------|
| `name` | string | BBS name |
| `sysop` | string | SysOp name |
| `version` | string | Vision/3 version string |

#### v3.session.user

Read-only snapshot of the current user taken at session start.

| Property | Type | Description |
|----------|------|-------------|
| `id` | number | User ID |
| `handle` | string | User handle |
| `realName` | string | Real name |
| `accessLevel` | number | Access level |
| `timesCalled` | number | Total login count |
| `location` | string | User location |
| `screenWidth` | number | Terminal width |
| `screenHeight` | number | Terminal height |

> **Note:** `v3.session.user` is a static snapshot. For live values, use `v3.user` instead.

---

### v3.prompt

For a script run in place of a `strings.json` value (see
[Scripts and files in place of text](advanced/string-editor.md#scripts-and-files-in-place-of-text)).
When that value is a prompt, the script can answer it, and the BBS then skips reading an answer
from the caller.

| Member | Type | Description |
|--------|------|-------------|
| `kind` | string | The prompt the script stands in for: `"yesno"`, `"pause"`, `"menu"`, or `""` when the value is not a prompt, or the script was started from a menu |
| `answer(value)` | function | Hands `value` back as the prompt's answer. Calling it again replaces the earlier answer. Outside a prompt it is ignored |

| Kind | What `answer` takes | Without an answer |
|------|---------------------|-------------------|
| `yesno` | `true`/`false`, or a string reading `yes`, `no`, `y` or `n` in any case. Anything else is logged and ignored | The BBS draws its Yes/No lightbar after the script and reads the answer |
| `pause` | Anything, or `answer()` with no argument | The BBS waits for Enter after the script |
| `menu` | A string: `GOTO:NAME` goes to menu `NAME`, `LOGOFF` ends the call, and anything else is the command line the caller would have typed (`W`, `MR`, an empty string for Enter). Anything but a string is logged and ignored | The BBS reads the caller's command after the script |

The `menu` kind is the default prompt (`defPrompt`) of a menu without a lightbar, as the main run
loop shows it, and a script a menu's `SCRIPT` names (see [v3.menu](#v3menu)); the sponsor, door and twit-list menus draw the same prompt but read the command
themselves, so a script there sees kind `""`. A `GOTO:` to a menu that does not exist, or whose
screen file cannot be read, is logged and the caller is asked for a command as usual; one to a menu
the caller's access does not allow shows the access-denied string and does the same, rather than
logging the caller off as reaching such a menu by a command would. The menu's own ACS and
password checks run when it is entered, as for any `GOTO:`.

```javascript
// confirm.js — a Yes/No prompt drawn as a lightbar of our own
if (v3.prompt.kind === "yesno") {
    v3.console.println("|15" + v3.args.join(" "));
    v3.prompt.answer(v3.console.yesno("|07Sure"));
} else {
    v3.console.println("|07" + v3.args.join(" "));
}
```

```javascript
// prompt.js — a main-menu prompt with a shortcut of its own
v3.console.print("|15Command: ");
if (v3.prompt.kind === "menu") {
    // Read the whole command: menus take multi-key commands such as MR.
    var cmd = v3.console.getstr(10);
    if (cmd === "?") { v3.prompt.answer("GOTO:HELP"); }
    else { v3.prompt.answer(cmd); }
}
// With any other kind the BBS reads the command itself after the script,
// so reading here would swallow it.
```

An answer counts only when the script runs to its end: a script that answers and then throws, or
is ended by a disconnect or the time limit, leaves the prompt to the BBS. When a script answers,
the BBS prints nothing more for the prompt, so the script should leave the cursor where the caller
expects it, normally at the start of a new line.

---

### v3.menu

For a script a menu's `.MNU` names in `SCRIPT` (see
[Scripted Menus](menus/scripted-menus.md), which sets one up step by step). The script runs each time the
menu is shown, in place of the menu's `.ANS` screen and prompt, with `v3.prompt.kind` set to
`"menu"`, and answers with the caller's choice through `v3.menu.command`. For explicit navigation or logoff, use `v3.prompt.answer` as described above. Other scripts have no `v3.menu`.

| Member | Type | Description |
|--------|------|-------------|
| `command(text)` | function | Pass a string through ordinary menu command matching. Keys such as `LOGOFF` and `GOTO:NAME` keep their configured actions. The last call to this function or `v3.prompt.answer` wins. |
| `items` | array | The commands the caller may choose, in `.CFG` order, each `{key, label, activity}`: `key` is the first of the command's `KEYS`, `label` its `LABEL` (or `NODE_ACTIVITY` without one), and `activity` its `NODE_ACTIVITY`. Commands the caller's access does not allow, `HIDDEN` commands and the `//` and `~~` entries are left out |

The menu shows its own screen and prompt instead when the door is missing, is not a `v3_script`
door, has no script file or refuses the caller, and when the script fails or ends without an answer
(or answers with an empty command). The
menu's ACS, password and `//` commands are checked and run before the script, as they are before
the screen.

```javascript
// menu.js — a menu drawn as a list of its commands
v3.console.cls();
v3.menu.items.forEach(function (item) {
    v3.console.println("|08[|15" + item.key + "|08] |07" + item.label);
});
v3.console.print("|15Choice: ");
v3.menu.command(v3.console.getstr(10));
```

---

### v3.user

Current user with live accessor properties and write support. All properties reflect the current in-memory state.

#### Properties (read-only)

| Property | Type | Description |
|----------|------|-------------|
| `id` | number | User ID |
| `handle` | string | User handle |
| `realName` | string | Real name |
| `accessLevel` | number | Access level |
| `timesCalled` | number | Total login count |
| `location` | string | User location |
| `messagesPosted` | number | Total messages posted |
| `uploads` | number | Number of uploads |
| `downloads` | number | Number of downloads |
| `filePoints` | number | File points balance |
| `validated` | boolean | Whether user is validated |

#### Methods

| Function | Description |
|----------|-------------|
| `set(field, value)` | Update a writable field. Changes are held in memory until `save()` |
| `save()` | Persist changes to the user database. Throws on error |

**Writable fields for `set()`:**

| Field | Type | Description |
|-------|------|-------------|
| `"realName"` | string | User's real name. A new name with a `\|` in it is refused, as at signup |
| `"location"` | string | User's location |
| `"screenWidth"` | number | Terminal width preference, held to 80–255 |
| `"screenHeight"` | number | Terminal height preference |

```javascript
v3.user.set("location", "New York, NY");
v3.user.save();
```

A `realName` value is checked before it is accepted, the same way the new-user application checks it: after trimming it must not be empty, must be at least 4 characters, and must contain a space. A value that fails is ignored rather than stored. Nothing is thrown, the old name stays, and the log records `script set('realName') rejected` with the reason (not the value). This stops a script from blanking a real name, which would switch off real-name-only areas for that user everywhere. An unknown field name is ignored silently.

---

### v3.users

Read-only access to the user database. Returns safe fields only — no passwords or private data.

| Function | Returns | Description |
|----------|---------|-------------|
| `get(handle)` | object \| `null` | Look up user by handle |
| `getByID(id)` | object \| `null` | Look up user by numeric ID |
| `count()` | number | Total registered user count |
| `list()` | array | All users (safe fields only) |

**User object fields** (returned by `get`, `getByID`, `list`):

| Field | Type |
|-------|------|
| `id` | number |
| `handle` | string |
| `realName` | string |
| `accessLevel` | number |
| `timesCalled` | number |
| `location` | string |
| `messagesPosted` | number |
| `uploads` | number |
| `downloads` | number |
| `filePoints` | number |
| `validated` | boolean |
| `lastLogin` | number (Unix timestamp) |
| `previousLogin` | number (Unix timestamp, `0` if never) |
| `createdAt` | number (Unix timestamp) |

#### `lastLogin` vs `previousLogin`

`lastLogin` is **the current session**, not the caller's previous visit. It is
stamped at authentication, before any script runs, so it always reads as "a
moment ago".

To ask *"what is new since this user was last here?"* — a custom newscan, a
bulletin gate, a welcome-back banner — compare against `previousLogin`:

```javascript
// Right: finds everything posted since the caller was last on.
var fresh = items.filter(function (i) { return i.postedAt > user.previousLogin; });

// Wrong: lastLogin is this session, so this is always empty.
var none = items.filter(function (i) { return i.postedAt > user.lastLogin; });
```

The failure is silent — the second form returns an empty list rather than an
error — which is what made the same mistake go unnoticed in the BBS itself for
system news, the rumors newscan, and the `|LCALL` display placeholder.

`previousLogin` is **`0`** for a caller with no previous visit. That is falsy,
so `if (user.previousLogin)` reads naturally, and it is early enough that a
`>` comparison treats everything as new — the right answer for a first-time
caller.

---

### v3.data

Per-script persistent key-value storage. Data is stored as JSON in `scripts/data/<script-name>.json`, or in the door's [data folder](#data-folder) if it has one. Values must be JSON-serializable (strings, numbers, booleans, arrays, plain objects).

| Function | Returns | Description |
|----------|---------|-------------|
| `get(key)` | any \| `undefined` | Read a value by key |
| `set(key, value)` | — | Write a value (creates the file if needed) |
| `update(key, fn)` | any | Change a value that other nodes may be changing too. See [Changing a shared value](#changing-a-shared-value) |
| `delete(key)` | — | Remove a key |
| `keys()` | array | Array of all keys in the store |
| `getAll()` | object | Entire store as a key-value object |

```javascript
// Track visit count
var count = v3.data.update("visits", function (visits) {
    return (visits || 0) + 1;
});

// Store complex data
v3.data.set("lastVisitor", {
    handle: v3.user.handle,
    time: Date.now()
});

// Clean up
v3.data.delete("oldKey");
```

#### Changing a shared value

Use `update()` for counters, polls, lists and anything else where the new value depends on the old one. With `get()` and then `set()`, two callers can read the same value, and the second `set()` writes over the first caller's change.

`update(key, fn)` calls `fn` with the current value, or `undefined` when the key is not set, and saves what it returns. It returns the saved value.

```javascript
v3.data.update("lines", function (lines) {
    lines = lines || [];
    lines.push(v3.user.handle + " was here");
    return lines;
});
```

- If another node changes the value while `fn` runs, nothing is saved and `fn` runs again with the new value. Ask the caller for input before `update()`, not inside `fn`.
- If `fn` returns nothing, the store is left alone and `update()` returns the current value.
- If `fn` throws, the store is left alone and the error reaches the script.
- `fn` must not change its own key with `set()` or `delete()`. After 100 tries `update()` throws `"<key>" kept changing`.

#### How the store is kept on disk

Every `v3.data` call reads the whole JSON file and, for `set()`, `update()` and `delete()`, writes it back. Several nodes running the same script take turns, so callers saving different keys at once keep each other's changes. For the same key, see [Changing a shared value](#changing-a-shared-value). The rules below decide what a sysop sees when something is wrong with the file itself.

| Situation | What happens |
|-----------|--------------|
| No store file yet | Reads return `undefined` or an empty set; the first `set()` creates the directory and the file |
| File is not valid JSON, or is JSON but not an object (`null`, a list, a number) | Every `v3.data` call throws `decode script data <path>`. The damaged file is left exactly as it is, so a `set()` cannot wipe what was there. Fix the JSON by hand with the BBS stopped, or move the file aside to start fresh |
| File cannot be read (permissions, or a symbolic link that points nowhere) | Every call throws `read script data <path>`. A dangling link is reported, not treated as an empty store |
| File is read-only for the BBS user | Reads work; `set()`, `update()` and `delete()` throw `open script data for writing <path>: permission denied` |
| File is a symbolic link | Reads follow the link; `set()`, `update()` and `delete()` throw `cannot safely replace script data at a symbolic link`. Replace the link with a real file |
| File belongs to another user or group, or carries a file-specific ACL (POSIX ACL on Linux, extended ACL on macOS, custom DACL on Windows) | Reads work; `set()`, `update()` and `delete()` throw `cannot safely replace script data ...`. The BBS will not rewrite a file whose access rules it cannot carry over to the new copy |
| Operating system other than Linux, macOS or Windows | New stores can be created, but updating an existing one throws `safe script data replacement is unsupported on this platform` |
| A change would leave the file over 4 MB | `set()`, `update()` or `delete()` throws `the data store is ..., over the 4 MB limit` and the previous store is kept. A store already over 4 MB can still shrink. See [Limits](#limits) |

Writes are atomic: the new contents go to a temporary file in the same directory and then replace the store in one step, so a crash or power cut mid-save leaves either the old file or the new one, never a half-written one. An existing store keeps its permission bits across saves. A new store is created with mode `0644` less the process umask, so a board run under a restrictive umask gets correspondingly tighter files.

> **Note:** All of these errors are ordinary JavaScript exceptions. A script that wraps its `v3.data` calls in `try/catch` can tell the caller what went wrong; one that does not simply ends with the door error message, and the reason is in the BBS log.

---

### v3.message

Message area access — read, post, and search messages.

| Function | Returns | Description |
|----------|---------|-------------|
| `areas()` | array | List the message areas the caller may read |
| `area(tag)` | object \| `null` | Get a message area by tag |
| `count(areaID)` | number | Message count in an area |
| `get(areaID, msgNum)` | object \| `null` | Get a specific message. Private mail the caller neither sent nor received comes back as `null`, as in the message reader |
| `newCount(areaID)` | number | Unread message count for the current user |
| `post(areaID, opts)` | number | Post a message, returns message number. Throws on error. Signed with the caller's handle, or their real name in a real-name-only area, exactly as the message editor signs a post |
| `postPrivate(areaID, opts)` | number | Post a private message, returns message number. Throws on error, including an unknown recipient (see below) |
| `totalCount()` | number | Total messages across the areas the caller may read |

An area the caller may not read is left out of `areas()` and `totalCount()`;
`area()` and `get()` return `null` for it, and `count()` and `newCount()` 0,
the same as for an area that doesn't exist. `post()` and `postPrivate()` throw
in an area the caller may not post in. See
[Message Area Access](#message-area-access), also for a script that needs more
than its caller.

**Message area object fields** (returned by `areas`, `area`):

| Field | Type | Description |
|-------|------|-------------|
| `id` | number | Area ID |
| `tag` | string | Area tag |
| `name` | string | Area display name |
| `description` | string | Area description |
| `type` | string | Area type (e.g., `"local"`, `"echo"`) |
| `echoTag` | string | FidoNet echo tag (if applicable) |
| `conferenceID` | number | Conference ID |

**Message object fields** (returned by `get`):

| Field | Type | Description |
|-------|------|-------------|
| `msgNum` | number | Message number within the area |
| `from` | string | Sender handle |
| `to` | string | Recipient handle |
| `subject` | string | Subject line |
| `body` | string | Message body exactly as stored, including any colour codes, terminal escape sequences and control characters |
| `text` | string | The body as plain text, safe to print: decoded to Unicode by the message's character set, with every escape sequence and control character removed and line breaks as `\n`. Pipe codes are text and stay |
| `date` | number | Timestamp (Unix) |
| `msgID` | string | Unique message ID |
| `replyID` | string | ID of the message being replied to |
| `replyToNum` | number | Message number being replied to |
| `isPrivate` | boolean | Whether this is a private message |
| `areaID` | number | Area ID the message belongs to |

To show a message to the caller, print `text`, not `body`, and with
`v3.console.write` or `writeln` rather than `print`, which would expand pipe
codes the author typed. A message from another system can carry sequences that
clear the screen, move the cursor or send queries to the caller's terminal;
`body` keeps them, so use it only to store, repost or examine the message.

**Post options object** (for `post` and `postPrivate`):

| Field | Required | Default | Description |
|-------|----------|---------|-------------|
| `to` | No | `"All"` | Recipient handle |
| `subject` | No | `""` | Subject line |
| `body` | No | `""` | Message body |
| `replyTo` | No | `""` | Message ID being replied to |

For `postPrivate`, `to` is required. Private mail can only be read by the user
whose handle is on it, so outside netmail areas `to` must name an existing,
non-deleted user: their handle, their real name (if no other user shares it),
or `"Sysop"` for user #1. The message is stored addressed to that user's
handle, and `postPrivate` throws if `to` matches no user or more than one. In a
netmail area `to` is not resolved: pass `"Name@zone:net/node"`, and the message
is stored with `to` set to `Name` and the destination address `zone:net/node`.

`to` may be up to 35 characters (in a netmail area, the name before `@`),
`subject` up to 71 and `body` up to 64 KB; a post over any of them throws and
posts nothing.
See [Limits](#limits).

```javascript
// Post a public message
v3.message.post(1, {
    to: "All",
    subject: "Hello from VPL",
    body: "This message was posted by a script!"
});

// Post a private message
v3.message.postPrivate(1, {
    to: "SysOp",
    subject: "Script Notification",
    body: "Something happened."
});
```

---

### v3.file

File areas and file listings, the contents of files and ZIP archives, and
the caller's batch queue.

| Function | Returns | Description |
|----------|---------|-------------|
| `areas()` | array | List the file areas the caller can see |
| `area(tag)` | object \| `null` | Get a file area by tag |
| `list(areaID)` | array | List files in an area |
| `count(areaID)` | number | File count in an area |
| `search(query)` | array | Keyword search across the areas the caller can see |
| `totalCount()` | number | Total files across the areas the caller can see |
| `read(areaID, filename)` | string \| `null` | A file's contents as text. See [read](#v3fileread) |
| `members(areaID, filename[, sampleBytes])` | array \| `null` | A ZIP's entries, optionally with the start of each. See [members](#v3filemembers) |
| `readMember(areaID, filename, member)` | string \| `null` | One ZIP entry's contents as text. See [readMember](#v3filereadmember) |
| `isMarked(areaID, filename)` | boolean | Whether a file is in the caller's batch queue. See [isMarked](#v3fileismarked) |
| `mark(areaID, filename)` | boolean | Add a file to the batch queue. See [mark](#v3filemark) |
| `unmark(areaID, filename)` | boolean | Take a file out of the batch queue. See [unmark](#v3fileunmark) |

In every call that takes a filename, it matches ignoring case, as in the file
list.

A script sees only the areas the caller passes the list ACS of, as in the file
area menus. An area hidden from the caller is left out of `areas()`,
`search()` and `totalCount()`; `area()` returns `null` for it, `list()` an
empty array and `count()` 0, the same as for an area that doesn't exist.

#### v3.file.read

`read(areaID, filename)` returns the whole file as text. The caller must pass
the area's download ACS, the same check as a download. It returns `null`
without it, for a file that isn't in the area, or for a file over 4 MB (the
text pager's limit).

Text comes back one character per byte: CP437 bytes from `0x80` up as their
Unicode characters (`0xDB` is `█`), and every byte below `0x80` as itself,
escape sequences included. So ANSI art read this way draws as intended through
`v3.console.write` on CP437 and UTF-8 terminals alike.

```javascript
var text = v3.file.read(area.id, "README.TXT");
if (text !== null) v3.console.write(text);
```

#### v3.file.members

`members(areaID, filename)` lists a ZIP archive's entries as objects
`{name, size, date, isDir, method, encrypted, readable}`: `size` is the
unpacked size in bytes, `date` a Unix time, and `method` the ZIP compression
method number. `readable` says whether [`readMember`](#v3filereadmember) can
unpack the entry: it isn't `encrypted`, and its method is one the BBS reads
(see `readMember`). It needs the same download ACS as `read`, and returns `null` for a
file that isn't a ZIP. Only ZIP archives can be opened; 7z, RAR, ARJ and LHA
archives return `null`. At most 4096 entries are listed.

With `sampleBytes`, each entry that `readable` says can be read, other than
directories, also gets `sample`: its first `sampleBytes` characters (at most
65536), as `readMember` would give them, or `null` for an entry over 4 MB or
whose data can't be unpacked. The archive is opened once and only those
starts are unpacked, which is far quicker than a `readMember` for each when a
script only needs to tell art from binaries. Samples count against a 4 MB
budget by their length (a `null` one costs nothing); once less than
`sampleBytes` of it is left, later entries have no `sample`.

```javascript
var list = v3.file.members(area.id, "ACID0796.ZIP", 4096) || [];
for (var i = 0; i < list.length; i++) {
    var e = list[i];
    if ("sample" in e && e.sample !== null && e.sample.indexOf("\x00") < 0) {
        v3.console.writeln(e.name + " looks like text");
    }
}
```

#### v3.file.readMember

`readMember(areaID, filename, member)` reads one entry of a ZIP archive, in
memory, and returns it as text like `read`; nothing is extracted to disk.
`member` is the entry's name as `members` gives it, matched exactly. It needs
the same download ACS, and returns `null` for an entry that isn't in the
archive, a directory, one that unpacks to more than 4 MB, or one it can't
unpack (`readable` false in `members`), or whose data is damaged.

Entries can be stored or deflated, as any ZIP tool makes them, or packed with
PKZIP 1.x's older methods, which archives from before 1993 often use:
shrunk (method 1), reduced (2 to 5) and imploded (6). Other methods (such as
bzip2 or LZMA) and encrypted entries can't be read.

```javascript
var list = v3.file.members(area.id, "ACID0796.ZIP") || [];
for (var i = 0; i < list.length; i++) {
    if (/\.ANS$/i.test(list[i].name)) {
        v3.console.write(v3.file.readMember(area.id, "ACID0796.ZIP", list[i].name));
        break;
    }
}
```

#### v3.file.isMarked

`isMarked(areaID, filename)` reports whether the file is in the caller's batch
queue, the files marked for download in the file list. It returns `false` for
a file that isn't in the area.

#### v3.file.mark

`mark(areaID, filename)` adds the file to the batch queue, where the file list
shows it as marked and a batch download picks it up. It applies the same
checks as `DOWNLOADFILE`: the area's download ACS, and at most 50 files in the
queue. It returns `true` when the file is in the queue afterwards (including
when it already was) and `false` when it couldn't be added. The change is saved
to the caller's record at once.

#### v3.file.unmark

`unmark(areaID, filename)` takes the file out of the batch queue and saves the
change. It returns `true` when the file was in the queue.

```javascript
// a Tag key in a viewer
if (v3.file.isMarked(areaID, name)) v3.file.unmark(areaID, name);
else if (!v3.file.mark(areaID, name)) v3.console.println("Can't tag that one.");
```

**File area object fields** (returned by `areas`, `area`):

| Field | Type | Description |
|-------|------|-------------|
| `id` | number | Area ID |
| `tag` | string | Area tag |
| `name` | string | Area display name |
| `description` | string | Area description |
| `conferenceID` | number | Conference ID |

**File record fields** (returned by `list`, `search`):

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | File UUID |
| `areaID` | number | Area ID |
| `filename` | string | File name |
| `description` | string | File description |
| `size` | number | File size in bytes |
| `uploadedAt` | number | Upload timestamp (Unix) |
| `uploadedBy` | string | Uploader handle |
| `downloadCount` | number | Number of times downloaded |

---

### v3.fs

Sandboxed file operations. All paths are resolved relative to `scripts/data/`, or to the door's [data folder](#data-folder) if it has one. The directory is created on the first write if it does not exist. Path traversal (`../`) and absolute paths are refused with `access denied: path "..." is outside sandbox`. The sandbox is enforced by the operating system at lookup time, not only by inspecting the text of the path, so a symbolic link inside the directory that points outside it is refused as well, even a dangling one. Functions throw on error unless noted; `exists()` and `delete()` return `false` instead of throwing, and `list()` with no argument lists the sandbox directory itself.

| Function | Returns | Description |
|----------|---------|-------------|
| `read(path)` | string | Read a text file of up to 4 MB. Throws if not found |
| `write(path, content)` | — | Write a text file of up to 4 MB (overwrites if exists, creates parent dirs) |
| `append(path, content)` | — | Append to a file (creates if not exists). The file may grow to 4 MB |
| `exists(path)` | boolean | Check if file or directory exists |
| `delete(path)` | boolean | Delete a file. Returns `true` if deleted |
| `list(dir)` | array | List directory contents, up to 10,000 entries |
| `mkdir(path)` | — | Create a directory (and parents) |

**Directory listing entry fields** (returned by `list`):

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | File or directory name |
| `isDir` | boolean | `true` if entry is a directory |
| `size` | number | File size in bytes (0 for directories) |

```javascript
// Write and read a log file
v3.fs.append("logs/activity.txt", v3.user.handle + " visited\n");
var log = v3.fs.read("logs/activity.txt");

// Check before reading
if (v3.fs.exists("config.txt")) {
    var cfg = v3.fs.read("config.txt");
}

// List files
var files = v3.fs.list("logs");
for (var i = 0; i < files.length; i++) {
    v3.console.println(files[i].name + " (" + files[i].size + " bytes)");
}
```

> **Security:** `v3.fs` cannot access files outside `scripts/data/` or the door's data folder. Attempting to use `../`, an absolute path, or a symbolic link that leads out of the directory throws an error. Files are written with mode `0644` and directories with `0755`, less the process umask.

---

### v3.http

Requests to remote HTTP and HTTPS servers. Only servers in the door's [`allowed_hosts`](#allowed-hosts) can be reached. The script waits for each answer, so tell the caller first when it may take a while.

| Function | Description |
|----------|-------------|
| `get(url)`, `get(url, opts)` | Send a GET request |
| `post(url, body)`, `post(url, body, opts)` | Send a POST request. `body` is a string; use `JSON.stringify` for an object |
| `request(method, url, opts)` | Send a `GET`, `HEAD`, `POST`, `PUT`, `PATCH` or `DELETE` request |

**Options:**

| Option | Type | Default | Description |
|--------|------|---------|-------------|
| `headers` | object | none | Request headers. `Host`, `Connection`, `Content-Length`, `Transfer-Encoding` and `Accept-Encoding` can't be set |
| `timeout` | number | `15000` | Milliseconds to wait for the whole answer, up to `60000`. The sysop can change both numbers, and a `timeout` over the board's maximum throws |
| `body` | string | none | Request body, for `request()` |

**Response:**

| Property | Type | Description |
|----------|------|-------------|
| `status` | number | HTTP status, such as `200` or `404` |
| `ok` | boolean | `true` for a status from 200 to 299 |
| `headers` | object | Response headers, with lowercase names |
| `body` | string | Response text. Binary data is not supported |

Any status is a normal answer, so check `ok`. Redirects are not followed: the script gets the 3xx answer, with the new address in `headers.location`. A request that gets no answer throws an error whose `code` says how far it got:

| `code` | Meaning |
|--------|---------|
| `"not_allowed"` | The server is not in `allowed_hosts` |
| `"connect"` | No connection was made, so nothing was sent |
| `"timeout"` | No full answer in time. The server may still have acted on the request |
| `"network"` | The exchange failed part way, or the server's certificate was refused. The server may have acted on the request |

```javascript
try {
    var r = v3.http.get("https://api.example.com/weather?city=Lisbon");
    if (r.ok) {
        v3.console.println("|07Temperature: |15" + JSON.parse(r.body).temp);
    } else {
        v3.console.println("|12The weather service answered " + r.status + ".");
    }
} catch (e) {
    v3.console.println("|12The weather is unavailable right now.");
}
```

The log records each request's node, method, server, status and duration, but not its path, headers or body. `scripts/examples/weather.js` is a full example; see [Connecting to other servers](how-to-guides/door-vpl.md#connecting-to-other-servers) to set it up.

> **Caller input:** Check anything the caller typed before putting it in a request. Use `encodeURIComponent` in a URL and `JSON.stringify` in JSON. Text from a server can hold pipe codes and escape sequences; pass it through `v3.util.stripAnsi` and show it with `v3.console.write`.

---

### v3.ws

Live WebSocket connections to remote servers, for feeds, chat bridges and the like. Only servers in the door's [`allowed_hosts`](#allowed-hosts) can be reached.

`v3.ws.connect(url)` or `v3.ws.connect(url, opts)` opens a connection to a `ws://` or `wss://` address and returns it. The options are `headers` and `timeout`, as for [`v3.http`](#v3http). Subprotocols are not supported.

**Connection:**

| Member | Type | Description |
|--------|------|-------------|
| `send(text)` | function | Send a text message |
| `recv()` | function | Wait for the next message and return it. Returns `null` once the connection is closed |
| `recv(timeout_ms)` | function | Wait up to `timeout_ms` milliseconds. Also returns `null` when nothing arrived; `0` only checks |
| `close()` | function | Close the connection. Messages not yet received are dropped |
| `open` | boolean | `true` while `recv` may still return a message |
| `closeCode`, `closeReason` | number, string | Why the server closed the connection. `1006` means it was lost |

There are no callbacks. A script that also listens to the caller takes turns, with short waits:

```javascript
var ws = v3.ws.connect("wss://feed.example.com/live");
v3.console.println("|07Live feed. Press |15Q|07 to leave.");
while (ws.open) {
    var msg = ws.recv(100);
    if (msg !== null) v3.console.writeln(v3.util.stripAnsi(msg));
    if (v3.console.getkey(50).toUpperCase() === "Q") break;
}
ws.close();
```

- Errors have a `code`, as for `v3.http`. `send` on a closed connection throws `"closed"`. A connection that is lost, or that brings a binary or oversized message, makes `recv` throw `"network"` once, after any messages that came before.
- When 32 messages are waiting (or the number [the sysop set](#limits)), the BBS stops reading until the script receives some. The server may drop a connection that falls too far behind.
- A connection the server closed counts towards the number a script may have open until its messages are received or it is closed with `close()`.
- Connections left open are dropped when the script ends. Call `close()` to end one cleanly.
- `scripts/examples/wsfeed.js` is a full example; see [Connecting to other servers](how-to-guides/door-vpl.md#connecting-to-other-servers).

---

### v3.ansi

Display ANSI art files (.ANS) from scripts, and draw art a script has read. `display` and `displayRaw` resolve files by searching the script's working directory first, then `menus.d/v3/ansi/`, `menus/v3/ansi/`, `menus.d/v3/templates/`, and `menus/v3/templates/` in that order. Overlay files shadow shipped artwork.

| Function | Description |
|----------|-------------|
| `display(filename)` | Read and display an .ANS file with pipe-code processing |
| `template(filename)` | Read a .TOP, .MID or .BOT basename through the same art lookup. Returns Unicode text with pipe codes intact, or `undefined` if unavailable. Accepts UTF-8 or CP437 and strips SAUCE. If CP437 art such as `█▓` also forms valid UTF-8 bytes, put `#!cp437` alone on the first line to force CP437 decoding. The marker is omitted from the display. See [AutoMessage](how-to-guides/door-vpl.md#automessage). |
| `displayRaw(filename)` | Display an .ANS file without pipe-code processing |
| `render(text, options)` | Draw art into rows of text (see below) |
| `sauce(text)` | Read art's SAUCE title, author and group (see below) |
| `glyphs(text)` | Make the control bytes CP437 draws as glyphs show on the caller's terminal (see below) |

SAUCE metadata is automatically stripped. Art is displayed as menu screens are: CP437 terminals receive the file's bytes unchanged, and on UTF-8 terminals CP437 art is converted to UTF-8 (a file that is already valid UTF-8 is sent unchanged).

```javascript
v3.ansi.display("welcome.ans");     // with pipe codes
v3.ansi.displayRaw("artwork.ans");  // raw ANSI only
```

#### v3.ansi.render

`render(text, options)` draws ANSI art the way ANSI.SYS would and returns the
screen it leaves, one string per row, so a script can show it a screen at a
time, scroll it, or put it in a window. It uses the renderer the message
reader draws art with: cursor movement and positioning, saved positions
(`ESC[s`/`ESC[u` and `ESC 7`/`ESC 8`), auto-wrap at the last column, and the
colours carried from one sequence to the next. `text` is art as
[`v3.file.read`](#v3fileread) and [`readMember`](#v3filereadmember) return
it; everything from the first Ctrl-Z, where SAUCE and comments start, is left
out.

Each row is the text with the colour sequences it needs, ending in a reset,
with trailing blank rows dropped. Write a row with `v3.console.write`, which
sends it in the caller's encoding. The control bytes CP437 draws as glyphs
are drawn as [`glyphs`](#v3ansiglyphs) leaves them, so they show on either
kind of terminal.

| Option | Default | |
|---|---|---|
| `width` | 80 | Columns the art is drawn on, up to 255 |
| `rows` | 1000 | Rows kept, up to 4000; a screen wider than 80 columns keeps proportionally fewer (at most 320,000 cells) |

#### v3.ansi.glyphs

`glyphs(text)` returns `text` (as `read` and `readMember` return it) with the
control bytes CP437 draws as glyphs (☺ ☻ ♥ ♦ ♣ ♠ ► ◄ ▲ ▼ and the rest) made
visible on the caller's terminal. A UTF-8 terminal draws nothing for those
bytes, so for a UTF-8 caller they become the glyphs' characters; a CP437
terminal draws them itself, so for a CP437 caller the text is returned as it
is. Tab, CR, LF, ESC, BEL, BS, NUL and Ctrl-Z are left alone either way. Use
it on text written without [`render`](#v3ansirender), which does this
itself.

#### v3.ansi.sauce

`sauce(text)` returns the SAUCE record at the end of `text` (as `read` and
`readMember` return it) as `{title, author, group}`, padding trimmed, or
`null` when there is none.

```javascript
var art = v3.file.readMember(area.id, "ACID0796.ZIP", "TC-ACID.ANS");
var info = v3.ansi.sauce(art);
var rows = v3.ansi.render(art);
v3.console.writeln((info ? info.title + " by " + info.author : "untitled") + ", " + rows.length + " rows");
for (var i = 0; i < Math.min(rows.length, 22); i++) {
    v3.console.write(rows[i] + "\r\n");
}
```

---

### v3.util

Common utility functions for scripting.

| Function | Returns | Description |
|----------|---------|-------------|
| `sleep(ms)` | — | Pause execution for `ms` milliseconds. Respects disconnect |
| `random(max)` | number | Random integer from 0 to `max - 1` |
| `time()` | number | Current Unix timestamp (seconds) |
| `date()` | string | Current date/time as `"2006-01-02 15:04:05"` |
| `date(format)` | string | Current date/time in Go format (see below) |
| `padRight(str, width)` | string | Pad string on the right with spaces to `width` (up to 4096) |
| `padRight(str, width, char)` | string | Pad with specified character |
| `padLeft(str, width)` | string | Pad string on the left with spaces to `width` (up to 4096) |
| `padLeft(str, width, char)` | string | Pad with specified character |
| `center(str, width)` | string | Center string within `width` characters (up to 4096) |
| `stripAnsi(str)` | string | Remove ANSI escape sequences |
| `stripPipe(str)` | string | Remove Vision/3 pipe codes |
| `displayLen(str)` | number | Visible display length (ignoring ANSI and pipe codes) |

**Date format** uses Go's reference time layout. Common patterns:

| Format String | Example Output |
|---------------|----------------|
| `"2006-01-02"` | `2026-03-14` |
| `"01/02/2006"` | `03/14/2026` |
| `"15:04:05"` | `14:30:00` |
| `"Mon Jan 2, 2006"` | `Sat Mar 14, 2026` |

```javascript
// Pause for 2 seconds
v3.util.sleep(2000);

// Random number 1-6 (dice roll)
var roll = v3.util.random(6) + 1;

// Formatted columns
v3.console.println(v3.util.padRight("Name", 20) + v3.util.padLeft("Score", 10));
```

---

### v3.nodes

Access to active BBS nodes (who's online) and inter-node messaging.

| Function | Returns | Description |
|----------|---------|-------------|
| `list()` | array | List active nodes. Invisible sessions hidden from non-sysops |
| `count()` | number | Active node count (respects invisible flag) |
| `send(nodeNum, message)` | boolean | Send a page message to a specific node. Returns `false` if node not found |
| `broadcast(message)` | — | Send a page message to all active nodes (except self) |

**Node entry fields** (returned by `list`):

| Field | Type | Description |
|-------|------|-------------|
| `node` | number | Node number |
| `handle` | string | User handle (empty if not logged in) |
| `activity` | string | Current activity description |
| `idle` | number | Seconds since last input |
| `invisible` | boolean | Whether session is invisible (sysop only) |

```javascript
// Show who's online
var nodes = v3.nodes.list();
for (var i = 0; i < nodes.length; i++) {
    var n = nodes[i];
    v3.console.println("|15Node " + n.node + "|07: " + n.handle + " - " + n.activity);
}

// Page another node
v3.nodes.send(2, "Hey, check out the new files!");

// Broadcast to everyone
v3.nodes.broadcast("System maintenance in 5 minutes");
```

> **Note:** Page messages are delivered at the recipient's next menu prompt, not immediately. A page may be up to 255 characters; `send` and `broadcast` throw for a longer one.

---

### Pipe Codes Quick Reference

Use pipe codes in `print()`, `println()`, `center()`, `yesno()`, `noyes()`, and `color()`.

| Code | Color |
|------|-------|
| `\|00` | Black |
| `\|01` | Dark Blue |
| `\|02` | Dark Green |
| `\|03` | Dark Cyan |
| `\|04` | Dark Red |
| `\|05` | Dark Magenta |
| `\|06` | Brown |
| `\|07` | Light Gray (default) |
| `\|08` | Dark Gray |
| `\|09` | Light Blue |
| `\|10` | Light Green |
| `\|11` | Light Cyan |
| `\|12` | Light Red |
| `\|13` | Light Magenta |
| `\|14` | Yellow |
| `\|15` | White (bright) |

Background colors use `|B0` through `|B7`.
