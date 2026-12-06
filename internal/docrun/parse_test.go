package docrun

import (
	"strings"
	"testing"
	"time"
)

func TestParseBlocks(t *testing.T) {
	src := "# Title\n\n```console timeout=2s dir=examples fuzzy\n$ printf 'hi\\n'\nhi\n```\n\n~~~bash\necho ignored\n~~~\n"
	blocks := ParseBlocks(src)
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(blocks))
	}
	b := blocks[0]
	if b.Lang != "console" || !b.Attr.Fuzzy || !b.Attr.TimeoutSet || b.Attr.Timeout != 2*time.Second {
		t.Fatalf("attrs: %+v", b.Attr)
	}
	if b.Attr.Dir != "examples" || !b.Attr.DirSet {
		t.Fatalf("dir: %+v", b.Attr)
	}
	if b.StartLine != 3 || b.BodyStartLine != 4 {
		t.Fatalf("lines start=%d body=%d", b.StartLine, b.BodyStartLine)
	}
	if got := src[b.BodyStart:b.BodyEnd]; got != "$ printf 'hi\\n'\nhi\n" {
		t.Fatalf("body %q", got)
	}
	if blocks[1].Lang != "bash" {
		t.Fatalf("second lang %q", blocks[1].Lang)
	}
}

func TestParseBlocksIgnoresUnclosedAndNested(t *testing.T) {
	src := "````md\n```console\n$ echo hi\nhi\n```\n````\n\n```console\nno closing fence\n"
	blocks := ParseBlocks(src)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	if blocks[0].Lang != "md" {
		t.Fatalf("lang %q", blocks[0].Lang)
	}
}

func TestParseAttrsRejectsUnknown(t *testing.T) {
	src := "```bash frob=1\n$ true\n```\n"
	blocks := ParseBlocks(src)
	if len(blocks) != 1 || blocks[0].AttrErr == nil {
		t.Fatalf("expected attr error, got %+v", blocks)
	}
	src = "```console stream=nope\n$ true\n```\n"
	blocks = ParseBlocks(src)
	if blocks[0].AttrErr == nil || !strings.Contains(blocks[0].AttrErr.Error(), "stream") {
		t.Fatalf("stream error: %v", blocks[0].AttrErr)
	}
}

func TestParseSessionPrompts(t *testing.T) {
	body := "# setup\n\n$ echo one \\\n> two\none two\n$ false\n[exit 1]\n"
	s, ok := ParseSession(body, 10)
	if !ok {
		t.Fatal("expected a session")
	}
	if len(s.Leading) != 2 || len(s.Commands) != 2 {
		t.Fatalf("leading %d commands %d", len(s.Leading), len(s.Commands))
	}
	if s.Commands[0].Line != 12 || s.Commands[0].Script != "echo one \\\ntwo" || s.Commands[0].Expected != "one two" {
		t.Fatalf("cmd0: %+v", s.Commands[0])
	}
	if !s.Commands[1].ExitSet || s.Commands[1].Exit != 1 || s.Commands[1].Expected != "" {
		t.Fatalf("cmd1: %+v", s.Commands[1])
	}
	again := RenderSession(s, nil, nil)
	if again != body {
		t.Fatalf("round trip\n got: %q\nwant: %q", again, body)
	}
}

func TestParseSessionSkipsNotes(t *testing.T) {
	body := "$ printf 'hello\\n'\nhello\n# next\n$ printf 'bye\\n'\nbye\n"
	s, ok := ParseSession(body, 1)
	if !ok || len(s.Commands) != 2 {
		t.Fatalf("session %+v ok=%v", s, ok)
	}
	if s.Commands[0].Expected != "hello" || len(s.Commands[0].Notes) != 1 || s.Commands[0].Notes[0] != "# next" {
		t.Fatalf("cmd0 %+v", s.Commands[0])
	}
	again := RenderSession(s, nil, nil)
	if again != body+"\n" && again != body {
		t.Fatalf("round trip\n got: %q\nwant: %q", again, body)
	}
}

func TestParseSessionRejectsProse(t *testing.T) {
	if _, ok := ParseSession("echo hello\n", 1); ok {
		t.Fatal("bare script should not be a session")
	}
}
