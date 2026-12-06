package docrun

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// WriteReport writes a human report, or JSON when jsonOut is set.
// JSON is a single document on w suitable for CI.
func WriteReport(w io.Writer, rep Report, jsonOut bool) error {
	if jsonOut {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(rep)
	}
	for _, res := range rep.Results {
		writeHuman(w, res)
	}
	s := rep.Summary
	fmt.Fprintf(w, "%s, %s: %d passed, %d failed, %d blocked, %d timed out, %d skipped, %d ignored\n",
		plural(s.Files, "file"),
		plural(s.Commands, "command"),
		s.Passed, s.Failed, s.Blocked, s.TimedOut, s.Skipped, s.Ignored)
	if s.UpdatedFiles > 0 {
		fmt.Fprintf(w, "updated %s\n", plural(s.UpdatedFiles, "file"))
	}
	return nil
}

func writeHuman(w io.Writer, r CommandResult) {
	label := "FAIL"
	switch r.Status {
	case statusPassed:
		label = "PASS"
	case statusBlocked:
		label = "BLOCK"
	case statusTimeout:
		label = "TIME"
	case statusSkipped:
		label = "SKIP"
	}
	if r.Updated {
		label = "UPD"
	}
	cmd := displayCmd(r.Command)
	if cmd == "" {
		cmd = "-"
	}
	fmt.Fprintf(w, "%-5s %s:%d  %s\n", label, r.File, r.Line, cmd)
	if r.Updated {
		fmt.Fprintf(w, "      updated expected output\n")
	} else if r.Reason != "" && r.Status != statusPassed {
		fmt.Fprintf(w, "      %s\n", r.Reason)
	}
	if r.Status == statusFailed {
		writeLabeled(w, "expected", r.Expected)
		writeLabeled(w, "actual", r.Actual)
		if r.Stderr != "" && r.Stderr != r.Actual {
			writeLabeled(w, "stderr", r.Stderr)
		}
		if r.ExitCode != r.ExpectedExit {
			fmt.Fprintf(w, "      exit: %d (expected %d)\n", r.ExitCode, r.ExpectedExit)
		}
	}
}

func writeLabeled(w io.Writer, label, text string) {
	fmt.Fprintf(w, "      %s:\n", label)
	if text == "" {
		fmt.Fprintf(w, "        (empty)\n")
		return
	}
	for _, line := range strings.Split(text, "\n") {
		fmt.Fprintf(w, "        %s\n", line)
	}
}

func displayCmd(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
