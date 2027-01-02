# Admin Roles

An access level decides most of what a caller may do, and the admin
functions go with the top of it: the Admin Menu and the user editor are the
SysOp's (`sysOpLevel`, 255 by default). Giving someone a level high enough to
validate new users would give them every other admin function too.

A **role** hands out one admin job without raising anyone's level. You define
roles in `configs/roles.json`, each a name and the **permissions** it grants,
and give them to users in [`./ue`](users/user-editor.md) or the
[Admin Menu's user editor](users/admin-menu.md#r--roles-u--groups). The person keeps their
level, their time limit and their door privileges; the role adds that one
job and nothing else.

A board with no roles works exactly as before. SysOps keep every admin
function whether or not any roles are defined.

## Permissions

A permission is an admin action the BBS defines:

| Permission | What it allows |
|---|---|
| `users.validate` | Review accounts waiting for validation and approve them. Approving sets the account validated and raises its level to `regularUserLevel` if it is below that. |
| `messages.moderate` | Delete any message in a message area from the reader. A role can grant it in some areas or conferences only (see [Limiting a grant to some areas](#limiting-a-grant-to-some-areas)). It never covers private mail. |
| `users.edit` | In the user editor, change the real name, group/location and private note of accounts below `coSysOpLevel`. |
| `users.ban` | Ban, un-ban and un-validate accounts below `coSysOpLevel`, in the user editor or with `BANUSER` and `UNVALIDATEUSER`. |
| `files.manage` | Look after the files in a file area: edit any file's description, delete, move and rename files, and work through the upload review queue. A role can grant it in some file areas or conferences only. |

`users.validate` is approval and nothing more. In the queue, someone who has
it below SysOp level sees each pending account's handle, real name,
group/location, sign-up date and number of calls, and can press `G` to
approve and `S` to save. They can't see the private note or the flags, and
can't change a level, flags, roles or password, ban, delete or
un-validate. The BBS checks this when the change is saved, not only by
hiding keys, so there is no way round it through another screen.

`messages.moderate` is what an area's [sponsor](users/sponsor-menus.md#moderating-messages)
can already do in their area, and a co-SysOp in every area. A role hands it
out without a sponsorship or a co-SysOp level. Editing an area's settings
stays with its sponsor and co-SysOps.

Every delete made through a role or a sponsorship is logged at `INFO` as
`message deleted by moderator`, with the area, the message, its author and
subject, and the grant that allowed it.

`users.edit` and `users.ban` open the user editor's full list (`ADMINLISTUSERS`)
in a limited view. It lists only accounts below `coSysOpLevel` (never User #1,
never deleted accounts), and offers only the keys the holder's permissions
use:

- **`users.edit`:** `B` real name, `C` group/location, `D` private note.
- **`users.ban`:** `G` validated (to un-validate) and `0` ban / un-ban. An
  un-ban restores the account to `regularUserLevel` and validates it.
  Nobody can ban themselves.

Level, flags, roles, groups, handle, password, the network chat bar and
deleting an account stay the SysOp's. So does the time limit, which only
`./ue` edits. As with validation, the BBS checks each change when it's
saved, so another screen can't get round it. The audit log's `notes` records
the grant, for example `users.ban via role moderator`.

The shipped Admin Menu stays SysOp-only. To give a holder the editor, add a
command such as `RUN:ADMINLISTUSERS` with `ACS: PERM:users.edit|PERM:users.ban`,
or `RUN:BANUSER` with `ACS: PERM:users.ban`.

`files.manage` is what a co-SysOp could already do with the files in any
area. In the file list (lightbar), the holder gets the management keys
(`*` shows them): **Edit** description, **Kill**, **Move** and **Rename**,
in the areas the grant covers. **Move** needs the grant in the area the
file goes to as well. `EDITUPLOAD` lets them change any file's
description in those areas, not only their own uploads. The review queue
(`EDITFILERECORD`) opens for them and lists only those areas. The areas
themselves (their ACS, path or name) stay with the SysOp.

Below co-SysOp level, a manager must also meet the area's `acs_list`.
This applies to the review queue and both ends of a move. Each action
checks list access again before saving, so raising the requirement at
a prompt can stop the change. Co-SysOps and SysOps keep every area.

Every change made through a role is logged at `INFO` as `file deleted by
file manager` (or `moved`, `renamed`, `description changed`), with the file,
the area and the grant that allowed it. Each action checks the grant again
just before it changes anything, so one taken away while the holder is at a
prompt stops it.

## roles.json

```json
{
    "roles": [
        {
            "name": "validator",
            "description": "Reviews new accounts and approves them",
            "permissions": ["users.validate"]
        }
    ]
}
```

| Field | Meaning |
|---|---|
| `name` | The role's name: a letter, then letters, digits, `_` and `-`, up to 24 characters, not ending in `-`. Case doesn't matter; it is stored in lower case. |
| `description` | Optional, for your own notes. |
| `permissions` | The permissions the role grants, from the table above. |

New installs ship this file with the `validator` role above, assigned to
nobody.

### Limiting a grant to some areas

A permission can be written as an object instead of a name. A scoped
permission then applies only in the areas it lists by tag, and in every area
of the conferences it lists by tag. The areas are of the permission's kind:
message areas for `messages.moderate`, file areas for `files.manage`:

```json
{
    "name": "fsxnet_mod",
    "description": "Moderates fsxNet and the local general area",
    "permissions": [
        {"permission": "messages.moderate", "conferences": ["FSXNET"], "areas": ["GENERAL"]}
    ]
},
{
    "name": "librarian",
    "description": "Looks after the utilities and the upload drop box",
    "permissions": [
        {"permission": "files.manage", "areas": ["UTILS", "UPLOADS"]}
    ]
}
```

A plain name, or an object with neither list, covers every area. An object
that names `areas` or `conferences` but leaves the list empty is ignored,
rather than read as every area. Tags are
matched without regard to case. A tag that doesn't match any area or
conference covers nothing, and doctor warns about it. A permission that
isn't scoped (`users.validate`) can't be limited; a grant that tries is
ignored. Roles only ever add permissions. There are no deny rules and no
inheritance: a user with two roles has what both grant.

The BBS rereads `roles.json` when it changes, with no restart. Mistakes can
only ever grant less:

- A role with a bad or repeated name is ignored.
- A permission the BBS doesn't know (`users.vaildate`) grants nothing.
- A grant object with a key other than `permission`, `areas` and
  `conferences` (`"area"` for `"areas"`) is ignored, rather than read as a
  grant for every area.
- If the file isn't valid JSON, no role grants anything until it is fixed.
  Deleting the file removes every role.

Each problem is logged when the file loads, and `vision3 doctor` lists them
under **Access control**, with any user whose record names a role or group
the file doesn't define.

## Groups

A **group** is a named list of people, for ACS strings: `GROUP:fsxnet-ops`
on a menu command, a message area's `acs_read`, a door. Being in a group
grants no admin permission; it only identifies who is in it. Groups go in the
same file, under `groups`:

```json
{
    "roles": [],
    "groups": [
        {"name": "fsxnet-ops", "description": "Runs the fsxNet echoes"},
        {"name": "beta", "description": "Tries new doors first"}
    ]
}
```

Group names follow the same rules as role names. A group and a role may
share a name; they are separate. A group with a bad or repeated name is
ignored, and doctor reports it.

Put someone in a group in `./ue` (the **Roles/Groups** dialog) or the Admin Menu's
user editor (`U`), the same way as roles.

Groups and [named flags](#named-flags) both identify people for ACS without
granting anything. A group is a list of people you name together, and has a
mail address; a flag is a mark on one person, and can expire.

A group can also be sent mail as `@fsxnet-ops`: see
[Mail to a group](messages/private-mail.md#mail-to-a-group). `mail_acs`
decides who may send it; without one, the group's members and co-SysOps
and up may:

```json
{"name": "fsxnet-ops", "mail_acs": "S20&V"}
```

Doctor checks `mail_acs` like every other ACS string.

`@everyone` reaches every account without a group being defined: see
[Mail to everyone](messages/private-mail.md#mail-to-everyone). Defining a
group named `everyone` replaces it.

## Named flags

A **named flag** marks a user for ACS strings, like the one-letter flags
(`FA`), but with a name and, if you like, an expiry: `FLAG:donor` on a door
for supporters, `FLAG:beta_tester` on a menu until a test ends. Flags are
declared in the same file, under `flags`, each with a description:

```json
{
    "roles": [],
    "flags": [
        {"name": "donor", "description": "Supports the board; gets the extra doors"},
        {"name": "beta_tester", "description": "Trying the new file areas"},
        {"name": "helper", "description": "Answers new users over the holidays"}
    ]
}
```

Flag names follow the rules for role names, and must be **two or more
characters**: a one-character name is the legacy flag (`FLAG:A` is still
`FA`, read from the user's **Flags**). The ACS term names (`LEVEL`, `NOTE`,
`ROLE`, `GROUP`, `PERM` and the rest) are reserved. A flag with a bad,
reserved or repeated name is ignored, and doctor reports it. A flag, a
group and a role may share a name; they are separate.

**A flag only marks a user; a role grants permissions.** Gating a menu
command on `FLAG:validator` shows the command, but doesn't open the
validation queue: the queue checks `users.validate`, which only a role
gives. Use a flag to decide who sees or reaches something, and a role for
what someone may do as an admin.

### Granting, expiring and revoking

Only a SysOp sets named flags: in `./ue` (**Named Flags** opens a dialog)
or the Admin Menu's user editor (`L`). Both take the same list, separated
by commas:

```text
beta_tester, donor=2027-01-01, helper=2026-12-24 18:00
```

A name alone never expires. `=` and a date, or a date and time, sets an
expiry on the board's clock (its `timezone` setting): the flag passes until
that instant and fails from it on. A date alone is midnight at its start, so
`donor=2027-01-01` passes through 31 December. An RFC 3339 time
(`2027-01-01T00:00:00Z`) is taken as it is. To revoke a flag, leave it out of
the list.

Each name is checked against `roles.json` as you type, and a new expiry that
has already passed is refused. A grant that has expired stays on the record,
shown as expired (`donor expired 2027-01-01`), until you take it off; the
list can be saved again with it in.

The record keeps each flag with its expiry as an RFC 3339 instant (UTC), in
`namedFlags`:

```json
"namedFlags": {"beta_tester": "", "donor": "2027-01-01T08:00:00Z"}
```

Expiry is checked each time a string is: nothing needs to run to end a
grant, and someone online loses the flag at the instant it expires. A grant
or revocation made in `./ue` while the user is online reaches their session
within a second, at its next check, and their session's next save can't
bring a revoked flag back.

Doctor's **admin roles** check reports a user with a flag `roles.json`
doesn't declare, or with an expiry that isn't an RFC 3339 time (such a
grant never passes).

## Giving someone a role

- **`./ue`:** **Roles/Groups** on the edit screen opens a dialog. Type role
  names separated by commas or spaces, each with an optional
  [expiry](#until-a-date); a role with an expiry needs a comma on each side
  (`msgops, validator=2027-01-01`). Clear the line to remove them all.
- **Admin Menu:** `E` (Edit Users), select the user, press `R`.

Both check each name against `roles.json` as you type it, so a misspelt or
undefined role is refused instead of saved. Only a SysOp can assign roles.

### Until a date

A role can be given until a time, for a temporary validator or a
moderator covering a holiday: write `=` and the date, or the date and time,
after its name, as for [named flags](#granting-expiring-and-revoking):

```text
msgops, validator=2027-01-01, greeter=2026-12-24 18:00
```

Times are on the board's clock (its `timezone` setting), and a date alone is
midnight at its start. The role grants its permissions until that instant
and nothing from it on: an admin command, `ROLE:` and `PERM:` all stop
then, for someone online too, and a save they started in the validation
queue before it is refused after it. Nothing needs to run to end the grant.
A new expiry that has already passed is refused; to hold the role for good
again, write its name without one.

An expired role stays on the record, shown as expired
(`validator expired 2027-01-01`), until you take it off. The editors list
the user's roles with their expiries, and the ACS tester shows them on its
**Roles:** line.

A role given until a time is kept apart from those held for good, under
`expiringRoles`, with its expiry as an RFC 3339 instant (UTC):

```json
"roles": ["msgops"],
"expiringRoles": {"validator": "2027-01-01T08:00:00Z"}
```

A BBS older than this ignores `expiringRoles`, so if you go back to one, a
role given until a time grants nothing there, rather than lasting for ever,
and that BBS drops it on its next save. Doctor's **admin roles** check
reports an expiry that isn't an RFC 3339 time (the role grants nothing) and
a role in both lists (it is held for good).

## Taking a role away

Take the role off the user, let its [expiry](#until-a-date) pass, or remove
it or its permission from `roles.json`. The change applies from the next protected action, even for
someone who is online with the validation queue already open: their next
save is refused. The BBS rereads the user's record just before each save,
picking up a `./ue` edit within a second.

## Menus: ROLE and PERM

Two [ACS terms](reference/acs.md#admin-roles-and-permissions) let menus
follow roles:

- `PERM:users.validate` passes for anyone who holds the permission: a
  SysOp, or a user with a role that grants it. Use this to offer a command,
  since it uses the same check as the command itself.
- `PERM:messages.moderate` answers for the caller's current message area:
  a co-SysOp, the area's sponsor, or a role that grants it there.
- `PERM:files.manage` answers for the caller's current file area: a
  co-SysOp, the area's sponsor, or a role that grants it there. The shipped file menu's `E`
  opens the review queue for SysOps only (`ACS: SYSOP`). To give a holder
  the queue, add a command for `RUN:EDITFILERECORD` with
  `ACS: PERM:files.manage`.
- `ROLE:validator` passes for a member of the role. A SysOp is not a member
  of a role unless it is assigned to them.
- `GROUP:fsxnet-ops` passes for a member of the group, in the same way.

The shipped Admin Menu stays SysOp-only. To give a validator a way into the
queue, add a command to a menu they can reach with
[`menuedit`](menus/menu-system.md), for example `/VAL` on the main menu:

```json
{
    "KEYS": "/VAL",
    "CMD": "RUN:VALIDATEUSER",
    "ACS": "PERM:users.validate",
    "HIDDEN": false,
    "NODE_ACTIVITY": "Validating Users"
}
```

The login step [`NEWUSERVAL`](users/login-sequence.md#newuserval) also offers the
queue to anyone with `users.validate`, provided its `sec_level` lets them
reach it. The shipped `login.json` sets 255; lower it, or remove it, to
include your validators.

A string that names a role or group `roles.json` doesn't define fails for
every caller, SysOps included, and `!` can't make it pass. So a typo in
`!ROLE:validatr` or `!GROUP:fsxnet-op` locks everyone out rather than
letting everyone in. Doctor reports such strings as failures.

## The audit log

Every change made through the user editors is written to
`data/users/admin_activity.json` with who made it, to which account, and the
field. A change made through a role also records the grant that allowed it
in `notes`, for example `users.validate via role validator`.

## Co-SysOps and sponsors

Roles don't replace or widen what a level or a sponsorship already gives.

- A co-SysOp holds `messages.moderate` and `files.manage` in every area by
  level, as before, and no other permission unless a role grants it:
  `users.validate`, `users.edit` and `users.ban` aren't theirs by level,
  any more than the user editor was before.
- A message-area [sponsor](users/sponsor-menus.md) keeps their area: they
  hold `messages.moderate` there, and only the sponsor and co-SysOps can
  change its settings. A role that grants moderation in an area doesn't
  make anyone its sponsor.
- A file-area [sponsor](files/file-areas.md#sponsors) holds `files.manage` in
  their area.
- Neither a role nor a sponsorship reaches `PRIVMAIL`: private mail has no
  moderator below co-SysOp level.
