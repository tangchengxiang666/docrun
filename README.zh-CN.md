# docrun

docrun 把 README 里的 shell 示例当成回归测试来跑。示例过期、复制粘贴就会失败时，它会报错。

把一个 Markdown 文件交给它。它找出标记为 `sh`、`bash`、`console` 的围栏代码块，执行其中以 `$ ` 开头的命令，再把输出和命令下面写的内容比较。适合刚写完一个 CLI、想确认 README 还能照着跑的人。

v0.1 是单个二进制，不需要配置文件，也没有发布到软件源。

## v0.1 不做什么

- 不运行 Python、Ruby、JavaScript 或其他语言的 doctest。
- 不分配终端，也不录制交互式提示符会话。
- 不把 README 正文和 `--help` 做对照。

## 构建

在本仓库的检出目录中（需要 Go 1.22 或更新版本，以及 bash）：

```bash
go install ./cmd/docrun
```

上面这个代码块没有 `$ ` 提示符，docrun 不会执行它。只有某一行以 `$ ` 开头时，这个围栏才是一次会话。如果整段都要当成一个脚本执行、并且只检查退出码，给围栏加上 `run` 属性。

## 本文件里真正会跑的例子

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

在检出目录中检查：

```bash
docrun README.zh-CN.md
docrun --json README.zh-CN.md
docrun --update README.zh-CN.md
```

不给文件时，docrun 读取 `README.md`。CI 还会跑 [`testdata/sample/README.md`](testdata/sample/README.md)。

## 怎么写会话

围栏语言用 `sh`、`bash` 或 `console`。命令写在 `$ ` 后面。直到下一条 `$ ` 之前的行，都是期望的终端输出：先标准输出，再标准错误。行末的 `\` 表示续行；续行上的 `> ` 提示符会被去掉，不属于命令本身。单独一行、以 `#` 开头的内容是写在命令之间的注释，不参与比较。`--update` 会把这行注释留在原处。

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

`[exit N]` 是语法，不是输出。不写它时，命令必须退出码为 0。默认比较的是标准输出后面接上标准错误，也就是终端里看得到的内容，但两路输出不会按时间交错。`stream=stdout` 或 `stream=stderr` 只比较其中一路。程序如果真的打印出以 `#` 开头的一行，也会被当成注释，无法断言。

同一个围栏里，工作目录和 `export` 的变量会带到下一条 `$ `。它们不会带到下一个围栏。没有 export 的赋值、别名、函数，以及 `set -e` 这类 shell 选项都不会保留。命令的标准输入是 `/dev/null`，不是终端。如果某行输出自己以 `$ ` 开头，它会被当成新命令。

语言标记后面可以写这些属性：

| 属性 | 作用 |
| --- | --- |
| `timeout=30s` | 单条命令的时限，覆盖 `--timeout`。 |
| `dir=path` 或 `cwd=path` | 工作目录。相对路径相对于该 Markdown 文件，绝对路径则照写。 |
| `stream=combined` | 默认。标准输出后面接标准错误。`stdout` 或 `stderr` 只比较一路。 |
| `exit=N` | 命令没有 `[exit N]` 行时使用的期望退出码。 |
| `fuzzy` | 比较前规范化时间戳和工作目录。 |
| `network` | 这个围栏可以运行网络命令，见下文。 |
| `run` | 没有 `$ ` 时，把整个代码块当成一个脚本，只检查退出码。 |
| `skip` | 不运行这个围栏。 |

无法识别的属性会让这个围栏失败，避免拼写错误被悄悄忽略。

## 占位符

期望输出里有两个通配标记：

- `{{timestamp}}` 匹配 ISO-8601 时间戳（`2026-12-06T02:03:04Z`、`2026-12-06 02:03:04`）或日期 `YYYY-MM-DD`。
- `{{path}}` 匹配一个路径，例如 `/tmp/work` 或 `./file`。

