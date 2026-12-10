# CLI-Guided Onboarding for a New Balde Budget

**Status:** Proposed

## Goal

Starting with only an installed `balde` binary, a person or an AI agent can
initialize a budget, create an account, record a transaction, and read the
first budget report by following the CLI's prompts and output. The flow must
not require the documentation, repository, or an agent skill.

## Workflow

Each successful onboarding command ends with a **Next steps** block. The
block names the next action, shows the command to run, and explains any
inputs the user or agent needs to supply.

| Step | Required guidance |
| --- | --- |
| Discover setup | `balde --help` points to `balde init`. `balde init --help` explains how to choose a durable budget directory and initialize interactively or without prompts. It makes the encryption choice explicit. |
| Initialize the budget | `balde init` confirms the absolute budget directory and whether encryption is enabled. It shows how to target that same budget in subsequent commands. If the budget is locked, the next step is to unlock it; otherwise, it is to create an account. Interactive and non-interactive initialization lead into the same flow. |
| Unlock if needed | `balde unlock` points to the next step based on whether the budget already has an account and a transaction. If a command fails because the budget is locked, show how to unlock it and retry the original command. |
| Create the first account | Show `balde account add <name> <type> <balance>`. List the supported types (`checking`, `savings`, `credit`) and explain that the opening balance is in integer cents. After creation, use the actual account ID in the transaction command. |
| Record the first transaction | Show `balde transaction add <amount> <description> <account_id> <bucket_id>`. Explain that amounts are integer cents, income is positive, and expenses are negative. Show how to find a bucket ID with `balde view buckets --json` or how to pass an empty bucket argument (`''`) for an uncategorized transaction. After success, point to `balde status --json` for the first report; recording more transactions is optional. |
| Read the first report | Reuse the existing budget snapshot from `balde status --json`. If it contains an account and a transaction, say that no further setup is required and offer `balde view transactions --json` as an optional follow-up. If either is missing, point to the missing step instead. |

## Output and recovery

- Keep existing command results and JSON schemas on stdout. Write next-step
  guidance to stderr, including when stdout is redirected or no terminal is
  attached. A guidance block on stderr does not indicate failure.
- Show commands that target the right budget, including one created with
  `--dir` from a different working directory. When commands require the
  budget directory as their working directory, show how to enter it using
  its quoted absolute path.
- Use actual IDs when known and label placeholders clearly. Never invent
  financial details or write sample records to a user's budget automatically.
- Non-interactive setup never waits for input. If encrypted setup or unlock
  needs a password, explain how to supply it through an approved secret
  mechanism or enter it locally. Never print passwords, put them in example
  commands, or ask agents to collect them in chat.
- Detect existing progress from the budget itself. If initialization finds
  an existing budget, explain how to resume it rather than reinitialize it.
  Do not suggest creating another account as a required step when one
  already exists.
- On invalid input, a canceled prompt, or a failed step, explain how to retry
  or resume. Do not claim success or recommend a retry that could duplicate
  a record without telling the user how to check what was saved.

## Out of scope

A new setup wizard, a new reporting engine, persisted onboarding state, and
automatic creation of accounts or transactions.

## Acceptance criteria

1. **Interactive setup:** Starting with `balde --help` in a terminal, a person
   can initialize a new budget, add an account, record a transaction, and
   read the first report by following only CLI prompts and output.
2. **Agent setup:** An agent without a terminal can complete the same flow
   with user-approved inputs. Cover both plain and encrypted budgets,
   including a locked session that must be unlocked before continuing.
   No command waits for input or exposes a password.
3. **Budget targeting:** Initialize with `--dir` at an absolute path
   containing spaces. From another working directory, follow the printed
   guidance and verify that each command uses the intended budget.
4. **First report:** After the first transaction, `balde status --json`
   returns valid JSON with the new account and transaction on stdout.
   Completion guidance appears on stderr.
5. **Recovery:** An existing budget, a canceled prompt, and invalid account
   or transaction inputs each produce a concrete next action without a
   false success message or instructions to recreate saved data.
