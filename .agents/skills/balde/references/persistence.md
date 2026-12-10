# Persistence and backups

Read this the first time you create, look for, move, back up or restore a
budget in an environment. It turns the rules in "Where the budget lives"
(SKILL.md) into procedures. Everything below reflects how the CLI behaves
today.

## What a budget directory contains

| File | What it is | Created by | Permissions |
| --- | --- | --- | --- |
| `balde.json` | Currency, separators, frequency, `encrypted` flag | `balde init`, `balde encrypt` | `0600` |
| `balde.db` (plain) | One SQLite file; no `-wal` or `-shm` sidecar | `balde init` | umask default, usually `0644` |
| `balde.db` (encrypted) | One AES-256-GCM blob, rewritten at the end of every command | `balde init --password`, `balde encrypt` | `0600` |
| `balde.db.backup` | Plain copy left behind by `balde encrypt` | `balde encrypt` | Original file permissions |
| `.balde/plugins/` | Plugin lockfile and source: code, not data | `balde plugin install` | - |

The two budget files must stay together. Commands read `balde.json` from the
directory that holds `balde.db`, so a database without its config is not a
budget.

Two half-states are traps, and both usually mean an interrupted copy:

- Only `balde.json`. For a plain budget `balde status` does not fail: it
  creates an **empty** `balde.db`, which then looks like a budget that lost
  its data.
- Only `balde.db`. `balde init` writes a new `balde.json` and then fails,
  leaving a directory that still is not a working budget.

Restore the missing file from a backup, or ask the user. Never try to repair
either state with `balde init` or by copying a config from another budget.

## Choosing a durable directory

You cannot prove persistence from inside a session: every directory looks the
same while you are in it. Decide from evidence, in this order:

1. **What the environment documents.** Sandboxed agents usually state which
   paths survive (a home volume, a mounted folder). That is the answer, and it
   beats a working directory that merely looks permanent.
2. **What the user says**, when nothing is documented. Ask where budgets
   should live.
3. **Nothing.** Say so. Tell the user that this session's storage is
   temporary and that a budget created here may disappear, and let them decide.
   Do not promise the budget will be there next time.

Whatever the location:

- It must be writable and outside git repositories.
- Create it owner-only: run `umask 077` before `balde init`, or `chmod 600`
  both files right after.
- One budget per directory. The file names are fixed, so two budgets in one
  directory is impossible; one budget spread over two directories is a copy,
  and copies are backups (see below).
- Keep the `balde` binary in a durable place as well. In a new session a
  missing binary says nothing about the budget: look for the budget files
  first, then reinstall.

## Recording the location

After `balde init`, save one entry in the agent's own persistent instructions
or memory: whatever this environment keeps between sessions. Keep it a
pointer.

```text
balde budget: /home/me/balde/personal (plain). Created 2026-12-10.
Pointer only: no balances, transactions or passwords in this note.
```

Never record balances, transactions, account names or passwords. The record
cannot bring a budget back — it only says where to look — and it is read into
context in every later session, so anything financial in it travels with it.

If the environment has no persistent instruction mechanism, or writing to it
fails, give the user the exact path and ask them to repeat it in the next
session. Update the entry when the budget moves or is encrypted, and remove it
once the user confirms the budget was deleted.

## Resuming in a new session

In order:

1. **Working directory.** If `balde.db` and `balde.json` are both here, this
   is a candidate.
2. **The record.** If a location is recorded, that is another candidate (or
   the same one).
3. **Known locations**, if the working directory and record do not locate
   the budget: look in documented durable storage or the agent's accessible
   home directory. Finding files there does not prove persistence. Skip
   temp folders, and skip
   matches inside a directory you use for backups: those are copies, not
   budgets in use.
4. **Count the candidates.**
   - None: tell the user that no budget was found and ask where it is. Do not
     run `balde init`.
   - One: verify it and open it (next two steps).
   - More than one: list them by path, one line each, and ask which one. Never
     pick silently, and do not run commands against a budget the user has not
     chosen.
5. **Verify before the first command**: both `balde.db` and `balde.json` exist
   and are non-empty. A half-state means an interrupted copy (see above).
