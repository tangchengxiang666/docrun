package docrun

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Options configures one docrun invocation.
type Options struct {
	Timeout    time.Duration
	Dir        string
	Fuzzy      bool
	AllowHosts []string
	PassEnv    []string
	KeepEnv    bool
	Update     bool
}

func (o Options) commandTimeout() time.Duration {
	if o.Timeout <= 0 {
		return 30 * time.Second
	}
	return o.Timeout
}

// CommandResult is one example docrun considered.
type CommandResult struct {
	File         string `json:"file"`
	Line         int    `json:"line"`
	Command      string `json:"command,omitempty"`
	Status       string `json:"status"`
	Reason       string `json:"reason,omitempty"`
	Expected     string `json:"expected,omitempty"`
	Actual       string `json:"actual,omitempty"`
	Stderr       string `json:"stderr,omitempty"`
	ExitCode     int    `json:"exit_code"`
	ExpectedExit int    `json:"expected_exit_code"`
	DurationMS   int64  `json:"duration_ms"`
	Updated      bool   `json:"updated,omitempty"`
}

// Report is the machine-readable result of a run.
type Report struct {
	OK      bool            `json:"ok"`
	Version string          `json:"version"`
	Error   string          `json:"error,omitempty"`
	Summary Summary         `json:"summary"`
	Results []CommandResult `json:"results"`
}

// Summary counts examples across every file in the run.
type Summary struct {
	Files        int `json:"files"`
	Commands     int `json:"commands"`
	Passed       int `json:"passed"`
	Failed       int `json:"failed"`
	Skipped      int `json:"skipped"`
	Blocked      int `json:"blocked"`
	TimedOut     int `json:"timed_out"`
	Ignored      int `json:"ignored"`
	UpdatedFiles int `json:"updated_files,omitempty"`
}

type fileRun struct {
	Results []CommandResult
	Ignored int
	Updated bool
}

type replacement struct {
	start int
	end   int
	text  string
}

// RunPaths executes the shell examples in each Markdown file.
func RunPaths(files []string, opt Options) (Report, error) {
	rep := Report{
		Version: Version,
		Results: []CommandResult{},
	}
	env := filterEnv(os.Environ(), opt.KeepEnv, opt.PassEnv)
	for _, file := range files {
		fr, err := runFile(file, opt, env)
		if err != nil {
			return Report{}, fmt.Errorf("%s: %w", file, err)
		}
		rep.Results = append(rep.Results, fr.Results...)
		rep.Summary.Ignored += fr.Ignored
		if fr.Updated {
			rep.Summary.UpdatedFiles++
		}
	}
	rep.Summary.Files = len(files)
	rep.finalize()
	return rep, nil
}

func (r *Report) finalize() {
	if r.Results == nil {
		r.Results = []CommandResult{}
	}
	r.Summary.Commands = 0
	r.Summary.Passed = 0
	r.Summary.Failed = 0
	r.Summary.Skipped = 0
	r.Summary.Blocked = 0
	r.Summary.TimedOut = 0
	for _, res := range r.Results {
		switch res.Status {
		case statusPassed:
			r.Summary.Passed++
			r.Summary.Commands++
		case statusFailed:
			r.Summary.Failed++
			r.Summary.Commands++
		case statusSkipped:
			r.Summary.Skipped++
		case statusBlocked:
			r.Summary.Blocked++
			r.Summary.Commands++
		case statusTimeout:
			r.Summary.TimedOut++
			r.Summary.Commands++
		default:
			r.Summary.Failed++
			r.Summary.Commands++
		}
	}
	r.OK = r.Summary.Failed == 0 && r.Summary.Blocked == 0 && r.Summary.TimedOut == 0
}

