package main

// agentyard slim: a new worktree is a full second copy of every tracked file,
// because git writes each one afresh. Most of them are byte for byte what the
// main checkout already holds, so slim replaces those with APFS clones: same
// content, own inode, no second copy on disk until one of the two is edited.
//
// macOS has no call that shares the blocks of two existing files, so a file has
// to be replaced by its clone. That cannot be made safe against a program that is
// writing to the file at that moment. The hooks therefore do their work before
// the new worktree is handed to anybody, and never touch it a second time.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	slimUsage    = "usage: agentyard slim run [-all] [path ...] | install | uninstall | status"
	slimHookName = "agentyard-slim" // the [hook "…"] section in the global git config
	slimWorkers  = 8

	// slimMark in a worktree's git folder says a hook has been here.
	slimMark = "agentyard-slimmed"
	// slimBudget bounds how long a hook may hold up a new worktree. Whatever is
	// not shared by then stays an ordinary file.
	slimBudget = 20 * time.Second
	// slimFresh is how old a worktree may be for Claude's hook to touch it.
	slimFresh = 2 * time.Minute
)

func slimLogPath() string { return filepath.Join(home, "Library", "Logs", "agentyard-slim.log") }

func runSlim(args []string) error {
	if len(args) == 0 {
		return errors.New(slimUsage)
	}
	if args[0] == "hook" || args[0] == "run" {
		// Git exports GIT_DIR and friends to hooks, and a shell can have them set
		// too; the worktree's path alone says which repository is meant.
		for _, kv := range os.Environ() {
			if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "GIT_") {
				os.Unsetenv(name)
			}
		}
	}
	if args[0] == "hook" { // called by git, so it never reports an error
		slimHook(args[1:])
		return nil
	}
	if runtime.GOOS != "darwin" {
		return errors.New("slim needs macOS: it uses APFS clones")
	}
	switch args[0] {
	case "run":
		return runSlimNow(args[1:])
	case "install", "uninstall", "status":
		f := newFlags("slim "+args[0], "slim "+args[0])
		if err := parse(f, args[1:]); err != nil {
			return err
		}
		switch args[0] {
		case "install":
			return installSlimHook()
		case "uninstall":
			return uninstallSlimHook()
		}
		return slimStatus()
	}
	return errors.New(slimUsage)
}

// ---------------------------------------------------------------- run

func runSlimNow(args []string) error {
	f := newFlags("slim run", "slim run [-all] [path ...]")
	all := f.Bool("all", false, "every linked worktree of every repository under the installed agent's root; only while nothing is working in them")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errUsage
	}
	paths := f.Args()
	if *all {
		if len(paths) > 0 {
			return errors.New("give paths or -all, not both")
		}
		cfg, _ := agentConfig()
		for _, repo := range discoverRepos(cfg.Root, *flagDepth) {
			list, err := listWorktrees(repo)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", tilde(repo), err)
				continue
			}
			for _, e := range list {
				if e.path != "" && !e.prunable {
					paths = append(paths, e.path)
				}
			}
		}
	} else if len(paths) == 0 {
		paths = []string{"."}
	}
	failed := 0
	for _, p := range paths {
		rep, err := slimWorktree(p, 0)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "%s: %v\n", tilde(p), err)
			continue
		}
		fmt.Println(rep)
	}
	if failed > 0 {
		return fmt.Errorf("%s not slimmed", counted(failed, "worktree", "worktrees"))
	}
	return nil
}

// slimReport is what one pass over a worktree did.
type slimReport struct {
	Path    string
	Cloned  int   // files that now share their blocks with the main checkout
	Bytes   int64 // what those files took on disk
	Already int   // files that shared them before
	Kept    int   // files that differ, or have no twin in the main checkout
	Late    bool  // stopped at the time budget
	Took    time.Duration
}

func (r slimReport) String() string {
	late := ""
	if r.Late {
		late = ", stopped at the time limit"
	}
	return fmt.Sprintf("%s: %s now shared (%s), %d already shared, %d kept, %.1fs%s",
		tilde(r.Path), byteSize(uint64(r.Bytes)), counted(r.Cloned, "file", "files"), r.Already, r.Kept, r.Took.Seconds(), late)
}

