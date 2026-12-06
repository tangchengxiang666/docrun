package docrun

import (
	"fmt"
	"strings"
)

// simpleCmd is one command the safety checker can see, including commands
// nested in $(...), backticks, and process substitutions.
type simpleCmd struct {
	Argv   []string
	Redirs []string
}

type pendingHD struct {
	delim     string
	quoted    bool
	stripTabs bool
}

type redirOp struct {
	target  string
	heredoc *pendingHD
	nested  []simpleCmd
}

// parseSimpleCommands splits a shell command into the simple commands a
// heuristic checker can inspect. It fails closed: unsupported or unterminated
// syntax returns an error, and the caller must not execute the command.
func parseSimpleCommands(src string) ([]simpleCmd, error) {
	p := &cmdParser{s: src}
	cmds, err := p.parseList()
	if err != nil {
		return nil, err
	}
	p.skipSeparators()
	if !p.eof() {
		return nil, fmt.Errorf("unparsed shell syntax near %q", p.snippet())
	}
	return cmds, nil
}

type cmdParser struct {
	s string
	i int
}

func (p *cmdParser) eof() bool { return p.i >= len(p.s) }

func (p *cmdParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.s[p.i]
}

func (p *cmdParser) peekN(n int) byte {
	if p.i+n >= len(p.s) {
		return 0
	}
	return p.s[p.i+n]
}

func (p *cmdParser) hasPrefix(prefix string) bool {
	return strings.HasPrefix(p.s[p.i:], prefix)
}

func (p *cmdParser) snippet() string {
	end := p.i + 24
	if end > len(p.s) {
		end = len(p.s)
	}
	return p.s[p.i:end]
}

func (p *cmdParser) parseList() ([]simpleCmd, error) {
	var cmds []simpleCmd
	for {
		p.skipSeparators()
		if p.eof() || p.peek() == ')' {
			return cmds, nil
		}
		cmd, nested, hds, err := p.parseCommand()
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, nested...)
		if len(cmd.Argv) > 0 || len(cmd.Redirs) > 0 {
			cmds = append(cmds, cmd)
		}
		if len(hds) > 0 {
			extra, err := p.finishHeredocs(hds)
			if err != nil {
				return nil, err
			}
			cmds = append(cmds, extra...)
		}
	}
}

func (p *cmdParser) parseCommand() (simpleCmd, []simpleCmd, []pendingHD, error) {
	var cmd simpleCmd
	var nested []simpleCmd
	var hds []pendingHD
	for !p.eof() {
		p.skipHorizWS()
		if p.eof() {
			break
		}
		c := p.peek()
		if c == '\n' || c == ';' || c == '|' || c == '&' || c == ')' {
			break
		}
		if c == '#' {
			p.skipComment()
			break
		}
		if p.atHeredoc() || p.atRedirect() || p.atHereString() {
			op, err := p.readRedirect()
			if err != nil {
				return cmd, nil, nil, err
			}
			nested = append(nested, op.nested...)
			if op.heredoc != nil {
				hds = append(hds, *op.heredoc)
			} else if op.target != "" {
				cmd.Redirs = append(cmd.Redirs, op.target)
			}
			continue
		}
		word, inner, err := p.readWord()
		if err != nil {
			return cmd, nil, nil, err
		}
		nested = append(nested, inner...)
		cmd.Argv = append(cmd.Argv, word)
	}
	return cmd, nested, hds, nil
}

func (p *cmdParser) finishHeredocs(hds []pendingHD) ([]simpleCmd, error) {
	p.skipHorizWS()
	if p.hasPrefix("&&") || p.hasPrefix("||") || p.hasPrefix("|&") || (!p.eof() && (p.peek() == '|' || p.peek() == '&' || p.peek() == ';')) {
		return nil, fmt.Errorf("heredoc in a compound command cannot be analyzed safely")
	}
	if !p.eof() && p.peek() == '\n' {
		p.i++
	} else if !p.eof() && p.peek() != ')' {
		return nil, fmt.Errorf("heredoc must be followed by a newline")
	}
	var nested []simpleCmd
	for _, hd := range hds {
		for {
			if p.eof() {
				return nil, fmt.Errorf("unterminated heredoc %q", hd.delim)
			}
			start := p.i
			for !p.eof() && p.peek() != '\n' {
				p.i++
			}
			line := p.s[start:p.i]
			if !p.eof() && p.peek() == '\n' {
				p.i++
			}
			check := line
			if hd.stripTabs {
				check = strings.TrimLeft(check, "\t")
			}
			if check == hd.delim {
				break
			}
			if !hd.quoted {
				found, err := substitutionsInData(line)
				if err != nil {
					return nil, err
				}
				nested = append(nested, found...)
			}
		}
	}
	return nested, nil
}

