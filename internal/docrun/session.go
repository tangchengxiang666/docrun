package docrun

import (
	"regexp"
	"strconv"
	"strings"
)

// SessionCommand is one `$ ` prompt and the output the doc expects after it.
type SessionCommand struct {
	Line        int
	PromptLines []string
	TailLines   []string
	Notes       []string // `#` lines in the tail; not part of the expected output
	Script      string
	Expected    string
	Exit        int
	ExitSet     bool
}

// Session is a prompt-style shell example inside one fence.
type Session struct {
	Commands   []SessionCommand
	Leading    []string
	TrailingNL bool
}

var exitLineRE = regexp.MustCompile(`^\[exit ([0-9]{1,3})\]$`)

// ParseSession reads a `$ ` session. ok is false when the body is not a session
// (no prompt line). Leading `#` comments and blank lines are kept so --update
// can write them back.
func ParseSession(body string, bodyStartLine int) (Session, bool) {
	lines, trailingNL := splitBodyLines(body)
	var leading []string
	var cmds []SessionCommand
	i := 0
	for i < len(lines) && !isPrompt(lines[i]) {
		trim := strings.TrimSpace(lines[i])
		if trim != "" && !strings.HasPrefix(trim, "#") {
			return Session{}, false
		}
		leading = append(leading, lines[i])
		i++
	}
	if i >= len(lines) {
		return Session{}, false
	}
	for i < len(lines) {
		if !isPrompt(lines[i]) {
			// A non-prompt between commands belongs to the previous tail.
			// Reaching here means the body started mid-output, which is not a session.
			return Session{}, false
		}
		start := i
		var prompts []string
		prompts = append(prompts, lines[i])
		i++
		for i < len(lines) && lineContinues(prompts[len(prompts)-1]) {
			prompts = append(prompts, lines[i])
			i++
		}
		var tail []string
		for i < len(lines) && !isPrompt(lines[i]) {
			tail = append(tail, lines[i])
			i++
		}
		expected, notes, exitCode, exitSet := splitTail(tail)
		cmds = append(cmds, SessionCommand{
			Line:        bodyStartLine + start,
			PromptLines: prompts,
			TailLines:   tail,
			Notes:       notes,
			Script:      scriptFromPrompts(prompts),
			Expected:    expected,
			Exit:        exitCode,
			ExitSet:     exitSet,
		})
	}
	return Session{Commands: cmds, Leading: leading, TrailingNL: trailingNL}, true
}

func splitBodyLines(body string) ([]string, bool) {
	trailingNL := strings.HasSuffix(body, "\n")
	body = strings.TrimSuffix(body, "\n")
	body = strings.TrimSuffix(body, "\r")
	if body == "" {
		return nil, trailingNL
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines, trailingNL
}

func isPrompt(line string) bool {
	return strings.HasPrefix(line, "$ ")
}

func lineContinues(line string) bool {
	n := 0
	for i := len(line) - 1; i >= 0 && line[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

func scriptFromPrompts(lines []string) string {
	var b strings.Builder
	for i, line := range lines {
		switch {
		case i == 0 && strings.HasPrefix(line, "$ "):
			b.WriteString(strings.TrimPrefix(line, "$ "))
		case strings.HasPrefix(line, "> "):
			b.WriteString(strings.TrimPrefix(line, "> "))
		default:
			b.WriteString(line)
		}
		if i != len(lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func isNoteLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "#")
}

// splitTail separates expected output from `#` notes and a trailing `[exit N]`.
// A line that is only a `#` comment is a note for the reader, not output.
// That includes a program that prints a line starting with `#`: write that
// assertion without a leading hash, or it will be skipped.
func splitTail(tail []string) (expected string, notes []string, exitCode int, exitSet bool) {
	var kept []string
	for _, line := range tail {
		if isNoteLine(line) {
			notes = append(notes, line)
			continue
		}
		m := exitLineRE.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			kept = append(kept, line)
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n > 255 {
			kept = append(kept, line)
			continue
		}
		exitCode = n
		exitSet = true
	}
	if len(kept) == 0 {
		return "", notes, exitCode, exitSet
	}
	return strings.Join(kept, "\n"), notes, exitCode, exitSet
}

// RenderSession rebuilds a fence body. rewrite[i] replaces that command's
// expected output with newTails[i]; other commands keep their original lines.
func RenderSession(s Session, rewrite []bool, newTails [][]string) string {
	var lines []string
	lines = append(lines, s.Leading...)
	for i, cmd := range s.Commands {
		lines = append(lines, cmd.PromptLines...)
		if i < len(rewrite) && rewrite[i] {
			if i < len(newTails) {
				lines = append(lines, newTails[i]...)
			}
			continue
		}
		lines = append(lines, cmd.TailLines...)
	}
	body := strings.Join(lines, "\n")
	if s.TrailingNL || len(lines) > 0 {
		body += "\n"
	}
	return body
}

// TailFromOutput turns captured output and an exit code into expected lines.
// Notes are written back after the output and before `[exit N]`, so --update
// does not drop comments that sit between commands.
func TailFromOutput(output string, exitCode int, notes []string) []string {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	output = strings.TrimSuffix(output, "\n")
	var lines []string
	if output != "" {
		lines = strings.Split(output, "\n")
	}
	lines = append(lines, notes...)
	if exitCode != 0 {
		lines = append(lines, "[exit "+strconv.Itoa(exitCode)+"]")
	}
	return lines
}
