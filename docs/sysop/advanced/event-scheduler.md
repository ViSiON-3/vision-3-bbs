# Event Scheduler

The ViSiON/3 BBS includes a built-in event scheduler that runs maintenance tasks, polls FTN and QWK mail, and launches any other command on a cron-style timetable — the job a separate cron tab or a batch file did for a DOS board, kept inside the BBS where it can see your areas, log to your log, and show its history in the WFC console. An event is a command line with a schedule; the scheduler starts it at the right minute, limits how many run at once, kills one that runs too long, and remembers how it went.

## Overview

The event scheduler provides:

- **Scheduling**: At a time on chosen weekdays, every so many minutes, or by cron expression
- **Concurrency control**: Limit how many events run at once; an event that fires while every slot is busy waits for one instead of being dropped
- **Timeout protection**: Prevent runaway processes with configurable timeouts
- **Event chaining**: Run an event when another finishes, with an optional delay
- **Event history**: Track execution statistics, success/failure rates and skipped runs, visible in the WFC console's Events tab
- **Placeholder substitution**: Dynamic values in commands and arguments
- **Non-interactive execution**: All events run in batch mode (no TTY/PTY)

## Configuration

Use the [Configuration Editor](configuration/configuration.md#configuration-editor-tui)
(`./config`, key **0 — Event Scheduler**) to add, edit and remove events.
Press **I** to insert an event, fill in the fields, **Esc** to leave the
record, then **Q** and **Y** to save. The running board reschedules within a
couple of seconds; no restart is needed.

| Field | Meaning |
|-------|---------|
| Name | Shown in logs and the WFC Events tab |
| Event Type | What starts the event: **Timed**, **Interval**, **None** or **Advanced (cron)**. See [When an event runs](#when-an-event-runs) |
| Command | Path to the program; `{BBS_ROOT}` expands to the BBS directory |
| Args | Command-line arguments |
| Working Dir | Directory the command runs in |
| Timeout (sec) | Kill the command after this long; `0` = no limit. Also how long the event will wait for a free slot |
| Enabled | Off keeps the event on file without scheduling it |
| Run At Start | Also run once when the BBS starts |
| Run After | ID of the event this one follows (see [Event Chaining](#event-chaining-run_after)) |
| Delay After | Seconds to wait after the followed event finishes |

### When an event runs

The **Event Type** decides which fields follow it:

| Event Type | Fields | Example |
|------------|--------|---------|
| Timed | **Time** (`HH:MM`, 24-hour) and **Days to Run**, one switch per weekday | Mon-Fri at 08:00 |
| Interval | **Every (min)**, from 1 minute to a week (10080) | Every 15 minutes |
| None | None. Only **Run At Start** or **Run After** starts it | After "FTN poll" |
| Advanced (cron) | **Schedule**, a cron expression | `0 3 1 * *`, 3am on the 1st of the month |

**Run At Start** and **Run After** work with any type. On **Days to Run**, Left
and Right choose a day and Space turns it on or off. At least one day must be
on; turn **Enabled** off to stop an event.

An interval that fits the clock runs at even times: every 15 minutes is :00,
:15, :30 and :45, and every 2 hours is on the even hours. Any other, such as
45 minutes, counts from when the BBS started or last reloaded `events.json`.

The event list shows when each event runs, such as *Daily at 03:00*. A `+` after
it means the event also runs at startup or after another event.

`events.json` still stores the schedule as cron, so existing events need no
changes. A schedule the first two types can't express, such as one for a day of
the month or for several times a day, opens as **Advanced (cron)** and is kept as
written until you edit it. `*/45 * * * *` is one: cron runs it at :00 and :45,
not every 45 minutes.

The FTN and QWK wizards create their own poll events (`echomail_poll_<network>`,
`qwknet_poll_<key>`), so most boards only add the nightly message-base
maintenance by hand. The shipped `events.json` carries every example on this
page, disabled; enable the ones you want rather than retyping them. The file
format is in the [Technical Reference](#technical-reference).

### Finding Command Paths

```bash
# Check if binkd is installed
which binkd

# Common locations
/usr/bin/binkd
/usr/local/bin/binkd
~/bin/binkd
```

### Testing Commands Manually

Before adding to scheduler, test commands manually:

```bash
cd /home/bbs/git/vision3
/usr/local/bin/binkd -p -D data/ftn/binkd.conf
./v3mail toss --config configs --data data
./v3mail scan --config configs --data data
./v3mail ftn-pack --config configs --data data
```

## Common Use Cases

### FTN Mail Polling (Binkd)

**Events** is where you configure scheduled FTN hub polling. The FTN wizard
creates an enabled `echomail_poll_<network>` event that runs every 15 minutes.
Edit that event's interval or type for a different cadence or polling window, or disable
it to stop scheduled hub polls. The former **Poll Seconds** field in Echomail
Networks did not control hub polling and has been removed; legacy
`poll_interval_seconds` values in `ftn.json` are ignored.

> **Note:** If the integrated binkd mailer is enabled (Server Setup → Binkd
> Mailer), the scan/toss/ftn-pack scheduler events above **should be
> disabled**. The integrated mailer already runs its own export loop against
> the same JAM message bases; leaving both enabled risks two processes
> concurrently exporting the same bases (double-export). Scheduler events
> remain useful for forced polls (`binkd -p`) of specific hubs. See
> [ftn-echomail.md](messages/ftn-echomail.md#enabling-the-integrated-mailer-recommended).

To poll several hubs one after another — over a single line, say, or to toss
once after the last poll — chain the events with `run_after`; see
[Event Chaining](#event-chaining-run_after).

**Simple poll all nodes every 30 minutes:**

```json
{
  "id": "binkd_poll",
  "name": "Poll FTN Mail",
  "schedule": "*/30 * * * *",
  "command": "/usr/local/bin/binkd",
  "args": ["-p", "-D", "{BBS_ROOT}/data/ftn/binkd.conf"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 300,
  "enabled": true
}
```

**Poll specific node every 15 minutes:**

```json
{
  "id": "binkd_poll_fsxnet",
  "name": "Poll FSXNet Hub",
  "schedule": "*/15 * * * *",
  "command": "/usr/local/bin/binkd",
  "args": ["-P", "21:4/158@fsxnet", "-D", "{BBS_ROOT}/data/ftn/binkd.conf"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 300,
  "enabled": true
}
```

### Echomail Tossing (v3mail)

> **Note:** If the integrated binkd mailer is enabled, inbound mail is tossed
> automatically via `binkd.conf`'s `exec "v3mail toss"` hook and outbound mail
> is scanned/packed on the `export_interval_seconds` timer — these scheduler
> events are only needed when running binkd externally.

**Toss inbound echomail every hour:**

```json
{
  "id": "v3mail_toss",
  "name": "Toss Echomail",
  "schedule": "@hourly",
  "command": "/usr/bin/go",
  "args": ["run", "{BBS_ROOT}/cmd/v3mail", "toss", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 600,
  "enabled": true
}
```

**Scan outbound messages every 5 minutes:**

```json
{
  "id": "v3mail_scan",
  "name": "Scan Outbound Echomail",
  "schedule": "*/5 * * * *",
  "command": "/usr/bin/go",
  "args": ["run", "{BBS_ROOT}/cmd/v3mail", "scan", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 300,
  "enabled": true
}
```

**Pack outbound bundles (runs 2 minutes after scan):**

```json
{
  "id": "v3mail_ftn_pack",
  "name": "Pack Outbound Bundles",
  "schedule": "2,7,12,17,22,27,32,37,42,47,52,57 * * * *",
  "command": "/usr/bin/go",
  "args": ["run", "{BBS_ROOT}/cmd/v3mail", "ftn-pack", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 300,
  "enabled": true
}
```

### QWK Network Polling (v3mail)

The QWK Network Wizard creates an enabled `qwknet_poll_<key>` event for each
network you join, on the schedule you chose (default `*/30 * * * *`). One run
does the whole exchange with the hub, so no separate scan or toss events are
needed. Edit the schedule to change the cadence; disable the event to stop
polling that hub. Add one by hand for a network configured without the wizard:

```json
{
  "id": "qwknet_poll_dovenet",
  "name": "Poll QWK Hub (VERT)",
  "schedule": "*/30 * * * *",
  "command": "{BBS_ROOT}/v3mail",
  "args": ["qwk-poll", "--network", "dovenet", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 600,
  "enabled": true
}
```

See [QWK Networking](messages/qwk-networking.md).

### Full FTN Mail Workflow

Process mail in stages with timing offsets:

```json
{
  "events": [
    {
      "id": "binkd_poll",
      "name": "Poll FTN Mail",
      "schedule": "0,30 * * * *",
      "command": "/usr/local/bin/binkd",
      "args": ["-p", "-D", "{BBS_ROOT}/data/ftn/binkd.conf"],
      "timeout_seconds": 300,
      "enabled": true
    },
    {
      "id": "v3mail_toss",
      "name": "Toss Mail After Poll",
      "schedule": "5,35 * * * *",
      "command": "/usr/bin/go",
      "args": ["run", "{BBS_ROOT}/cmd/v3mail", "toss", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
      "working_directory": "{BBS_ROOT}",
      "timeout_seconds": 600,
      "enabled": true
    },
    {
      "id": "v3mail_scan",
      "name": "Scan Outbound After Toss",
      "schedule": "7,37 * * * *",
      "command": "/usr/bin/go",
      "args": ["run", "{BBS_ROOT}/cmd/v3mail", "scan", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
      "working_directory": "{BBS_ROOT}",
      "timeout_seconds": 300,
      "enabled": true
    },
    {
      "id": "v3mail_ftn_pack",
      "name": "Pack Outbound Bundles",
      "schedule": "10,40 * * * *",
      "command": "/usr/bin/go",
      "args": ["run", "{BBS_ROOT}/cmd/v3mail", "ftn-pack", "--config", "{BBS_ROOT}/configs", "--data", "{BBS_ROOT}/data"],
      "working_directory": "{BBS_ROOT}",
      "timeout_seconds": 300,
      "enabled": true
    }
  ]
}
```

This creates a workflow:
- **:00, :30** - Poll mail from uplinks
- **:05, :35** - Toss received mail into message bases
- **:07, :37** - Scan JAM bases for new outbound messages
- **:10, :40** - Pack outbound `.pkt` files into ZIP bundles for binkd pickup

### Nightly Message Base Maintenance

ViSiON/3 uses `v3mail` for JAM message base maintenance. The recommended nightly sequence runs in three stages, chained with `run_after` so each starts when the one before it finishes:

| When | Stage | Purpose |
|------|-------|---------|
| 2:03 AM | `fix --repair --all` | Check integrity and repair malformed headers |
| After fix | `purge --all` | Remove messages exceeding per-area age/count limits |
| After purge | `pack --all` | Defragment bases and reclaim space from deleted messages |

The fix runs at 2:03 because no poll, toss, scan or pack event in the template fires on that minute. Enable all three: purge and pack have no schedule of their own, so with the fix disabled they never run (the BBS logs a warning at startup when that happens).

Purge limits (`max_age`, `max_messages`) are configured per area in `message_areas.json`. See [Message Purge Configuration](messages/message-areas.md#message-purge-configuration) for details.

> **Note:** Those limits do nothing until an enabled event runs `v3mail purge`.
> A board with limits set and no such event logs a warning at every startup,
> and `./config` says *No enabled event runs 'v3mail purge', so this limit is
> not enforced* whenever you set Max Messages or Max Age on an area or under a
> network's Auto-Create settings. Enabling the three events below is the fix.

```json
{
  "events": [
    {
      "id": "nightly_msgbase_fix",
      "name": "Nightly Message Base Integrity Check",
      "schedule": "3 2 * * *",
      "command": "/usr/bin/go",
      "args": ["run", "{BBS_ROOT}/cmd/v3mail", "fix", "--repair", "--all"],
      "working_directory": "{BBS_ROOT}",
      "timeout_seconds": 3600,
      "enabled": true
    },
    {
      "id": "nightly_msgbase_purge",
      "name": "Nightly Message Base Purge",
      "run_after": "nightly_msgbase_fix",
      "comment": "Purge limits are read from max_age/max_messages in message_areas.json",
      "command": "/usr/bin/go",
      "args": ["run", "{BBS_ROOT}/cmd/v3mail", "purge", "--all"],
      "working_directory": "{BBS_ROOT}",
      "timeout_seconds": 3600,
      "enabled": true
    },
    {
      "id": "nightly_msgbase_pack",
      "name": "Nightly Message Base Pack",
      "run_after": "nightly_msgbase_purge",
      "command": "/usr/bin/go",
      "args": ["run", "{BBS_ROOT}/cmd/v3mail", "pack", "--all"],
      "working_directory": "{BBS_ROOT}",
      "timeout_seconds": 3600,
      "enabled": true
    }
  ]
}
```

### Nightly User Purge

Permanently remove soft-deleted user accounts that have exceeded the retention period configured in `configs/config.json` (`deletedUserRetentionDays`, default 30 days). Safe to run daily — accounts not yet past the retention window are left untouched.

```json
{
  "id": "purge_deleted_users",
  "name": "Nightly Deleted User Purge",
  "schedule": "0 3 * * *",
  "command": "{BBS_ROOT}/helper",
  "args": ["users", "purge"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 60,
  "enabled": true
}
```

See [Purging Deleted Users](users/user-management.md#purging-deleted-users) for full details including CLI usage and the `--dry-run` preview flag.

### Nightly Maintenance

Run maintenance script at 3 AM:

```json
{
  "id": "maintenance",
  "name": "Nightly Maintenance",
  "schedule": "0 3 * * *",
  "command": "/bin/sh",
  "args": ["-c", "cd {BBS_ROOT} && ./cleanup.sh && ./optimize.sh"],
  "timeout_seconds": 1800,
  "enabled": true
}
```

### Daily Backup

Daily backup at 2 AM with date in filename:

```json
{
  "id": "backup",
  "name": "Daily Backup",
  "schedule": "0 2 * * *",
  "command": "/usr/bin/tar",
  "args": ["-czf", "/backups/bbs-{DATE}.tar.gz", "{BBS_ROOT}/data"],
  "timeout_seconds": 7200,
  "enabled": true
}
```

## Event History

The scheduler tracks execution history in `data/logs/event_history.json`:

```json
[
  {
    "event_id": "ftn_poll",
    "last_run": "2026-02-11T14:30:00Z",
    "last_status": "success",
    "last_duration_ms": 1234,
    "run_count": 50,
    "success_count": 48,
    "failure_count": 2,
    "skip_count": 1,
    "last_skipped": "2026-02-11T02:00:00Z",
    "last_skip_reason": "no free slot within its timeout"
  }
]
```

History is updated after each event execution and saved on scheduler shutdown. The
`skip_*` fields appear once a firing has been skipped: the event was already
running, no slot freed up within its timeout, or the scheduler was shutting
down. The WFC console's **Events** tab shows the same history, with **Skipped**
and **Last Skipped** in an event's details.

## Logging

Event execution is logged to the BBS log with the following patterns:

- `INFO: Event scheduler started with N events`
- `INFO: Event 'event_id' (Event Name) scheduled: @hourly`
- `INFO: Event 'event_id' (Event Name) started`
- `INFO: Event 'event_id' (Event Name) completed in 1.234s (exit code: 0)`
- `ERROR: Event 'event_id' (Event Name) failed with exit code 1`
- `ERROR: Event 'event_id' (Event Name) timed out after 300s`
- `INFO: event waiting for a free slot: max concurrent events reached`
- `WARN: event skipped: already running`
- `WARN: event skipped: no free slot within its timeout`

Debug output (stdout/stderr) is logged at DEBUG level when events complete.

## Concurrency Control

The scheduler includes two levels of concurrency control:

1. **Global limit**: `max_concurrent_events` limits total concurrent executions
2. **Per-event limit**: An event will not start if it's already running

### Behavior

- If an event is due but is already running (or already waiting for a slot), that run is skipped
- If the global concurrency limit is reached, the event waits for a free slot, for up to its `timeout_seconds` (with no timeout, until shutdown), and then runs. If no slot frees up in that time, the run is skipped
- Skipped runs are logged as warnings and counted in the event's history: the WFC console's Events tab shows **Skipped** and **Last Skipped** (with the reason) in the event's details, and an event that is waiting shows as `waiting for slot`

### Example

With `max_concurrent_events: 2`:

```text
Time  Event A  Event B  Event C  Result
----  -------  -------  -------  ------
0:00  Start    -        -        A runs (1/2 slots)
0:01  Running  Start    -        B runs (2/2 slots)
0:02  Running  Running  Due      C waits (limit reached)
0:03  Done     Running  Start    C runs (A freed slot)
```

## Event Chaining (`run_after`)

An event can follow another event instead of, or as well as, having a
schedule. Set `run_after` to the ID of the event it follows, and optionally
`delay_after_seconds` to wait before it starts:

```json
{
  "id": "echomail_poll_tqwnet",
  "name": "Poll tqwNet (after fsxNet)",
  "run_after": "echomail_poll_fsxnet",
  "delay_after_seconds": 30,
  "command": "{BBS_ROOT}/bin/binkd",
  "args": ["-p", "-P", "1337:3/123@tqwnet", "{BBS_ROOT}/data/ftn/binkd.conf"],
  "working_directory": "{BBS_ROOT}",
  "timeout_seconds": 300,
  "enabled": true
}
```

In the events editor these are the **Run After** and **Delay After** fields.

How it behaves:

- **The chained event runs when its parent finishes, whatever the parent's
  exit status.** "Run after" is about order, not success: a poll that failed
  is exactly when the next network still wants its turn. An event that must
  not run after a failure should be a different event.
- **A chained event needs no schedule.** One with only `run_after` is fine; one
  with both fires on its schedule *and* after its parent.
- **Several events may follow one parent**, and chains may be several events
  long (up to 16 deep, which is more than any real chain).
- **A disabled event is never chained**, the same as it is never scheduled,
  and it is ignored when the chain graph is checked.
- **A cycle disables chaining for every event.** A after B after A would
  re-trigger forever, so the scheduler refuses the whole graph at startup or
  reload, logs an error naming the loop, and runs schedules only until the
  loop is broken in the events editor.
- **Chained events count toward `max_concurrent_events`**, but the parent
  gives its slot back before the child asks for one, so a limit of 1 still
  chains.
- A `run_after` naming an event that does not exist is warned about at
  startup and never fires. An enabled event naming itself counts as a cycle
  and disables chaining like any other loop. A disabled event still gets
  these warnings, but never takes part in chaining or in the cycle check.
- A BBS shutdown cancels a chained event still waiting out its delay.

## Error Handling

### Non-Fatal Errors (logged, scheduler continues)

- Event fails to start (command not found)
- Event times out
- Event exits with non-zero status
- Concurrency limit reached
- History save fails

### Fatal Errors (prevent scheduler startup)

- Invalid cron syntax in configuration
- Configuration file parse errors
- Cannot create event history directory

## Security Considerations

- Events run with the same privileges as the BBS process
- Use absolute paths for commands to avoid PATH attacks
- Validate command paths and arguments before enabling events
- Use `timeout_seconds` to prevent runaway processes
- Review environment variables for sensitive data
- Events run non-interactively (no stdin/terminal access)

## Troubleshooting

### Event Not Running

**Check logs for scheduler startup:**

```bash
tail -f data/logs/vision3.log | grep "Event"
```

Look for:
```text
INFO: Event scheduler started with N events
INFO: Event 'event_id' scheduled: @hourly
```

**If missing:**
1. Verify the event has `enabled: true` in `configs/events.json` (the root-level `enabled` is ignored)
2. Check cron schedule syntax
3. Review BBS startup logs for configuration errors
4. If the event only has `run_after`, make sure the event it follows is enabled too

### Command Not Found

```text
ERROR: Event 'binkd_poll' failed to start: fork/exec /usr/local/bin/binkd: no such file or directory
```

**Fix:**
- Find correct path: `which binkd`
- Use absolute path in `command` field
- Test command manually before adding to scheduler

### Config File Not Found

```text
ERROR: Event 'v3mail_toss' stderr: cannot open config directory
```

**Fix:**
1. Verify directory exists: `ls -la configs/`
2. Use absolute path or `{BBS_ROOT}/configs` for `--config` argument
3. Check `working_directory` is set correctly
4. Verify directory permissions

### Event Timeout

```text
ERROR: Event 'event_id' timed out after 300s
```

**Fix:**
- Increase `timeout_seconds` value
- Optimize the command/script
- Check for hung processes: `ps aux | grep command-name`
- Test command duration manually

### Event Always Skipped

```text
WARN: Event 'binkd_poll' skipped: already running
```

**Fix:**
- Event still running from previous execution
- Increase `timeout_seconds` if command is slow
- Space out schedule (use `*/30` instead of `*/15`)
- Check for stuck processes

**No free slot:**

```text
INFO: event waiting for a free slot: max concurrent events reached
WARN: event skipped: no free slot within its timeout
```

An event that fires while every slot is busy waits for one, for up to its
`timeout_seconds`. It is only skipped when none frees up in that time, and
the skip is recorded in its history (`skip_count`, `last_skip_reason`) and
shown in the WFC Events tab.

**Fix:**
- Increase `max_concurrent_events`
- Give the event a longer `timeout_seconds` so it can wait out the busy period
- Stagger event schedules to avoid conflicts
- Reduce event durations

### Areas Grow Past Their Limits

```text
WARN: message areas have purge limits but no enabled event runs 'v3mail purge', so the limits are not enforced; enable the nightly purge event in events.json
```

`max_messages` and `max_age` on a message area are only enforced by an event
that runs `v3mail purge --all`. Enable the nightly sequence under
[Nightly Message Base Maintenance](#nightly-message-base-maintenance); the
config editor shows the same note when you set a limit without one.

**Purge is enabled but never runs:**

```text
WARN: event runs after a disabled event and has no schedule of its own; it will never run — enable the event it follows
```

The shipped purge and pack events have no schedule; they follow the fix
event. Enable all three.

### Event Always Failing

```text
ERROR: Event 'event_id' failed with exit code 1
ERROR: Event 'event_id' stderr: [error message]
```

**Debug steps:**
1. Check stderr in BBS logs (DEBUG level)
2. Test command manually with exact arguments
3. Verify working directory exists and is accessible
4. Check file permissions on command and config files
5. Test environment variables are set correctly
6. Review command-specific logs if available

## Disabling the Scheduler

The scheduler always runs; the root-level `"enabled"` key in `events.json` is
kept for older files and ignored. To stop everything, disable each event
(**Enabled** = No in the editor, or `"enabled": false` in the file). A board
with no enabled events starts normally and schedules nothing.

## Technical Reference

Everything below is for hand-editing `configs/events.json`. The config editor
writes the same keys; after a hand edit, the running board picks the file up
within a couple of seconds, and `vision3 doctor` reports a file that does not parse.

### File Format

`configs/events.json` is a JSON object with a list of events. The shipped
template carries every example on this page, disabled.

### Basic Structure

```json
{
  "enabled": true,
  "max_concurrent_events": 3,
  "events": [
    {
      "id": "my_event",
      "name": "My Scheduled Event",
      "schedule": "*/15 * * * *",
      "command": "/path/to/command",
      "args": ["arg1", "arg2"],
      "working_directory": "/path/to/workdir",
      "timeout_seconds": 300,
      "enabled": true,
      "environment_vars": {
        "VAR_NAME": "value"
      }
    }
  ]
}
```

### Configuration Fields

#### Root Configuration

- **enabled** (boolean): Deprecated and ignored — the scheduler always runs; enable/disable individual events instead (kept for compatibility with older versions)
- **max_concurrent_events** (integer): Maximum number of events that can run simultaneously (default: 3)
- **events** (array): List of event configurations

#### Event Configuration

- **id** (string, required): Unique identifier for the event
- **name** (string, required): Human-readable name for logging
- **schedule** (string): Cron schedule expression (see below). Required unless the event is `run_at_startup` or has a `run_after`
- **command** (string, required): Path to the executable
- **args** (array): Command-line arguments
- **working_directory** (string): Directory to run the command in
- **timeout_seconds** (integer): Maximum execution time (0 = no timeout)
- **enabled** (boolean): Enable/disable this specific event
- **environment_vars** (object): Environment variables to set
- **run_at_startup** (boolean): Also run once when the BBS starts (**Run At Start** in the editor)
- **run_after** (string): Event ID this event follows; it runs when that event finishes (see [Event Chaining](#event-chaining-run_after))
- **delay_after_seconds** (integer): Seconds to wait after the `run_after` event finishes before starting
- **comment** (string): Free-text note; the BBS ignores it

### Cron Schedule Syntax

The scheduler uses standard 5-field cron syntax:

```text
┌───────────── minute (0-59)
│ ┌───────────── hour (0-23)
│ │ ┌───────────── day of month (1-31)
│ │ │ ┌───────────── month (1-12)
│ │ │ │ ┌───────────── day of week (0-6, Sunday=0)
│ │ │ │ │
│ │ │ │ │
* * * * *
```

#### Examples

- `* * * * *` - Every minute
- `*/15 * * * *` - Every 15 minutes
- `0 * * * *` - Every hour (at minute 0)
- `0 3 * * *` - Daily at 3:00 AM
- `0 0 * * 0` - Weekly on Sunday at midnight
- `0 0 1 * *` - Monthly on the 1st at midnight

#### Special Schedules

The scheduler also supports special keywords:

- `@hourly` - Run once an hour (same as `0 * * * *`)
- `@daily` - Run once a day at midnight (same as `0 0 * * *`)
- `@weekly` - Run once a week on Sunday at midnight
- `@monthly` - Run once a month on the 1st at midnight
- `@yearly` - Run once a year on January 1st at midnight

### Placeholders

Event commands and arguments can include placeholders that are substituted at runtime:

- `{TIMESTAMP}` - Unix timestamp (seconds since epoch)
- `{EVENT_ID}` - Event identifier
- `{EVENT_NAME}` - Event name
- `{BBS_ROOT}` - BBS installation directory
- `{DATE}` - Current date (YYYY-MM-DD)
- `{TIME}` - Current time (HH:MM:SS)
- `{DATETIME}` - Current date and time (YYYY-MM-DD HH:MM:SS)

#### Example with Placeholders

```json
{
  "id": "backup",
  "name": "Daily Backup",
  "schedule": "@daily",
  "command": "/usr/local/bin/backup.sh",
  "args": [
    "{BBS_ROOT}/data",
    "/backups/bbs-{DATE}.tar.gz"
  ],
  "timeout_seconds": 3600,
  "enabled": true
}
```

### Quick Reference

#### Cron Schedule Patterns

| Schedule | Description |
|----------|-------------|
| `* * * * *` | Every minute |
| `*/5 * * * *` | Every 5 minutes |
| `*/15 * * * *` | Every 15 minutes |
| `*/30 * * * *` | Every 30 minutes |
| `0 * * * *` | Every hour (at minute 0) |
| `0 */2 * * *` | Every 2 hours |
| `0 0 * * *` | Daily at midnight |
| `0 3 * * *` | Daily at 3 AM |
| `0 0 * * 0` | Weekly (Sunday midnight) |
| `0 0 1 * *` | Monthly (1st at midnight) |
| `@hourly` | Every hour |
| `@daily` | Once per day at midnight |
| `@weekly` | Weekly on Sunday |
| `@monthly` | Monthly on the 1st |
