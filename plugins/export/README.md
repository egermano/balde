# Balde Report Export

Preview a Balde report as a standalone GitHub Dark–inspired HTML page, or
save it as HTML or PDF. The default preview writes no report file.

## Quickstart

From your existing Balde budget directory, install the plugin. You need a
Balde build with report export support and Go 1.26 or later to build the
plugin at install time.

```sh
export BALDE_EXPERIMENTAL=1
balde plugin install github.com/egermano/balde --path plugins/export
balde export --help
balde export status
```

`balde export status` opens the report in your default browser. To save a
copy instead, choose one of these commands:

```sh
balde export status --save               # Save as HTML (default)
balde export status --save --format pdf  # Save as PDF
```

Saving prints the new file's path under `reports/` beside the active
database. A save never overwrites an earlier report or opens the browser.

## Available reports

| Command | Contents |
| --- | --- |
| `balde export status` | Budget totals and the account, bucket, and transaction details. |
| `balde export rain` | Money available to allocate. |
| `balde export view accounts` | Account names, types, and balances. |
| `balde export view buckets` | Bucket targets, balances, and fill percentages. |
| `balde export view transactions` | Transactions in the order shown by Balde. |

Use `--dir` to select a different budget. `--experimental` enables plugins
for one invocation instead of setting `BALDE_EXPERIMENTAL=1` for the shell
session. `balde export --help` works even when the selected budget is locked.

## Preview and privacy

The HTML is assembled in memory and handed to the default browser as a
Base64 data URL. It contains inline styles and works without network access.
Balde does not write temporary HTML, start a server, or print the URL.
Base64 is not encryption: the browser or operating system may retain the
URL in history or session state. Saved HTML and PDF also contain readable
financial data, even if the budget database is encrypted.

If no browser opens, the browser shows a blank page, or the preview is too
large, retry with `--save` and open the printed path. Browser and desktop
policies can block data URLs even after Balde hands them off. A desktop
browser is only needed for preview; on Linux Balde launches the configured
desktop browser directly when it can resolve its desktop entry, and falls
back to `xdg-open` otherwise.
PDF export runs locally without a browser or intermediate HTML file. Its
embedded font covers common Latin characters and currency symbols; use
HTML if the PDF cannot display a character in your report.

The export protocol limits a report's input and its resulting artifact to
32 MiB each. Saving bypasses the much smaller browser-launch limit, not the
export protocol limit.
