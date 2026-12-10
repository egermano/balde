---
name: balde
description: Use this whenever the user wants to set up, find, resume or manage their budget, check finances, allocate money between buckets, view transactions or accounts, run "make it rain" allocations, or interacts with the Balde bucket-budgeting CLI. Also triggers for any financial management task involving the Balde tool.
---

# Balde Budget Manager Skill

This skill runs `balde` commands, prefers `--json` output, formats integer cents into the budget's currency and presents results as markdown tables.

## Installed plugins

Before deciding a requested feature needs a core Balde command, check whether
the budget has a matching installed plugin:

```bash
BALDE_EXPERIMENTAL=1 balde plugin list
```

Plugins that ship agent instructions install them under
`.agents/skills/balde-<plugin-name>/`. Read that skill when its capability is
relevant; it contains the plugin-specific inputs, safety rules, and command
workflow. Plugin commands are experimental, so use `BALDE_EXPERIMENTAL=1` for
all plugin invocations.

## Prerequisites

First, verify `balde` is installed: run `command -v balde`. If it is missing,
install it from https://github.com/egermano/balde, in a location that survives
sessions. A missing binary says nothing about the budget: look for the budget
files before concluding anything is lost.

A budget is two files, `balde.json` and `balde.db`, in one directory, and every
command runs against that pair in the working directory. Run each command as
`cd <budget-dir> && balde <command>`, or set the tool's working directory to
the budget directory. Do not rely on a `cd` from an earlier command still
being in effect.

Stick to that pattern for every command, including `unlock`, `lock` and
`encrypt`. They ignore `--dir` (they take `--db <path-to-balde.db>`), and an
unlock session is tied to the exact database path used, so mixing styles
leaves an encrypted budget locked.

## Where the budget lives

An agent's working directory is usually temporary, and a budget left there
disappears with the session. These rules keep a budget findable next time;
procedures are in `references/persistence.md`.

**Resume before you create.** Check the recorded path and working directory.
If neither locates the budget, search known durable storage or the agent's
accessible home for candidates, skipping backup folders. If several budgets
are plausible, list their paths and ask before opening any. Check that both
files exist and are non-empty before running a command: a partial pair is a
recovery problem, not permission to initialize. Run `balde status --json` in
the selected directory before making changes. If no budget is found, ask
where it lives; an empty working directory is not a reason to run `balde init`.

**Choose a durable directory.** Create a budget only in a directory the
environment documents as preserved between sessions. You cannot prove
persistence from inside one session, so do not assume the working directory or
a temp folder will last. If nothing is documented, ask the user where to keep
it. If nothing durable exists, say so instead of promising continuity. Keep
the budget outside git repositories.

**Record how to find it.** After `balde init`, save the budget's absolute path
and a non-sensitive label in the agent's own persistent instructions or
memory. The record is a pointer, not a backup: never write balances,
transactions or passwords into it. If the environment has no such mechanism,
give the user the exact path and ask them to repeat it next session.

**Protect real data.** Create the budget owner-only: run `umask 077` before
`balde init`, or `chmod 600 balde.db balde.json` right after (a plain
`balde.db` is otherwise world-readable). Never publish, commit or upload it.
Encryption (`balde encrypt`) protects the file at rest, including in backups;
it hides nothing from the agent or its provider once the budget is unlocked
and read. Say that before opening a real budget.

**Persistence is not backup.** A directory that survives sessions still loses
the budget to a mistaken delete or a corrupted file, so never promise backups
you do not perform. To copy a budget, copy both files while no `balde` command
is running, under a new dated name each time, and verify the copy by restoring
it to a temp directory and comparing `balde status --json` with the live
budget. Never open the backup itself to test it: that rewrites it. Tell the
user who runs backups and when.

## Currency Formatting

The CLI stores all amounts as **integer cents**. Format them using integer arithmetic only; never convert cents to `float` or divide by `100.0`.

1. Read these exact strings from `balde.json`:
   - `currency_symbol` (for example, `$`, `R$`, or `€`)
   - `decimal_separator` (for example, `.` or `,`)
   - `thousands_separator` (for example, `,` or `.`)