// slimWorktree shares every tracked file of the linked worktree at dir that is
// identical in the repository's main checkout. A budget above 0 stops it early.
func slimWorktree(dir string, budget time.Duration) (slimReport, error) {
	start := time.Now()
	var rep slimReport
	out, err := git(dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
	if err != nil {
		return rep, err
	}
	at := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(at) != 3 {
		return rep, errors.New("not a worktree")
	}
	top, gitDir := at[0], at[1]
	rep.Path = top
	if gitDir == at[2] {
		return rep, errors.New("this is a main checkout, not a linked worktree")
	}
	list, err := allWorktrees(top)
	if err != nil {
		return rep, err
	}
	if len(list) == 0 || list[0].path == "" {
		return rep, errors.New("the repository is bare: there is no main checkout to share files with")
	}
	main := list[0].path

	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		if _, err := os.Lstat(filepath.Join(gitDir, name)); err == nil {
			return rep, errors.New("a merge or rebase is in progress")
		}
	}
	unlock, err := lockDir(gitDir)
	if err != nil {
		return rep, errors.New("another slim is working on this worktree")
	}
	defer unlock()
	// Clones are made next to git's own files for this worktree: the same
	// volume, and never visible as untracked files. Remove, not RemoveAll: a
	// file that could not be put back must stay where the error says it is.
	tmp := filepath.Join(gitDir, slimHookName)
	if err := os.Mkdir(tmp, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return rep, err
	}
	defer os.Remove(tmp)

	files, err := trackedFiles(top)
	if err != nil {
		return rep, err
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		jobs = make(chan string)
		lost error
	)
	for i := range slimWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mine := slimReport{}
			scratch := filepath.Join(tmp, fmt.Sprintf("%d-%d", os.Getpid(), i))
			dirs := map[string]bool{}
			for name := range jobs {
				d := filepath.Dir(name)
				ok, seen := dirs[d]
				if !seen {
					ok = realDir(top, d)
					dirs[d] = ok
				}
				n, res := int64(0), slimKept
				if ok {
					var err error
					n, res, err = shareFile(filepath.Join(main, name), filepath.Join(top, name), scratch)
					if err != nil {
						mu.Lock()
						lost = errors.Join(lost, err)
						mu.Unlock()
						for range jobs { // this worker's scratch file is taken now
						}
						break
					}
				}
				switch res {
				case slimCloned:
					mine.Cloned++
					mine.Bytes += n
				case slimAlready:
					mine.Already++
				default:
					mine.Kept++
				}
			}
			mu.Lock()
			rep.Cloned += mine.Cloned
			rep.Bytes += mine.Bytes
			rep.Already += mine.Already
			rep.Kept += mine.Kept
			mu.Unlock()
		}()
	}
	for _, name := range files {
		if budget > 0 && time.Since(start) > budget {
			rep.Late = true
			break
		}
		jobs <- name
	}
	close(jobs)
	wg.Wait()

	if rep.Cloned > 0 {
		refresh := 5 * time.Minute
		if budget > 0 {
			refresh = budget
		}
		// New inodes make git read every file again once. Do it here, with
		// optional locks on, so git saves what it learned.
		runEnv(refresh, top, []string{"GIT_OPTIONAL_LOCKS=1"}, "git", "status", "--porcelain", "--untracked-files=no", "--ignore-submodules=all")
	}
	rep.Took = time.Since(start)
	return rep, lost
}

// trackedFiles lists the files git tracks in top, each once: not the several
// stages of an unmerged path, and not two names that differ only in case, which
// are one file on a normal Mac volume.
func trackedFiles(top string) ([]string, error) {
	out, err := git(top, "ls-files", "-z", "--stage")
	if err != nil {
		return nil, err
	}
	var files []string
	seen := map[string]int{}
	for _, line := range strings.Split(out, "\x00") {
		info, name, ok := strings.Cut(line, "\t")
		if !ok || !strings.HasSuffix(info, " 0") || !strings.HasPrefix(info, "100") {
			continue // unmerged, a symlink or a submodule
		}
		seen[strings.ToLower(name)]++
		files = append(files, name)
	}
	return slices.DeleteFunc(files, func(name string) bool { return seen[strings.ToLower(name)] > 1 }), nil
}

