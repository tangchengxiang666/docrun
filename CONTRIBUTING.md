# Contributing

docrun v0.1 runs shell examples from Markdown. Keep changes inside that cut.

## Build and test

Go 1.22 or newer, and bash:

```bash
go test ./...
go vet ./...
go run ./cmd/docrun --json README.md README.zh-CN.md testdata/sample/README.md
```

`go test` is the check that has to stay green. The documentation files are executed by docrun too, so an example you add to a README must pass, be ignored on purpose (no `$ ` prompt and no `run` attribute), or sit inside a longer fence so it is not extracted.

## Scope

In scope:

- parsing `sh`, `bash`, and `console` fences
- running `$ ` sessions and `run` scripts
- comparing output, including timestamp and path matching
- `--update`, `--json`, timeouts, and the working directory
- the safety check and the network allowlist

Out of scope for this tool:

- doctests in Python, Ruby, JavaScript, or any other language
- allocating a TTY or recording an interactive prompt session
- comparing README text with `--help` output

A change that needs one of those belongs in a different tool.

## Safety checks

The command check is a heuristic. It is there so a normal README is less likely to delete a disk or dial the network by accident. It is not a sandbox for untrusted Markdown.

When you change it:

- add a case to `TestCheckCommand`
- fail closed when the shell syntax cannot be analyzed
- do not put real credentials, access keys, or live tokens in tests or fixtures

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/), for example `feat: 支持 --update` or `fix: keep timestamp placeholders`.

## 参与贡献

docrun v0.1 只运行 Markdown 里的 shell 示例。改动请留在这个范围内。

本地验证：

```bash
go test ./...
go vet ./...
go run ./cmd/docrun --json README.md README.zh-CN.md testdata/sample/README.md
```

范围内：解析 `sh` / `bash` / `console`、运行 `$ ` 会话、比较输出、`--update`、`--json`、超时、工作目录、安全检查和网络允许列表。

不要在这个工具里做：其他语言的 doctest、交互式 TTY 录制、README 与 `--help` 的对照。

安全检查是启发式的，用来减少误执行，不是用来跑不可信文档的沙箱。修改检查逻辑时补上 `TestCheckCommand`，无法解析的语法应拒绝执行。测试和 fixture 里不要放入真实的凭据或密钥。

提交说明使用 Conventional Commits，例如 `feat: 支持 --update`。
