# ViSiON/3 Installation Guide

> **Current Version: v0.9.10** — [GitHub Releases](https://github.com/ViSiON-3/vision-3-bbs/releases)
>
> ⚠️ **Early Development:** ViSiON/3 is under active development and not yet feature-complete. Expect rough edges and missing features. Use at your own risk. Check the [releases page](https://github.com/ViSiON-3/vision-3-bbs/releases) and the [README](https://github.com/ViSiON-3/vision-3-bbs) for the current status of features.

---

## Installation

ViSiON/3 is a single directory: the programs, your settings in `configs/`,
your callers and messages in `data/`, and the menu set in `menus/`. Installing
is extracting that directory, running a setup script once, putting your
board's name on it, and starting it. Ten minutes from download to the first
caller, and nothing is installed anywhere else on the system.

**Always start with a release archive.** Pre-built bundles include all binaries (`vision3`, `v3mail`, `helper`, `strings`, `ue`, `config`, `menuedit`, `wfc`, `binkd`, `sexyz`) and all runtime assets (configs, menus, data skeleton, Synchronet JS door libraries). No Go toolchain or build tools required.

If you want to run from source instead, clone the repo and use `dev-setup.sh` — see [Keeping Binaries Updated](how-to-guides/keeping-binaries-updated.md).

---

## Step 1: Download a Release Archive

Download the archive for your platform from the [releases page](https://github.com/ViSiON-3/vision-3-bbs/releases):

| Platform | Architecture                      | Archive                                        |
| -------- | --------------------------------- | ---------------------------------------------- |
| Linux    | x86_64 (amd64)                    | `vision3-bundle-linux-amd64-v*.tar.gz`         |
| Linux    | ARM64                             | `vision3-bundle-linux-arm64-v*.tar.gz`         |
| Linux    | ARMv7 (Raspberry Pi 3/4)          | `vision3-bundle-linux-armv7-v*.tar.gz`         |
| macOS    | Universal (Intel + Apple Silicon) | `vision3-bundle-darwin-universal-v*.tar.gz`    |
| Windows  | x86_64                            | `vision3-bundle-windows-amd64-v*.zip`          |
| Windows  | x86 (32-bit)                      | `vision3-bundle-windows-386-v*.zip`            |

## Step 2: Extract

Pick an install location and extract the archive there.

Use an empty destination for a new board. For an existing board, follow
the [upgrade guide](getting-started/upgrading.md).

**Linux or macOS**

Choose the filename from the table above for your platform. For example,
on Linux amd64, run the following from your download directory.

```bash
mkdir vision3 &&
tar -xzf vision3-bundle-linux-amd64-v0.9.10.tar.gz -C vision3 &&
cd vision3
```

**Windows (PowerShell):**

```powershell
Expand-Archive vision3-bundle-windows-amd64-v*.zip -DestinationPath C:\vision3
cd C:\vision3
```

v0.9.10 bundles include `bin/sexyz.ini`. **For v0.9.9 bundles**, copy `configs/sexyz.ini` to `bin/sexyz.ini` if
the destination is missing. The [file transfer helper](files/file-transfer.md#installing-the-binary)
reads the copy beside its executable. Keep any customised copy already there.

## Step 3: Run the Setup Script

The setup script generates your SSH host key and creates any missing runtime directories.

**Linux / macOS:**

```bash
./setup.sh
```

**Windows (PowerShell):**

```powershell
.\setup.ps1
```

### macOS setup on v0.9.9

If `./setup.sh` stops at “Removing macOS quarantine attributes” on a
fresh installation, a file may already lack that attribute. The script
can exit before generating the SSH host key. On a **new board only**,
run these commands in the extracted directory.

```bash
mkdir -p doors/drive_c
if [ ! -e configs/ssh_host_rsa_key ]; then
    ssh-keygen -t rsa -b 4096 -f configs/ssh_host_rsa_key -N "" -q
fi
./vision3 doctor
```

Review the report for missing directories or other setup problems.
On an existing board, restore the original SSH host key from backup
so callers continue to recognise the server.

## Step 4: Configure Your BBS

Run the interactive config editor and set at minimum your BBS name, sysop name, location, and server settings:

```bash
./config          # Linux/macOS
.\config.exe      # Windows
```

Navigate to **System Setup** (key 1), then:
- **BBS Registration** (item 1) — board name, sysop name, location, timezone
- **Server Setup** (item 2) — SSH/Telnet ports and enabled flags

Press **Q** to quit and save when done.

See the [Configuration Guide](configuration/configuration.md) for all available settings.

## Step 5: Start the BBS

First, let the BBS check its own setup. From the install directory:

```bash
./vision3 doctor          # Linux/macOS
.\vision3.exe doctor      # Windows
```

It reads every config file and the menu set without starting anything and
prints a report; on a fresh install expect `CHECK WARNINGS` with the default
sysop password listed and nothing else serious. Anything marked `FAIL` (a
missing directory or host key, a config file that does not parse) is worth
fixing before the first caller arrives, and each finding says how. See
[Doctor](configuration/configuration.md#doctor).

Then start the board.

**Linux / macOS:**

```bash
./vision3
```

**Windows:**

```powershell
.\vision3.exe
```

The server listens on port 2222 (SSH) and 2323 (Telnet) by default.

To start the BBS automatically at boot on Linux, see
[Running as a systemd Service](how-to-guides/systemd-service.md).

## Step 6: Connect and Verify

```bash
ssh felonius@localhost -p 2222
# Default password: password
```

**Important:** Change the default password immediately after first login.

---

## Troubleshooting

### Port Already in Use

Change the SSH port in `./config` → System Setup → Server Setup (item 2), then restart the server.

### Permission Denied

```bash
chmod +x vision3
```

### SSH Key Issues

If you encounter SSH key errors, ensure the key exists at `configs/ssh_host_rsa_key`. Re-run `setup.sh` to regenerate it.

---

## Running from Source

If you want to run the latest unreleased code, clone the repo and use `dev-setup.sh`:

```bash
git clone https://github.com/ViSiON-3/vision-3-bbs.git ~/git/vision3
cd ~/git/vision3
./dev-setup.sh /opt/vision3 --symlink
```

This builds all binaries, creates a full BBS directory at the target path, and symlinks the binaries back to the repo. Rebuilding (`./build.sh`) automatically updates the BBS. See [Keeping Binaries Updated](how-to-guides/keeping-binaries-updated.md) for details.

---

## Next Steps

- Review the [Configuration Guide](configuration/configuration.md) to customize your BBS
- Set up [Message Areas](messages/message-areas.md) and [File Areas](files/file-areas.md)
- Configure [Door Programs](doors/doors.md) if desired
- Review [File Transfer Protocols](files/file-transfer.md) (sexyz ZModem 8k)
- Refer to [User Management](users/user-management.md) for managing users
- Set up the [WFC Sysop Console](how-to-guides/wfc-console.md) to monitor live callers remotely over SSH
- When a new version lands, follow [Upgrading](getting-started/upgrading.md) — config settings added since your version are not merged into your files automatically

---

## Technical Reference

What the bundle puts on disk and what the main binary accepts on its command line.

### Directory Structure After Installation

```text
vision3/
├── vision3              # Main BBS server binary
├── v3mail               # JAM message base / FTN mail processor
├── helper               # FTN setup utility
├── strings              # TUI string configuration editor
├── ue                   # TUI user editor
├── config               # TUI configuration editor
├── menuedit             # TUI menu editor
├── wfc                  # Sysop WFC console (connects over SSH)
├── setup.sh             # One-time setup script
├── bin/
│   ├── binkd            # FTN mailer
│   ├── sexyz            # ZModem file transfer binary
│   └── sexyz.ini        # Active file transfer settings
├── configs/             # Configuration files
│   ├── config.json
│   ├── doors.json
│   ├── file_areas.json
│   ├── strings.json     # Your changed strings, once ./strings saves one
│   ├── badusers.txt     # Handles refused at signup
│   ├── blocklist.txt, allowlist.txt  # IP lists
│   └── ssh_host_rsa_key # SSH host key (generated by setup.sh)
├── data/                # Runtime data (created automatically)
│   ├── users/           # User database and call history
│   ├── msgbases/        # JAM message bases
│   ├── ftn/             # FidoNet/echomail data
│   └── logs/            # Application logs (vision3.log)
├── doors/
│   ├── drive_c/         # DOS door C: drive (populate with your DOS door programs)
│   └── sbbs/            # Synchronet JS door runtime
│       ├── exec/load/   # JS utility libraries (recordfile.js, sbbsdefs.js, etc.)
│       ├── exec/dorkit/ # DORKit terminal I/O framework
│       └── xtrn/        # Door games (lord/, lord2/ included)
└── menus/v3/            # Menu system files
```

---

### Command Line Options

```bash
./vision3                      # start the BBS
./vision3 --output-mode=utf8   # force an encoding for every session
./vision3 doctor               # check the board and exit (also: --doctor)
./vision3 doctor --json        # the same report as JSON
./vision3 doctor --fix         # apply repairs including theme colour migration (--dry-run to preview)
```

| Flag | Meaning |
|------|---------|
| `--output-mode` | `auto` (default: detect per session), `utf8` or `cp437` for every caller. See [Encoding](advanced/encoding.md) |
| `doctor`, `--doctor` | Read-only health check of the board in the current directory; exit `0` clean, `1` warnings, `2` failures. See [Doctor](configuration/configuration.md#doctor) |
| `--json` | With `doctor`: JSON output |
| `--fix` | With `doctor`: create missing standard data directories, trim `strings.json` to the strings you changed, and remove the keys of an overlay `theme.json` that only repeat the shipped theme. Move custom overlay colours into `config.json` under `theme.colors` (each file backed up to `data/backups/` first) |
| `--dry-run` | With `--fix`: preview only |
