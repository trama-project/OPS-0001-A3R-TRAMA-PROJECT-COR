package guard

import "testing"

func TestHasUnpushedMigrationIgnoresPublishedNoUpstreamBranch(t *testing.T) {
	r := newRunner(t)
	work, _ := newRemote(t, r)
	g := New(r, work)

	runGit(t, r, work, "checkout", "--no-track", "-b", "topic")
	writeFile(t, work, "pointer.txt", "migrated\n")
	runGit(t, r, work, "add", "--", "pointer.txt")
	runGit(t, r, work, "commit", "-m", SubjectMigrate, "-m", "Trama-Generated: true")
	runGit(t, r, work, "push", "origin", "topic:topic")

	pending, err := g.HasUnpushedMigration()
	if err != nil {
		t.Fatalf("HasUnpushedMigration: %v", err)
	}
	if pending {
		t.Error("a published migration commit on a branch without upstream was reported as unpushed")
	}
}

func TestHasUnpushedMigrationDetectsUnpublishedNoUpstreamCommit(t *testing.T) {
	r := newRunner(t)
	work, _ := newRemote(t, r)
	g := New(r, work)

	runGit(t, r, work, "checkout", "--no-track", "-b", "topic")
	writeFile(t, work, "pointer.txt", "migrated\n")
	runGit(t, r, work, "add", "--", "pointer.txt")
	runGit(t, r, work, "commit", "-m", SubjectMigrate, "-m", "Trama-Generated: true")

	pending, err := g.HasUnpushedMigration()
	if err != nil {
		t.Fatalf("HasUnpushedMigration: %v", err)
	}
	if !pending {
		t.Error("an unpublished migration commit on a branch without upstream was not detected")
	}
}