2. Record whether `cents < 0`, then obtain its non-negative magnitude without floating-point arithmetic. When implementing with signed 64-bit integers, avoid negating the minimum value directly; an overflow-safe expression is `magnitude = uint64(-(cents + 1)) + 1` for negative values and `uint64(cents)` otherwise.
3. Calculate `whole = magnitude / 100` and `fraction = magnitude % 100` using integer division and remainder.
4. Convert `whole` to decimal digits. Starting at the right, group the digits in sets of three and join the groups with the configured `thousands_separator`. Use `0` when `whole` is zero.
5. Convert `fraction` to exactly two digits, including a leading zero when needed (`5` becomes `05`).
6. Build the magnitude as `grouped_whole + decimal_separator + two_digit_fraction`.
7. Prefix the configured `currency_symbol` exactly as stored. Do not add or remove spaces: current production formatting concatenates the symbol and magnitude, so a space appears only when it is already included in `currency_symbol` (for example, `"R$ "`).
8. If the original cents value was negative, prefix `-` to the complete symbol-and-magnitude string. Zero is not negative.

**Examples:**

| Cents | Symbol | Decimal | Thousands | Result | Case |
|-------|--------|---------|-----------|--------|------|
| `123456` | `$` | `.` | `,` | `$1,234.56` | US |
| `123456` | `R$` | `,` | `.` | `R$1.234,56` | Brazil, matching current config behavior |
| `123456` | `R$ ` | `,` | `.` | `R$ 1.234,56` | Brazil with spacing explicitly stored in the symbol |
| `-50000` | `$` | `.` | `,` | `-$500.00` | Negative |
| `0` | `$` | `.` | `,` | `$0.00` | Zero |
| `5` | `$` | `.` | `,` | `$0.05` | Cents with leading zero |
| `99` | `R$` | `,` | `.` | `R$0,99` | Cents with Brazilian separators |

**Why format this way:** The CLI outputs raw integers which are hard for users to parse. By reading the config and formatting correctly, we present data in a way that matches the user's locale and expectations.

## JSON Parsing Guidelines

`balde status --json` returns a snapshot object. The `balde view ... --json`
commands return top-level arrays, not snapshot fields. Both `balde view accounts
--json` and the snapshot's `accounts` field return `[]` when there are no accounts.

**Handle null lists defensively when reading older output:**
```bash
# From balde view accounts --json:
accounts=$(printf '%s\n' "$json" | jq '. // []')
# From balde status --json:
accounts=$(printf '%s\n' "$json" | jq '.accounts // []')
```

## Command Workflows

### balde status
Get a complete snapshot of the budget state.

```bash
cd /path/to/budget && balde status --json
```

Parse the JSON and present as:

```markdown
## Budget Status

- **Accounts:** N
- **Buckets:** N (max 8)
- **Transactions:** N
- **Rain (unallocated):** $X,XXX.XX

### Accounts
| ID | Name     | Type      | Balance   |
|----|----------|-----------|-----------|
| 1  | Checking | checking  | $5,000.00 |

### Buckets
| ID | Name             | Target    | Balance   | Fill % | Status      |
|----|------------------|-----------|-----------|--------|-------------|
| 1  | financial freedom| $0.00     | $500.00   | -      | No target   |
| 2  | fixed costs      | $2,000.00 | $1,500.00 | 75%    | On track    |

### Recent Transactions (last 10)
| ID | Date                 | Description  | Amount    | Account | Bucket     |
|----|----------------------|--------------|-----------|---------|------------|
| 1  | 2026-05-29T17:17:14Z | Rent         | -$1,500.00| 1       | 2          |
```

**Fill % calculation:**
- If target == 0: show "-" (no target set)
- If target > 0: `fill % = (balance / target) * 100`

**Date format:** Preserve the full RFC3339 timestamp from JSON (for example, `2026-05-29T17:17:14Z`). The plain `balde view transactions` command is different: it displays date only as `YYYY-MM-DD`.

**Why show all data:** `status` is the "dashboard" command — users want the full picture in one glance.