6. **Open it**: `cd <budget-dir> && balde status --json`. For an encrypted
   budget, see the next section.
7. **Confirm if needed**: if you found a previously unrecorded budget, report
   its path and confirm it is the intended one before making changes.

If a recorded path no longer exists, say so and continue with step 3. Creating
a replacement budget is never your call.

## Encrypted budgets across sessions

The unlock cache lives in the OS temp directory and can expire or disappear
between sessions. It contains the password: do not read, copy or back it up.

- If locked, use approved secret injection through `BALDE_PASSWORD` or ask
  the user to unlock locally in the same environment. Do not ask for the
  password in chat, put it in a tool command, or save it in notes.
- Run `balde unlock` from the budget directory with `BALDE_PASSWORD` supplied
  through the approved secret channel.
  `unlock` ignores `--dir`. Its `--db` flag takes the database path, and the
  session it creates is tied to that exact path string, so
  `balde unlock --db /abs/path/balde.db` does not unlock `balde status` run
  from inside the directory. Running every command from inside the budget
  directory keeps the session consistent.
- A locked budget shows up as `Error: open db: read password: inappropriate
  ioctl for device`: a command tried to prompt for a password and there is no
  terminal. That means "locked", not "broken". Use the unlock workflow above.
- Encryption protects the file at rest, on disk and in backups. It hides
  nothing from you or your provider once the budget is unlocked and read.

## Copies and backups

Persistence is not backup. Before making any copy, be able to say who runs
backups and when. If the answer is "nobody", tell the user that instead of
letting them assume they are covered.

A consistent copy, made while no `balde` command is running:

1. Copy `balde.db` and `balde.json` together, in one step, into a new
   directory with a dated name. Never overwrite the previous copy: an
   overwritten backup repeats every mistake made since the last one.
2. Never copy while a command is running. A plain database can be mid-write,
   and an encrypted one is rewritten whole at the end of every command, even a
   read-only one.
3. Keep copies outside the budget directory, in a directory named for
   backups. If the only durable storage is the same volume as the budget, say
   so: that copy survives a mistaken delete, not a lost disk.

Verify before calling it a backup, on a **second** copy. Never on the backup
itself: opening a database with any `balde` command rewrites the file.

1. Copy the backup's two files into a fresh temp directory.
2. Run `balde status --json` there and in the live budget, and compare the two
   outputs. They are identical for identical state. Unlock the temp copy first
   if the budget is encrypted.
3. If the `sqlite3` command-line tool is installed,
   `sqlite3 <temp-dir>/balde.db "PRAGMA integrity_check;"` must answer `ok`.
   It cannot read an encrypted database.
4. Delete the temp directory.

Restoring is the same procedure with the live directory as the final
destination, and only with the user's confirmation: copy the two files into a
new directory, verify as above, and let the user switch over.

`balde encrypt` leaves the previous, unencrypted database at
`balde.db.backup` (or a numbered variant), with the original permissions.
Restrict access and ask before removing it after verifying the encrypted
budget and an independent backup.

## Environments seen so far

| Environment | Working directory | Durable storage | Where the record goes |
| --- | --- | --- | --- |
| Coding agent in a real repository (OpenCode, Claude Code, Codex CLI) | The project: persistent, but usually a git repo | The user's home directory, for example `~/balde/<name>` | The agent's memory or instruction files |
| Sandbox with a persistent home volume (Nod is one) | A per-thread workspace, temporary | The home volume | The agent's notes, if it can write them; otherwise the user keeps the path |
| Sandbox with no persistent storage | Temporary | None | Nowhere: say so before creating anything |

Nod specifics, as its documentation described them in December 2026 (check the
current documentation; these are Nod's details, not balde's): each thread
works in `/workspace/<thread ID>`, `/home/node` is a separate volume that
survives restarts, commands run without `sudo`, and an imported skill is
stored as text only: it loses its fenced shell blocks and its reference files
do not come along, so the rules in SKILL.md are written to stand alone. Nod
also writes memory notes from the owner's messages, not from tool results, so
the reliable way to record a budget path there is to give the user the exact
path and ask them to save it. A worked example is in the balde repository:
`docs/agent-demo.md`.
