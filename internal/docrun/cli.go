package docrun

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

const usageText = `docrun runs shell examples in Markdown and checks their output.

Usage:
  docrun [flags] [file...]

With no files, docrun reads README.md. Fenced sh, bash, and console blocks
that contain "$ " prompts are executed. The lines that follow each prompt are
the expected terminal output (stdout, then stderr). A "# " comment between
prompts is a note, not output. Blocks without a prompt are ignored unless
they carry the run attribute. stream=stdout or stream=stderr compares one stream.

Flags:
  -C, -dir directory
        working directory (default: the Markdown file's directory)
  -timeout duration
        per-command timeout (default 30s)
  -u, -update
        write the actual output back into the Markdown
  -json
        print a JSON report on stdout
  -fuzzy
        treat timestamps and the working directory as equivalent
  -allow-network hosts
        comma-separated hosts a network example may contact (* allows any)
  -pass-env names
        comma-separated variables to expose even if they look like secrets
  -keep-env
        do not filter secret-like environment variables
  -version
        print the version and exit

A network command runs only when its fence has the network attribute and
every host it names is listed in -allow-network. docrun also refuses a
short list of destructive commands. This is a heuristic, not a sandbox
you should point at untrusted Markdown.

Exit codes:
  0  examples passed, or -update rewrote every mismatch
  1  an example failed, was blocked, or timed out
  2  usage error, missing file, or docrun could not start
`

// Main runs the docrun CLI. args does not include the program name.
func Main(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("docrun", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		dir      string
		dirC     string
		update   bool
		updateU  bool
		jsonOut  bool
		fuzzy    bool
		allowNet string
		passEnv  string
		keepEnv  bool
		version  bool
	)
	timeout := fs.Duration("timeout", 30*time.Second, "per-command timeout")
	fs.StringVar(&dir, "dir", "", "working directory (default: each file's directory)")
	fs.StringVar(&dirC, "C", "", "working directory (same as -dir)")
	fs.BoolVar(&update, "update", false, "write actual output back into the Markdown")
	fs.BoolVar(&updateU, "u", false, "write actual output back into the Markdown")
	fs.BoolVar(&jsonOut, "json", false, "print a JSON report")
	fs.BoolVar(&fuzzy, "fuzzy", false, "normalize timestamps and the working directory")
	fs.StringVar(&allowNet, "allow-network", "", "comma-separated hosts network examples may contact (* allows any)")
	fs.StringVar(&passEnv, "pass-env", "", "comma-separated environment variables to keep even if they look like secrets")
	fs.BoolVar(&keepEnv, "keep-env", false, "do not filter secret-like environment variables")
	fs.BoolVar(&version, "version", false, "print version and exit")
	fs.Usage = func() {
		fmt.Fprint(stderr, usageText)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if version {
		fmt.Fprintf(stdout, "docrun %s\n", Version)
		return 0
	}
	if dir == "" {
		dir = dirC
	}
	files := fs.Args()
	if len(files) == 0 {
		files = []string{"README.md"}
	}
	opt := Options{
		Timeout:    *timeout,
		Dir:        dir,
		Fuzzy:      fuzzy,
		AllowHosts: splitCSV(allowNet),
		PassEnv:    splitCSV(passEnv),
		KeepEnv:    keepEnv,
		Update:     update || updateU,
	}
	rep, err := RunPaths(files, opt)
	if err != nil {
		if jsonOut {
			failed := Report{
				OK:      false,
				Version: Version,
				Error:   err.Error(),
				Results: []CommandResult{},
			}
			if werr := WriteReport(stdout, failed, true); werr != nil {
				fmt.Fprintf(stderr, "docrun: %s\n", werr)
			}
		} else {
			fmt.Fprintf(stderr, "docrun: %s\n", err)
		}
		return 2
	}
	if err := WriteReport(stdout, rep, jsonOut); err != nil {
		fmt.Fprintf(stderr, "docrun: %s\n", err)
		return 2
	}
	if !rep.OK {
		return 1
	}
	return 0
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
