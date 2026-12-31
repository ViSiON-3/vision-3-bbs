# Upgrading

Upgrading ViSiON/3 replaces the programs. Followed as written, none of the
procedures below touch your settings in `configs/` or your `data/` — which is
what makes upgrading safe, and also what makes two steps necessary:

- Settings added since your version are not applied to your existing config
  files.
- Your menu set is a different story, and which story depends on how you
  installed. A repo-in-place upgrade **will** update `menus/`, and can
  overwrite menu edits you made in the repo. An instance or bundle install
  never updates it, so artwork fixes do not reach you at all. Keeping your
  edits in `menus.d/` instead of `menus/` sidesteps both problems — see
  [Customising menus without losing your changes](menus/menu-system.md#customising-menus-without-losing-your-changes).
- The binaries in `bin/` (`binkd`, `sexyz`) are prebuilt — a source build
  (`git pull` + `build.sh`) never touches them, so they stay at the version you
  first installed. Most releases don't change them; when one does, the release
  notes and the worked examples below say so.

Nothing warns you about any of these, so this is the part of an upgrade worth
reading.

## Which install do you have

| Layout | How to tell |
| ------ | ----------- |
| **Repo in place** — you run the BBS from the git clone | `.git`, `cmd/` and `configs/` are all in one directory |
| **Instance + repo** — built by `dev-setup.sh` into a separate directory | The BBS directory has `configs/` and `data/` but no `cmd/`; its programs may be symlinks |
| **Release bundle** — extracted `vision3-bundle-*` | No `.git` and no `cmd/` anywhere |

To check an instance, look at whether the programs are symlinks:

```bash
ls -l /opt/vision3/vision3
# -> /home/you/git/vision3/vision3  means symlinked; a plain file means copied
```

## Before you start

Take the BBS down, and copy these somewhere safe:

```text
configs/      your settings — the thing an upgrade must not lose
data/         users, messages, files, logs
menus/        if you have edited any menu, .ANS or .CFG file
```

Two ways to lose work, both avoidable:

- **`menus/` on a repo-in-place install.** The menu set is version-controlled,
  so a pull can overwrite edits you made in place. This one bites even when you
  do everything else right.
- **`configs/` and `data/` if you extract a release bundle over your existing
  directory.** A bundle contains both, so extracting in place replaces your
  settings and can overwrite your data. The bundle section below says how to
  avoid this; it is the single most destructive thing you can do while
  upgrading.

Follow the procedures below and the backups are insurance. Deviate from the
bundle one and they are the only thing between you and starting over.

## Repo in place

```bash
git pull
./build.sh          # or build.ps1 / build.bat on Windows
```

`configs/` is git-ignored, so `git pull` cannot touch your settings.

**`menus/` is tracked**, so a pull does update the shipped menu set — and will
conflict, or overwrite, if you have edited a menu, `.ANS` or `.CFG` file in
place. Keep your edits in **`menus.d/`** instead: it is searched before `menus/`
file by file, it is git-ignored, and `menuedit` saves there by default. If you
already have edits inside `menus/`, move them across once:

```bash
# see which shipped files you have changed
git status --short menus/
# move each one into the overlay, then let git restore the shipped copy
mkdir -p menus.d/v3/ansi
mv menus/v3/ansi/MAIN.ANS menus.d/v3/ansi/
git checkout -- menus/v3/ansi/MAIN.ANS
```

After that, `git pull` cannot conflict on menus again. The full procedure,
including edits committed on a branch, is in
[Moving existing customisations into menus.d](menus/menu-system.md#moving-existing-customisations-into-menusd).

Re-running `./setup.sh` is safe: it copies a config template only when the
target does not already exist. It fills in genuinely new files and leaves
everything else alone. It does not merge new keys into files you already have.

## Instance + repo (`dev-setup.sh`)

Update the repo, then rebuild:

```bash
cd ~/git/vision3
git pull
./build.sh
```

If the instance's programs are **symlinks** (`--symlink`), they already
point at the rebuilt binaries. Continue with the menu update below.
If the programs were **copied**, copy them again first:

```bash
cd /opt/vision3
for b in vision3 helper v3mail strings ue config menuedit wfc; do
  src=~/git/vision3/$b
  [[ -f $src ]] || { echo "missing from the repo: $b"; continue; }
  cp "$src" . || echo "FAILED to copy: $b"
done
```

Do not silence that loop with `2>/dev/null`. A copy that fails on permissions
leaves the old program in place, and an upgrade that half happened is worse
than one that visibly did not.

**Your `menus/` does not track the repo.** `dev-setup.sh` copies the menu set
once, when the instance is created, and skips it on every later run — regardless
of `--symlink`, which only ever applies to the programs. So menu and artwork
fixes never arrive on their own. Either copy the changed files by hand:

```bash
cp ~/git/vision3/menus/v3/ansi/SOMEFILE.ANS /opt/vision3/menus/v3/ansi/
```

…or replace the directory with a symlink once and it will track the repo from
then on, with your own customisations kept in the instance's `menus.d/` where
the symlinked set cannot overwrite them:

```bash
cd /opt/vision3
diff -rq menus/v3 ~/git/vision3/menus/v3      # find what you changed or added
# move each of those files to the same path under menus.d/v3/, then:
rm -rf menus && ln -s ~/git/vision3/menus menus
```

`menus.d/` is searched before `menus/`, file by file, so the shipped set can
change underneath you without touching a file you have overridden. Step by
step, including how to tell your edits from fixes you have not copied yet:
[Moving existing customisations into menus.d](menus/menu-system.md#moving-existing-customisations-into-menusd).

The same is true of `configs/`: templates are copied only when the file is
absent, so see [Settings added since your version](#settings-added-since-your-version).

## Release bundle

**Do not extract a new bundle over your existing directory.** A bundle is a full
distribution — it contains `configs/`, `menus/` and a `data/` skeleton — so
extracting it in place will overwrite your settings and your menu set.

Extract to a scratch directory, then copy the programs across:

```bash
mkdir -p /tmp/v3new
tar xzf vision3-bundle-linux-amd64-vX.Y.Z.tar.gz -C /tmp/v3new
cd /opt/vision3
cp /tmp/v3new/{vision3,ue,strings,config,menuedit,helper,v3mail,wfc} .   # wfc ships from v0.9.4
cp /tmp/v3new/bin/{binkd,sexyz} bin/    # the bundle carries these; a source build does not
```

Then compare `/tmp/v3new/configs/` against your own, as below, and copy across
any menu or artwork files you have not customised.

When a release changes `bin/binkd` or `bin/sexyz`, a bundle is the simplest
way to get the new one: it is already in the archive, so the `cp` above is all
it takes.

## Settings added since your version

This is the step that gets missed. New settings ship in the templates, and
**templates are only ever copied to a config file that does not exist yet**. A
config file you already have is never modified, so a new setting simply is not
in it.

What that means depends on the file:

| File | A missing key means |
| ---- | ------------------- |
| `config.json` | The built-in default applies. Usually nothing to do. |
| `strings.json` | The shipped text applies. Nothing to do. |
| `login.json` | **Nothing happens.** A login step that is not listed does not run. |
| `doors.json`, `events.json` | Entries are lists, not settings; nothing is inherited. |

So `login.json` is the one that always needs a decision, and `config.json` is
usually informational — worth reading so you know a new setting exists, but it
is already doing something sensible.

To list what your files are missing, run this from your BBS directory, with
`TPL` pointing at the new version's templates — `templates/configs` in the repo,
or the extracted bundle's `configs`:

```bash
TPL=~/git/vision3/templates/configs

for f in config.json; do
  echo "== $f =="
  python3 -c "
import json
tpl=json.load(open('$TPL/$f'))
live=json.load(open('configs/$f'))
print('\n'.join('  '+k for k in tpl if k not in live) or '  (nothing new)')
"
done

echo "== login.json =="
python3 -c "
import json
tpl={i['command'] for i in json.load(open('$TPL/login.json'))}
live={i['command'] for i in json.load(open('configs/login.json'))}
print('\n'.join('  '+c for c in sorted(tpl-live)) or '  (nothing new)')
"
```

Add what you want in `./config` and `./strings`, or by editing the JSON
directly. There is no merge tool, and adding every new setting is not required —
the defaults above are chosen so that skipping this step still leaves a working
system.

### Changed shipped strings

Sometimes a release changes the text of a string that already shipped, for
example to list a new key in a prompt. A key your `strings.json` leaves out
gets the new text. But an older install's `strings.json` is a full copy of the
strings as they shipped then, so it has the key with the old text.

`./vision3 doctor` says how many strings in your file still hold text they
shipped with, from any release. `./vision3 doctor --fix` takes them out, after
copying the file to `data/backups/`, and keeps every string you changed, so
from then on new wording reaches every string you haven't touched
(`--dry-run` shows what it would do first). It also removes keys the BBS no
longer reads. The board prints the same afterwards, apart from strings whose
shipped text had already been reworded.

For a string you did change, your version is kept. When a later release
changes that string's shipped default, `./vision3 doctor` names it and
`./strings` marks it `!`, showing the new default; `F4` takes it, `F5` keeps
yours.

`QuotePrefix` is the exception. Its shipped value went from `"^I> "` to
`" ^I> "`, so new quotes start with one space (` RW> text`), but it is not
switched for you even if you never edited it, because it changes the text your
board sends out in echomail and netmail. To take the new default, set **Quote
Prefix** in `./strings` to ` ^I> `, with the leading space, or edit
`configs/strings.json`. Your own prefix keeps working if you would rather leave
it. Either way the message reader shows every quote line with one leading space
and rewraps it to the caller's screen; stored messages are not changed.

## Check the board with doctor

Before restarting, run the new binary's health check from the BBS directory:

```bash
./vision3 doctor
```

It reads every config file, the menu set and the mail setup without starting
the board, and reports anything the new version is unhappy about: a config
file that no longer parses, a key the new version does not know (a typo an
older version silently ignored), a template file the upgrade expects you to
have, a world-readable file holding passwords. Each finding comes with a
`FIX →` line. It exits `0` when clean, `1` with warnings and `2` with
failures, so a deploy script can stop on `2`. See
[Doctor](configuration/configuration.md#doctor).

If it notes keys in `menus.d/<theme>/theme.json` that only repeat the
shipped theme, or strings in `configs/strings.json` that hold shipped text,
`./vision3 doctor --fix` removes them (after a backup to `data/backups/`), so
the new release's values reach the board. The overlay is merged over the shipped
`theme.json` key by key, so only keys you set yourself stay ahead of it.
If it notes colours the overlay sets of its own, they keep working as they
are; `./vision3 doctor --fix` moves them into `config.json`
`theme.colors`, where `./config` edits them; see
[Board Colour Overrides](configuration/configuration.md#board-colour-overrides).

## Restarting

Restart the BBS. A running `vision3` keeps executing the binary it started with,
so new programs do nothing until it does.

Once it is running, most configuration changes need no restart. Saving from
`./config`, or editing a config file by hand, is picked up within a couple of
seconds. Changes to message areas, file areas and `v3net.json` wait until no
callers are online. Some settings still need a restart, among them listening
ports and hosts, SSH host keys, turning SSH or telnet on or off, and the
logging directory and rolling settings. The full list is under
[Applying Configuration Changes](configuration/configuration.md#applying-configuration-changes).

## Coming from a version older than v0.9.8

The examples below cover v0.9.8 through v0.9.11. Upgrade notes are
cumulative: coming from further back, work through each release you are
skipping, oldest first, before the examples below. The notes for v0.9.0 to v0.9.3
are in the guide as it stood at v0.9.3, and the later ones in the guide as it
stood at each release:

| Upgrading to | What needs doing by hand |
| ------------ | ------------------------ |
| [v0.9.0](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.3/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v090) | Replace `bin/binkd`, which was a broken build; add two steps to `login.json`; copy the menu set |
| [v0.9.1](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.3/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v091) | Anonymous posting is off by default; new file-menu commands in `FILEM.CFG` |
| [v0.9.2](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.3/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v092) | Custom `login.json`: put `SYSOPNOTICES` and `NMAILSCAN` first |
| [v0.9.3](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.3/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v093) | Two or more FTN networks: each needed its own binkd outbound, which v0.9.4 now does for you |
| [v0.9.4](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.4/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v094) | Run `v3mail readdress --all` once; copy the changed menu files; repoint `GOTO:USERCFG` and removed `CFG_*` commands at `RUN:USERCONFIG` |
| [v0.9.5](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.5/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v095) | Copy `templates/configs/badusers.txt` into `configs/`; copy the changed menu files; review `configs/blocklist.txt`, because past auto-blocks now take effect |
| [v0.9.6](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.6/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v096) | Copy the changed menu files and `wfc` with the BBS; set `QuotePrefix` to ` ^I> ` if you want the new quote style, as it is not switched for you |
| [v0.9.7](https://github.com/ViSiON-3/vision-3-bbs/blob/53393b7c8cb7e6043fa553a77af6ad4cc86f2818/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v097) | Copy the changed menu files; fix what `./vision3 doctor` warns about in ACS strings, because v0.9.8 turns those warnings into failures |
| [v0.9.8](https://github.com/ViSiON-3/vision-3-bbs/blob/v0.9.8/docs/sysop/getting-started/upgrading.md#worked-example-upgrading-to-v098) | Fix access check failures, verify V3Net signing and update menu files |

Where those notes say to restart after a config edit, see
[Restarting](#restarting) instead: most files have reloaded on save since
v0.9.2.

## Worked example: upgrading to v0.9.9

Back up the board and follow the instructions above for your installation.
Source builds need Go 1.27.5 or later. Two changes need planning before
you restart.

### 1. Check doors and network chat

- If a door uses `DROPFILE.INI`, change its dropfile type in
  `configs/doors.json` to `DOORDROP.INI`. Check that the door supports
  the 1.0 format. Update launch scripts that use the old filename or
  environment variable to use `DOORDROP.INI` and `DOORDROP_INI`.
  Other dropfile formats are unaffected.
- No configuration change is needed for terminal detection. When testing
  a door, reconnect after changing your terminal settings. ViSiON/3
  checks capabilities at login over Telnet and SSH with a PTY. See
  [DOORDROP.INI](doors/doors.md#doordropini) for the optional keys.
- For [V3Net Central chat](v3net/central.md#chat-and-older-versions),
  arrange a common upgrade window for the hub and participating boards.
  The hub now requires signed room list and history requests. A v0.9.8
  board gets HTTP 401, and a v0.9.9 board rejects unsigned replies.
  Local chat is unaffected. Central remains in preview.

### 2. Update the menu set

**Release bundles and all `dev-setup.sh` instances** have a separate
copy of `menus/`, even when the programs are symlinks. Compare the files
below with the new `menus/v3/`. Copy new files and replace unmodified
stock files. If you run directly from the repo, pulling the update
already brings in the shipped files.

**On every installation**, check `menus.d/v3/` for overrides and merge
changes into your custom files. For example, an existing
`menus.d/v3/cfg/EMAILM.CFG` takes precedence over the updated Email Menu
even when you run directly from the repo.

- `ansi/EMAILM.ANS` and `cfg/EMAILM.CFG` add the new-mail scan.
  On a custom Email Menu, assign a key to `RUN:NMAILSCAN`.
- `ansi/KONFIG.ANS` shows how to leave the settings screen. If your
  header omits that help, set `konfigLegend` in `configs/strings.json`.
- Compare `theme.json` and the prompts in `mnu/*.MNU` for the new colour
  settings. Retire unmodified copies of `FILELISTHI.BAR`, `MSGAREAHI.BAR`,
  `MSGCONFHI.BAR` and `FILELISTCMD.BAR` from `bar/` to let the file and
  message screens follow the shared colours. Keep any custom commands.
- Copy the new `templates/DOORSTAT.HDR`, `DOORSTAT.MID`, `TOPTEN.TOP`,
  `TOPTEN.MID`, `TOPTEN.BOT` and `WELCOME.MSG` from the templates directory.
  Review the welcome letter before enabling `sendWelcomeMail`.

### 3. Check the board

If you use LHA, add `"magic": "2D6C68"` and `"magicOffset": 2` to the
LHA entry in `configs/archivers.json` to recognise archives with unusual
extensions. Keep your own commands and enabled settings.

Run [the doctor check](#check-the-board-with-doctor) before restarting.
Review any theme and string overrides it reports. After restarting, check
the Email Menu and user settings, launch any doors you changed, and test
a room join and history read on each board using network chat.

## Worked example: upgrading to v0.9.10

From v0.9.9, back up the board and replace the programs as described
above. No menu or configuration changes are required for the SSH and
Telnet fixes. Restart the board to load the new programs.

If you use `sexyz`, keep your existing `bin/sexyz.ini`. If it is missing,
copy your v0.9.9 `configs/sexyz.ini` there or use the new bundle's
`bin/sexyz.ini`. The macOS setup fix applies to new installations.
You do not need to rerun setup on a working board.

## Worked example: upgrading to v0.9.11

From v0.9.10, back up the board, replace the programs as described above
and restart ViSiON/3. Boards that accept SSH connections should upgrade
promptly. The two-minute limit for connections without a session takes
effect on restart and needs no configuration. Active sessions are unaffected.

Check **D** on the main menu after upgrading. The stock menu opens the
searchable door picker. Existing `MAIN.CFG` overrides and customized
`DOORSM` menus are preserved. To opt in, follow the
[generated menu instructions](../doors/generated-menu.md#upgrading-a-customized-doors-menu).