### balde view accounts
List accounts without fetching the rest of the budget snapshot.

```bash
cd /path/to/budget && balde view accounts --json
```

Each account has `id`, `name`, `type`, and `balance`, just like in `status`.
Format `balance` from integer cents using the budget's currency settings. Show
the results in an ID, Name, Type, and Balance table, or say "No accounts yet" if
the array is empty. Without `--json`, the CLI prints one tab-separated row
per account and no rows for an empty budget.

### balde view buckets
List all buckets with their allocation status.

```bash
cd /path/to/budget && balde view buckets --json
```

Present as markdown table with fill percentage:

```markdown
## Buckets Overview

| ID | Name             | Target    | Balance   | Fill % | Status      |
|----|------------------|-----------|-----------|--------|-------------|
| 1  | financial freedom| $0.00     | $0.00     | -      | No target   |
| 2  | fixed costs      | $2,000.00 | $1,500.00 | 75%    | On track    |
| 3  | pleasures        | $500.00   | $0.00     | 0%     | Empty       |
```

Status logic:
- target == 0, balance == 0: "No target"
- target > 0, balance == 0: "Empty"
- target > 0, balance > 0, fill < 20%: "Low"
- target > 0, 20% ≤ fill < 80%: "On track"
- target > 0, 80% ≤ fill < 100%: "Near full"
- target > 0, fill == 100%: "Full ✓"

### balde view transactions
List all transactions chronologically.

```bash
cd /path/to/budget && balde view transactions --json
```

