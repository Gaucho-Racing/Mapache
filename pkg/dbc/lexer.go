package dbc

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokNumber
	tokString
	tokPunct
)

type token struct {
	kind      tokenKind
	text      string
	line, col int
	lineStart bool
}

func (t token) String() string {
	if t.kind == tokEOF {
		return "end of file"
	}
	return fmt.Sprintf("%q", t.text)
}

// cp1252 maps the bytes 0x80-0x9F that Windows-1252 assigns differently from
// Latin-1. Zero entries are undefined there and fall back to U+FFFD.
var cp1252 = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// decodeText returns src as UTF-8. DBC files are ASCII by spec but CANdb++
// writes Windows-1252, so anything that is not valid UTF-8 is read as that.
func decodeText(src []byte) string {
	src = trimBOM(src)
	if utf8.Valid(src) {
		return string(src)
	}
	var b strings.Builder
	b.Grow(len(src))
	for _, c := range src {
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case c < 0xA0:
			if r := cp1252[c-0x80]; r != 0 {
				b.WriteRune(r)
			} else {
				b.WriteRune(utf8.RuneError)
			}
		default:
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

func trimBOM(src []byte) []byte {
	if len(src) >= 3 && src[0] == 0xEF && src[1] == 0xBB && src[2] == 0xBF {
		return src[3:]
	}
	return src
}

func lex(text string) ([]token, error) {
	var tokens []token
	line, col := 1, 1
	lineStart := true
	i := 0
	advance := func(n int) {
		for range n {
			if text[i] == '\n' {
				line++
				col = 1
				lineStart = true
			} else {
				col++
			}
			i++
		}
	}
	for i < len(text) {
		c := text[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v':
			advance(1)
			continue
		case c == '/' && i+1 < len(text) && text[i+1] == '/':
			for i < len(text) && text[i] != '\n' {
				advance(1)
			}
			continue
		}

		start := token{line: line, col: col, lineStart: lineStart}
		lineStart = false
		switch {
		case c == '"':
			var b strings.Builder
			advance(1)
			closed := false
			for i < len(text) {
				ch := text[i]
				if ch == '\\' && i+1 < len(text) && (text[i+1] == '"' || text[i+1] == '\\') {
					b.WriteByte(text[i+1])
					advance(2)
					continue
				}
				if ch == '"' {
					advance(1)
					closed = true
					break
				}
				b.WriteByte(ch)
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{Line: start.line, Column: start.col, Message: "unterminated string"}
			}
			start.kind, start.text = tokString, b.String()
		case isDigit(c) || (c == '.' && i+1 < len(text) && isDigit(text[i+1])):
			j := i
			for j < len(text) && isDigit(text[j]) {
				j++
			}
			if j < len(text) && text[j] == '.' {
				j++
				for j < len(text) && isDigit(text[j]) {
					j++
				}
			}
			if j < len(text) && (text[j] == 'e' || text[j] == 'E') {
				k := j + 1
				if k < len(text) && (text[k] == '+' || text[k] == '-') {
					k++
				}
				if k < len(text) && isDigit(text[k]) {
					for k < len(text) && isDigit(text[k]) {
						k++
					}
					j = k
				}
			}
			start.kind, start.text = tokNumber, text[i:j]
			// Names such as 2017_5 or 64_BIT_LE break the C identifier rule,
			// but generated files use them and cantools reads them as names.
			if j < len(text) && isIdentPart(text[j]) && !strings.ContainsRune(text[i:j], '.') {
				for j < len(text) && isIdentPart(text[j]) {
					j++
				}
				start.kind, start.text = tokIdent, text[i:j]
			}
			advance(j - i)
		case isIdentStart(c):
			j := i
			for j < len(text) && isIdentPart(text[j]) {
				j++
			}
			start.kind, start.text = tokIdent, text[i:j]
			advance(j - i)
		case strings.IndexByte(":;|@()[],+-", c) >= 0:
			start.kind, start.text = tokPunct, string(c)
			advance(1)
		default:
			r, _ := utf8.DecodeRuneInString(text[i:])
			return nil, &SyntaxError{Line: line, Column: col, Message: fmt.Sprintf("unexpected character %q", r)}
		}
		tokens = append(tokens, start)
	}
	tokens = append(tokens, token{kind: tokEOF, line: line, col: col, lineStart: true})
	return tokens, nil
}

func isDigit(c byte) bool      { return c >= '0' && c <= '9' }
func isIdentStart(c byte) bool { return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isIdentPart(c byte) bool  { return isIdentStart(c) || isDigit(c) }
