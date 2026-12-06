package docrun

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Block is one fenced code block extracted from Markdown.
type Block struct {
	Lang          string
	Attr          Attrs
	AttrErr       error
	Body          string
	StartLine     int // 1-based line of the opening fence
	BodyStartLine int // 1-based line of the first body line
	BodyStart     int // byte offset of the body
	BodyEnd       int // byte offset of the closing fence (end of body)
}

// Attrs are the docrun options carried on a fence info string.
type Attrs struct {
	Timeout    time.Duration
	TimeoutSet bool
	Dir        string
	DirSet     bool
	Fuzzy      bool
	Skip       bool
	Run        bool
	Network    bool
	Stream     string
	Exit       int
	ExitSet    bool
}

// ParseBlocks returns every fenced code block in src.
// Unclosed fences are ignored so a stray ``` cannot swallow the rest of the file.
func ParseBlocks(src string) []Block {
	type line struct {
		num   int
		start int
		end   int
		text  string
	}
	var lines []line
	offset := 0
	num := 1
	rest := src
	for rest != "" {
		i := strings.IndexByte(rest, '\n')
		var text string
		var end int
		if i < 0 {
			text = rest
			end = offset + len(rest)
			rest = ""
		} else {
			text = rest[:i]
			end = offset + i + 1
			rest = rest[i+1:]
		}
		if strings.HasSuffix(text, "\r") {
			text = strings.TrimSuffix(text, "\r")
		}
		lines = append(lines, line{num: num, start: offset, end: end, text: text})
		offset = end
		num++
		if i < 0 {
			break
		}
	}

	var blocks []Block
	for i := 0; i < len(lines); i++ {
		ok, marker, count, info := fenceOpen(lines[i].text)
		if !ok {
			continue
		}
		closeIdx := -1
		for j := i + 1; j < len(lines); j++ {
			if fenceClose(lines[j].text, marker, count) {
				closeIdx = j
				break
			}
		}
		if closeIdx < 0 {
			continue
		}
		bodyStart := lines[i].end
		bodyEnd := lines[closeIdx].start
		body := ""
		if bodyEnd >= bodyStart && bodyEnd <= len(src) {
			body = src[bodyStart:bodyEnd]
		}
		lang, attr, attrErr := parseInfo(info)
		blocks = append(blocks, Block{
			Lang:          lang,
			Attr:          attr,
			AttrErr:       attrErr,
			Body:          body,
			StartLine:     lines[i].num,
			BodyStartLine: lines[i].num + 1,
			BodyStart:     bodyStart,
			BodyEnd:       bodyEnd,
		})
		i = closeIdx
	}
	return blocks
}

func fenceOpen(text string) (ok bool, marker byte, count int, info string) {
	spaces := 0
	for spaces < len(text) && text[spaces] == ' ' {
		spaces++
	}
	if spaces > 3 || spaces >= len(text) {
		return false, 0, 0, ""
	}
	rest := text[spaces:]
	marker = rest[0]
	if marker != '`' && marker != '~' {
		return false, 0, 0, ""
	}
	n := 0
	for n < len(rest) && rest[n] == marker {
		n++
	}
	if n < 3 {
		return false, 0, 0, ""
	}
	info = strings.TrimSpace(rest[n:])
	if marker == '`' && strings.ContainsRune(info, '`') {
		return false, 0, 0, ""
	}
	return true, marker, n, info
}

func fenceClose(text string, marker byte, count int) bool {
	spaces := 0
	for spaces < len(text) && text[spaces] == ' ' {
		spaces++
	}
	if spaces > 3 || spaces >= len(text) {
		return false
	}
	rest := text[spaces:]
	n := 0
	for n < len(rest) && rest[n] == marker {
		n++
	}
	if n < count {
		return false
	}
	return strings.TrimSpace(rest[n:]) == ""
}

func isShellLang(lang string) bool {
	switch lang {
	case "sh", "bash", "console":
		return true
	default:
		return false
	}
}

func parseInfo(info string) (string, Attrs, error) {
	toks := strings.Fields(info)
	if len(toks) == 0 {
		return "", Attrs{}, nil
	}
	lang := strings.ToLower(toks[0])
	if !isShellLang(lang) {
		return lang, Attrs{}, nil
	}
	attr, err := parseAttrs(toks[1:])
	return lang, attr, err
}

func parseAttrs(toks []string) (Attrs, error) {
	var attr Attrs
	for _, t := range toks {
		switch t {
		case "fuzzy":
			attr.Fuzzy = true
		case "skip":
			attr.Skip = true
		case "run":
			attr.Run = true
		case "network":
			attr.Network = true
		default:
			key, val, ok := strings.Cut(t, "=")
			if !ok {
				return Attrs{}, fmt.Errorf("unknown attribute %q (allowed: fuzzy, skip, run, network, timeout=, dir=, cwd=, stream=, exit=)", t)
			}
			switch key {
			case "timeout":
				d, err := time.ParseDuration(val)
				if err != nil || d <= 0 {
					return Attrs{}, fmt.Errorf("invalid timeout %q", val)
				}
				attr.Timeout = d
				attr.TimeoutSet = true
			case "dir", "cwd":
				if val == "" {
					return Attrs{}, fmt.Errorf("empty %s", key)
				}
				attr.Dir = val
				attr.DirSet = true
			case "stream":
				switch val {
				case "stdout", "stderr", "combined":
					attr.Stream = val
				default:
					return Attrs{}, fmt.Errorf("invalid stream %q (want stdout, stderr, or combined)", val)
				}
			case "exit":
				n, err := strconv.Atoi(val)
				if err != nil || n < 0 || n > 255 {
					return Attrs{}, fmt.Errorf("invalid exit %q", val)
				}
				attr.Exit = n
				attr.ExitSet = true
			default:
				return Attrs{}, fmt.Errorf("unknown attribute %q (allowed: fuzzy, skip, run, network, timeout=, dir=, cwd=, stream=, exit=)", t)
			}
		}
	}
	return attr, nil
}