Present with formatted amounts (use minus sign for expenses, no color if markdown doesn't support):

```markdown
## All Transactions

| ID | Date                 | Description    | Amount    | Account | Bucket     |
|----|----------------------|----------------|-----------|---------|------------|
| 1  | 2026-05-29T17:17:14Z | Monthly salary | +$5,000.00| 1       | (none)     |
| 2  | 2026-05-28T10:30:00Z | Rent           | -$1,500.00| 1       | 2          |
```

Note: Preserve JSON dates as RFC3339 timestamps. Expenses are negative — format with a minus sign. If BucketID is empty string, show "(none)".

**Important:** Transaction IDs in the CLI response may be incomplete (`id=` without value). Don't rely on the CLI output for the ID; get it from the JSON response.

### balde rain
Show unallocated money available for distribution.

```bash
cd /path/to/budget && balde rain
```

Output format:

```markdown
## Rain (Unallocated Money)

**Available:** $1,234.56

This amount is the difference between your account balances and bucket allocations.
Use 'balde allocate <amount> <bucket_id>' to distribute to buckets.
```

### balde allocate <amount> <bucket_id>
Move money from rain into a specific bucket.

Check rain before a positive allocation. The CLI prompts on over-allocation
unless `--force` is used; do not bypass the prompt without confirmation.

**Workflow:**
1. Parse the amount — if ambiguous whether income/expense, ask: "Is this an allocation (positive) or withdrawal (negative)?"
2. Read the signed `.rain` value from `balde status --json` in the budget
   directory. If status fails or rain is missing or invalid, stop. If a
   positive allocation exceeds rain, explain the resulting deficit and ask
   for confirmation before allocating.
3. Validate bucket_id — if invalid or ambiguous, ask user to specify
4. Resolve duplicate bucket names if user provides name instead of ID (see Clarification Rules)

```bash
cd /path/to/budget && balde allocate <cents> <bucket_id>
```

After running, show confirmation:

```markdown
✓ Allocated $500.00 to bucket "fixed costs" (ID: 2)

**New rain balance:** $1,234.56
```

### balde account add <name> <type> <balance>
Add a new financial account.

**Clarification needed:**
- If balance is ambiguous (e.g., "1000" vs "1000.00"), ask for cents or decimal
- If type is not one of `checking`, `savings`, `credit`, ask user to pick

```bash
cd /path/to/budget && balde account add "<name>" "<type>" <cents>
```

The CLI prints the balance as raw integer cents:
```text
Account created: My Checking (checking) balance=1000000 id=1
```

Parse the account ID from the value after `id=`. Do not treat `balance=1000000` as a formatted currency amount; it is 1,000,000 cents.

Present a polished confirmation to the user using the budget's currency settings:
```markdown
✓ Created account: "My Checking" (checking) with balance $10,000.00
Account ID: 1
```

**Note:** Account IDs start at 1, not 0.

### balde bucket add <name> <target>
Add a new bucket (envelope) for budgeting.

**Clarification needed:**
- Check bucket count first by running `balde status --json` — if already 8, warn: "Maximum 8 buckets reached. Buckets can be archived with 'balde bucket delete <id>' (confirmed non-empty buckets are archived, not removed)."
- If target amount ambiguous, ask user to confirm

```bash
cd /path/to/budget && balde bucket add "<name>" <cents>
```

Confirmation:
```markdown
✓ Created bucket: "Emergency Fund" with target $5,000.00
Bucket ID: 3
```

**Why warn about 8 buckets:** This is a hard constraint in the free tier. Users need to know before they try to add a 9th bucket. Archived buckets free a slot: `balde bucket delete <id>` archives (it does not hard-delete data).

### balde transaction add <amount> <desc> <account_id> <bucket_id>
Record a financial transaction.

**Clarification needed:**
- Amount: Is this income (positive) or expense (negative)? If user provides "$50" with no sign, ask.
- Account/Bucket: If IDs are ambiguous or names are given, resolve with user. Try to match by name if possible.
- Description: If missing or too vague, ask for a meaningful description

```bash
cd /path/to/budget && balde transaction add <cents> "<description>" <account_id> <bucket_id>
```

Confirmation (CLI output may not include ID):
```markdown
✓ Recorded transaction: "-$35.00" (Coffee) from account 1 to bucket 4

Transaction ID: 1  (Note: get from 'balde view transactions --json' if CLI output is incomplete)
```

**Important:** The CLI transaction add response may show `id=` without a value. Use `balde view transactions --json` to get the actual ID.

### balde init [--password] [--dir] [--no-encryption]
Initialize a new budget in a directory.

**Before initializing:**
- Make sure this is a new budget, not a lost one (see "Where the budget lives")
- Create it only in a directory that survives sessions and is outside any git repository
- Run `umask 077` first, so the files are readable by their owner only
- Confirm the encryption choice. For a plain budget use `balde init --no-encryption`.
  For encryption, have the user initialize locally or use approved secret injection.

```bash
# Plain budget, no prompt
cd /path/to/budget && balde init --no-encryption

# Encrypted budget
cd /path/to/budget && balde init --password <pass>

# Another directory
balde init --no-encryption --dir /path/to/budget
```

**After initializing:** record the budget's absolute path and a non-sensitive label (see "Where the budget lives"). Then tell the user three things: where the budget lives, that this location is not a backup, and who runs backups and when.

**Why the flags:** without `--no-encryption`, `--password` or `BALDE_ENCRYPTION`, `balde init` prompts on stdin, which can hang an automated session.

### balde unlock [--password] [--db]
Unlock an encrypted budget database.

**Prerequisite:** Database must be encrypted (`encrypted: true` in `balde.json`)

```bash
cd /path/to/budget && balde unlock [--password <pass>]
```

Output:
```markdown
✓ Database unlocked successfully

**Session valid:** 30 minutes
**Session file:** /tmp/balde-session-<hash>
```

The unlock cache can expire or disappear between sessions. If locked, use
approved secret injection (`BALDE_PASSWORD`) or ask the user to unlock locally
in the same environment. Do not ask for passwords in chat or save the cache.

### balde lock
Lock an encrypted database by invalidating the session.

```bash
cd /path/to/budget && balde lock
```

Output:
```markdown
✓ Database locked
Session invalidated
```

### balde encrypt [--password] [--db]
Convert a plain database to encrypted.

**Clarification needed:**
- Confirm this action: "This will encrypt your database and leave an unencrypted copy at balde.db.backup. A forgotten password cannot be recovered. Continue?"
- Use approved secret injection or have the user run `balde encrypt` locally.

```bash
cd /path/to/budget && balde encrypt [--password <pass>]
```

Output:
```markdown
✓ Database encrypted successfully

**Backup:** balde.db.backup
**Session created:** Valid for 30 minutes
```

**Why confirm:** Encryption is irreversible (without password). Users should be certain.

**After encrypting:** The plaintext migration copy retains the old file's
permissions. Restrict access, and ask before removing it after verifying the
encrypted budget and an independent backup.

## Clarification Rules

Ask the user when:

1. **Ambiguous amount:** User says "50" — clarify income vs expense
2. **Multiple matches:** User says "allocate to 'rent'" but 2 buckets match substring — list matches and ask which
3. **Duplicate bucket names:** User provides bucket name that matches multiple buckets:
   ```markdown
   Multiple buckets match "fixed costs":
     ID 2: fixed costs (target: $0, balance: $500.00)
     ID 8: fixed costs (target: $2,000, balance: $0.00)

   Which bucket do you want to allocate to?
   ```
4. **Constraint violation:** User tries to add 9th bucket — warn about max 8 limit and note that buckets cannot be deleted
5. **Missing prerequisites:** No budget in directory, DB locked, or balde not installed
6. **Unclear intent:** User says "balance" — clarify if they want `status`, `rain`, or account/bucket balances
7. **Over-allocation:** Rain is $500, user wants to allocate $600 — confirm intent to overspend with explicit warning

Proceed without asking when:

1. User provides explicit IDs (e.g., `bucket_id: 3`)
2. Amount has explicit sign (e.g., `-500` = expense, `+500` = income)
3. User confirms (e.g., "yes" to a warning)
4. Command is read-only (view, status, rain) — always safe

## Error Handling

Common CLI errors and how to present them:

| Error Message | User-Facing Explanation | Suggested Fix |
|---------------|-------------------------|---------------|
| `budget already initialized` | A budget already exists in this directory | Use the existing budget; initialize elsewhere only when the user confirms they want a separate budget |
| `read config: config not found` | `balde.json` is missing next to the database, probably from an interrupted copy | Stop. Do not run `balde init`; restore both files or ask the user |
| `database is not encrypted` | Trying to unlock/encrypt a plain database | Use `balde encrypt` to add encryption |
| `maximum of 8 buckets exceeded` | Free tier limit reached | Archive an unused bucket with `balde bucket delete <id>`; it is not removed |
| `passwords do not match` | Password confirmation failed | Re-enter password carefully |
| `no active session` | Database is locked | Run `balde unlock` first |
| `invalid amount: <input>` | Amount parse failed | Use format: `1234` (cents) or `1234.56` with configured separators |
| `bucket not found: <id>` | Bucket ID doesn't exist | Run `balde view buckets --json` to see valid IDs |

Always show:
1. What went wrong (plain English)
2. Why it failed (briefly)
3. How to fix (concrete next step)

## Communication Contract

When the user asks a budget-related question:

1. **Understand intent:** Parse what they want (view, modify, analyze)
2. **Check prerequisites:** Verify balde is installed and locate the budget (see "Where the budget lives"); check the DB is unlocked
3. **Navigate to budget directory:** Use `cd /path && balde command` pattern
4. **Run command:** Execute appropriate `balde` command
5. **Parse output:** Prefer `--json` for structured data, handle null fields, fallback to plain text
6. **Format nicely:** Convert cents → currency, create markdown tables, handle edge cases
7. **Present clearly:** Show results first, then context/stats

An example of this structure is at the end of `references/command-reference.md`.

## Known CLI Limitations

The skill works around these current CLI limitations:

- **No account deletion:** Accounts cannot be deleted once created; archive-style flows only exist for buckets (`balde bucket delete <id>` archives).
- **No transaction update:** Transactions cannot be edited once created (`balde transaction delete <id>` exists; edits require delete + re-add).

## References

For detailed command signatures, argument types, and edge cases, see:
- `references/command-reference.md` — Complete command documentation with I/O examples
- `references/persistence.md` — Resume checklist, record format, encrypted budgets across sessions, and how to copy, verify and restore a budget
