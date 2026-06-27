package burn2kicad

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

// SExpr is a loss-tolerant KiCad s-expression tree. The converter preserves
// unknown KiCad fields by editing only the small nodes it understands.
type SExpr struct {
	Atom     string
	IsString bool
	List     []*SExpr
	Line     int
	Column   int
}

// Atom creates an unquoted s-expression atom.
func Atom(value string) *SExpr {
	return &SExpr{Atom: value}
}

// StringAtom creates a quoted s-expression atom.
func StringAtom(value string) *SExpr {
	return &SExpr{Atom: value, IsString: true}
}

// List creates an s-expression list.
func List(items ...*SExpr) *SExpr {
	return &SExpr{List: items}
}

// ParseSExpr parses the KiCad-style s-expression subset burn2kicad needs.
func ParseSExpr(data []byte) (*SExpr, error) {
	p := sexprParser{data: data, line: 1, col: 1}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if !p.eof() {
		return nil, p.errf("unexpected trailing input")
	}
	return expr, nil
}

type sexprParser struct {
	data []byte
	pos  int
	line int
	col  int
}

func (p *sexprParser) parseExpr() (*SExpr, error) {
	p.skipSpace()
	if p.eof() {
		return nil, p.errf("expected expression")
	}
	switch p.peek() {
	case '(':
		return p.parseList()
	case '"':
		return p.parseString()
	default:
		return p.parseAtom()
	}
}

func (p *sexprParser) parseList() (*SExpr, error) {
	line, col := p.line, p.col
	p.advance()
	var items []*SExpr
	for {
		p.skipSpace()
		if p.eof() {
			return nil, p.errf("unterminated list")
		}
		if p.peek() == ')' {
			p.advance()
			return &SExpr{List: items, Line: line, Column: col}, nil
		}
		item, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
}

func (p *sexprParser) parseString() (*SExpr, error) {
	line, col := p.line, p.col
	p.advance()
	var b strings.Builder
	for !p.eof() {
		ch := p.advance()
		switch ch {
		case '"':
			return &SExpr{Atom: b.String(), IsString: true, Line: line, Column: col}, nil
		case '\\':
			if p.eof() {
				return nil, p.errf("unterminated escape")
			}
			escaped := p.advance()
			switch escaped {
			case '"', '\\':
				b.WriteByte(escaped)
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(escaped)
			}
		default:
			b.WriteByte(ch)
		}
	}
	return nil, p.errf("unterminated string")
}

func (p *sexprParser) parseAtom() (*SExpr, error) {
	line, col := p.line, p.col
	start := p.pos
	for !p.eof() {
		ch := p.peek()
		if ch == '(' || ch == ')' || unicode.IsSpace(rune(ch)) {
			break
		}
		p.advance()
	}
	if p.pos == start {
		return nil, p.errf("expected atom")
	}
	return &SExpr{Atom: string(p.data[start:p.pos]), Line: line, Column: col}, nil
}

func (p *sexprParser) skipSpace() {
	for !p.eof() {
		ch := p.peek()
		if unicode.IsSpace(rune(ch)) {
			p.advance()
			continue
		}
		if ch == ';' {
			for !p.eof() && p.peek() != '\n' {
				p.advance()
			}
			continue
		}
		return
	}
}

func (p *sexprParser) eof() bool {
	return p.pos >= len(p.data)
}

func (p *sexprParser) peek() byte {
	return p.data[p.pos]
}

func (p *sexprParser) advance() byte {
	ch := p.data[p.pos]
	p.pos++
	if ch == '\n' {
		p.line++
		p.col = 1
	} else {
		p.col++
	}
	return ch
}

func (p *sexprParser) errf(format string, args ...any) error {
	return fmt.Errorf("s-expression line %d col %d: %s", p.line, p.col, fmt.Sprintf(format, args...))
}

// FormatSExpr writes stable formatting so regenerated library files are easy to
// diff even when the original vendor export used different whitespace.
func FormatSExpr(expr *SExpr) []byte {
	var b bytes.Buffer
	writeSExpr(&b, expr, 0)
	b.WriteByte('\n')
	return b.Bytes()
}

func writeSExpr(w io.Writer, expr *SExpr, depth int) {
	if len(expr.List) == 0 {
		writeAtom(w, expr)
		return
	}

	fmt.Fprint(w, "(")
	for i, item := range expr.List {
		if i == 0 {
			writeSExpr(w, item, depth+1)
			continue
		}
		if len(item.List) == 0 && i < 3 && shortAtom(item) {
			fmt.Fprint(w, " ")
			writeSExpr(w, item, depth+1)
			continue
		}
		fmt.Fprint(w, "\n", strings.Repeat("\t", depth+1))
		writeSExpr(w, item, depth+1)
	}
	fmt.Fprint(w, ")")
}

func shortAtom(expr *SExpr) bool {
	return len(expr.List) == 0 && len(expr.Atom) <= 48 && !strings.ContainsAny(expr.Atom, "\r\n\t")
}

func writeAtom(w io.Writer, expr *SExpr) {
	if expr.IsString {
		fmt.Fprint(w, strconv.Quote(expr.Atom))
		return
	}
	fmt.Fprint(w, expr.Atom)
}

// Head returns the first atom in a list, or an empty string for atoms/nil.
func (e *SExpr) Head() string {
	if e == nil || len(e.List) == 0 {
		return ""
	}
	return e.List[0].Atom
}

// Child returns the first direct child list with the requested head.
func (e *SExpr) Child(head string) *SExpr {
	for _, child := range e.List {
		if child.Head() == head {
			return child
		}
	}
	return nil
}

// Children returns all direct child lists with the requested head.
func (e *SExpr) Children(head string) []*SExpr {
	var out []*SExpr
	for _, child := range e.List {
		if child.Head() == head {
			out = append(out, child)
		}
	}
	return out
}

// Clone deep-copies an expression before mutation so parsed vendor symbols and
// footprints can be reused safely during rendering.
func (e *SExpr) Clone() *SExpr {
	if e == nil {
		return nil
	}
	cp := &SExpr{Atom: e.Atom, IsString: e.IsString, Line: e.Line, Column: e.Column}
	if len(e.List) > 0 {
		cp.List = make([]*SExpr, len(e.List))
		for i, child := range e.List {
			cp.List[i] = child.Clone()
		}
	}
	return cp
}

func atomValue(expr *SExpr) (string, bool) {
	if expr == nil || len(expr.List) > 0 {
		return "", false
	}
	return expr.Atom, true
}
