# docrun

docrun runs the shell examples in a README and fails when they go stale.

You point it at a Markdown file. It finds fenced `sh`, `bash`, and `console` blocks, runs each `$ ` command, and compares the output with the lines written under that command. The person who just finished a CLI can run it before merging, so the copy-paste in the README still works.

v0.1 is a single static binary with no config file. It is not published to a package registry.

## What v0.1 does not do

- It does not run Python, Ruby, JavaScript, or any other language doctest.
- It does not allocate a terminal, and it does not record an interactive prompt session.
- It does not compare README prose with `--help`.

## Build

From a checkout of this repository (Go 1.22 or newer, and bash):

```bash
go install ./cmd/docrun
```

That block has no `$ ` prompt, so docrun does not execute it. A fence is a session only when a command line starts with `$ `. Add the `run` attribute when the whole fence should be executed as one script and only the exit code matters.

## Examples this file actually runs

```console
$ printf 'hello\n'
hello
```

```console
$ export GREETING=hello
$ printf '%s\n' "$GREETING"
hello
```

```console
$ false
[exit 1]
```

```console
$ pwd
{{path}}
```

```console
$ date -u +%Y-%m-%dT%H:%M:%SZ
{{timestamp}}
```

Check them from a checkout:

```bash
docrun README.md
docrun --json README.md
docrun --update README.md
```

With no file argument, docrun reads `README.md`. A sample that CI also runs lives in [`testdata/sample/README.md`](testdata/sample/README.md).

## Writing a session

Tag the fence `sh`, `bash`, or `console`. Put the command after `$ `. The lines that follow, until the next `$ `, are the expected terminal output: stdout, then stderr. A trailing `\` continues the command. A `> ` prompt on that continuation line is stripped and is not part of the command. A line that is only a `#` comment sits between commands as a note and is not compared. `--update` leaves that note in place.

````md
```console
$ printf 'hello\n'
hello
$ echo one \
> two
one two
$ false
[exit 1]
```
````

`[exit N]` is syntax, not output. When it is absent the command must exit 0. The default comparison is stdout followed by stderr, which is what a terminal shows, without interleaving the two streams. `stream=stdout` or `stream=stderr` compares one of them. A line of real output that starts with `#` is also read as a note, so it cannot be asserted.

Within one fence, the working directory and exported variables carry from one `$ ` line to the next. They do not carry into the next fence. Assignments that are not exported, aliases, functions, and shell options such as `set -e` do not carry. Commands read from `/dev/null`, not from a terminal. A line of output that itself starts with `$ ` is read as a new command.

These attributes go on the info string, after the language:

| Attribute | Effect |
| --- | --- |
| `timeout=30s` | Per-command limit. Overrides `--timeout`. |
| `dir=path` or `cwd=path` | Working directory, relative to the Markdown file unless it is absolute. |
| `stream=combined` | Default. Stdout followed by stderr. `stdout` or `stderr` compares one stream. |
| `exit=N` | Expected exit code when a command has no `[exit N]` line. |
| `fuzzy` | Normalize timestamps and the working directory before comparing. |
| `network` | This fence may run network commands. See below. |
| `run` | No `$ ` prompts: run the body as one script and only check the exit code. |
| `skip` | Do not run the fence. |

An unknown attribute fails the fence, so a typo does not silently do nothing.

## Placeholders

Two tokens in the expected output are wildcards:

- `{{timestamp}}` matches an ISO-8601 timestamp (`2026-12-06T02:03:04Z`, `2026-12-06 02:03:04`) or a calendar date `YYYY-MM-DD`.
- `{{path}}` matches one path token, such as `/tmp/work` or `./file`.

`--fuzzy`, or the `fuzzy` attribute, also rewrites both sides before comparing: timestamps become `{{timestamp}}`, and the current working directory is replaced with `.` (`/tmp/work/file` becomes `./file`). The same normalization is what `--update` writes back into a fuzzy fence.

