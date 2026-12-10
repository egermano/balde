# Balde CLI Command Reference

Complete documentation for every Balde CLI command, including signatures, input/output formats, edge cases, and examples.

## Command Quick Reference

| Command | JSON Output | Interactive Prompts |
|---------|-------------|-------------------|
| `balde init` | No | Yes (password, encryption) |
| `balde unlock` | No | Yes, when no password is supplied and stdin is a terminal |
| `balde lock` | No | No |
| `balde encrypt` | No | Yes (password confirmation) |
| `balde account add` | No | No |
| `balde bucket add` | No | No |
| `balde transaction add` | No | No |
| `balde allocate` | No | No |
| `balde rain` | No | No |
| `balde view buckets` | **Yes** | No |
| `balde view transactions` | **Yes** | No |
| `balde status` | **Yes** | No |

---

## balde init

**Purpose:** Initialize a new budget database

**Signature:**
```bash
balde init [--password <pass>] [--dir <path>] [--no-encryption] [--non-interactive]
balde init -p <pass> -d <path>
```

**Arguments:** None

**Flags:**
- `--password`, `-p`: Password for the encrypted database (optional)
- `--dir`, `-d`: Directory to initialize budget in (optional, default: current directory; created if missing)
- `--no-encryption`: Create a plain database without prompting
- `--non-interactive`: Never prompt; read the encryption decision from `BALDE_ENCRYPTION`

**How encryption is decided, in order:**
1. `--no-encryption` → plain database
2. `--password <pass>` → encrypted database (no confirmation prompt)
3. `BALDE_ENCRYPTION=true` → encrypted with `BALDE_PASSWORD` (error if it is unset)
4. `BALDE_ENCRYPTION=false`, or `--non-interactive` with `BALDE_ENCRYPTION` unset → plain database
5. Otherwise → prompt `Enable encryption? (y/N):` on stdin, then password and confirmation (needs a terminal)

**Prerequisites:**
- Check that neither `balde.json` nor `balde.db` exists. A lone `balde.db` is **not** detected by the initial CLI check; `init` can write a new config before failing
- If `--dir` provided, must be a valid absolute or relative path

**Creates:**
- `balde.json` — Budget configuration (`0600`)
- `balde.db` — SQLite database: the umask's default permissions when plain (usually `0644`), `0600` when encrypted. Run `umask 077` first to keep a plain budget owner-only

**Default buckets (created automatically):**
1. financial freedom
2. fixed costs
3. pleasures
4. comfort
5. knowledge
6. goals

**Plain text output:**
```
Budget initialized.
```

**JSON output:** None

**Examples:**

**Initialize in current directory (plain, unencrypted, no prompt):**
```bash
balde init --no-encryption
# Creates: balde.json, balde.db
```

**Initialize in current directory (interactive):**
```bash
balde init
# Prompt: "Enable encryption? (y/N):"
```

**Initialize with encryption:**
```bash
balde init --password mysecretpassword
# Creates: balde.json (encrypted: true), balde.db (encrypted)
```

