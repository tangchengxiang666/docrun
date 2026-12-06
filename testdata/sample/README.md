# Sample

This file is a fixture. `docrun` runs it in CI. The commands are ordinary
shell builtins and do not call the network.

```console
$ printf 'hello\n'
hello
$ export GREETING=hi
$ printf '%s\n' "$GREETING"
hi
```

```console
$ false
[exit 1]
```

```bash
$ pwd
{{path}}
```

```sh
$ date -u +%Y-%m-%dT%H:%M:%SZ
{{timestamp}}
```

```bash run
set -e
printf 'ok\n' | grep ok >/dev/null
```

```bash
echo "this block has no prompt, so docrun ignores it"
```
