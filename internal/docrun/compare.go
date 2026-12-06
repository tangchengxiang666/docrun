package docrun

import (
	"path/filepath"
	"regexp"
	"strings"
)

// timestampRE matches ISO-8601 / RFC3339 timestamps and bare calendar dates.
// Longer forms are preferred by being listed first inside the alternation
// only when we replace; the pattern itself is leftmost-longest because the
// time portion is optional at the end, so a datetime is consumed as a whole.
var timestampRE = regexp.MustCompile(`\d{4}-\d{2}-\d{2}(?:[T ][0-2]\d:[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-][0-2]\d:?[0-5]\d)?)?`)

const (
	timestampPattern = `\d{4}-\d{2}-\d{2}(?:[T ][0-2]\d:[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-][0-2]\d:?[0-5]\d)?)?`
	// A path token: a relative or absolute path, `.`, `..`, or a Windows path.
	pathPattern = `(?:[A-Za-z]:[\\/])?(?:[^\s]*[/\\][^\s]*|\.{1,2})`
)

// OutputsMatch reports whether actual output satisfies expected.
// A single trailing newline is ignored on both sides.
// Placeholders {{timestamp}} and {{path}} are always wildcards.
// When fuzzy is set, timestamps and the working directory are normalized
// on both sides before the comparison.
func OutputsMatch(expected, actual string, fuzzy bool, cwd string) bool {
	e := canon(expected)
	a := canon(actual)
	if fuzzy {
		e = applyFuzzy(e, cwd)
		a = applyFuzzy(a, cwd)
	}
	eLines := splitOut(e)
	aLines := splitOut(a)
	if len(eLines) != len(aLines) {
		return false
	}
	for i := range eLines {
		if !lineMatch(eLines[i], aLines[i]) {
			return false
		}
	}
	return true
}

// NormalizeUpdated rewrites actual output the way --update --fuzzy stores it:
// timestamps become {{timestamp}} and the working directory becomes `.`.
func NormalizeUpdated(actual string, fuzzy bool, cwd string) string {
	actual = canon(actual)
	if fuzzy {
		actual = applyFuzzy(actual, cwd)
	}
	return actual
}

func canon(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSuffix(s, "\n")
}

func splitOut(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func applyFuzzy(s, cwd string) string {
	s = timestampRE.ReplaceAllString(s, "{{timestamp}}")
	return replaceCWD(s, cwd)
}

func replaceCWD(s, cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" || cwd == "/" || cwd == "." {
		return s
	}
	cwd = filepath.Clean(cwd)
	if cwd == "" || cwd == "/" || cwd == "." {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(s, cwd)
		if i < 0 {
			b.WriteString(s)
			break
		}
		end := i + len(cwd)
		if end < len(s) {
			next := s[end]
			// Avoid eating a longer path that merely shares this prefix
			// (/tmp/doc vs /tmp/docrun). `/` continues the same path and is
			// replaced so the suffix stays (`/tmp/doc/file` -> `./file`).
			if next != '/' && next != ' ' && next != '\t' && next != '\n' && next != '"' && next != '\'' && next != ':' {
				b.WriteString(s[:end])
				s = s[end:]
				continue
			}
		}
		b.WriteString(s[:i])
		b.WriteByte('.')
		s = s[end:]
	}
	return b.String()
}

func lineMatch(expected, actual string) bool {
	if !strings.Contains(expected, "{{timestamp}}") && !strings.Contains(expected, "{{path}}") {
		return expected == actual
	}
	var b strings.Builder
	b.WriteByte('^')
	rest := expected
	for rest != "" {
		ti := strings.Index(rest, "{{timestamp}}")
		pi := strings.Index(rest, "{{path}}")
		next := -1
		kind := ""
		switch {
		case ti >= 0 && (pi < 0 || ti <= pi):
			next = ti
			kind = "timestamp"
		case pi >= 0:
			next = pi
			kind = "path"
		}
		if next < 0 {
			b.WriteString(regexp.QuoteMeta(rest))
			break
		}
		b.WriteString(regexp.QuoteMeta(rest[:next]))
		if kind == "timestamp" {
			// Also accept the token fuzzy mode already wrote in place of a timestamp.
			b.WriteString(`(?:` + timestampPattern + `|` + regexp.QuoteMeta("{{timestamp}}") + `)`)
			rest = rest[next+len("{{timestamp}}"):]
		} else {
			b.WriteString(pathPattern)
			rest = rest[next+len("{{path}}"):]
		}
	}
	b.WriteByte('$')
	re, err := regexp.Compile(b.String())
	if err != nil {
		return false
	}
	return re.MatchString(actual)
}