`--update` leaves a command alone when it already matches, including a match through a placeholder. On a mismatch it replaces the expected lines with what the command printed. A non-zero exit is written back as `[exit N]`. Blocked and timed-out commands are not rewritten.

## Safety

docrun runs the commands in your environment. It drops variables whose names look like secrets (`TOKEN`, `SECRET`, `PASSWORD`, `CREDENTIAL`, `API_KEY`, and similar) unless you pass `--pass-env NAME` or `--keep-env`.

Before a command runs, a heuristic checker refuses:

- destructive commands, including `sudo`, `mkfs`, `dd`, `git push`, publishing commands, and `rm -rf` of `/`, `~`, `..`, or a glob
- redirects onto `/etc`, `/proc`, `/sys`, `/boot`, or block devices
- inline interpreter code such as `python -c` or `node -e`
- a shell that reads its script from stdin, such as `curl | sh`
- shell syntax it cannot parse, including comma brace-expansion
- network clients (`curl`, `wget`, `ssh`, `git clone`, `npm install`, `go get`, and others) unless the fence is marked `network` and every host the command names is listed in `--allow-network`. Use `--allow-network=*` only when you mean every host. A command with no detectable host needs `*`.

`--allow-network=example.com` does nothing for a fence that lacks `network`, and a `network` fence still cannot contact a host that is not on the list.

This is not a sandbox. Do not point docrun at Markdown you do not trust.

The working directory defaults to the directory of the Markdown file. `--dir` (or `-C`) replaces that default. docrun will not use `/`, `/etc`, `/usr`, or other system roots as the working directory. The default timeout is 30 seconds per command. On timeout, docrun kills the command's process group.

## JSON

`--json` prints one document on stdout and nothing else. `ok` is true when every example passed. Exit status is `0` on success (including a successful `--update`), `1` when an example failed, was blocked, or timed out, and `2` when docrun could not start.

```json
{
  "ok": true,
  "version": "0.1.0",
  "summary": {
    "files": 1,
    "commands": 1,
    "passed": 1,
    "failed": 0,
    "skipped": 0,
    "blocked": 0,
    "timed_out": 0,
    "ignored": 0
  },
  "results": [
    {
      "file": "README.md",
      "line": 28,
      "command": "printf 'hello\\n'",
      "status": "passed",
      "expected": "hello",
      "actual": "hello",
      "exit_code": 0,
      "expected_exit_code": 0,
      "duration_ms": 2
    }
  ]
}
```

Fences with a shell tag but no `$ ` prompt and no `run` attribute are counted as `ignored`, not failed. `skip` is `skipped`. A refused command is `blocked` and fails the run.

## GitHub Actions

Run docrun from the module. There is no published action and no versioned download.

```yaml
name: docs
on:
  push:
  pull_request:

permissions:
  contents: read

jobs:
  docrun:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.22"
      - name: Check README examples
        run: go run ./cmd/docrun --json README.md
```

In a different repository, build the binary from a checkout of docrun (`go install ./cmd/docrun`) and call `docrun --json README.md`. This repository's own workflow is [`.github/workflows/ci.yml`](.github/workflows/ci.yml). It runs the test suite and the examples in this file, [`README.zh-CN.md`](README.zh-CN.md), and the sample fixture.

## Flags

| Flag | Meaning |
| --- | --- |
| `-dir`, `-C` | Working directory. Default: the Markdown file's directory. |
| `-timeout` | Per-command timeout. Default: `30s`. |
| `-u`, `-update` | Write actual output back into the file. |
| `-json` | JSON report on stdout. |
| `-fuzzy` | Normalize timestamps and the working directory. |
| `-allow-network` | Comma-separated hosts. `*` allows any host. |
| `-pass-env` | Comma-separated variables to keep even when the name looks like a secret. |
| `-keep-env` | Do not filter secret-like variables. |
| `-version` | Print `docrun 0.1.0`. |

`-h` prints the same summary.

## License

MIT. Copyright 2026 Chengxiang Tang (唐承翔).

中文说明见 [README.zh-CN.md](README.zh-CN.md)。