**Initialize in a specific directory:**
```bash
umask 077 && balde init --no-encryption --dir ~/finances
# Creates: ~/finances/balde.json, ~/finances/balde.db (both 0600)
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `budget already initialized in this directory` | `balde.json` already exists |
| `create default bucket <name>: ... bucket "<name>" already exists` | A `balde.db` without `balde.json` was already in the directory: restore the config instead of initializing |
| `password required when encryption enabled (use --password flag or BALDE_PASSWORD env var)` | `BALDE_ENCRYPTION=true` without a password |
| `BALDE_ENCRYPTION must be 'true' or 'false'` | Any other value |
| `read password: <error>` | The encryption prompt needs a terminal and none is attached |
| `passwords do not match` | Interactive prompt: the confirmation differs from the first password |
| `create directory: <error>` | `--dir` path invalid or permissions denied |
| `create db: <error>` | SQLite initialization failed |

---

## balde unlock

**Purpose:** Unlock an encrypted budget database

**Signature:**
```bash
balde unlock [--password <pass>] [--db <path>]
balde unlock -p <pass> --db ~/finances/balde.db
```

**Arguments:** None

**Flags:**
- `--password`, `-p`: Password for encryption (optional, uses `BALDE_PASSWORD` env var as fallback)
- `--db`: Path to budget database (optional, default: `balde.db`)

**Prerequisites:**
- Database must be encrypted (`encrypted: true` in `balde.json`)
- Must have valid password

**Creates:**
- Session file at `<temp dir>/balde-session-<hash>` (valid for 30 minutes, renewed on each command). `<temp dir>` is the OS temp directory (`$TMPDIR`, usually `/tmp`)

**How the session works:**
- `unlock` ignores `--dir`. `balde.json` is read from the directory that holds the `--db` file
- The session file name is a hash of the database path **exactly as given**: `balde.db` and `/abs/path/balde.db` are two different sessions. Later commands must address the database the same way, so run everything from the budget directory
- The unlock cache can expire or disappear when the temp directory is reset
- The session file holds what balde needs to reopen the database. Treat it as sensitive: never read, copy or record it

**Plain text output:**
```
Successfully unlocked database. Session valid for 30 minutes.
Session file: /tmp/balde-session-abc123...
```

**JSON output:** None

**Examples:**

**Unlock with password flag (from the budget directory):**
```bash
balde unlock --password mysecretpassword
# Session file created
```

**Unlock using environment variable:**
```bash
export BALDE_PASSWORD=mysecretpassword
balde unlock
# Uses BALDE_PASSWORD
```

**Unlock specific database:**
```bash
balde unlock --db ~/finances/balde.db
# Uses custom DB path; address the database the same way in later commands
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `database is not encrypted` | Plain database, unlock not needed |
| `password required` | No password provided and no terminal. Have the user unlock locally or inject `BALDE_PASSWORD` through an approved secret mechanism |
| `read config: config not found` | No `balde.json` next to the `--db` file |
| `unlock failed: <error>` | Wrong password or crypto error |

---

## balde lock

**Purpose:** Lock an encrypted database by invalidating the session

**Signature:**
```bash
balde lock [--db <path>]
```

**Arguments:** None

**Flags:**
- `--db`: Path to budget database (optional, default: `balde.db`). `--dir` is ignored

**Prerequisites:**
- Database must be encrypted
- Active session must exist

**Creates:** Nothing (removes session file)

**Plain text output:**
```
Database locked. Session invalidated.
```

**JSON output:** None

**Examples:**

**Lock current database:**
```bash
balde lock
# Session file removed
```

**Lock specific database:**
```bash
balde lock --db ~/finances/balde.db
# Locks custom DB
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `database is not encrypted` | Plain database, locking irrelevant |
| `no active session` | Already locked or never unlocked |
| `remove session: <error>` | File system permission error |

---

## balde encrypt

**Purpose:** Convert a plain budget database to encrypted

**Signature:**
```bash
balde encrypt [--password <pass>] [--db <path>]
balde encrypt -p <pass> --db ~/finances/balde.db
```

**Arguments:** None

**Flags:**
- `--password`, `-p`: Password for encryption (optional, uses `BALDE_PASSWORD` env var as fallback)
- `--db`: Path to budget database (optional, default: `balde.db`). `--dir` is ignored

**Prerequisites:**
- Database must be plain (not encrypted)
- Must have password for encryption

**Creates:**
- Encrypted `balde.db` (`0600`; replaces original)
- Backup at `balde.db.backup` (or `balde.db.backup.N` if collision): the previous **plain** database, with the umask's default permissions (usually `0644`). Delete it once the encrypted budget is verified
- Session file (same as `unlock`)

**Plain text output:**
```
Database encrypted successfully.
Original backed up to: balde.db.backup
Session created for 30 minutes.
```

**JSON output:** None

**Examples:**

**Encrypt current database:**
```bash
balde encrypt --password mysecretpassword
# Creates: balde.db (encrypted), balde.db.backup
```

**Encrypt with environment variable:**
```bash
export BALDE_PASSWORD=mysecretpassword
balde encrypt
# Uses BALDE_PASSWORD
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `database is already encrypted` | Already encrypted, no action needed |
| `passwords do not match` | Confirmation password doesn't match |