// realDir reports whether top/dir is a folder of the worktree itself, not one
// reached through a symlink to somewhere else.
func realDir(top, dir string) bool {
	root, err := filepath.EvalSymlinks(top)
	if err != nil {
		return false
	}
	real, err := filepath.EvalSymlinks(filepath.Join(top, dir))
	return err == nil && real == filepath.Join(root, dir)
}

type slimResult int

const (
	slimKept slimResult = iota
	slimAlready
	slimCloned
)

// shareFile makes dst a clone of src if both hold the same bytes, keeping dst's
// mode and modification time. scratch is a free path on dst's volume. It returns
// the space dst took. Any doubt leaves dst as it is. An error means dst was
// changed by somebody else in the middle of it and its content is in scratch.
func shareFile(src, dst, scratch string) (int64, slimResult, error) {
	before, err := os.Lstat(dst)
	if err != nil || !plainFile(before) || before.Size() == 0 {
		return 0, slimKept, nil
	}
	from, err := os.Lstat(src)
	if err != nil || !plainFile(from) || from.Size() != before.Size() || os.SameFile(from, before) {
		return 0, slimKept, nil
	}
	if id := cloneID(dst); id != 0 && id == cloneID(src) {
		return 0, slimAlready, nil
	}
	if hasOwnAttrs(src) || hasOwnAttrs(dst) || cloneFile(src, scratch) != nil {
		return 0, slimKept, nil
	}
	// The clone is compared, not src: src can change after the comparison.
	same, err := sameContent(scratch, dst)
	if err != nil || !same || os.Chmod(scratch, before.Mode().Perm()) != nil || os.Chtimes(scratch, time.Time{}, before.ModTime()) != nil {
		os.Remove(scratch)
		return 0, slimKept, nil
	}
	clone, err := os.Lstat(scratch)
	now, err2 := os.Lstat(dst)
	if err != nil || err2 != nil || !untouched(before, now) || swapFiles(scratch, dst) != nil {
		os.Remove(scratch)
		return 0, slimKept, nil
	}
	// scratch is the old file now. If it was written to between the last look
	// and the swap, that version is the newer one: put it back, unless dst has
	// moved on as well.
	if old, err := os.Lstat(scratch); err != nil || !untouched(before, old) {
		if now, err := os.Lstat(dst); err == nil && untouched(clone, now) && swapFiles(scratch, dst) == nil {
			if back, err := os.Lstat(scratch); err == nil && untouched(clone, back) {
				os.Remove(scratch)
				return 0, slimKept, nil
			}
		}
		return 0, slimKept, fmt.Errorf("%s was changed at the same moment; its other version is in %s", tilde(dst), scratch)
	}
	os.Remove(scratch)
	return diskSize(before), slimCloned, nil
}

// untouched leaves out the change time (ctime): the swap itself updates it.
func untouched(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && a.Mode() == b.Mode() && plainFile(b)
}

func sameContent(a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	ba, bb := make([]byte, 128<<10), make([]byte, 128<<10)
	for {
		na, ea := io.ReadFull(fa, ba)
		nb, eb := io.ReadFull(fb, bb)
		if !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		enda, endb := ea == io.EOF || ea == io.ErrUnexpectedEOF, eb == io.EOF || eb == io.ErrUnexpectedEOF
		switch {
		case enda && endb:
			return true, nil
		case ea != nil && !enda:
			return false, ea
		case eb != nil && !endb:
			return false, eb
		case enda != endb:
			return false, nil
		}
	}
}

// ---------------------------------------------------------------- git hook

