package docrun

import "testing"

func TestParseSimpleCommands(t *testing.T) {
	cmds, err := parseSimpleCommands("echo 'a b' | grep a && printf ok")
	if err != nil {
		t.Fatal(err)
	}
	got := binsOf(cmds)
	want := []string{"echo", "grep", "printf"}
	if stringsJoin(got) != stringsJoin(want) {
		t.Fatalf("got %v", got)
	}
	if len(cmds[0].Argv) < 2 || cmds[0].Argv[1] != "a b" {
		t.Fatalf("quoted arg: %+v", cmds[0].Argv)
	}
}

func TestParseSubstitutionAndRedirect(t *testing.T) {
	cmds, err := parseSimpleCommands("echo $(date +%s) >/tmp/out")
	if err != nil {
		t.Fatal(err)
	}
	if stringsJoin(binsOf(cmds)) != "date echo" && stringsJoin(binsOf(cmds)) != "echo date" {
		// Nested command is recorded before the outer command.
		if len(cmds) != 2 {
			t.Fatalf("cmds %+v", cmds)
		}
	}
	foundDate, foundEcho, foundRedir := false, false, false
	for _, c := range cmds {
		bin, _ := commandBin(c.Argv)
		if bin == "date" {
			foundDate = true
		}
		if bin == "echo" {
			foundEcho = true
		}
		for _, r := range c.Redirs {
			if r == "/tmp/out" {
				foundRedir = true
			}
		}
	}
	if !foundDate || !foundEcho || !foundRedir {
		t.Fatalf("date=%v echo=%v redir=%v cmds=%+v", foundDate, foundEcho, foundRedir, cmds)
	}
}

func binsOf(cmds []simpleCmd) []string {
	var out []string
	for _, c := range cmds {
		bin, _ := commandBin(c.Argv)
		out = append(out, bin)
	}
	return out
}

func stringsJoin(parts []string) string {
	return joinWS(parts)
}

func joinWS(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " "
		}
		out += p
	}
	return out
}
