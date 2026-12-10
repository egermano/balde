# Balde Report Export Plugin

**Status:** Implemented (experimental). See the [plugin README](../../plugins/export/README.md) for installation and usage.

## Goal

Export any built-in, read-only Balde report, status, or view to a standalone
HTML document. By default, generate the document in memory and open it in the
default browser through a Base64 data URL. Write a report to disk only when
the user explicitly requests it. Saved reports support HTML and PDF.

## Command interface

```text
balde export <source> [--save] [--format html|pdf]
balde export --help
```

| Command | Result |
| --- | --- |
| `balde export status` | Preview the budget status in the default browser. |
| `balde export rain` | Preview unallocated money. |
| `balde export view accounts` | Preview the accounts view. |
| `balde export view buckets --save` | Save the buckets view as HTML and print its path. |
| `balde export view transactions --save --format pdf` | Save the transactions view as PDF and print its path. |
| `balde export --help` | List report sources, options, and examples. |

Source names match their Balde commands. Preserve the selected source's data,
ordering, filters, and totals. Amounts stay in integer cents until rendering;
format them using the active budget's currency settings, even when the
terminal view shows raw cents. Do not include unrelated data, even in hidden
markup or embedded metadata. An empty data set is a valid report, not an error.

| Initial source | Report data |
| --- | --- |
| `status` | Account, bucket, and transaction counts; rain; and details from the structured budget snapshot. |
| `rain` | The canonical unallocated amount, including zero and negative values. |
| `view accounts` | The account rows from the accounts view. |
| `view buckets` | The bucket rows from the buckets view, including targets, balances, and fill where applicable. |
| `view transactions` | The transaction rows from the transactions view, retaining their order. |

New built-in read-only reports should use the same source contract. Exporting
reports from other installed plugins is an open scope decision, not a release
requirement. The export command must not execute arbitrary Balde commands
as report sources.

Unknown sources, unsupported formats, and invalid flag combinations return a
usage error before opening the budget, launching a browser, or creating a
file. `--format html` is valid for either preview or save. The host's
`--dir` selects the budget for both operations.

## Preview and persistence

- **Preview by default.** Generate the complete UTF-8 HTML in memory, then
  open `data:text/html;charset=utf-8;base64,<payload>` in the default browser.
  Balde and the plugin must not create a report directory, write temporary
  HTML, start a local web server, or print or log the URL. Browser-managed
  history and session storage are outside this guarantee.
- **Preview failure.** If the browser is unavailable, the launch fails, or
  the URL exceeds the platform's launch limit, return an actionable error
  that says no report was saved and suggests rerunning with `--save`. Never
  truncate the report or save it as a fallback. Use a platform browser
  launcher without shell interpolation. A successful handoff does not prove
  the browser rendered the page: document that a browser or desktop policy
  may reject data URLs after handoff and that `--save` is then the alternative.
- **Explicit save.** With `--save`, write one artifact to `reports/` beside
  the active database, not relative to the working directory. Create the
  directory only as part of an explicit save. Use a descriptive filename
  such as `view-buckets-2026-12-10.html`, avoid overwriting existing reports,
  and print the resulting path only after the write succeeds. Balde chooses
  the filename from the selected source and format; report data and the
  plugin cannot select a path. Use owner-only permissions where supported
  and do not leave a partially written report at the final path. A save
  does not open the browser.
- **Formats.** HTML (`.html`) is the default. `--save --format pdf` writes a
  PDF (`.pdf`) from the same report data, with selectable text, readable
  page breaks, repeated headers for long tables, and no clipped rows.
  Render PDF locally without writing intermediate HTML to disk. PDF
  need not use the HTML dark palette. `--format pdf` without `--save` is a
  usage error that explains how to request a PDF.

## HTML and visual design