---

## balde account add

**Purpose:** Add a new financial account

**Signature:**
```bash
balde account add <name> <type> <balance>
```

**Arguments:**
1. `name`: Account name (string, quoted if contains spaces)
2. `type`: Account type (one of: `checking`, `savings`, `credit`)
3. `balance`: Initial balance (integer cents)

**Flags:** None

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked (if encrypted)

**Creates:** New account in database

**Plain text output:**
```text
Account created: My Checking (checking) balance=5000000 id=1
```

`balance=5000000` is the raw integer-cent value supplied to the command. Parse the created account ID from the value after `id=`. For user-facing output, format the balance using the budget's currency settings; for example, present `5000000` cents as `$50,000.00` with the default settings.

**JSON output:** None

**Examples:**

**Add checking account:**
```bash
balde account add "My Checking" checking 5000000
# Balance: $50,000.00 (5,000,000 cents)
```

**Add savings account:**
```bash
balde account add "Emergency Fund" savings 10000000
# Balance: $10,000.00
```

**Add credit card (starting at $0):**
```bash
balde account add "Visa" credit 0
# Credit cards start at 0, expenses become negative balance
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `invalid balance: <input>` | Not an integer |
| `invalid type: <input>` | Not `checking`, `savings`, or `credit` |

---

## balde bucket add

**Purpose:** Add a new bucket (envelope) for budgeting

**Signature:**
```bash
balde bucket add <name> <target>
```

**Arguments:**
1. `name`: Bucket name (string, quoted if contains spaces)
2. `target`: Target allocation amount (integer cents)

**Flags:** None

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked
- Must have fewer than 8 buckets

**Creates:** New bucket in database

**Plain text output:**
```
Bucket created: Travel fund target=2000000 id=3
```

**JSON output:** None

**Examples:**

**Add bucket:**
```bash
balde bucket add "Travel fund" 2000000
# Target: $2,000.00
```

**Add with specific ID** (not possible, ID auto-generated):
```bash
balde bucket add "Car repairs" 1500000
# Auto-generated ID: 4
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `maximum of 8 buckets exceeded` | Already have 8 buckets (free tier limit) |
| `invalid target: <input>` | Not an integer |

**Note:** Free version has 6 default buckets, allowing 2 custom buckets.

---

## balde transaction add

**Purpose:** Record a financial transaction

**Signature:**
```bash
balde transaction add <amount> <description> <account_id> <bucket_id>
```

**Arguments:**
1. `amount`: Transaction amount in cents (negative = expense, positive = income)
2. `description`: Transaction description (quoted if contains spaces)
3. `account_id`: Account ID (integer, string representation)
4. `bucket_id`: Bucket ID (integer, string representation)

**Flags:**
- `cmd.DisableFlagParsing = true` — all flags disabled, everything is positional

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked
- Account ID must exist
- Bucket ID must exist

**Creates:** New transaction with `Date: time.Now()` and `Categorized: false`

**Plain text output:**
```
Transaction created: amount=-50000 desc="Coffee" id=1
```

**JSON output:** None

**Examples:**

**Record expense:**
```bash
balde transaction add -50000 "Coffee" 1 4
# $50.00 from account 1 to bucket 4
```

**Record income:**
```bash
balde transaction add 5000000 "Salary" 1 1
# $5,000.00 to account 1 and bucket 1
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `invalid amount: <input>` | Not an integer |
| `account not found: <id>` | Account ID doesn't exist |
| `bucket not found: <id>` | Bucket ID doesn't exist |

**Important:** Date is always `time.Now()` — cannot set custom date via CLI.

---

## balde transaction import

**Purpose:** Import a bank CSV into an existing account as uncategorized transactions.

```bash
balde transaction import bank.csv --format csv --account 1
balde transaction import bank.csv --format csv --account 1 \
  --map 'date=Posted,description=Memo,amount=Amount'
