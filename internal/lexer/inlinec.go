package lexer

import "github.com/AurielSolaris/runescript/internal/diagnostics"

func (l *lexer) cBody() {
	open := l.pos()
	l.advance()
	start := l.pos()
	depth := 1
	for l.off < len(l.src) {
		at := l.pos()
		ch := l.cNext()
		switch ch {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				// cNext can skip a splice before this closing brace.
				l.emit(CBody, string(l.src[start.Offset:l.off-1]), start)
				return
			}
		case '"', '\'':
			for l.off < len(l.src) {
				c := l.cNext()
				if c == ch {
					break
				}
				if c == '\n' || c == 0 {
					l.errorf(diagnostics.LexInlineC, at, "unterminated inline C literal")
					return
				}
				if c == '\\' {
					l.cNext()
				}
			}
		case '/':
			l.cSplices()
			switch l.peek(0) {
			case '/':
				for l.off < len(l.src) && l.cNext() != '\n' {
				}
			case '*':
				l.advance()
				for prev := byte(0); l.off < len(l.src); {
					c := l.cNext()
					if prev == '*' && c == '/' {
						break
					}
					prev = c
				}
			}
		}
	}
	l.errorf(diagnostics.LexInlineC, open, "unterminated inline C body")
}

func (l *lexer) cNext() byte {
	l.cSplices()
	ch := l.peek(0)
	if l.off < len(l.src) {
		l.advance()
	}
	return ch
}

// C removes escaped newlines before identifying comments and literals.
func (l *lexer) cSplices() {
	for l.peek(0) == '\\' {
		switch {
		case l.peek(1) == '\n':
			l.advance()
		case l.peek(1) == '\r' && l.peek(2) == '\n':
			l.advance()
			l.advance()
		default:
			return
		}
		l.advance()
	}
}