// slimHook slims a brand-new worktree while its maker waits, so nobody works in
// it yet. Git calls it as its post-checkout hook: <previous HEAD> <new HEAD> <1 =
// branch checkout>, where a previous HEAD of zeros means a new checkout. Claude
// Code switches such hooks off for the worktrees it makes itself, so its own
// hooks call "slim hook claude", with the worktree as "cwd" in the JSON on stdin.
func slimHook(args []string) {
	if runtime.GOOS != "darwin" {
		return
	}
	var (
		dir    string
		claude bool
	)
	switch {
	case len(args) == 1 && args[0] == "claude" && !isTerminal(os.Stdin):
		var event struct {
			Cwd string `json:"cwd"`
		}
		if json.NewDecoder(io.LimitReader(os.Stdin, 16<<20)).Decode(&event) != nil {
			return
		}
		dir, claude = event.Cwd, true
	case len(args) == 3 && strings.Trim(args[0], "0") == "" && args[2] == "1":
		dir, _ = os.Getwd()
	}
	top, gitDir := linkedWorktree(dir)
	if top == "" {
		return
	}
	// Once per worktree, and only while it is new: Claude's events also come
	// from sessions that have been working in a worktree for days.
	if fi, err := os.Lstat(filepath.Join(top, ".git")); claude && (err != nil || time.Since(fi.ModTime()) > slimFresh) {
		return
	}
	mark, err := os.OpenFile(filepath.Join(gitDir, slimMark), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	mark.Close()
	rep, err := slimWorktree(top, slimBudget)
	out, logErr := os.OpenFile(slimLogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if logErr != nil {
		return
	}
	defer out.Close()
	at := time.Now().Format(time.DateTime)
	if err != nil {
		fmt.Fprintf(out, "%s %s: %v\n", at, tilde(top), err)
		return
	}
	fmt.Fprintln(out, at, rep)
}

// linkedWorktree is the root of the linked worktree that holds dir and its own
// git folder, or "". A linked worktree has a .git file that points into
// <repo>/.git/worktrees; a main checkout has a folder, and a submodule's file
// points into .git/modules.
func linkedWorktree(dir string) (top, gitDir string) {
	if !filepath.IsAbs(dir) {
		return "", ""
	}
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if fi, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			if !fi.Mode().IsRegular() {
				return "", ""
			}
			b, _ := os.ReadFile(filepath.Join(d, ".git"))
			at, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
			if !ok || filepath.Base(filepath.Dir(at)) != "worktrees" {
				return "", ""
			}
			if !filepath.IsAbs(at) {
				at = filepath.Join(d, at)
			}
			return d, at
		}
		if d == filepath.Dir(d) {
			return "", ""
		}
	}
}

func globalGit(args ...string) (string, error) {
	return runIsolated(gitTimeout, home, nil, "git", append([]string{"config", "--global"}, args...)...)
}

// installSlimHook adds the hook to the global git config, where it runs next to
// whatever hooks a repository has of its own.
func installSlimHook() error {
	exe, err := os.Executable() // not EvalSymlinks: the brew symlink survives upgrades
	if err != nil {
		return err
	}
	// `|| :` keeps a checkout successful whatever happens here, also after the
	// binary is gone.
	command := `f() { ` + shellQuote(exe) + ` slim hook "$@" >/dev/null 2>&1 || :; }; f`
	if _, err := globalGit("--replace-all", "hook."+slimHookName+".command", command); err != nil {
		return err
	}
	if _, err := globalGit("--replace-all", "hook."+slimHookName+".event", "post-checkout"); err != nil {
		return err
	}
	if !slimHookActive() {
		if err := uninstallSlimHook(); err != nil {
			return err
		}
		return errors.New("this git does not run hooks from its config; git 2.54 or newer is needed")
	}
	fmt.Println("New worktrees of every repository now share unchanged files with their main checkout.")
	fmt.Println("For the ones you already have, run `agentyard slim run PATH` while nothing is working in them.")
	return nil
}

func uninstallSlimHook() error {
	if _, err := globalGit("--get", "hook."+slimHookName+".event"); err != nil {
		return nil // not installed
	}
	_, err := globalGit("--remove-section", "hook."+slimHookName)
	return err
}

// slimHookActive asks git itself, so it is only true if this git runs the hook.
func slimHookActive() bool {
	out, _ := runIsolated(gitTimeout, home, nil, "git", "hook", "list", "post-checkout")
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == slimHookName {
			return true
		}
	}
	return false
}

func slimStatus() error {
	state := "off (run: agentyard slim install)"
	if slimHookActive() {
		state = "on, for new worktrees of every repository"
	}
	rows := [][2]string{{"hook", state}}
	if cmd, err := globalGit("--get", "hook."+slimHookName+".command"); err == nil {
		rows = append(rows, [2]string{"command", strings.TrimSpace(cmd)})
	}
	rows = append(rows, [2]string{"log", tilde(slimLogPath())})
	printRows(os.Stdout, rows)
	return nil
}
