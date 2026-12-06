# Changelog

## Unreleased

### Changed

- The default comparison is terminal output: stdout followed by stderr. `stream=stdout` and `stream=stderr` still select one stream.
- A `#` comment between `$ ` commands is a note. It is not expected output, and `--update` keeps it.

### 变更

- 默认比较终端输出：标准输出后面接标准错误。`stream=stdout` 和 `stream=stderr` 仍可只比较一路。
- `$ ` 命令之间的 `#` 注释是说明，不是期望输出。`--update` 会保留它。

## 0.1.0 - 2026-12-06

First cut. docrun runs shell examples in Markdown. It is not tagged and it is not published.

### Added

- Extract fenced `sh`, `bash`, and `console` blocks.
- Run `$ ` prompt sessions, including `\` continuations, and compare stdout.
- Optional stderr or combined output via `stream=`.
- Expected exit codes with `[exit N]` or `exit=`.
- Per-command timeouts and a working directory (`--dir`, `dir=`).
- Placeholders `{{timestamp}}` and `{{path}}`, plus `--fuzzy`.
- `--update` to refresh expected output in the Markdown file.
- `--json` for CI.
- A safety check that refuses a short list of destructive commands, strips secret-like environment variables, and requires `network` plus `--allow-network` before a network client runs.
- GitHub Actions workflow that runs `go test` and the documentation examples.

### Not in this version

- Doctests for languages other than the shell.
- Recording an interactive TTY.
- Comparing README prose with `--help`.

## 0.1.0 - 2026-12-06（中文）

第一版。docrun 运行 Markdown 里的 shell 示例。此版本不打 tag，也不发布到软件源。

### 新增

- 提取标记为 `sh`、`bash`、`console` 的围栏代码块。
- 运行 `$ ` 提示符会话（含 `\` 续行），并比较标准输出。
- 用 `stream=` 改为比较标准错误，或标准输出再接标准错误。
- 用 `[exit N]` 或 `exit=` 声明期望退出码。
- 每条命令的超时，以及工作目录（`--dir`、`dir=`）。
- 占位符 `{{timestamp}}`、`{{path}}`，以及 `--fuzzy`。
- `--update` 把实际输出写回 Markdown。
- 面向 CI 的 `--json`。
- 安全检查：拒绝一小部分破坏性命令，去掉名字像密钥的环境变量；网络客户端必须同时带有 `network` 属性和 `--allow-network`。
- GitHub Actions：运行 `go test` 和文档中的示例。

### 此版本不做

- 除 shell 以外的语言 doctest。
- 录制交互式终端。
- 把 README 正文和 `--help` 做对照。
