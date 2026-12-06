package docrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeMD(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunSessionPass(t *testing.T) {
	path := writeMD(t, "```console\n$ printf 'hello\\n'\nhello\n$ export DOCRUN_EXAMPLE=ok\n$ printf '>%s<\\n' \"$DOCRUN_EXAMPLE\"\n>ok<\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Summary.Passed != 3 {
		t.Fatalf("summary %+v results %+v", rep.Summary, rep.Results)
	}
}

func TestRunSessionStateDoesNotLeakAcrossBlocks(t *testing.T) {
	path := writeMD(t, "```console\n$ export DOCRUN_EXAMPLE=ok\n```\n\n```console\n$ printf '>%s<\\n' \"$DOCRUN_EXAMPLE\"\n><\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("%+v", rep.Results)
	}
}

func TestRunSessionMismatch(t *testing.T) {
	path := writeMD(t, "```console\n$ printf 'hello\\n'\nnope\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK || rep.Summary.Failed != 1 {
		t.Fatalf("%+v", rep.Results)
	}
	if rep.Results[0].Actual != "hello" || rep.Results[0].Expected != "nope" {
		t.Fatalf("%+v", rep.Results[0])
	}
}

func TestRunUpdateRewritesAndIsIdempotent(t *testing.T) {
	body := "```console\n$ printf 'hello\\n'\nwrong\n$ printf 'side\\n'\nside\n```\n"
	path := writeMD(t, body)
	rep, err := RunPaths([]string{path}, Options{Update: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Summary.UpdatedFiles != 1 {
		t.Fatalf("summary %+v results %+v", rep.Summary, rep.Results)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "```console\n$ printf 'hello\\n'\nhello\n$ printf 'side\\n'\nside\n```\n"
	if string(got) != want {
		t.Fatalf("updated file:\n%s", got)
	}
	rep, err = RunPaths([]string{path}, Options{Update: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Summary.UpdatedFiles != 0 {
		t.Fatalf("second update %+v", rep.Summary)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != want {
		t.Fatalf("second pass changed the file:\n%s", again)
	}
}

func TestRunUpdatePreservesTimestampPlaceholder(t *testing.T) {
	body := "```console\n$ date -u +%Y-%m-%dT%H:%M:%SZ\n{{timestamp}}\n```\n"
	path := writeMD(t, body)
	rep, err := RunPaths([]string{path}, Options{Update: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Results[0].Updated {
		t.Fatalf("%+v", rep.Results)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Fatalf("placeholder was rewritten:\n%s", got)
	}
}

func TestRunFuzzyUpdate(t *testing.T) {
	body := "```console fuzzy\n$ date -u +%Y-%m-%dT%H:%M:%SZ\nstale\n```\n"
	path := writeMD(t, body)
	rep, err := RunPaths([]string{path}, Options{Update: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || !rep.Results[0].Updated {
		t.Fatalf("%+v", rep.Results)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "{{timestamp}}") {
		t.Fatalf("fuzzy update did not store a placeholder:\n%s", got)
	}
}

func TestRunExitCodeAndStderr(t *testing.T) {
	path := writeMD(t, "```console\n$ false\n[exit 1]\n```\n\n```console stream=stderr\n$ printf 'err\\n' >&2\nerr\n```\n\n```console\n$ printf 'out\\n'; printf 'err\\n' >&2\nout\nerr\n```\n\n```console stream=stdout\n$ printf 'err\\n' >&2\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Summary.Passed != 4 {
		t.Fatalf("%+v", rep.Results)
	}
	if rep.Results[3].Stderr != "err" || rep.Results[3].Actual != "" {
		t.Fatalf("stdout stream should ignore stderr: %+v", rep.Results[3])
	}
}

func TestRunNotesBetweenCommands(t *testing.T) {
	body := "```console\n$ printf 'hello\\n'\nhello\n# next command\n$ printf 'bye\\n'\nbye\n```\n"
	path := writeMD(t, body)
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Summary.Passed != 2 {
		t.Fatalf("%+v", rep.Results)
	}
	if rep.Results[0].Expected != "hello" {
		t.Fatalf("comment was treated as output: %+v", rep.Results[0])
	}
}

func TestRunUpdateKeepsNotes(t *testing.T) {
	path := writeMD(t, "```console\n$ printf 'hello\\n'\nwrong\n# keep me\n```\n")
	rep, err := RunPaths([]string{path}, Options{Update: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || !rep.Results[0].Updated {
		t.Fatalf("%+v", rep.Results)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "```console\n$ printf 'hello\\n'\nhello\n# keep me\n```\n"
	if string(got) != want {
		t.Fatalf("updated file:\n%s", got)
	}
}

func TestRunBlocksNetworkAndContinuesNoFurther(t *testing.T) {
	path := writeMD(t, "```console\n$ printf 'before\\n'\nbefore\n$ curl https://example.com/a\n$ printf 'after\\n'\nafter\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Summary.Passed != 1 || rep.Summary.Blocked != 1 || rep.Summary.Skipped != 1 {
		t.Fatalf("%+v", rep.Results)
	}
	if !strings.Contains(rep.Results[1].Reason, "network") {
		t.Fatalf("reason %q", rep.Results[1].Reason)
	}
}

func TestRunTimeout(t *testing.T) {
	path := writeMD(t, "```console timeout=300ms\n$ sleep 30\n```\n")
	start := time.Now()
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Summary.TimedOut != 1 {
		t.Fatalf("%+v", rep.Results)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("timeout took too long: %s", time.Since(start))
	}
}

func TestRunScriptAndIgnore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	body := "```bash run\nprintf 'ok\\n' > out.txt\ntest -s out.txt\nrm -f out.txt\n```\n\n```bash\necho not a session\n```\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Summary.Passed != 1 || rep.Summary.Ignored != 1 {
		t.Fatalf("summary %+v results %+v", rep.Summary, rep.Results)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.txt")); !os.IsNotExist(err) {
		t.Fatal("script left out.txt behind")
	}
}

func TestRunStripsSecretEnv(t *testing.T) {
	t.Setenv("DOCRUN_TEST_TOKEN", "dummy")
	t.Setenv("DOCRUN_EXAMPLE_VALUE", "visible")
	path := writeMD(t, "```console\n$ printf '>%s<\\n' \"$DOCRUN_TEST_TOKEN\"\n><\n$ printf '>%s<\\n' \"$DOCRUN_EXAMPLE_VALUE\"\n>visible<\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("%+v", rep.Results)
	}
	path = writeMD(t, "```console\n$ printf '>%s<\\n' \"$DOCRUN_TEST_TOKEN\"\n>dummy<\n```\n")
	rep, err = RunPaths([]string{path}, Options{PassEnv: []string{"DOCRUN_TEST_TOKEN"}})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("pass-env: %+v", rep.Results)
	}
}

func TestRunRefusesSensitiveWorkDir(t *testing.T) {
	path := writeMD(t, "```console dir=/\n$ printf ok\\n\nok\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK || !strings.Contains(rep.Results[0].Reason, "refusing") {
		t.Fatalf("%+v", rep.Results)
	}
}

func TestRunWorkingDirectoryAndPathPlaceholder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	body := "```console\n$ mkdir -p sub\n$ cd sub\n$ pwd\n{{path}}\n```\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("%+v", rep.Results)
	}
	if !strings.HasSuffix(rep.Results[2].Actual, "/sub") {
		t.Fatalf("pwd %q", rep.Results[2].Actual)
	}
}

func TestRunSkipAndSampleFixture(t *testing.T) {
	path := writeMD(t, "```console skip\n$ printf skipped\\n\nnope\n```\n")
	rep, err := RunPaths([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Summary.Skipped != 1 {
		t.Fatalf("%+v", rep)
	}
	sample := filepath.Join("..", "..", "testdata", "sample", "README.md")
	rep, err = RunPaths([]string{sample}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("sample: %+v", rep.Results)
	}
}
