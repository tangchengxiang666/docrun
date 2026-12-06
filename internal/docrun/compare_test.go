package docrun

import "testing"

func TestOutputsMatchExact(t *testing.T) {
	if !OutputsMatch("hello", "hello\n", false, "") {
		t.Fatal("trailing newline should not matter")
	}
	if OutputsMatch("hello", "world\n", false, "") {
		t.Fatal("different text matched")
	}
	if !OutputsMatch("a\n\nb", "a\n\nb\n", false, "") {
		t.Fatal("blank line should be preserved")
	}
}

func TestOutputsMatchPlaceholders(t *testing.T) {
	if !OutputsMatch("{{timestamp}}", "2026-12-06T02:03:04Z\n", false, "") {
		t.Fatal("timestamp placeholder")
	}
	if !OutputsMatch("now {{timestamp}} ok", "now 2026-12-06 02:03:04 ok", false, "") {
		t.Fatal("timestamp inside a line")
	}
	if OutputsMatch("{{timestamp}}", "not-a-time", false, "") {
		t.Fatal("placeholder matched plain text")
	}
	if !OutputsMatch("{{path}}", "/tmp/docrun/file\n", false, "") {
		t.Fatal("path placeholder")
	}
	if !OutputsMatch("wrote {{path}}/out", "wrote ./out", false, "") {
		t.Fatal("path placeholder with suffix")
	}
}

func TestOutputsMatchFuzzy(t *testing.T) {
	cwd := "/tmp/docrun-work"
	if !OutputsMatch("2020-01-02T03:04:05Z", "2026-12-06T02:03:04Z", true, cwd) {
		t.Fatal("fuzzy timestamps should match")
	}
	if OutputsMatch("2020-01-02T03:04:05Z", "2026-12-06T02:03:04Z", false, cwd) {
		t.Fatal("timestamps should not match without fuzzy")
	}
	if !OutputsMatch(".", cwd, true, cwd) {
		t.Fatal("fuzzy cwd itself")
	}
	if !OutputsMatch("./file", cwd+"/file", true, cwd) {
		t.Fatal("fuzzy cwd prefix")
	}
	// A longer directory that only shares the prefix must not be rewritten.
	if OutputsMatch(".", cwd+"extra/file", true, cwd) {
		t.Fatal("fuzzy cwd ate a longer path")
	}
	got := NormalizeUpdated(cwd+"/file 2026-12-06T00:00:00Z\n", true, cwd)
	if got != "./file {{timestamp}}" {
		t.Fatalf("normalize: %q", got)
	}
}
