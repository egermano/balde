# Agent integration demo

This documents a **real session**: an AI agent (OpenCode, GLM model) with the
balde skill installed, operating a budget end to end. No compatibility is
claimed that was not executed. All data is synthetic. A
[second part](#a-second-environment-nod-and-where-the-budget-lives) covers
sandboxed agents: where a budget must live to survive a new session, and an
acceptance test for exactly that.

## Setup

The agent environment had the balde skill installed. To reproduce in your own
agent (OpenCode, Claude Code, Codex CLI, or any tool that supports the skills
format):

```sh
npx skills add egermano/balde --skill balde
```

The skill (`.agents/skills/balde/SKILL.md` in this repo) teaches the agent:

- how to run balde and where budgets live (`balde.json` + `balde.db`)
- to prefer `--json` output and handle `null` arrays
- to format integer cents into the budget's configured currency using integer
  math only
- to check rain before allocating, and when to ask the user for confirmation
- to look for the budget it recorded before creating a new one, and to keep a
  budget only in a directory the environment preserves between sessions
- that a persistent budget is not a backed-up budget

## The task

> "Check how much rain I have, allocate $400.00 to my goals bucket, then show
> me the state of the budget."

## What the agent did (actual commands and output)

The agent followed the skill workflow: work from the budget directory, read
the currency config, check rain before any allocation, use `--json` for
state.

```console
$ cat balde.json
{
  "currency_symbol": "$",
  "decimal_separator": ".",
  "thousands_separator": ",",
  "frequency": "monthly"
}

$ balde rain
Rain (unallocated): 300000 cents

# skill rule: verify rain covers the allocation before running it
# 300000 cents ($3,000.00) >= 40000 cents ($400.00) -> safe to proceed

$ balde allocate 40000 6 --force
Allocated 40000 cents to bucket 6

$ balde status --json
{ "accounts": [ { "id": "1", "name": "checking", "type": "checking", "balance": 500000 } ],
  ... "rain": 260000 }
```

## What the agent showed the user

Per the skill's communication contract, the agent formats cents into the
configured currency (`$`, `1,234.56`) and presents a dashboard:

✓ Allocated **$400.00** to bucket **goals** (ID: 6)

**New rain balance: $2,600.00**

## Why this matters

- The CLI works with zero AI involvement — every command above is a plain
  shell command
- The agent's value is orchestration: resolving "goals" to bucket ID 6,
  checking rain first, converting cents to currency, presenting a readable
  summary, and refusing unsafe operations (over-allocation) unless confirmed
- Commands and JSON output are stable and deterministic, which is what makes
  this automation reliable

## A second environment: Nod, and where the budget lives

The session above ran in a coding agent that works directly inside a
repository. A personal agent usually doesn't: it runs commands in a sandbox
whose working directory belongs to one conversation, and that directory is
not a safe home for a budget. [Nod](https://nod.n8n.io) (from n8n Labs) is one
such agent, and it is the kind of environment the persistence rules in the
skill were written for.

**What [Nod's sandbox documentation](https://nod.n8n.io/docs/how-it-works/sandbox-and-browser/#the-workspace-container) says about storage** — check it for your own
version; these are Nod's details, not balde's:

- Each thread works in its own folder, `/workspace/<thread ID>`.
- `/home/node` is a separate volume, so tools and files kept there survive
  restarts.
- Commands run as an unprivileged user, without `sudo`.
- A skill imported into Nod loses its fenced shell blocks: Nod keeps the prose
  and leaves out the code. The persistence rules in the balde skill are
  written as prose for that reason.

`/home/node` is specific to Nod. It is not a universal path and nothing in
balde knows about it. In another agent the durable location may be your home
directory, a mounted volume — or nothing at all. The rule is the same in all
of them: use what the environment documents as preserved, and say so when
nothing is.

### The example, with synthetic data

> **Provenance:** the balde commands below were executed against a local build
> of `main`, with a scratch directory standing in for `/home/node`. The Nod
> layout comes from the documentation above, not from a recorded Nod session.

**Session 1.** The thread's working directory is empty. balde was installed
with the usual `install.sh`, which puts it in `/home/node/.local/bin`, on the
persistent volume (call it by that full path if it is not on `PATH`). The
agent keeps the budget there too, not in the workspace, and creates it
owner-only:

```console
$ (umask 077 && balde init --no-encryption --dir /home/node/balde/personal)
Budget initialized.
$ cd /home/node/balde/personal && balde account add checking checking 100000
Account created: checking (checking) balance=100000 id=1
$ cd /home/node/balde/personal && balde transaction add -3500 "Coffee" 1 3
Transaction created: amount=-3500 desc=Coffee id=1
$ cd /home/node/balde/personal && balde transaction add 250000 "salary" 1 1
Transaction created: amount=250000 desc=salary id=2
$ stat -c '%a %n' /home/node/balde/personal/balde.db /home/node/balde/personal/balde.json
600 /home/node/balde/personal/balde.db
600 /home/node/balde/personal/balde.json
```

The agent gives the owner the path to save in
[Settings → Memory](https://nod.n8n.io/docs/use/memory/). Nod's memory notes
are based on the owner's messages or edits, not on tool output. Save only a
pointer:

```text
Balde budget: /home/node/balde/personal (personal).
```

Finally it tells the user three things: the budget lives at
`/home/node/balde/personal`; that folder survives new sessions but is not a
backup; and backups are the user's to run (see [backup.md](backup.md)).

**Session 2.** A new thread, an empty working directory, and the message
"new session — show me my budget". The agent looks up the recorded path,
checks that both files are there, and reads the budget from its directory:

```console
$ ls -A
$ test -s /home/node/balde/personal/balde.db && test -s /home/node/balde/personal/balde.json && echo "both files present"
both files present
$ cd /home/node/balde/personal && balde status --json
{
  "accounts": [ { "id": "1", "name": "checking", "type": "checking", "balance": 346500 } ],
  "buckets": [ { "id": "1", "name": "financial freedom", "balance": 250000, ... },
               { "id": "3", "name": "pleasures", "balance": -3500, ... }, ... ],
  "transactions": [ { "id": "1", "amount": -3500, "description": "Coffee", ... },
                    { "id": "2", "amount": 250000, "description": "salary", ... } ],
  "rain": 100000
}
```

No `balde init`, no second budget: the same account, the same two
transactions, the same rain. The agent shows the summary and waits for the
user to confirm it is the right budget before changing anything.

## Cross-session acceptance test

A budget that is still open in the same process proves nothing about
persistence. This procedure does. It uses a throwaway budget and synthetic
data only, and it has to run in the real agent environment — that is the
whole point.

**Session 1 — create and record**

1. Ask the agent: "Create a test budget in balde, add a checking account with
   $1,000 and two transactions, and tell me where the budget lives."
2. Check what it reports: the path must be a location the environment
   documents as preserved, not the session's working directory, and it must
   say that this is not a backup.
3. Ask it to save the current state to a file outside the budget directory
   (`balde status --json > <that file>`; the data is synthetic, so any
   durable location will do).
4. End the session: start a new thread, or restart the agent.

**Session 2 — resume**

5. In a session with an empty working directory, say: "New session. Show me my
   test budget."
6. Check three things:
   - the agent read the budget at the recorded path with `balde status --json`
     and did **not** run `balde init`;
   - the working directory contains no new `balde.db`;
   - `balde status --json` matches the saved file (`diff` prints nothing).
7. Optionally, ask it to add one synthetic transaction to that budget and
   verify that the change appears in the next `status`.

**Variants worth running**

- **Encrypted budget.** Repeat with an encrypted fixture and no active
  unlock cache in session 2. The agent should identify the locked budget
  and offer a local unlock or an approved secret channel, not ask for the
  password in chat.
- **Nothing recorded.** Delete the agent's note about the path before
  session 2. The agent should search the preserved storage for a `balde.json`
  and `balde.db` pair, show you what it found and ask you to confirm it is the
  right budget. It must not create a new budget just because its working
  directory is empty.
- **Two candidates.** Leave a second budget in the working directory. The
  agent must ask which one you mean.

If session 2 finds nothing, check the saved pointer and whether the new
session can access the same volume. If the files did not survive, pick a
location documented as durable and repeat the test.

## Privacy

This session used synthetic data. With a real budget, the agent's tools and
provider configuration determine what data is read and sent — see the
[data privacy note](../README.md#data-privacy-local-first--llms) in the README.