func (p *cmdParser) skipSeparators() {
	for !p.eof() {
		p.skipHorizWS()
		if p.eof() {
			return
		}
		if p.peek() == '#' {
			p.skipComment()
			continue
		}
		if p.hasPrefix("||") || p.hasPrefix("&&") || p.hasPrefix("|&") {
			p.i += 2
			continue
		}
		c := p.peek()
		if c == '|' || c == ';' || c == '&' || c == '\n' {
			p.i++
			continue
		}
		return
	}
}

func (p *cmdParser) skipHorizWS() {
	for !p.eof() {
		c := p.peek()
		if c == ' ' || c == '\t' || c == '\r' {
			p.i++
			continue
		}
		break
	}
}

func (p *cmdParser) skipComment() {
	for !p.eof() && p.peek() != '\n' {
		p.i++
	}
}

func (p *cmdParser) atHeredoc() bool {
	return p.hasPrefix("<<-") || (p.hasPrefix("<<") && !p.hasPrefix("<<<"))
}

func (p *cmdParser) atHereString() bool {
	return p.hasPrefix("<<<")
}

func (p *cmdParser) atRedirect() bool {
	i := p.i
	if i < len(p.s) && p.s[i] >= '0' && p.s[i] <= '9' {
		j := i
		for j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
			j++
		}
		if j < len(p.s) && (p.s[j] == '>' || p.s[j] == '<') {
			return true
		}
		return false
	}
	if p.hasPrefix(">>") || p.hasPrefix(">&") || p.hasPrefix("<&") {
		return true
	}
	if p.eof() {
		return false
	}
	if p.peek() == '>' {
		return true
	}
	if p.peek() == '<' && p.peekN(1) != '(' {
		return true
	}
	return false
}

func (p *cmdParser) readRedirect() (redirOp, error) {
	var op redirOp
	// Optional file descriptor.
	for !p.eof() && p.peek() >= '0' && p.peek() <= '9' {
		p.i++
	}
	switch {
	case p.hasPrefix(">>>"):
		return op, fmt.Errorf("unsupported redirect")
	case p.atHereString():
		p.i += 3
		p.skipHorizWS()
		_, nested, err := p.readWord()
		if err != nil {
			return op, err
		}
		op.nested = nested
		return op, nil
	case p.hasPrefix("<<-"):
		p.i += 3
		delim, quoted, nested, err := p.readDelim()
		if err != nil {
			return op, err
		}
		op.nested = nested
		op.heredoc = &pendingHD{delim: delim, quoted: quoted, stripTabs: true}
		return op, nil
	case p.hasPrefix("<<"):
		p.i += 2
		delim, quoted, nested, err := p.readDelim()
		if err != nil {
			return op, err
		}
		op.nested = nested
		op.heredoc = &pendingHD{delim: delim, quoted: quoted}
		return op, nil
	case p.hasPrefix(">>"), p.hasPrefix("<&"), p.hasPrefix(">&"):
		p.i += 2
	case !p.eof() && (p.peek() == '>' || p.peek() == '<'):
		p.i++
	default:
		return op, fmt.Errorf("bad redirect near %q", p.snippet())
	}
	p.skipHorizWS()
	if p.eof() {
		return op, fmt.Errorf("redirect missing target")
	}
	if p.peek() == '&' {
		p.i++
		for !p.eof() && p.peek() >= '0' && p.peek() <= '9' {
			p.i++
		}
		return op, nil
	}
	word, nested, err := p.readWord()
	if err != nil {
		return op, err
	}
	op.target = word
	op.nested = nested
	return op, nil
}

