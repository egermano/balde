# Backup, restore & destructive operations

Balde has no built-in backup command yet (it is on the
[roadmap](../ROADMAP.md)); this document explains what you can do today,
safely, and which operations destroy data.

## What a budget is made of

A budget directory contains exactly two files that matter:

| File | Contents | If lost |
| --- | --- | --- |
| `balde.db` | All accounts, buckets, transactions (SQLite; encrypted at rest if you ran `balde encrypt`) | Everything is gone |
| `balde.json` | Configuration: currency symbol, separators, frequency, `encrypted` flag | Balde cannot open the budget |

Back up **both** files. A database without its config is a problem; a config
without its database is just settings.

Two things make the pair easy to copy safely:

- A plain `balde.db` is a single SQLite file in rollback-journal mode — there
  is no `-wal` or `-shm` sidecar to chase.
- Every `balde` command opens the database, does its work and closes it, so
  between two commands the files on disk are complete.

An **encrypted** `balde.db` is different: it is one AES-256-GCM-encrypted blob,
not a SQLite file at rest. balde decrypts it into memory for each command and
rewrites it whole when the command ends — even a read-only `balde status`
re-encrypts the file. Copy it only while no command is running. The rewrite
replaces the file in place, so a crash or a full disk at that instant can
leave it truncated: an encrypted budget especially needs a real backup.

Installed plugins keep their lockfile and source under `.balde/plugins/` in
the same directory. That is code you chose to trust, not budget data. Back up
the two files; after a restore, reinstall plugins with
`balde plugin install <source>@<revision>` — the lockfile records the revision
and hash you had.

## Manual backup

```sh
# From the budget directory, while no Balde command is running.
# Use a private backup location, ideally on a separate volume.
(
  umask 077
  backup_dir=$(mktemp -d "$HOME/balde-backup-$(date +%Y%m%d)-XXXXXX") || exit 1
  tar -czf "$backup_dir/budget.tar.gz" balde.db balde.json &&
    printf '%s\n' "$backup_dir/budget.tar.gz"
)
```

Run backups when no command is writing (a copy taken mid-write can capture a
torn SQLite state). Give every backup its own dated name: one copy that is
overwritten each time repeats every mistake and inherits every corruption.

To restore: copy both files into a (new) directory and run `balde status`
there. For encrypted budgets the restored `balde.db` stays encrypted — you
will need the password and `balde unlock`.

Note: `balde encrypt` leaves the pre-encryption plaintext database at
`balde.db.backup` (or a numbered variant). Restrict access to it, then review
whether to keep it once you have verified the encrypted budget and an
independent backup.

## Verify a backup before you rely on it

A copy you have never restored is a hope, not a backup. Test it on a **second
copy**: balde rewrites `balde.db` on every open (it re-applies its schema
check and, for encrypted budgets, re-encrypts the whole file), so opening the
backup itself would modify the one copy you are counting on.

```sh
# 1. restore into a scratch directory — never over the live budget
scratch=$(mktemp -d) || exit 1
tar -xzf "$archive" -C "$scratch" || exit 1  # archive is the path printed above
test -s "$scratch/balde.db" && test -s "$scratch/balde.json" || exit 1

# 2. compare the restored state with the live budget
(cd "$scratch" && balde status --json) > "$scratch/restored.json" || exit 1
(cd ~/finances && balde status --json) > "$scratch/live.json" || exit 1
diff "$scratch/restored.json" "$scratch/live.json" && echo "backup matches"
```

`balde status --json` reports the budget's visible state. Compare it with
the expected state at backup time if the live budget has changed since then.
Remove the private scratch directory and JSON reports when finished.
If the `sqlite3` command-line
tool is installed, `sqlite3 "$scratch/balde.db" "PRAGMA integrity_check;"`
should answer `ok`. It cannot read an encrypted database — restore that into
the scratch directory and run `balde unlock` there with the password.

## File permissions

| File | Created by | Permissions |
| --- | --- | --- |
| `balde.json` | `balde init`, `balde encrypt` | `0600` — owner only |
| `balde.db` (encrypted) | `balde init --password`, `balde encrypt` | `0600` — owner only |
| `balde.db` (plain) | `balde init` | your umask: `0644` by default, readable by every user |
| `balde.db.backup` | `balde encrypt` | Original file permissions; it is a **plain** copy |

A plain budget is therefore readable by other accounts on a shared machine.
Create it with a restrictive umask, or tighten it right away:

```sh
umask 077                        # before balde init: files and directory stay owner-only
chmod 600 balde.db balde.json    # any time later
```

Backups, scratch copies and `balde.db.backup` need the same care: a copy with
loose permissions is a leak, not a safeguard.

## Persistence is not backup

A budget that is still there after a restart — it sits on your own disk, on a
persistent volume or in a synced folder — has only survived *time*. It can
still be deleted by a mistaken command, truncated by an interrupted copy or
lost with the disk. Persistence answers "will the file be here tomorrow?"; a
backup answers "can I get it back if it isn't?"

The difference matters most with AI agents, which often work in a temporary
workspace: a task folder, a container, a virtual machine. An agent that keeps
your budget in a directory the environment preserves has made it *persistent*
— nothing more. The balde skill tells agents to say so: to report where the
budget lives, and to state who makes backups and when, instead of letting
persistence pass for one. balde itself never backs anything up. A worked
example in a sandboxed agent, and an acceptance test for cross-session
persistence, are in [agent-demo.md](agent-demo.md).

## Destructive operations

| Command | What it actually does | Reversible? |
| --- | --- | --- |
| `balde transaction delete <id>` | Hard-deletes the transaction **and rolls back its effect** on account/bucket balances | No |
| `balde bucket delete <id>` | **Archives** the bucket (asks for confirmation if it holds money or has transactions) | Yes in data terms — archived rows remain in the database, but there is no unarchive command yet |
| `balde encrypt` | Re-encrypts the database in place (plain backup left behind) | Only via the backup file |
| `balde init` in an existing budget directory | Refuses (`budget already initialized`) — safe | n/a |

Two half-states look like a missing budget but are not. For a plain budget
with only `balde.json` present, `balde status` does not fail: it silently
creates an **empty** `balde.db`. With only `balde.db` present, `balde init`
writes a new `balde.json` and then fails. Both usually mean an interrupted
copy: restore the missing file instead of running either command.

Spending from a bucket (`transaction add` with a negative amount) never
destroys history — it is a normal, reversible-by-record transaction.

## What cannot be recovered

- **A forgotten encryption password.** Encrypted budgets are AES-256-GCM;
  without the password the data is intentionally unrecoverable. There is no
  backdoor.
- **A deleted transaction** (after the command succeeds).
- **A budget file that was never backed up** and is corrupted or deleted.

If you rely on Balde daily, put the two files under whatever backup rotation
you already use for important documents — that is the whole story until
`balde backup` ships.