`--fuzzy` 或 `fuzzy` 属性还会在比较前改写两边：时间戳变成 `{{timestamp}}`，当前工作目录换成 `.`（`/tmp/work/file` 变成 `./file`）。`--update` 写回 fuzzy 围栏时用的也是这套规范化。

命令已经匹配时（包括靠占位符匹配），`--update` 不会改它。不匹配时，用实际输出替换期望行。非零退出码会写成 `[exit N]`。被拒绝或超时的命令不会被改写。

## 安全

docrun 在你的环境里执行命令。名字看起来像密钥的变量（含 `TOKEN`、`SECRET`、`PASSWORD`、`CREDENTIAL`、`API_KEY` 等）会被去掉，除非使用 `--pass-env NAME` 或 `--keep-env`。

执行前，启发式检查会拒绝：

- 破坏性命令，包括 `sudo`、`mkfs`、`dd`、`git push`、各种 publish，以及对 `/`、`~`、`..` 或通配符的 `rm -rf`
- 重定向到 `/etc`、`/proc`、`/sys`、`/boot` 或块设备
- 解释器内联代码，例如 `python -c`、`node -e`
- 从标准输入读脚本的 shell，例如 `curl | sh`
- 无法解析的 shell 语法，包括带逗号的花括号展开
- 网络客户端（`curl`、`wget`、`ssh`、`git clone`、`npm install`、`go get` 等），除非围栏标了 `network`，并且命令里出现的每个主机都在 `--allow-network` 中。只有确实要放行所有主机时才用 `--allow-network=*`。看不出主机名的命令需要 `*`。

只写 `--allow-network=example.com`、围栏上没有 `network`，命令仍然不会跑。标了 `network` 也不能访问允许列表以外的主机。

这不是沙箱。不要用 docrun 跑你不信任的 Markdown。

工作目录默认是 Markdown 文件所在目录。`--dir`（或 `-C`）替换这个默认值。docrun 不会把 `/`、`/etc`、`/usr` 或其他系统根目录当作工作目录。默认每条命令 30 秒超时。超时后会杀掉该命令的进程组。

## JSON

`--json` 只在标准输出打印一份 JSON。全部通过时 `ok` 为 true。退出码：成功（包括 `--update` 成功写回）为 `0`；示例失败、被拒绝或超时为 `1`；docrun 自己无法启动为 `2`。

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
      "file": "README.zh-CN.md",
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

有 shell 标记、但没有 `$ ` 也没有 `run` 的围栏计入 `ignored`，不算失败。`skip` 是 `skipped`。被拒绝的命令是 `blocked`，会导致本次运行失败。

## GitHub Actions

从模块源码运行。没有已发布的 Action，也没有带版本号的下载包。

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

在别的仓库里，先在 docrun 的检出目录执行 `go install ./cmd/docrun`，再调用 `docrun --json README.md`。本仓库的工作流是 [`.github/workflows/ci.yml`](.github/workflows/ci.yml)，会跑测试，以及本文件、[README.md](README.md) 和示例 fixture。

## 参数

| 参数 | 含义 |
| --- | --- |
| `-dir`、`-C` | 工作目录。默认是 Markdown 文件所在目录。 |
| `-timeout` | 单条命令超时。默认 `30s`。 |
| `-u`、`-update` | 把实际输出写回文件。 |
| `-json` | 在标准输出打印 JSON 报告。 |
| `-fuzzy` | 规范化时间戳和工作目录。 |
| `-allow-network` | 逗号分隔的主机。`*` 表示任意主机。 |
| `-pass-env` | 逗号分隔的变量名。即使名字像密钥也保留。 |
| `-keep-env` | 不过滤看起来像密钥的变量。 |
| `-version` | 打印 `docrun 0.1.0`。 |

`-h` 会打印同样的说明。

## 许可证

MIT。Copyright 2026 Chengxiang Tang（唐承翔）。

English documentation: [README.md](README.md).