```

Use `balde view accounts --json` to find the destination account ID. The command
validates the CSV before writing and skips rows with the same date, amount, and
description within the destination account. For supported formats and examples,
see the README in the Balde repository.

---

## balde allocate

**Purpose:** Allocate money from rain to a specific bucket

**Signature:**
```bash
balde allocate <amount> <bucket_id>
```

**Arguments:**
1. `amount`: Amount to allocate (integer cents, typically positive)
2. `bucket_id`: Target bucket ID (integer, string representation)

**Flags:** None

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked
- Bucket ID must exist

**Effect:** Increases bucket balance, does not check rain availability (can over-allocate)

**Plain text output:**
```
Allocated 500000 cents to bucket 3
```

**JSON output:** None

**Examples:**

**Allocate to bucket:**
```bash
balde allocate 500000 3
# Allocate $5,000.00 to bucket 3
```

**Withdraw from bucket** (negative amount):
```bash
balde allocate -500000 3
# Remove $5,000.00 from bucket 3 (returns to rain)
```

**Edge cases:**

| Error | Condition |
|-------|-----------|
| `invalid amount: <input>` | Not an integer |
| `bucket not found: <id>` | Bucket ID doesn't exist |

**Note:** No rain checking — you can allocate more than available, resulting in negative rain.

---

## balde rain

**Purpose:** Show unallocated money available

**Signature:**
```bash
balde rain
```

**Arguments:** None

**Flags:** None

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked

**Effect:** Computes `rain = sum(account balances) - sum(bucket balances)`

**Plain text output:**
```
Rain (unallocated): 123456 cents
```

**JSON output:** None

**Examples:**

**Check rain:**
```bash
balde rain
# Output: Rain (unallocated): 123456 cents
# Meaning: $1,234.56 available to allocate
```

**Negative rain** (over-allocated):
```bash
balde rain
# Output: Rain (unallocated): -50000 cents
# Meaning: Buckets have $500.00 more than accounts
```

**Edge cases:** None (always succeeds if DB is unlocked)

---

## balde view buckets

**Purpose:** List all buckets with their allocation status

**Signature:**
```bash
balde view buckets [--json]
```

**Arguments:** None

**Flags:**
- `--json`: Output as JSON array (default: false)

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked

**Effect:** Queries all buckets

**Plain text output** (tab-separated):
```
1	financial freedom	target=0	balance=0
2	fixed costs	target=2000000	balance=1500000
3	pleasures	target=500000	balance=0
```

**JSON output:**
```json
[
  {
    "ID": "1",
    "Name": "financial freedom",
    "Target": 0,
    "Balance": 0,
    "BudgetID": "default"
  },
  {
    "ID": "2",
    "Name": "fixed costs",
    "Target": 2000000,
    "Balance": 1500000,
    "BudgetID": "default"
  }
]
```

**Examples:**

**View buckets (plain):**
```bash
balde view buckets
# Tab-separated, one per line
```

**View buckets (JSON):**
```bash
balde view buckets --json
# Prettified JSON array
```

**Edge cases:** None (always succeeds if DB is unlocked)

---

## balde view transactions

**Purpose:** List all transactions

**Signature:**
```bash
balde view transactions [--json]
```

**Arguments:** None

**Flags:**
- `--json`: Output as JSON array (default: false)

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked

**Effect:** Queries all transactions

**Plain text output** (tab-separated):
```
1	-50000	Coffee	2026-05-29
2	5000000	Salary	2026-05-28
```

**JSON output:**
```json
[
  {
    "ID": "1",
    "Amount": -50000,
    "Description": "Coffee",
    "Date": "2026-05-29T17:17:14Z",
    "AccountID": "1",
    "BucketID": "4",
    "Categorized": false
  },
  {
    "ID": "2",
    "Amount": 5000000,
    "Description": "Salary",
    "Date": "2026-05-28T10:30:00Z",
    "AccountID": "1",
    "BucketID": "1",
    "Categorized": false
  }
]
```

**Examples:**

**View transactions (plain):**
```bash
balde view transactions
# Tab-separated, one per line
```

**View transactions (JSON):**
```bash
balde view transactions --json
# Prettified JSON array
```

**Edge cases:** None (always succeeds if DB is unlocked)

---

## balde status

**Purpose:** Get complete budget snapshot

**Signature:**
```bash
balde status [--json]
```

**Arguments:** None

**Flags:**
- `--json`: Output as JSON object (default: false)

**Prerequisites:**
- Budget must be initialized
- Database must be unlocked

**Effect:** Returns accounts, buckets, transactions, and rain

**Plain text output:**
```
Accounts: 2
Buckets: 6
Transactions: 10
Rain: 500000 cents
```

**JSON output:**
```json
{
  "accounts": [
    {
      "ID": "1",
      "Name": "Checking",
      "Type": "checking",
      "Balance": 5000000
    },
    {
      "ID": "2",
      "Name": "Savings",
      "Type": "savings",
      "Balance": 10000000
    }
  ],
  "buckets": [
    {
      "ID": "1",
      "Name": "financial freedom",
      "Target": 0,
      "Balance": 0,
      "BudgetID": "default"
    }
  ],
  "transactions": [
    {
      "ID": "1",
      "Amount": -50000,
      "Description": "Coffee",
      "Date": "2026-05-29T17:17:14Z",
      "AccountID": "1",
      "BucketID": "4",
      "Categorized": false
    }
  ],
  "rain": 500000
}
```

**Examples:**

**Status overview:**
```bash
balde status
# Counts + rain in cents
```

**Full JSON export:**
```bash
balde status --json
# Complete snapshot with all objects
```

**Edge cases:** None (always succeeds if DB is unlocked)

---

## Where files live

| File | Created by | Permissions | Back it up? |
|------|------------|-------------|-------------|
| `balde.json` | `balde init`, `balde encrypt` | `0600` | Yes, together with `balde.db` |
| `balde.db` (plain) | `balde init` | umask default, usually `0644` | Yes |
| `balde.db` (encrypted) | `balde init --password`, `balde encrypt` | `0600` | Yes (it stays encrypted) |
| `balde.db.backup` | `balde encrypt` | Original file permissions; a **plain** copy | Not a complete backup |
| `.balde/plugins/` | `balde plugin install` | - | No: code, reinstall instead |
| `<temp dir>/balde-session-<hash>` | Any command that opens an encrypted database with a password | `0600` | Never: sensitive, and it expires |

Every command accepts `--dir <path>`, except that `unlock`, `lock` and `encrypt` ignore it and use `--db <path-to-balde.db>`.

A plain `balde.db` is one SQLite file in rollback-journal mode: there is no `-wal` or `-shm` sidecar, and each command opens and closes the database, so the two files are complete between commands. Opening a database with any `balde` command rewrites it (and an encrypted one is re-encrypted on every close), so verify backups on a copy. `references/persistence.md` has the procedures.

---

## Not Yet Implemented (from spec)

These commands are specified in `AGENTS.md` but not yet implemented:

| Command | Spec |
|---------|------|
| `balde config set locale <code>` | Not implemented — no `config` command |
| `balde transaction categorize` | Not implemented |
| `--quiet` flag | Not implemented anywhere |

When user asks for these, inform them they're not yet implemented and suggest alternative workflows.

---

## Config File Format (`balde.json`)

Located in the budget directory, contains currency and locale settings.

**Example:**
```json
{
  "locale": "en",
  "currency_symbol": "$",
  "decimal_separator": ".",
  "thousands_separator": ",",
  "frequency": "monthly",
  "encrypted": false
}
```

**Fields:**

| Field | Type | Default | Notes |
|-------|------|---------|-------|
| `locale` | string | `en` | Language code for i18n (MVP: en only) |
| `currency_symbol` | string | `$` | Currency symbol (`$`, `R$`, `€`, `£`, etc.) |
| `decimal_separator` | string | `.` | Decimal point separator (`.` or `,`) |
| `thousands_separator` | string | `,` | Thousands grouping separator (`,` or `.`) |
| `frequency` | string | `monthly` | Budget cycle: `weekly`, `fortnightly`, `monthly` |
| `encrypted` | boolean | `false` | Whether database is encrypted |

**Currency Formatting Examples:**

| Locale | Symbol | Decimal | Thousands | `500000` cents → |
|--------|--------|---------|-----------|-----------------|
| US (en) | `$` | `.` | `,` | `$5,000.00` |
| Brazil | `R$` | `,` | `.` | `R$ 5.000,00` |
| EU (de) | `€` | `,` | `.` | `5.000,00 €` |

---

## Frequency Conversion

When converting bucket targets between cycles:

| Source | To Weekly | To Fortnightly | To Monthly |
|--------|-----------|----------------|------------|
| Monthly | ÷ 4.33 | ÷ 2.17 | × 1 |
| Fortnightly | × 2 | × 1 | × 2.17 |
| Weekly | × 1 | ÷ 2 | × 4.33 |

**Note:** These conversions are not implemented in CLI yet — for skill knowledge only.

---

## Rain Calculation

**Formula:** `rain = sum(account balances) - sum(bucket balances)`

**Scenarios:**

| Scenario | Account Sum | Bucket Sum | Rain | Meaning |
|----------|-------------|------------|------|---------|
| Fresh budget | $5,000 | $0 | $5,000 | All money available to allocate |
| Partially allocated | $5,000 | $2,000 | $3,000 | $3,000 remaining |
| Fully allocated | $5,000 | $5,000 | $0 | All money in buckets |
| Over-allocated | $5,000 | $6,000 | -$1,000 | Buckets exceed accounts (warning) |

**When rain is negative:** The user has allocated more money to buckets than exists in accounts. This is a warning state — either a mistake or intentional over-budgeting.

---

## CLI Conventions

### Amount Input

- **Always integer cents:** `50000` = $500.00
- **Negative = expense:** `-50000` = -$50.00
- **Positive = income:** `50000` = +$50.00
- **No commas in input:** Use `50000`, not `50,000`

### Date Format

- **JSON output:** Full RFC3339 timestamp, for example `2026-05-29T17:17:14Z`
- **Plain `balde view transactions` output:** Date only (`YYYY-MM-DD`), for example `2026-05-29`
- **Note:** `transaction add` always uses `time.Now()` — custom dates not supported

### ID Format

- **IDs are strings:** `"1"`, `"2"`, `"3"` (even though internally integers)
- **Auto-generated:** No manual ID assignment
- **Unique per type:** Account IDs, bucket IDs, and transaction IDs are separate sequences

---

## Testing Your Integration

To verify the skill works correctly:

1. **Initialize a test budget.** A temp directory is fine for throwaway test data, and for nothing else:
   ```bash
   test_dir=$(mktemp -d) && cd "$test_dir" || exit 1
   balde init --no-encryption
   ```

2. **Add test data:**
   ```bash
   balde account add "Test Checking" checking 10000000
   balde bucket add "Test Bucket" 5000000
   balde transaction add -500000 "Test Expense" 1 1
   ```

3. **Verify JSON outputs:**
   ```bash
   balde status --json | jq .
   balde view buckets --json | jq .
   balde view transactions --json | jq .
   ```

4. **Clean up:**
   ```bash
   cd /tmp
   rm -r -- "$test_dir"
   ```

This gives you a reproducible test environment for skill development.

---

## Agent Response Structure

The shape the communication contract in SKILL.md produces:

```markdown
<Optional: What I'm doing>
I'll check your current bucket allocation status.

<Command output formatted nicely>
## Buckets Overview
[... table ...]

<Optional: Insights or next steps>
You have $500 of rain available. Would you like to allocate to the "fixed costs" bucket?
```
