# Set Up a VPL Script Door

VPL scripts are JavaScript files that run inside the BBS with access to the caller, the user database, messages and files. They need no external program, no dropfile and no emulator, which makes them the quickest door to set up and a good first one.

Seven examples ship under `scripts/examples/`. The Doors menu lists Hello World, Voting Booth, System Stats, User Stats and Last 10 Callers. In the generated picker, **Q** or **Esc** goes back one level or exits at the top. One-liners stays on the main menu (**O**) and in the login sequence.

Two more, `weather.js` and `wsfeed.js`, connect to other servers, so they have no door until you add one. See [Connecting to other servers](#connecting-to-other-servers).

## AutoMessage

Open **% → A** as a level 255 sysop. Choose **N** to replace a message. Enter up to five lines of 60 characters each, including any pipe colors. A blank line or the fifth line opens the preview. Only **S** saves. **R** starts a fresh draft and **Q** or **Esc** discards it. To remove the published message, choose **C**, then **Y**, on the editor screen.

Normal logins show the published message after Fast Login, with the board’s configured pause. A missing or blank message skips both the screen and the pause. Preview and login share the same layout. On terminals narrower than 80 columns the script uses a simple text layout.

Both doors run `scripts/examples/automsg.js` and share `scripts/data/automsg.json`. The hidden `AUTOMSG` door requires `S255`. The hidden `AUTOINFO` door passes `--login` to display the message without editing controls, even for sysops.

On an existing board, merge the `AUTOMSG`, `AUTOINFO` and `ONELINERS` entries from `templates/configs/doors.json` into `configs/doors.json`. Place `{"command":"DOOR:AUTOINFO"}` after `FASTLOGIN` in `configs/login.json`. Keep any local customizations and check corresponding overrides in `menus.d/` for ADMIN, DOORSM, DOORCAT.BOT and DOORMENU.BOT.

### Customize the AutoMessage screen

Copy any of these files from `menus/v3/templates/` to `menus.d/v3/templates/` and edit the copy. For a different theme, substitute its directory name. Each file is read again when the screen is drawn.

| File | What to put in it |
|---|---|
| `AUTOMSG.TOP` | Logo and timestamp. `{date}` expands to MM.DD.YY and `{time}` to HH:MM. |
| `AUTOMSG.MID` | One row per message line. Include `{line}` and leave 60 columns for its value. |
| `AUTOMSG.BOT` | Signature and bottom border. `{handle}` is the author. |

Use CP437 or UTF-8. If CP437 art such as `█▓` also forms valid UTF-8 bytes, put `#!cp437` alone on the first line to force CP437 decoding. The marker is omitted from the display. Pipe colors work in the templates and message. For example, try this one-line MID override to add a blue marker and restore the board text color before the message.

```text
  |09▌ |C3{line}|C3
```

The VPL call `v3.ansi.template("AUTOMSG.MID")` reads the template without drawing it. The script fills the placeholders and prints each part separately with `v3.console.print()` for color expansion and terminal encoding. Missing sections fall back to plain text. Upgrade the executable along with the script to enable template loading.

## 1. Write the greeting script

Create `scripts/greeting.js`:

```javascript
v3.console.clear();
v3.console.println("|11Welcome, |15" + v3.user.handle + "|11!");
v3.console.println("|07You have called |15" + v3.user.timesCalled + "|07 times.");
v3.console.println("|07There are |15" + v3.users.count() + "|07 users registered.");
v3.console.pause();
```

Pipe codes such as `|11` set colours, the same as in menu strings. The full API is in [VPL Scripting](scripting/vpl-scripting.md#programming-reference).

## 2. Define the door

Run `./config`, press **7** for Door Programs and **1** for Doors, then **I** to insert a record and fill in:

| Field | Value |
| --- | --- |
| Code | `GREETING` |
| Name | `Greeting` |
| Type | VPL Script |
| Working Dir | `scripts` |
| Script | `greeting.js` |

Leave **Script Args** blank unless the script reads `v3.args`. **Max Run Mins** stops the script after that many minutes; leave it at `0` for the 30-minute default, or see [Run Time Limit](scripting/vpl-scripting.md#run-time-limit) for scripts callers stay in longer. **Data Folder** keeps what the script saves apart from other scripts' data; see [Data Folder](scripting/vpl-scripting.md#data-folder). Press **Esc** to leave the record, then **Q** and answer **Y** to save. If you prefer to edit JSON, the record is shown under [Manual Configuration](#manual-configuration).

## 3. Find it on the Doors menu

Press **D** on the stock main menu and use **/** to find the door by name. The [generated menu](doors/generated-menu.md) lists visible doors automatically.

If you use the hand-drawn `DOORSM` menu, run `./menuedit`, open `DOORSM`, press **F5** to add a command, and set:

| Field | Value |
| --- | --- |
| Keys | `W` |
| Command | `DOOR:GREETING` |
| ACS | `*` |

**W** is free on the hand-drawn doors menu; **G** is not, it logs the caller off. Press **Esc** to save; the editor writes the change to the `menus.d/v3/` overlay. The key works straight away. To show it on the doors screen, copy the shipped art into the overlay and add a `[W] Greeting` line with an ANSI editor:

```bash
mkdir -p menus.d/v3/ansi
cp menus/v3/ansi/DOORSM.ANS menus.d/v3/ansi/
```

## 4. Try it

Connect to the BBS, press **D** and select the door. No restart is needed, and the script is read fresh each time it runs, so you can edit `greeting.js` and select it again to see the change.

## Passing arguments

The shipped voting booth shows how a script takes settings from its record. Its **Script Args** are a poll ID, a question and the choices, which the script reads as `v3.args[0]`, `v3.args[1]` and so on. Reuse the same script under a second code with different arguments to run two polls.

## Connecting to other servers

A script can use web APIs and live feeds, but only on the servers its door lists. Two examples show how. Add either record to `configs/doors.json` and change the arguments to suit.

`weather.js` shows the current weather with [`v3.http`](scripting/vpl-scripting.md#v3http). Its arguments are a latitude, a longitude and the name to show; add `"F"` for Fahrenheit and miles. The data comes from [Open-Meteo](https://open-meteo.com), which needs no key and is free for non-commercial use.

```json
{
    "code": "WEATHER",
    "name": "Local Weather",
    "type": "v3_script",
    "script": "weather.js",
    "working_directory": "scripts/examples",
    "args": ["38.72", "-9.14", "Lisbon"],
    "allowed_hosts": [{ "url": "https://api.open-meteo.com" }]
}
```

`wsfeed.js` shows a live feed with [`v3.ws`](scripting/vpl-scripting.md#v3ws), and the caller can send lines back with **T**. Its argument is the address of a WebSocket server that sends plain text.

```json
{
    "code": "WSFEED",
    "name": "Live Feed",
    "type": "v3_script",
    "script": "wsfeed.js",
    "working_directory": "scripts/examples",
    "args": ["wss://feed.example.com/live"],
    "allowed_hosts": [{ "url": "https://feed.example.com" }]
}
```

If the server needs a key or password, put it in the record's `headers`, not in the script. See [Allowed Hosts](scripting/vpl-scripting.md#allowed-hosts).

## See also

- [VPL Scripting](scripting/vpl-scripting.md) for the API and the shipped examples
- [Door Programs](doors/doors.md) for the remaining record fields such as **Single Instance** and **Min Access Level**

## Manual Configuration

The record from step 2, as the config editor writes it to `configs/doors.json`:

```json
{
    "code": "GREETING",
    "name": "Greeting",
    "type": "v3_script",
    "script": "greeting.js",
    "working_directory": "scripts"
}
```

`script` is relative to `working_directory`, and **Script Args** are stored as an `args` array that the script reads as `v3.args`; placeholders are not substituted in them. The seven shipped examples in `configs/doors.json` show the shape, the voting booth with arguments. The remaining keys are in the [Script Door Fields](doors/doors.md#script-door-fields) table.

