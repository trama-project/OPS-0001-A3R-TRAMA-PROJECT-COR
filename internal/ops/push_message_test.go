package ops_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

// commitMessage reads the exact commit message (including its final newline)
// from a local repository or bare remote.
func commitMessage(t *testing.T, r gitx.Runner, dir, ref string) string {
	t.Helper()
	res, err := r.Run(context.Background(), dir, gitx.Opts{}, "cat-file", "commit", ref)
	if err != nil {
		t.Fatalf("git cat-file commit %s in %s: %v\n%s", ref, dir, err, res.Stderr)
	}
	_, message, ok := strings.Cut(res.Stdout, "\n\n")
	if !ok {
		t.Fatalf("commit object without message separator:\n%s", res.Stdout)
	}
	return message
}

func TestPushLoomMessageLineEndingsAndCommitBody(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		message      string
		wantSubject  string
		wantBody     string
		cleanupStrip bool
	}{
		{
			name:        "LF with accents quotes and hash line",
			message:     "título: acentos áéíóú\n\ncuerpo con \"comillas\" y # almohadilla\nfin",
			wantSubject: "título: acentos áéíóú\n\ncuerpo con \"comillas\" y # almohadilla\nfin",
			wantBody:    "título: acentos áéíóú\n\ncuerpo con \"comillas\" y # almohadilla\nfin\n\nTrama-Generated: true\n",
		},
		{
			name:        "CRLF and lone CR with leading and trailing blanks",
			message:     "\r\nTítulo con acentos\r\n\r\nCuerpo con \"comillas\"\r\r# línea con almohadilla  \r\nFin\t\r\n\r\n",
			wantSubject: "Título con acentos\n\nCuerpo con \"comillas\"\n\n# línea con almohadilla  \nFin\t",
			wantBody:    "Título con acentos\n\nCuerpo con \"comillas\"\n\n# línea con almohadilla\nFin\n\nTrama-Generated: true\n",
		},
		{
			name:         "hash lines survive commit.cleanup strip",
			message:      "# título que parece comentario\n\ncuerpo\n# otra línea\n\n\nfinal",
			wantSubject:  "# título que parece comentario\n\ncuerpo\n# otra línea\n\n\nfinal",
			wantBody:     "# título que parece comentario\n\ncuerpo\n# otra línea\n\nfinal\n\nTrama-Generated: true\n",
			cleanupStrip: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRunnerWithHome(t, true)
			bare := newEmptyBare(t, r)
			root := newLoomProject(t, r, bare)
			loom := filepath.Join(root, "loom")
			if tc.cleanupStrip {
				run(t, r, loom, "config", "commit.cleanup", "strip")
			}
			write(t, loom, "documents/note.md", "note\n")

			result, err := pushLoom(t, r, root, ops.LoomPushOptions{Message: tc.message})
			if err != nil {
				t.Fatalf("PushLoom: %v", err)
			}
			if result.Subject != tc.wantSubject {
				t.Errorf("Subject = %q, want %q", result.Subject, tc.wantSubject)
			}
			if !result.Committed || !result.Pushed {
				t.Fatalf("result = %+v", result)
			}
			if got := commitMessage(t, r, bare, "refs/heads/main"); got != tc.wantBody {
				t.Errorf("remote commit message = %q, want %q", got, tc.wantBody)
			}
		})
	}
}

func TestPushLoomBlankMessageWithAndWithoutChanges(t *testing.T) {
	t.Parallel()

	for _, withChanges := range []bool{false, true} {
		name := "without changes"
		if withChanges {
			name = "with changes"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRunnerWithHome(t, true)
			bare := newEmptyBare(t, r)
			root := newLoomProject(t, r, bare)
			loom := filepath.Join(root, "loom")
			if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
				t.Fatalf("baseline PushLoom: %v", err)
			}
			if withChanges {
				write(t, loom, "documents/blank.md", "contenido\n")
			}
			headBefore := run(t, r, loom, "rev-parse", "HEAD")
			remoteBefore := run(t, r, bare, "rev-parse", "refs/heads/main")
			statusBefore := run(t, r, loom, "status", "--porcelain", "--untracked-files=all")
			indexBefore := run(t, r, loom, "ls-files", "-s")

			_, err := pushLoom(t, r, root, ops.LoomPushOptions{Message: " \r\n\t "})
			requireFailure(t, err, failure.CodeCLIInvalidValue, "error.cli.message_blank")

			if head := run(t, r, loom, "rev-parse", "HEAD"); head != headBefore {
				t.Errorf("local HEAD changed from %s to %s", headBefore, head)
			}
			if remote := run(t, r, bare, "rev-parse", "refs/heads/main"); remote != remoteBefore {
				t.Errorf("remote HEAD changed from %s to %s", remoteBefore, remote)
			}
			if status := run(t, r, loom, "status", "--porcelain", "--untracked-files=all"); status != statusBefore {
				t.Errorf("status changed from %q to %q", statusBefore, status)
			}
			if index := run(t, r, loom, "ls-files", "-s"); index != indexBefore {
				t.Errorf("index changed from %q to %q", indexBefore, index)
			}
		})
	}
}