func runFile(path string, opt Options, env []string) (fileRun, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileRun{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fileRun{}, err
	}
	src := string(data)
	blocks := ParseBlocks(src)
	var results []CommandResult
	var reps []replacement
	ignored := 0
	for _, block := range blocks {
		if !isShellLang(block.Lang) {
			continue
		}
		if block.AttrErr != nil {
			results = append(results, CommandResult{
				File:   path,
				Line:   block.StartLine,
				Status: statusFailed,
				Reason: block.AttrErr.Error(),
			})
			continue
		}
		if block.Attr.Skip {
			results = append(results, CommandResult{
				File:   path,
				Line:   block.StartLine,
				Status: statusSkipped,
				Reason: "skip attribute",
			})
			continue
		}
		dir, err := resolveDir(path, block.Attr, opt)
		if err != nil {
			results = append(results, CommandResult{
				File:   path,
				Line:   block.StartLine,
				Status: statusFailed,
				Reason: err.Error(),
			})
			continue
		}
		timeout := opt.commandTimeout()
		if block.Attr.TimeoutSet {
			timeout = block.Attr.Timeout
		}
		fuzzy := opt.Fuzzy || block.Attr.Fuzzy
		stream := block.Attr.Stream
		if stream == "" {
			// README sessions are copied from a terminal, which shows both
			// streams. stdout and stderr are still available via stream=.
			stream = "combined"
		}
		session, ok := ParseSession(block.Body, block.BodyStartLine)
		if ok {
			rs, body, changed := runSession(path, dir, env, opt, block, session, timeout, fuzzy, stream)
			results = append(results, rs...)
			if changed {
				reps = append(reps, replacement{start: block.BodyStart, end: block.BodyEnd, text: body})
			}
			continue
		}
		if block.Attr.Run {
			results = append(results, runScript(path, dir, env, opt, block, timeout))
			continue
		}
		ignored++
	}
	updated := false
	if opt.Update && len(reps) > 0 {
		next := applyReplacements(src, reps)
		if next != src {
			if err := os.WriteFile(path, []byte(next), info.Mode().Perm()); err != nil {
				return fileRun{}, err
			}
			updated = true
		}
	}
	return fileRun{Results: results, Ignored: ignored, Updated: updated}, nil
}

