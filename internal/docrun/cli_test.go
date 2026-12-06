package docrun

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIJSONAndUpdate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	if err := os.WriteFile(path, []byte("```console\n$ printf 'hello\\n'\nhello\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Main([]string{"--json", path}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr %s", code, stderr.String())
	}
	var rep Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Version != Version || rep.Summary.Passed != 1 {
		t.Fatalf("%+v", rep)
	}

	bad := filepath.Join(dir, "bad.md")
	if err := os.WriteFile(bad, []byte("```console\n$ printf 'hello\\n'\nnope\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = Main([]string{"-json", bad}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	stdout.Reset()
	code = Main([]string{"-u", bad}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("update exit %d\n%s\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "UPD") {
		t.Fatalf("human output:\n%s", stdout.String())
	}
	got, err := os.ReadFile(bad)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "hello") || strings.Contains(string(got), "nope") {
		t.Fatalf("file:\n%s", got)
	}
}

func TestCLIUsageAndMissingFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Main([]string{"--version"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), Version) {
		t.Fatalf("version code %d out %q", code, stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Main([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("help code %d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Main([]string{"--json", "missing.md"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing code %d", code)
	}
	var rep Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("json %s: %v", stdout.String(), err)
	}
	if rep.OK || rep.Error == "" {
		t.Fatalf("%+v", rep)
	}
}

func TestCLIDefaultReadmeAndDir(t *testing.T) {
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("```console\n$ pwd\n{{path}}\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Main([]string{"-C", work, "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	var rep Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.OK || !strings.HasPrefix(rep.Results[0].Actual, work) {
		t.Fatalf("pwd %q want prefix %s", rep.Results[0].Actual, work)
	}
}
