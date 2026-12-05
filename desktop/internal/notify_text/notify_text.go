package notify_text

import (
	"runtime"
	"strings"
	"unicode"
)

// Fyne's Windows SendNotification builds a PowerShell script with
// fmt.Sprintf("$title = %q"), then runs it through Invoke-Expression. Go's %q
// is not PowerShell quoting, so feed text (meeting titles) must be made safe
// before it reaches that call. See issue #184.
//
// Inside a PowerShell double-quoted string only three things are special:
//   - the backtick, which is the escape character
//   - the dollar sign, which starts a variable or a $( ) sub-expression
//   - a double quote, including the curly quotes U+201C, U+201D and U+201E,
//     which PowerShell treats as double quotes
//
// A backtick and a dollar sign can be escaped with a backtick and then show
// literally. A double quote cannot: Go turns it into \" and PowerShell ends
// the string at the quote, so it is replaced with an apostrophe.

// For_os returns the title and body to hand to SendNotification on
// the given operating system. Only Windows needs the text changed.
func For_os(goos, title, body string) (string, string) {
	if goos != "windows" {
		return title, body
	}
	return powershell_safe(title), powershell_safe(body)
}

func Current(title, body string) (string, string) {
	return For_os(runtime.GOOS, title, body)
}

// powershell_safe makes s safe to embed in a PowerShell double-quoted string
// written with Go's %q. Control characters and line breaks become spaces.
func powershell_safe(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '`':
			b.WriteString("``")
		case r == '$':
			b.WriteString("`$")
		case r == '"', r == '“', r == '”', r == '„':
			b.WriteByte('\'')
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r):
			// dropped
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