func resolveDir(file string, attr Attrs, opt Options) (string, error) {
	dir := opt.Dir
	switch {
	case attr.DirSet && filepath.IsAbs(attr.Dir):
		dir = attr.Dir
	case attr.DirSet:
		dir = filepath.Join(filepath.Dir(file), attr.Dir)
	case dir == "":
		dir = filepath.Dir(file)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := checkWorkDir(abs); err != nil {
		return "", err
	}
	return abs, nil
}

func checkWorkDir(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("working directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("working directory %s is not a directory", abs)
	}
	if disallowedWorkDirs[abs] {
		return fmt.Errorf("refusing to use %s as a working directory", abs)
	}
	return nil
}

func runSession(file, dir string, env []string, opt Options, block Block, session Session, timeout time.Duration, fuzzy bool, stream string) ([]CommandResult, string, bool) {
	state, err := newShellState()
	if err != nil {
		return []CommandResult{{
			File:   file,
			Line:   block.StartLine,
			Status: statusFailed,
			Reason: err.Error(),
		}}, "", false
	}
	defer state.cleanup()

	results := make([]CommandResult, 0, len(session.Commands))
	rewrite := make([]bool, len(session.Commands))
	newTails := make([][]string, len(session.Commands))
	changed := false
	stopped := ""

	for i, cmd := range session.Commands {
		wantExit := 0
		if cmd.ExitSet {
			wantExit = cmd.Exit
		} else if block.Attr.ExitSet {
			wantExit = block.Attr.Exit
		}
		res := CommandResult{
			File:         file,
			Line:         cmd.Line,
			Command:      cmd.Script,
			Expected:     cmd.Expected,
			ExpectedExit: wantExit,
		}
		if stopped != "" {
			res.Status = statusSkipped
			res.Reason = stopped
			results = append(results, res)
			continue
		}
		decision := CheckCommand(cmd.Script, PolicyOptions{
			Network:    block.Attr.Network,
			AllowHosts: opt.AllowHosts,
		})
		if !decision.Allow {
			res.Status = statusBlocked
			res.Reason = decision.Reason
			results = append(results, res)
			stopped = "not run because a previous command was blocked or timed out"
			continue
		}
		startDir := dir
		got, runErr := runShellCommand(dir, env, state, cmd.Script, timeout)
		res.DurationMS = got.Duration.Milliseconds()
		res.Stderr = canon(got.Stderr)
		if te, ok := runErr.(timeoutError); ok {
			res.Status = statusTimeout
			res.Reason = te.Error()
			res.ExitCode = -1
			results = append(results, res)
			stopped = "not run because a previous command was blocked or timed out"
			continue
		}
		if runErr != nil {
			res.Status = statusFailed
			res.Reason = runErr.Error()
			results = append(results, res)
			stopped = "not run because a previous command failed to start"
			continue
		}
		dir = got.Dir
		actual := selectStream(got.Stdout, got.Stderr, stream)
		res.Actual = canon(actual)
		res.ExitCode = got.ExitCode
		outputOK := OutputsMatch(cmd.Expected, actual, fuzzy, startDir)
		exitOK := got.ExitCode == wantExit
		if outputOK && exitOK {
			res.Status = statusPassed
			results = append(results, res)
			if err := checkWorkDir(dir); err != nil {
				stopped = err.Error()
			}
			continue
		}
		if opt.Update {
			fresh := NormalizeUpdated(actual, fuzzy, startDir)
			res.Status = statusPassed
			res.Reason = "updated"
			res.Updated = true
			res.Expected = fresh
			rewrite[i] = true
			newTails[i] = TailFromOutput(fresh, got.ExitCode, cmd.Notes)
			changed = true
			results = append(results, res)
			continue
		}
		res.Status = statusFailed
		res.Reason = mismatchReason(outputOK, exitOK, got.ExitCode, wantExit)
		results = append(results, res)
	}
	if !changed {
		return results, "", false
	}
	return results, RenderSession(session, rewrite, newTails), true
}

func runScript(file, dir string, env []string, opt Options, block Block, timeout time.Duration) CommandResult {
	res := CommandResult{
		File:         file,
		Line:         block.StartLine,
		Command:      oneLine(block.Body),
		ExpectedExit: 0,
	}
	if block.Attr.ExitSet {
		res.ExpectedExit = block.Attr.Exit
	}
	body := strings.ReplaceAll(block.Body, "\r\n", "\n")
	decision := CheckCommand(body, PolicyOptions{
		Network:    block.Attr.Network,
		AllowHosts: opt.AllowHosts,
	})
	if !decision.Allow {
		res.Status = statusBlocked
		res.Reason = decision.Reason
		return res
	}
	state, err := newShellState()
	if err != nil {
		res.Status = statusFailed
		res.Reason = err.Error()
		return res
	}
	defer state.cleanup()
	got, runErr := runShellCommand(dir, env, state, strings.TrimSuffix(body, "\n"), timeout)
	res.DurationMS = got.Duration.Milliseconds()
	res.Stderr = canon(got.Stderr)
	res.Actual = canon(selectStream(got.Stdout, got.Stderr, "stdout"))
	if te, ok := runErr.(timeoutError); ok {
		res.Status = statusTimeout
		res.Reason = te.Error()
		res.ExitCode = -1
		return res
	}
	if runErr != nil {
		res.Status = statusFailed
		res.Reason = runErr.Error()
		return res
	}
	res.ExitCode = got.ExitCode
	if got.ExitCode != res.ExpectedExit {
		res.Status = statusFailed
		res.Reason = fmt.Sprintf("exit code %d, expected %d", got.ExitCode, res.ExpectedExit)
		return res
	}
	res.Status = statusPassed
	return res
}

func selectStream(stdout, stderr, stream string) string {
	switch stream {
	case "stderr":
		return stderr
	case "combined":
		return stdout + stderr
	default:
		return stdout
	}
}

func mismatchReason(outputOK, exitOK bool, got, want int) string {
	var parts []string
	if !exitOK {
		parts = append(parts, fmt.Sprintf("exit code %d, expected %d", got, want))
	}
	if !outputOK {
		parts = append(parts, "output mismatch")
	}
	return strings.Join(parts, "; ")
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	parts := strings.Split(s, "\n")
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "; ")
}

func applyReplacements(src string, reps []replacement) string {
	sort.Slice(reps, func(i, j int) bool { return reps[i].start > reps[j].start })
	b := []byte(src)
	for _, r := range reps {
		if r.start < 0 || r.end > len(b) || r.start > r.end {
			continue
		}
		next := make([]byte, 0, len(b)-(r.end-r.start)+len(r.text))
		next = append(next, b[:r.start]...)
		next = append(next, r.text...)
		next = append(next, b[r.end:]...)
		b = next
	}
	return string(b)
}
