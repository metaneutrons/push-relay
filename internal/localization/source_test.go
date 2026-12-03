package localization

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `{"version":1,"title":"Desk","messages":{"desk.push.new_ticket":{"en":"New ticket.","de":"Neues Ticket."}}}`

func TestStageAndLoadPin(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "--object-format=sha1")
	if err := os.WriteFile(filepath.Join(repo, "catalog.json"), []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "catalog.json")
	run("-c", "user.name=Test", "-c", "user.email=test@example.test", "commit", "-m", "catalog")
	pin := Source{
		File:       filepath.Join(t.TempDir(), "catalog.json"),
		Repository: "https://example.test/desk.git",
		Commit:     run("rev-parse", "HEAD"),
		Path:       "catalog.json",
		SHA256:     fmt.Sprintf("%x", sha256.Sum256([]byte(sample))),
	}
	if err := pin.Validate(); err != nil {
		t.Fatal(err)
	}
	// Repoint this fixture’s HTTPS URL through Git's own config so the test
	// exercises fetching the commit without a network dependency.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+repo+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", pin.Repository)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	if err := pin.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	loaded, err := pin.Load()
	if err != nil || loaded.Version != 1 {
		t.Fatalf("load: %+v %v", loaded, err)
	}

	wrong := pin
	wrong.SHA256 = strings.Repeat("0", 64)
	if err := wrong.Stage(context.Background()); err == nil {
		t.Fatal("staged a catalog with the wrong digest")
	}
	if _, err := pin.Load(); err != nil {
		t.Fatalf("rejected staging replaced verified file: %v", err)
	}
	if err := os.WriteFile(pin.File, []byte(sample+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := pin.Load(); err == nil {
		t.Fatal("startup accepted modified catalog bytes")
	}

	mutable := pin
	mutable.Commit = "main"
	if err := mutable.Validate(); err == nil {
		t.Fatal("accepted a mutable ref")
	}
	traversal := pin
	traversal.Path = "../catalog.json"
	if err := traversal.Validate(); err == nil {
		t.Fatal("accepted a path that escapes the repository")
	}
}