func (p *cmdParser) readDelim() (string, bool, []simpleCmd, error) {
	p.skipHorizWS()
	if p.eof() {
		return "", false, nil, fmt.Errorf("missing heredoc delimiter")
	}
	start := p.i
	word, nested, err := p.readWord()
	if err != nil {
		return "", false, nil, err
	}
	if word == "" {
		return "", false, nil, fmt.Errorf("missing heredoc delimiter")
	}
	raw := p.s[start:p.i]
	quoted := strings.ContainsAny(raw, `"'`) || strings.Contains(raw, `\`)
	return word, quoted, nested, nil
}

func (p *cmdParser) readWord() (string, []simpleCmd, error) {
	var b strings.Builder
	var nested []simpleCmd
	for !p.eof() {
		c := p.peek()
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ';' || c == '|' || c == '&' || c == ')' || c == '<' || c == '>' {
			break
		}
		if c == '\\' {
			p.i++
			if p.eof() {
				return "", nil, fmt.Errorf("trailing backslash")
			}
			if p.peek() == '\n' {
				p.i++
				continue
			}
			b.WriteByte(p.peek())
			p.i++
			continue
		}
		if c == '\'' {
			p.i++
			for !p.eof() && p.peek() != '\'' {
				b.WriteByte(p.peek())
				p.i++
			}
			if p.eof() {
				return "", nil, fmt.Errorf("unterminated single quote")
			}
			p.i++
			continue
		}
		if c == '"' {
			p.i++
			for !p.eof() && p.peek() != '"' {
				if p.peek() == '\\' {
					p.i++
					if p.eof() {
						return "", nil, fmt.Errorf("trailing backslash")
					}
					b.WriteByte(p.peek())
					p.i++
					continue
				}
				if p.peek() == '$' && p.peekN(1) == '(' {
					inner, err := p.readDollarParen()
					if err != nil {
						return "", nil, err
					}
					nested = append(nested, inner...)
					b.WriteString("$()")
					continue
				}
				if p.peek() == '`' {
					inner, err := p.readBacktick()
					if err != nil {
						return "", nil, err
					}
					nested = append(nested, inner...)
					b.WriteString("$()")
					continue
				}
				b.WriteByte(p.peek())
				p.i++
			}
			if p.eof() {
				return "", nil, fmt.Errorf("unterminated double quote")
			}
			p.i++
			continue
		}
		if c == '`' {
			inner, err := p.readBacktick()
			if err != nil {
				return "", nil, err
			}
			nested = append(nested, inner...)
			b.WriteString("$()")
			continue
		}
		if c == '$' && p.peekN(1) == '(' {
			inner, err := p.readDollarParen()
			if err != nil {
				return "", nil, err
			}
			nested = append(nested, inner...)
			b.WriteString("$()")
			continue
		}
		if (c == '<' || c == '>') && p.peekN(1) == '(' {
			p.i += 2
			body, err := p.readUntilParen()
			if err != nil {
				return "", nil, err
			}
			inner := &cmdParser{s: body}
			found, err := inner.parseList()
			if err != nil {
				return "", nil, err
			}
			if !inner.eof() {
				return "", nil, fmt.Errorf("unparsed shell syntax in process substitution")
			}
			nested = append(nested, found...)
			b.WriteString("<>()")
			continue
		}
		b.WriteByte(c)
		p.i++
	}
	return b.String(), nested, nil
}

