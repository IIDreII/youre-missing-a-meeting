package about

import (
	"os"
	"strings"
	"testing"
)

func TestLicenseMatchesRepositoryCopy(t *testing.T) {
	root, err := os.ReadFile("../../../LICENSE")
	if err != nil {
		t.Fatalf("read root LICENSE: %v", err)
	}
	if string(root) != License {
		t.Error("internal/about/LICENSE.txt differs from LICENSE at the repository root")
	}
}

func TestCopyright(t *testing.T) {
	if !strings.HasPrefix(Copyright(), "Copyright (c) ") {
		t.Errorf("Copyright() = %q", Copyright())
	}
	saved := License
	License = "no line here"
	defer func() { License = saved }()
	if Copyright() != "" {
		t.Error("missing copyright line should give empty string")
	}
}

func TestAuthorshipSaysHumanSoftwareWrittenByAI(t *testing.T) {
	all := AuthorshipTitle + " " + strings.Join(Authorship, " ")
	for _, want := range []string{"Human software", "written by AI", "career professional software developer", "Claude"} {
		if !strings.Contains(all, want) {
			t.Errorf("authorship text is missing %q", want)
		}
	}
}
