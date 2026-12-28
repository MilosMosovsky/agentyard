package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func body(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func shared(a, b string) bool { id := cloneID(a); return id != 0 && id == cloneID(b) }

// slimRepo is a repository with a linked worktree on its own branch.
func slimRepo(t *testing.T) (repo, wt string) {
	t.Helper()
	base, repo := gitRepo(t)
	put(t, filepath.Join(repo, "big.bin"), strings.Repeat("0123456789abcdef", 64<<10), 0o644)
	put(t, filepath.Join(repo, "dir", "run.sh"), "#!/bin/sh\n", 0o755)
	put(t, filepath.Join(repo, "dir", "sp ace\n.txt"), "odd name", 0o644)
	put(t, filepath.Join(repo, "edited.txt"), "same length A", 0o644)
	put(t, filepath.Join(repo, "main-edited.txt"), "same length A", 0o644)
	put(t, filepath.Join(repo, "empty"), "", 0o644)
	if err := os.Symlink("big.bin", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	gitT(t, repo, "add", "-A")
	gitT(t, repo, "commit", "-qm", "files")
	wt = filepath.Join(base, "wt")
	gitT(t, repo, "worktree", "add", "-q", "-b", "topic", wt)
	return repo, wt
}

func TestSlimSharesOnlyIdenticalFiles(t *testing.T) {
	repo, wt := slimRepo(t)
	put(t, filepath.Join(wt, "edited.txt"), "same length B", 0o644)
	put(t, filepath.Join(repo, "main-edited.txt"), "same length C", 0o644)
	put(t, filepath.Join(wt, "untracked.txt"), "mine", 0o644)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(wt, "big.bin"), old, old); err != nil {
		t.Fatal(err)
	}
	dirty := gitT(t, wt, "status", "--porcelain")

	rep, err := slimWorktree(filepath.Join(wt, "dir"), 0) // from a folder inside it
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"big.bin", "dir/run.sh", "dir/sp ace\n.txt"} {
		if !shared(filepath.Join(repo, name), filepath.Join(wt, name)) {
			t.Errorf("%q is not shared", name)
		}
	}
	if rep.Cloned < 3 || rep.Bytes < 1<<20 {
		t.Errorf("report: %+v", rep)
	}
	for name, want := range map[string]string{"edited.txt": "same length B", "main-edited.txt": "same length A", "untracked.txt": "mine", "empty": ""} {
		if got := body(t, filepath.Join(wt, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if fi, _ := os.Stat(filepath.Join(wt, "big.bin")); !fi.ModTime().Equal(old) {
		t.Errorf("modification time changed to %v", fi.ModTime())
	}
	if fi, _ := os.Stat(filepath.Join(wt, "dir/run.sh")); fi.Mode().Perm() != 0o755 {
		t.Errorf("mode changed to %v", fi.Mode())
	}
	if fi, _ := os.Lstat(filepath.Join(wt, "link")); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("a symlink was replaced")
	}
	if got := gitT(t, wt, "status", "--porcelain"); got != dirty {
		t.Errorf("git status changed from %q to %q", dirty, got)
	}
	if left, _ := filepath.Glob(filepath.Join(repo, ".git/worktrees/*", slimHookName)); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}

	again, err := slimWorktree(wt, 0)
	if err != nil || again.Cloned != 0 || again.Already != rep.Cloned {
		t.Errorf("second pass: %+v, %v", again, err)
	}

	// Editing either side leaves the other alone.
	f, err := os.OpenFile(filepath.Join(wt, "big.bin"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("CHANGED")
	f.Close()
	if !strings.HasPrefix(body(t, filepath.Join(repo, "big.bin")), "0123456") {
		t.Error("an edit in the worktree reached the main checkout")
	}
}

func TestSlimRefusesWhatIsNotALinkedWorktree(t *testing.T) {
	repo, wt := slimRepo(t)
	if _, err := slimWorktree(repo, 0); err == nil {
		t.Error("slimmed a main checkout")
	}
	if _, err := slimWorktree(t.TempDir(), 0); err == nil {
		t.Error("slimmed a folder that is no repository")
	}
	unlock, err := lockDir(strings.TrimSpace(gitT(t, wt, "rev-parse", "--absolute-git-dir")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := slimWorktree(wt, 0); err == nil {
		t.Error("two passes ran at once")
	}
	unlock()
	if _, err := slimWorktree(wt, 0); err != nil {
		t.Error(err)
	}
}

func TestSlimDoesNotFollowASymlinkedFolder(t *testing.T) {
	repo, wt := slimRepo(t)
	outside := t.TempDir()
	put(t, filepath.Join(outside, "run.sh"), "#!/bin/sh\n", 0o755)
	if err := os.RemoveAll(filepath.Join(wt, "dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wt, "dir")); err != nil {
		t.Fatal(err)
	}
	if _, err := slimWorktree(wt, 0); err != nil {
		t.Fatal(err)
	}
	if shared(filepath.Join(repo, "dir/run.sh"), filepath.Join(outside, "run.sh")) {
		t.Error("replaced a file outside the worktree")
	}
}

// A writer that keeps saving the same file must never lose a save.
func TestSlimKeepsConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	for i := range 300 {
		put(t, src, "original", 0o644)
		os.Remove(dst)
		put(t, dst, "original", 0o644)
		done := make(chan struct{})
		go func() {
			defer close(done)
			time.Sleep(time.Duration(i%30) * 10 * time.Microsecond)
			os.WriteFile(dst+".new", []byte("saved!!!"), 0o644)
			os.Rename(dst+".new", dst)
		}()
		if _, _, err := shareFile(src, dst, filepath.Join(dir, "scratch")); err != nil {
			t.Fatal(err)
		}
		<-done
		if got := body(t, dst); got != "saved!!!" {
			t.Fatalf("round %d: the save was lost, file holds %q", i, got)
		}
	}
}

func TestSlimLeavesOddFilesAlone(t *testing.T) {
	dir := t.TempDir()
	src, dst, scratch := filepath.Join(dir, "src"), filepath.Join(dir, "dst"), filepath.Join(dir, "scratch")
	for name, prepare := range map[string]func() error{
		"hard link":     func() error { return os.Link(dst, filepath.Join(dir, "other")) },
		"attribute":     func() error { return exec.Command("xattr", "-w", "user.mine", "1", dst).Run() },
		"src attribute": func() error { return exec.Command("xattr", "-w", "com.apple.quarantine", "0081;0;x;", src).Run() },
		"locked src":    func() error { return exec.Command("chflags", "uchg", src).Run() },
	} {
		put(t, src, "same", 0o644)
		put(t, dst, "same", 0o644)
		if err := prepare(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, res, err := shareFile(src, dst, scratch); res != slimKept || err != nil {
			t.Errorf("%s: %v, %v", name, res, err)
		}
		if exists(scratch) {
			t.Errorf("%s: scratch file left", name)
		}
		exec.Command("chflags", "nouchg", src).Run()
		for _, p := range []string{src, dst, filepath.Join(dir, "other")} {
			os.Remove(p)
		}
	}
}

func TestSlimStaysOutOfAMerge(t *testing.T) {
	_, wt := slimRepo(t)
	gitDir := strings.TrimSpace(gitT(t, wt, "rev-parse", "--absolute-git-dir"))
	put(t, filepath.Join(gitDir, "MERGE_HEAD"), "x", 0o644)
	if _, err := slimWorktree(wt, 0); err == nil {
		t.Error("slimmed during a merge")
	}
}

func TestSlimStopsAtItsBudget(t *testing.T) {
	_, wt := slimRepo(t)
	rep, err := slimWorktree(wt, time.Nanosecond)
	if err != nil || !rep.Late || rep.Cloned != 0 {
		t.Errorf("%+v, %v", rep, err)
	}
}

// The whole path: install, then a plain `git worktree add` in a repository that
// has hooks of its own.
func TestSlimHookEndToEnd(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "agent yard") // a path that needs quoting
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	fake := t.TempDir()
	if err := os.MkdirAll(filepath.Join(fake, "Library/Logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", fake)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(fake, ".config"))
	put(t, filepath.Join(fake, ".gitconfig"), "[user]\n\tname = kept\n", 0o644)
	slim := func(args ...string) string {
		out, _ := exec.Command(bin, append([]string{"slim"}, args...)...).CombinedOutput()
		return string(out)
	}
	if out := slim("install"); strings.Contains(out, "git 2.54") {
		t.Skip(out)
	}
	slim("install") // twice is once
	if out := slim("status"); !strings.Contains(out, "on, for new worktrees") {
		t.Fatalf("status: %s", out)
	}

	base, repo := gitRepo(t)
	put(t, filepath.Join(repo, "big.bin"), string(bytes.Repeat([]byte("x"), 1<<20)), 0o644)
	put(t, filepath.Join(repo, ".hooks/post-checkout"), "#!/bin/sh\ntouch own-hook-ran\n", 0o755)
	gitT(t, repo, "config", "core.hooksPath", ".hooks")
	gitT(t, repo, "add", "-A")
	gitT(t, repo, "commit", "-qm", "files")
	wt := filepath.Join(base, "wt")
	gitT(t, repo, "worktree", "add", "-q", wt)
	if !exists(filepath.Join(wt, "own-hook-ran")) {
		t.Error("the repository's own hook did not run")
	}
	// No waiting: it is done before the worktree is handed over.
	if !shared(filepath.Join(repo, "big.bin"), filepath.Join(wt, "big.bin")) {
		log, _ := os.ReadFile(filepath.Join(fake, "Library/Logs/agentyard-slim.log"))
		t.Fatalf("not shared; log: %s", log)
	}

	// A worktree git's hook never saw, reported by Claude Code from a subfolder.
	quiet := filepath.Join(base, "claude")
	gitT(t, repo, "-c", "hook."+slimHookName+".enabled=false", "worktree", "add", "-q", quiet)
	if shared(filepath.Join(repo, "big.bin"), filepath.Join(quiet, "big.bin")) {
		t.Fatal("the disabled git hook ran")
	}
	claude := func(cwd string) {
		t.Helper()
		hook := exec.Command(bin, "slim", "hook", "claude")
		hook.Stdin = strings.NewReader(`{"hook_event_name":"SessionStart","cwd":"` + cwd + `"}`)
		if out, err := hook.CombinedOutput(); err != nil || len(out) > 0 {
			t.Errorf("claude hook: %v %q", err, out)
		}
	}
	inQuiet := filepath.Join(quiet, "big.bin")
	claude(filepath.Join(quiet, ".hooks"))
	if !shared(filepath.Join(repo, "big.bin"), inQuiet) {
		t.Fatal("the Claude hook did not share the files")
	}
	// Never twice, and never in a worktree that is not new.
	unshare := func(path string) {
		t.Helper()
		b := body(t, path)
		os.Remove(path)
		put(t, path, b, 0o644)
	}
	unshare(inQuiet)
	claude(quiet)
	if shared(filepath.Join(repo, "big.bin"), inQuiet) {
		t.Error("a second Claude session slimmed the worktree again")
	}
	os.Remove(filepath.Join(repo, ".git/worktrees/claude", slimMark))
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(quiet, ".git"), old, old); err != nil {
		t.Fatal(err)
	}
	claude(quiet)
	if shared(filepath.Join(repo, "big.bin"), inQuiet) {
		t.Error("Claude's hook touched an old worktree")
	}
	if got, _ := linkedWorktree(repo); got != "" {
		t.Errorf("a main checkout counts as linked worktree %q", got)
	}
	claude(repo) // and is left alone

	os.Remove(bin) // e.g. brew uninstall: git must go on working
	gitT(t, repo, "worktree", "add", "-q", filepath.Join(base, "wt2"))

	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	slim("uninstall")
	if got := body(t, filepath.Join(fake, ".gitconfig")); !strings.Contains(got, "name = kept") || strings.Contains(got, slimHookName) {
		t.Errorf("global config after uninstall:\n%s", got)
	}
}
