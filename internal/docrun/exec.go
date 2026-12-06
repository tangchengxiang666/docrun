package docrun

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type timeoutError struct {
	limit time.Duration
}

func (e timeoutError) Error() string {
	return fmt.Sprintf("timed out after %s", e.limit)
}

func (e timeoutError) Timeout() bool { return true }

// shellState holds the exported environment that persists between `$ ` commands
// in a single fenced block. Each command is a new bash process; only the
// working directory and exported variables carry forward.
type shellState struct {
	dir string
}

func newShellState() (*shellState, error) {
	dir, err := os.MkdirTemp("", "docrun-")
	if err != nil {
		return nil, err
	}
	return &shellState{dir: dir}, nil
}

func (s *shellState) cleanup() {
	if s != nil && s.dir != "" {
		_ = os.RemoveAll(s.dir)
	}
}

type execResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Dir      string
	Duration time.Duration
}

// runShellCommand runs command with bash. dir is the starting directory.
// Exported variables saved by a previous command in state are restored.
// The returned Dir is the directory after the command.
func runShellCommand(dir string, baseEnv []string, state *shellState, command string, timeout time.Duration) (execResult, error) {
	if _, err := exec.LookPath("bash"); err != nil {
		return execResult{}, fmt.Errorf("docrun requires bash: %w", err)
	}
	envFile := state.dir + "/env.sh"
	cmdFile := state.dir + "/cmd.sh"
	cwdFile := state.dir + "/cwd.txt"
	if err := os.WriteFile(cmdFile, []byte(command+"\n"), 0o600); err != nil {
		return execResult{}, err
	}
	// Remove a stale cwd so a killed command cannot report the previous one.
	_ = os.Remove(cwdFile)

	wrapper := `set +e
if [ -f "$DOCRUN_ENV" ]; then
  . "$DOCRUN_ENV"
fi
set +e
trap '__s=$?; set +e; pwd > "$DOCRUN_CWD"; export -p > "$DOCRUN_ENV.new"; mv -f "$DOCRUN_ENV.new" "$DOCRUN_ENV"; exit $__s' EXIT
. "$DOCRUN_CMD" < /dev/null
`
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", wrapper)
	cmd.Dir = dir
	cmd.Env = withDocrunPaths(baseEnv, envFile, cmdFile, cwdFile)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	setProcGroup(cmd)

	started := time.Now()
	if err := cmd.Start(); err != nil {
		return execResult{}, err
	}
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var runErr error
	timedOut := false
	timer := time.NewTimer(timeout)
	select {
	case runErr = <-waitCh:
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	case <-timer.C:
		timedOut = true
		if cmd.Process != nil {
			killGroup(cmd.Process.Pid)
		}
		runErr = <-waitCh
	}
	elapsed := time.Since(started)
	if timedOut {
		return execResult{
			Stdout:   stdout.String(),
			Stderr:   stderr.String(),
			ExitCode: -1,
			Dir:      dir,
			Duration: elapsed,
		}, timeoutError{limit: timeout}
	}

	exitCode := 0
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			exitCode = ee.ExitCode()
		} else {
			return execResult{Stdout: stdout.String(), Stderr: stderr.String(), Duration: elapsed}, runErr
		}
	}
	newDir := dir
	if b, err := os.ReadFile(cwdFile); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			newDir = s
		}
	}
	return execResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
		Dir:      newDir,
		Duration: elapsed,
	}, nil
}

func withDocrunPaths(base []string, envFile, cmdFile, cwdFile string) []string {
	out := make([]string, 0, len(base)+3)
	for _, e := range base {
		name, _, _ := strings.Cut(e, "=")
		switch name {
		case "DOCRUN_ENV", "DOCRUN_CMD", "DOCRUN_CWD", "SHELLOPTS", "BASHOPTS":
			continue
		}
		out = append(out, e)
	}
	out = append(out,
		"DOCRUN_ENV="+envFile,
		"DOCRUN_CMD="+cmdFile,
		"DOCRUN_CWD="+cwdFile,
	)
	return out
}

var secretEnvRE = regexp.MustCompile(`(?i)(SECRET|TOKEN|PASSWORD|PASSWD|CREDENTIAL|PRIVATE_KEY|API_KEY|ACCESS_KEY|SESSION_TOKEN|AUTH_TOKEN)`)

func filterEnv(base []string, keep bool, pass []string) []string {
	passSet := map[string]struct{}{}
	for _, name := range pass {
		name = strings.TrimSpace(name)
		if name != "" {
			passSet[name] = struct{}{}
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, e := range base {
		name, _, ok := strings.Cut(e, "=")
		if !ok || name == "" || seen[name] {
			continue
		}
		switch name {
		case "SHELLOPTS", "BASHOPTS", "DOCRUN_ENV", "DOCRUN_CMD", "DOCRUN_CWD":
			continue
		}
		if strings.HasPrefix(name, "BASH_FUNC") {
			continue
		}
		if _, forced := passSet[name]; forced {
			seen[name] = true
			out = append(out, e)
			continue
		}
		if !keep && secretEnvRE.MatchString(name) {
			continue
		}
		seen[name] = true
		out = append(out, e)
	}
	return out
}