Use the [GitHub Dark design reference](https://www.shadcn.io/design/github):
a dark canvas, subtle borders, readable text, and restrained accents. Give
each report a clear title. Use semantic tables, right-aligned numeric columns,
and tabular numerals. Do not rely on color alone for warnings or negative
balances.

The artifact must be a single HTML document that works offline. Keep all
styles and assets inline. Build-time frameworks are allowed, but the exported
HTML must not depend on a runtime library, a CDN, an external font,
stylesheet, or script, or make network requests. Escape budget-controlled
values such as account names and transaction descriptions so they render
as text, never as markup or code.

## Balde integration

[Plugin Protocol v1](../plugins/protocol.md) exposes accounts, buckets, and
transactions, but no general report source, artifact result, or database
path. Extend the host/plugin contract as an opt-in; existing plugins keep
their current commands and result format.

1. **Host discovery and validation.** Describe export sources and command
   options without opening the database. Use the same source definitions
   for help and execution. The current plugin command path opens the
   database before dispatch, so help and argument validation need a path
   that runs before that step.
2. **Host data access.** Once arguments are valid, open the selected budget
   using the normal session rules and supply the declared, read-only source
   to the plugin. Reuse the application services used by the CLI instead
   of scraping output or reimplementing calculations. Do not pass the
   database path, credentials, or budget write permissions to the renderer.
3. **Plugin render, host delivery.** The plugin returns the rendered
   artifact, not a path or a browser command. Balde checks the artifact
   format against the validated request, then opens the HTML data URL or
   saves the requested format. Neither raw artifacts nor URLs go to
   stdout or diagnostics. Keep the plugin runtime's authorization and
   artifact verification in effect for actual exports.
4. **Separate transport limits from browser limits.** The current runner
   caps each incoming JSON-RPC line at 4 MiB. Define a bounded artifact
   transfer that supports saves beyond the browser launch limit without
   assuming the artifact always fits in one line. If transport exceeds
   its own limit or fails mid-transfer, report that error without opening
   or publishing a partial artifact. Suggest `--save` only for failures
   it can resolve, not for a report that already exceeds the export limit.

## Help and plugin documentation

`balde export --help` must work without unlocking a budget, opening a browser,
or creating a file. It must be usable on its own: explain the experimental
opt-in, list available sources and their options, distinguish preview from
save, show HTML and PDF examples, identify the destination directory, and
explain what to do when a preview fails. Note that Base64 is not encryption
and saved reports contain readable financial data, even if the database is
encrypted.

Ship an English `plugins/export/README.md` with a **Quickstart** near the
top. Assume the user already has a working Balde budget. Do not include
Balde installation, budget initialization, or general onboarding steps.
Keep detailed troubleshooting and any platform-specific requirements in
the README or in linked pages under `plugins/export/docs/`. The README
and `--help` must agree on commands, defaults, and output locations.

### Quickstart content

From your existing Balde budget directory, enable experimental plugins for
this shell session and install the export plugin:

```sh
export BALDE_EXPERIMENTAL=1
balde plugin install github.com/egermano/balde --path plugins/export
```

List available reports and options, then preview your budget status:

```sh
balde export --help
balde export status
```

The preview opens in your browser without creating a report file.

To save a copy, choose one of the following commands. The command prints
the saved file's path under `reports/` beside your budget database.

```sh
balde export status --save               # Save as HTML
balde export status --save --format pdf  # Save as PDF
```

## Acceptance criteria

1. Each built-in source can be previewed. The decoded Base64 URL contains
   complete, offline HTML with the same source data and formatting, including
   non-ASCII text and safely escaped user data. Include an empty view, a
   negative rain amount, and a non-default currency configuration.
2. Successful previews and failed or oversized preview attempts create no
   report files or directories. A failed attempt suggests an explicit save.
3. Each explicit save writes one artifact under `reports/` beside the active
   database, including when `--dir` targets a budget from a different
   working directory. Repeated saves preserve earlier files, and a write
   failure leaves no partial final artifact. Invalid requests create no
   file. An HTML report too large for browser preview can still be saved
   if it is within the artifact transfer limit.
4. A multi-page transactions PDF includes every row, including the final row,
   and leaves no intermediate HTML behind.
5. `--help` works with a locked budget. A user with an existing Balde budget
   can use the README's Quickstart alone to install the plugin, preview a
   report, and optionally save it in either format.
6. Test browser handoff with a fake launcher that captures the URL without
   opening a real browser. Before release, verify an actual data URL opens
   in the documented OS/browser combinations; document any known
   desktop or browser policy limitations in the plugin README.