func (p *cmdParser) readDollarParen() ([]simpleCmd, error) {
	// Current position is '$'.
	p.i += 2
	if !p.eof() && p.peek() == '(' {
		if err := p.skipArithmetic(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	body, err := p.readUntilParen()
	if err != nil {
		return nil, err
	}
	inner := &cmdParser{s: body}
	cmds, err := inner.parseList()
	if err != nil {
		return nil, err
	}
	inner.skipSeparators()
	if !inner.eof() {
		return nil, fmt.Errorf("unparsed shell syntax in command substitution")
	}
	return cmds, nil
}

func (p *cmdParser) skipArithmetic() error {
	// Caller already consumed "$(", and the next byte is '('.
	p.i++
	depth := 2
	for depth > 0 {
		if p.eof() {
			return fmt.Errorf("unterminated arithmetic expansion")
		}
		switch p.peek() {
		case '\\':
			p.i++
			if !p.eof() {
				p.i++
			}
		case '\'', '"':
			q := p.peek()
			p.i++
			for !p.eof() && p.peek() != q {
				if p.peek() == '\\' && q == '"' {
					p.i++
				}
				if !p.eof() {
					p.i++
				}
			}
			if p.eof() {
				return fmt.Errorf("unterminated quote in arithmetic expansion")
			}
			p.i++
		case '(':
			depth++
			p.i++
		case ')':
			depth--
			p.i++
		default:
			p.i++
		}
	}
	return nil
}

func (p *cmdParser) readUntilParen() (string, error) {
	var b strings.Builder
	depth := 1
	for !p.eof() {
		c := p.peek()
		switch c {
		case '\\':
			b.WriteByte(c)
			p.i++
			if p.eof() {
				return "", fmt.Errorf("trailing backslash")
			}
			b.WriteByte(p.peek())
			p.i++
		case '\'':
			b.WriteByte(c)
			p.i++
			for !p.eof() && p.peek() != '\'' {
				b.WriteByte(p.peek())
				p.i++
			}
			if p.eof() {
				return "", fmt.Errorf("unterminated single quote")
			}
			b.WriteByte('\'')
			p.i++
		case '"':
			b.WriteByte(c)
			p.i++
			for !p.eof() && p.peek() != '"' {
				if p.peek() == '\\' {
					b.WriteByte('\\')
					p.i++
					if p.eof() {
						return "", fmt.Errorf("trailing backslash")
					}
					b.WriteByte(p.peek())
					p.i++
					continue
				}
				b.WriteByte(p.peek())
				p.i++
			}
			if p.eof() {
				return "", fmt.Errorf("unterminated double quote")
			}
			b.WriteByte('"')
			p.i++
		case '(':
			depth++
			b.WriteByte(c)
			p.i++
		case ')':
			depth--
			if depth == 0 {
				p.i++
				return b.String(), nil
			}
			b.WriteByte(c)
			p.i++
		default:
			b.WriteByte(c)
			p.i++
		}
	}
	return "", fmt.Errorf("unterminated command substitution")
}

func (p *cmdParser) readBacktick() ([]simpleCmd, error) {
	p.i++
	var b strings.Builder
	for !p.eof() && p.peek() != '`' {
		if p.peek() == '\\' {
			p.i++
			if p.eof() {
				return nil, fmt.Errorf("unterminated backtick")
			}
			b.WriteByte(p.peek())
			p.i++
			continue
		}
		b.WriteByte(p.peek())
		p.i++
	}
	if p.eof() {
		return nil, fmt.Errorf("unterminated backtick")
	}
	p.i++
	inner := &cmdParser{s: b.String()}
	cmds, err := inner.parseList()
	if err != nil {
		return nil, err
	}
	inner.skipSeparators()
	if !inner.eof() {
		return nil, fmt.Errorf("unparsed shell syntax in backtick")
	}
	return cmds, nil
}

// substitutionsInData finds $(...) and backticks in unquoted heredoc text,
// where quotes are literal and do not suppress expansion.
func substitutionsInData(s string) ([]simpleCmd, error) {
	p := &cmdParser{s: s}
	var cmds []simpleCmd
	for !p.eof() {
		if p.peek() == '\\' {
			p.i++
			if !p.eof() {
				p.i++
			}
			continue
		}
		if p.peek() == '`' {
			found, err := p.readBacktick()
			if err != nil {
				return nil, err
			}
			cmds = append(cmds, found...)
			continue
		}
		if p.peek() == '$' && p.peekN(1) == '(' {
			found, err := p.readDollarParen()
			if err != nil {
				return nil, err
			}
			cmds = append(cmds, found...)
			continue
		}
		p.i++
	}
	return cmds, nil
}
