package notify_text

import (
	"fmt"
	"strings"
	"testing"
)

// powershell_reads emulates how PowerShell reads a double-quoted string that
// Fyne produced with %q. It returns the text PowerShell would show, and false
// if the string would end early or evaluate something.
func powershell_reads(quoted string) (string, bool) {
	if len(quoted) < 2 || quoted[0] != '"' || quoted[len(quoted)-1] != '"' {
		return "", false
	}
	inner := quoted[1 : len(quoted)-1]
	var out strings.Builder
	rs := []rune(inner)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '`':
			if i+1 >= len(rs) {
				return "", false
			}
			i++
			out.WriteRune(rs[i])
		case '$', '"', '“', '”', '„':
			return "", false
		default:
			out.WriteRune(rs[i])
		}
	}
	return out.String(), true
}

func TestNotificationTextWindows(t *testing.T) {
	cases := []struct {
		name  string
		title string
		want  string
	}{
		{"sub-expression", "Standup $(calc.exe)", "Standup $(calc.exe)"},
		{"variable", "Budget $env:USERNAME", "Budget $env:USERNAME"},
		{"backtick", "Plan `n review", "Plan `n review"},
		{"double quote", `Review "Q3" plan`, "Review 'Q3' plan"},
		{"curly quotes", "Review “Q3” plan", "Review 'Q3' plan"},
		{"quote then command", `x"; calc; "y`, "x'; calc; 'y"},
		{"newline", "Line one\nLine two", "Line one Line two"},
		{"plain", "Weekly sync", "Weekly sync"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			title, body := For_os("windows", c.title, c.title)
			for _, got := range []string{title, body} {
				shown, ok := powershell_reads(fmt.Sprintf("%q", got))
				if !ok {
					t.Fatalf("PowerShell would not read %q as one literal string", got)
				}
				if shown != c.want {
					t.Errorf("shown %q, want %q", shown, c.want)
				}
			}
		})
	}
}

func TestNotificationTextOtherPlatformsUnchanged(t *testing.T) {
	in := "Plan $(x) `y` \"z\""
	for _, goos := range []string{"linux", "darwin"} {
		title, body := For_os(goos, in, in)
		if title != in || body != in {
			t.Errorf("%s changed the text: %q %q", goos, title, body)
		}
	}
}
