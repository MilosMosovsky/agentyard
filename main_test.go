package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestMain keeps tests off this machine's real data: transcripts and caches
// point at an empty temporary folder.
func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "agentyard-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", tmp) // os.UserCacheDir
	// Test repositories' origins are local folders, never GitHub.
	prFetch = func(repo, _ string, patient bool) error { return fetch(repo, "", patient) }
	*flagClaudeDir, *flagCodexDir, *flagRoot = tmp+"/.claude", tmp+"/.codex", tmp+"/code"
	summaryScratchRoots = nil // test folders live in the temp folder
	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

// get runs one request through h as if from remote (default: this Mac).
func get(t *testing.T, h http.Handler, method, target, remote string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr, req.Host = remote, "localhost:4777"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// captureLog collects log output so template errors, which render() only logs, fail the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buf
}

func noRenderErrors(t *testing.T, buf *bytes.Buffer) {
	t.Helper()
	if strings.Contains(buf.String(), "render ") {
		t.Fatalf("template error:\n%s", buf)
	}
}

const local = "127.0.0.1:50000"

func demoHandler(t *testing.T) (http.Handler, *sessionIndex) {
	t.Helper()
	s, tr, x, demo := newDemo(time.Now())
	return serve(s, tr, x, demo), x
}

func TestDemoPages(t *testing.T) {
	logs := captureLog(t)
	h, x := demoHandler(t)
	first := (*x.list.Load())[0]
	pages := map[string][]string{
		"/":             {"claude/fix-auth-race", "codex/migrate-payments-ledger", "Fix token refresh race in auth middleware", "worktree remove"},
		"/prs":          {"Migrate payments to the v2 ledger", "test (postgres-16)", "acme-labs/tinyhttp", "ada/dotfiles", "tkowalski"},
		"/summary":      {"Fix token refresh race in auth middleware", "In progress", "Waiting on you", "Blocked", "Done", "Unsorted sessions"},
		"/sessions":     {"Fix token refresh race in auth middleware", "claude --resume", "codex resume", "Scheduled: nightly-dependency-audit"},
		"/api.json":     {`"verdict":"merged"`, `"verdict":"prunable"`, `"verdict":"unmerged"`, `"verdict":"open"`, `"verdict":"keep"`},
		"/api/prs.json": {`"state":"In merge queue"`, `"state":"Draft"`, `"state":"Conflicts"`},
		"/api/status":   {`"demo":true`, `"version"`},
		"/sessions/view?tool=" + first.Tool + "&id=" + first.ID: {first.ResumeCmd()[:20], "keep the old ledger writes"},
	}
	for path, want := range pages {
		rec := get(t, h, "GET", path, local)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: %d %s", path, rec.Code, rec.Body)
			continue
		}
		body := rec.Body.String()
		for _, w := range want {
			if !strings.Contains(body, w) && !strings.Contains(body, templateEscape(w)) {
				t.Errorf("GET %s: missing %q", path, w)
			}
		}
	}
	noRenderErrors(t, logs)
}

func TestMergeTrainPage(t *testing.T) {
	logs := captureLog(t)
	h, _ := demoHandler(t)
	body := get(t, h, "GET", "/prs?view=train", local).Body.String()
	if !strings.Contains(body, `id="pr-train-tab"`) || !strings.Contains(body, "pull requests needing action") {
		t.Fatal("missing merge train subview or count")
	}
	start := strings.Index(body, `<section class="pr-train"`)
	if start < 0 {
		t.Fatal("missing train")
	}
	end := strings.Index(body[start:], `<footer class="footer"`)
	if end < 0 {
		end = strings.Index(body[start:], "</main>")
	}
	if end < 0 {
		t.Fatal("missing end of train")
	}
	train := body[start : start+end]
	for _, tag := range []string{"<form", "<button", "onclick=", "border-left", "box-shadow"} {
		if strings.Contains(train, tag) {
			t.Errorf("train contains action or stripe: %s", tag)
		}
	}
	last := -1
	for _, lane := range trainLanes() {
		pos := strings.Index(train, `data-lane="`+lane.Key+`"`)
		if pos <= last || !strings.Contains(train, templateEscape(lane.Label)) {
			t.Errorf("missing or unordered lane %s", lane.Key)
		}
		last = pos
	}
	for _, want := range []string{"stale", "open 38d · idle 21d", "base: main", "2 conflicts", "2 files also changed in base", "api/.claude/worktrees/fix-auth-race"} {
		if !strings.Contains(train, want) {
			t.Errorf("missing %q", want)
		}
	}
	noRenderErrors(t, logs)
}

// templateEscape is how html/template prints s in text (quotes, angle brackets, &).
func templateEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "'", "&#39;", `"`, "&#34;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func TestDemoCoversEveryState(t *testing.T) {
	s, tr, x, demo := newDemo(time.Now())
	seen := map[string]bool{}
	for _, r := range s.snap.Load().Repos {
		for _, w := range r.Worktrees {
			seen[w.Verdict] = true
		}
	}
	for _, v := range verdicts {
		if !seen[v.Key] {
			t.Errorf("no demo worktree is %q", v.Key)
		}
	}
	states := map[string]bool{}
	for _, p := range tr.snap.Load().PRs {
		states[p.State] = true
	}
	for _, st := range []string{"In merge queue", "Draft", "Conflicts", "Checks failing", "Changes requested",
		"Checks running", "Awaiting review", "Behind base", "Blocked", "Ready to merge"} {
		if !states[st] {
			t.Errorf("no demo PR is %q", st)
		}
	}
	var gone, scheduled, codex int
	for _, ss := range *x.list.Load() {
		if ss.FolderGone {
			gone++
		}
		if ss.Kind == "scheduled" {
			scheduled++
		}
		if ss.Tool == "codex" {
			codex++
		}
		if len(demo.messages[ss.Tool+"/"+ss.ID]) == 0 {
			t.Errorf("session %q has no messages", ss.Label())
		}
		if strings.Contains(ss.Path, "/Users/") && !strings.HasPrefix(ss.Path, demoHome) {
			t.Errorf("session path %s is outside the demo home", ss.Path)
		}
	}
	if gone == 0 || scheduled == 0 || codex == 0 {
		t.Errorf("sessions: %d folder-gone, %d scheduled, %d codex; want each > 0", gone, scheduled, codex)
	}
}

func TestDemoSyncIsNoOp(t *testing.T) {
	h, _ := demoHandler(t)
	rec := get(t, h, "POST", "/sync", local)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"started"`) {
		t.Fatalf("POST /sync: %d %s", rec.Code, rec.Body)
	}
	var st map[string]any
	json.Unmarshal(get(t, h, "GET", "/api/status", local).Body.Bytes(), &st)
	if st["syncing"] != false {
		t.Fatalf("demo sync left syncing=%v", st["syncing"])
	}
}

func TestDemoSessionsOpenToLAN(t *testing.T) {
	h, x := demoHandler(t)
	first := (*x.list.Load())[0]
	if rec := get(t, h, "GET", "/sessions/view?tool="+first.Tool+"&id="+first.ID, "192.168.1.20:5000"); rec.Code != http.StatusOK {
		t.Fatalf("demo detail from LAN: %d", rec.Code)
	}
}

func TestEmptySnapshotsRender(t *testing.T) {
	logs := captureLog(t)
	h := serve(&scanner{sizes: &sizeCache{m: map[string]sizeEntry{}}}, &prTracker{}, &sessionIndex{byPath: map[string]*Session{}}, nil)
	for _, path := range []string{"/", "/prs", "/sessions", "/api.json", "/api/prs.json", "/api/status"} {
		if rec := get(t, h, "GET", path, local); rec.Code != http.StatusOK {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	if rec := get(t, h, "GET", "/sessions/view?tool=claude&id=nope", local); rec.Code != http.StatusNotFound {
		t.Errorf("unknown session: %d, want 404", rec.Code)
	}
	noRenderErrors(t, logs)

	// Snapshots that exist but hold nothing.
	s := &scanner{}
	empty, _ := summarize(nil, time.Now(), 0)
	s.snap.Store(empty)
	tr := &prTracker{}
	tr.snap.Store(&PRSnapshot{At: time.Now()})
	x := &sessionIndex{byPath: map[string]*Session{}}
	x.show(nil)
	h = serve(s, tr, x, nil)
	for _, path := range []string{"/", "/prs", "/sessions"} {
		if rec := get(t, h, "GET", path, local); rec.Code != http.StatusOK {
			t.Errorf("GET %s (empty): %d", path, rec.Code)
		}
	}
	noRenderErrors(t, logs)
}

func TestSessionDetailWithoutMessages(t *testing.T) {
	logs := captureLog(t)
	s := &Session{Tool: "codex", ID: "abc", Cwd: "/tmp/x y", Path: "/nonexistent/rollout.jsonl", FolderGone: true}
	var buf bytes.Buffer
	if err := page.ExecuteTemplate(&buf, "session-detail", map[string]any{"S": s, "Msgs": []Message(nil)}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "codex resume abc") {
		t.Fatalf("detail lacks the resume command:\n%s", buf.String())
	}
	noRenderErrors(t, logs)
}

func TestAccessRules(t *testing.T) {
	_, tr, x, _ := newDemo(time.Now())
	s := &scanner{}
	h := serve(s, tr, x, nil) // production rules over demo data
	first := (*x.list.Load())[0]
	detail := "/sessions/view?tool=" + first.Tool + "&id=" + first.ID

	if rec := get(t, h, "GET", "/", "203.0.113.9:443"); rec.Code != http.StatusForbidden {
		t.Errorf("public address: %d, want 403", rec.Code)
	}
	if rec := get(t, h, "GET", detail, "192.168.1.20:5000"); rec.Code != http.StatusForbidden {
		t.Errorf("session detail from another LAN device: %d, want 403", rec.Code)
	}
	rec := get(t, h, "GET", "/sessions", "192.168.1.20:5000")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), first.ID) {
		t.Errorf("sessions list from another LAN device: %d, leaked=%v", rec.Code, strings.Contains(rec.Body.String(), first.ID))
	}
	if rec := get(t, h, "GET", detail, local); rec.Code != http.StatusOK {
		t.Errorf("session detail from this Mac: %d", rec.Code)
	}

	req := httptest.NewRequest("POST", "/sync", nil)
	req.RemoteAddr, req.Host, req.Header["Origin"] = local, "localhost:4777", []string{"https://evil.example"}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin sync: %d, want 403", rec.Code)
	}
}

func TestClassify(t *testing.T) {
	recent, old := time.Now().Add(-time.Hour), time.Now().Add(-72*time.Hour)
	cases := []struct {
		name    string
		w       Worktree
		verdict string
		reason  string
	}{
		{"dirty beats merged", Worktree{Modified: 1, Untracked: 2, PR: &PR{State: "MERGED"}}, "keep", "uncommitted: 1 modified, 2 untracked"},
		{"unpushed", Worktree{Unpushed: 3, LastCommit: old}, "keep", "3 commits exist only locally"},
		{"unpushed but in its PR", Worktree{Unpushed: 3, PR: &PR{State: "MERGED"}, PRRel: "behind"}, "merged", "merged: PR merged"},
		{"unpushed, PR diverged", Worktree{Unpushed: 1, PR: &PR{State: "MERGED"}, PRRel: "diverged"}, "keep", "1 commit exists only locally"},
		{"open draft", Worktree{PR: &PR{State: "OPEN", IsDraft: true}, PRRel: "same"}, "open", "draft PR; fully pushed"},
		{"in default, no PR", Worktree{InDefault: true}, "merged", "merged: no PR, HEAD already in default branch"},
		{"closed PR", Worktree{PR: &PR{State: "CLOSED"}, LastCommit: old}, "unmerged", "PR closed without merging"},
		{"pushed, recent", Worktree{RemoteBranch: true, LastCommit: recent}, "unmerged", "no PR; branch pushed · committed in the last 24h"},
		{"not on its own remote branch", Worktree{LastCommit: old}, "unmerged", "no PR; commits only on other remote branches"},
		// Content beats hashes: local work a remote already has is not a reason to keep.
		{"dirty, content in default", Worktree{Modified: 2, ContentRef: "origin/main", ContentInDefault: true}, "merged", "merged: every local change is already in origin/main"},
		{"unpushed, content in default", Worktree{Unpushed: 2, LastCommit: old, ContentRef: "origin/main", ContentInDefault: true}, "merged", "merged: every local change is already in origin/main"},
		{"dirty, content elsewhere", Worktree{Untracked: 1, LastCommit: old, ContentRef: "origin/v2"}, "unmerged", "no PR; local changes already on origin/v2"},
		{"unpushed, PR diverged, content in PR", Worktree{Unpushed: 1, PR: &PR{State: "MERGED"}, PRRel: "diverged", ContentRef: "abc123"}, "merged", "merged: PR merged; local changes already on abc123"},
		{"dirty, content in open PR", Worktree{Modified: 1, PR: &PR{State: "OPEN"}, ContentRef: "origin/feat"}, "open", "PR in review; fully pushed; local changes already on origin/feat"},
		// Uncommitted files are deleted with the worktree: Safe to delete only when they are in the default branch.
		{"HEAD in default, dirty, content on another branch", Worktree{Untracked: 1, InDefault: true, LastCommit: old, ContentRef: "origin/experiment"}, "unmerged", "no PR; local changes already on origin/experiment"},
		{"PR merged, dirty, content on its branch", Worktree{Modified: 1, PR: &PR{State: "MERGED"}, PRRel: "same", LastCommit: old, ContentRef: "origin/feat"}, "unmerged", "PR merged, but uncommitted changes are only on origin/feat, not in the default branch"},
		{"PR merged, dirty, content in default", Worktree{Modified: 1, PR: &PR{State: "MERGED"}, PRRel: "same", ContentRef: "origin/main", ContentInDefault: true}, "merged", "merged: PR merged; local changes already on origin/main"},
	}
	for _, c := range cases {
		w := c.w
		classify(&w)
		if w.Verdict != c.verdict || w.Reason != c.reason {
			t.Errorf("%s: got %s %q, want %s %q", c.name, w.Verdict, w.Reason, c.verdict, c.reason)
		}
	}
}

// Every reclaimable worktree's copyable command is agentyard remove, which
// re-checks it when it runs; a bare git command would skip those checks.
func TestJudgeRemoveCommands(t *testing.T) {
	quoted := `agentyard remove '/r/it'\''s here'`
	for _, w := range []*Worktree{
		{Path: "/r/it's here", Prunable: true},
		{Path: "/r/it's here", InDefault: true},
	} {
		judge("/r/repo", w)
		if !reclaimable(w.Verdict) || w.RemoveCmd != quoted {
			t.Errorf("%s: %q, want %q", w.Verdict, w.RemoveCmd, quoted)
		}
	}
	w := &Worktree{Path: "/r/wip", Modified: 1}
	judge("/r/repo", w)
	if w.RemoveCmd != "" {
		t.Errorf("keep got a remove command: %q", w.RemoveCmd)
	}
	// Dirty but proven to be in the default branch, or a detached HEAD's own
	// commits: reclaimable through the checked removal, which the command runs.
	for _, w := range []*Worktree{
		{Path: "/r/done", Modified: 1, InDefault: true, ContentRef: "origin/main", ContentInDefault: true},
		{Path: "/r/det", Branch: "(detached)", Unpushed: 2, ContentRef: "origin/main", ContentInDefault: true, headOnly: true},
	} {
		judge("/r/repo", w)
		if w.Verdict != "merged" || w.RemoveCmd != "agentyard remove "+w.Path {
			t.Errorf("checked removal %s: %s %q", w.Path, w.Verdict, w.RemoveCmd)
		}
	}
	// Covered elsewhere, HEAD in the default branch: not Safe to delete.
	w = &Worktree{Path: "/r/exp", Untracked: 1, InDefault: true, ContentRef: "origin/experiment"}
	judge("/r/repo", w)
	if w.Verdict != "unmerged" || w.RemoveCmd != "" {
		t.Errorf("dirty, content on another branch: %s %q", w.Verdict, w.RemoveCmd)
	}
	for _, force := range []bool{false, true} {
		if got := strings.Contains(strings.Join(removeArgs("/r/repo", w, force), " "), "--force"); got != force {
			t.Errorf("removeArgs force=%v gave --force=%v", force, got)
		}
	}
	// In use: no command at all.
	w = &Worktree{Path: "/r/busy", InDefault: true, InUse: []Use{{PID: 7, Command: "zsh"}}}
	judge("/r/repo", w)
	if w.Verdict != "inuse" || w.RemoveCmd != "" {
		t.Errorf("in use: %s %q", w.Verdict, w.RemoveCmd)
	}
	for _, w := range []*Worktree{
		{Path: "/r/gone", Prunable: true, Hazard: "folder is gone, but 1 commit is reachable only from its HEAD"},
		{Path: "/r/outer", InDefault: true, Hazard: "another git checkout sits in its ignored folder .worktrees/"},
	} {
		judge("/r/repo", w)
		if w.Verdict != "keep" || w.Reason != w.Hazard || w.RemoveCmd != "" {
			t.Errorf("hazard not kept: %s %q %q", w.Verdict, w.Reason, w.RemoveCmd)
		}
	}
	w = &Worktree{Path: "/r/env", InDefault: true, Ignored: []string{".env", "notes/"}}
	judge("/r/repo", w)
	if w.Verdict != "merged" || !strings.HasSuffix(w.Reason, "ignored files (non-artifacts backed up by agentyard remove): .env, notes/") {
		t.Errorf("ignored files not stated: %s %q", w.Verdict, w.Reason)
	}
}

func TestDeriveStatePrecedence(t *testing.T) {
	cases := []struct {
		name string
		pr   TrackedPR
		want string
		why  string
	}{
		{"queue beats everything", TrackedPR{QueuePosition: 1, IsDraft: true, Mergeable: "CONFLICTING"}, "In merge queue", "position 1"},
		{"draft beats conflicts", TrackedPR{IsDraft: true, Mergeable: "CONFLICTING"}, "Draft", "not ready for review"},
		{"conflicts beat failing checks", TrackedPR{MergeState: "DIRTY", Checks: CheckSummary{Failed: 1}}, "Conflicts", "rebase onto the base branch"},
		{"failing names", TrackedPR{Checks: CheckSummary{Failed: 2, Failing: []string{"lint", "test"}}}, "Checks failing", "lint, test"},
		{"failing count only", TrackedPR{Checks: CheckSummary{Failed: 2}}, "Checks failing", "2 failing"},
		{"changes requested", TrackedPR{ReviewDecision: "CHANGES_REQUESTED", ChangesBy: []string{"a", "b"}}, "Changes requested", "by a, b"},
		{"pending beats review", TrackedPR{ReviewDecision: "REVIEW_REQUIRED", Checks: CheckSummary{Pending: 3}}, "Checks running", "3 pending"},
		{"awaiting, nobody requested", TrackedPR{ReviewDecision: "REVIEW_REQUIRED"}, "Awaiting review", "no approval yet"},
		{"awaiting someone", TrackedPR{ReviewDecision: "REVIEW_REQUIRED", Waiting: []string{"jlee"}}, "Awaiting review", "waiting on jlee"},
		{"behind", TrackedPR{ReviewDecision: "APPROVED", MergeState: "BEHIND"}, "Behind base", "update the branch"},
		{"blocked", TrackedPR{MergeState: "BLOCKED"}, "Blocked", "branch protection not satisfied"},
		{"ready, approved", TrackedPR{ReviewDecision: "APPROVED", Approvers: []string{"priya"}, Mergeable: "MERGEABLE", MergeState: "CLEAN", Checks: CheckSummary{State: "SUCCESS", Passed: 3}}, "Ready to merge", "approved by priya"},
		{"no review rule, no evidence", TrackedPR{}, "Checks unconfirmed", "passing checks not confirmed"},
		{"no review rule, no merge evidence", TrackedPR{Checks: CheckSummary{State: "SUCCESS", Passed: 2}}, "Mergeability unknown", "GitHub has not confirmed this can merge"},
		{"no review rule, reviewer asked", TrackedPR{Waiting: []string{"jlee"}}, "Awaiting review", "waiting on jlee"},
		{"no review rule, blocked beats reviewer asked", TrackedPR{MergeState: "BLOCKED", Waiting: []string{"jlee"}}, "Blocked", "branch protection not satisfied"},
		{"no review rule, changes requested", TrackedPR{ChangesBy: []string{"a"}}, "Changes requested", "by a"},
		{"no check evidence", TrackedPR{ReviewDecision: "APPROVED"}, "Checks unconfirmed", "passing checks not confirmed"},
		{"no merge evidence", TrackedPR{ReviewDecision: "APPROVED", Checks: CheckSummary{State: "SUCCESS", Passed: 2}}, "Mergeability unknown", "GitHub has not confirmed this can merge"},
	}
	for _, c := range cases {
		pr := c.pr
		deriveState(&pr)
		if pr.State != c.want || pr.Why != c.why {
			t.Errorf("%s: got %s %q, want %s %q", c.name, pr.State, pr.Why, c.want, c.why)
		}
	}
}

func TestSummarize(t *testing.T) {
	now := time.Now()
	repos := []*Repo{
		{Path: "/x/old", Worktrees: []*Worktree{{Path: "/x/old/a", Folder: "/x/old", Verdict: "merged", SizeKB: 10, LastActive: now.Add(-48 * time.Hour)}}},
		{Path: "/x/none"},
		{Path: "/x/new", Worktrees: []*Worktree{
			{Path: "/w/b", Folder: "/w", Verdict: "keep", SizeKB: 5, LastActive: now.Add(-2 * time.Hour)},
			{Path: "/w/c", Folder: "/w", Verdict: "prunable", LastActive: now.Add(-time.Hour)},
		}},
	}
	snap, live := summarize(repos, now, time.Second)
	if len(snap.Repos) != 2 || snap.Repos[0].Path != "/x/new" {
		t.Fatalf("repos not filtered/sorted by activity: %v", snap.Repos)
	}
	if snap.Repos[0].Worktrees[0].Path != "/w/c" {
		t.Errorf("worktrees not newest first")
	}
	if snap.Total.Count != 3 || snap.Total.SizeKB != 15 || snap.Total.ReclaimKB != 10 || len(live) != 3 {
		t.Errorf("totals: %+v live=%d", snap.Total, len(live))
	}
	if len(snap.ByFolder) != 2 {
		t.Errorf("folders: %d", len(snap.ByFolder))
	}
}

func TestHostCheck(t *testing.T) {
	_, tr, x, _ := newDemo(time.Now())
	h := serve(&scanner{}, tr, x, nil)
	first := (*x.list.Load())[0]
	request := func(method, target, host string) int {
		req := httptest.NewRequest(method, target, nil)
		req.RemoteAddr, req.Host = local, host
		if method == "POST" {
			req.Header.Set("Origin", "http://"+host) // a rebound page is same-origin with itself
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	// DNS rebinding: attacker.example re-pointed at 127.0.0.1.
	for _, path := range []string{"/", "/prs", "/sessions", "/sessions/view?tool=" + first.Tool + "&id=" + first.ID, "/api.json", "/api/prs.json", "/api/status"} {
		if code := request("GET", path, "evil.example:4777"); code != http.StatusForbidden {
			t.Errorf("GET %s with a foreign Host: %d, want 403", path, code)
		}
	}
	if code := request("POST", "/sync", "evil.example:4777"); code != http.StatusForbidden {
		t.Errorf("POST /sync with a foreign Host: %d, want 403", code)
	}
	defer func(m string) { *flagMDNS = m }(*flagMDNS)
	*flagMDNS = "agentyard"
	for _, host := range []string{"localhost:4777", "LOCALHOST", "127.0.0.1:4777", "[::1]:4777", "192.168.1.5", "agentyard.local", "agentyard.local.:80"} {
		if code := request("GET", "/api/status", host); code != http.StatusOK {
			t.Errorf("Host %s: %d, want 200", host, code)
		}
	}
}

func TestClientIP(t *testing.T) {
	cases := map[string]bool{
		"[fe80::1%en0]:5000":     true, // link-local with a zone
		"[fe80::1]:5000":         true,
		"[::ffff:10.0.0.2]:5000": true,
		"192.168.1.20:5000":      true,
		"127.0.0.1:1":            true,
		"203.0.113.9:443":        false,
		"garbage":                false,
	}
	for remote, want := range cases {
		if got := isPrivate(remote); got != want {
			t.Errorf("isPrivate(%q) = %v, want %v", remote, got, want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "[::ffff:127.0.0.1]:5000"
	if !sessionsAllowed(r) {
		t.Error("IPv4-mapped loopback was refused the Sessions tab")
	}
}

func TestFirstFailedPollIsNotResults(t *testing.T) {
	defer func(f func(string, []string, any) error) { graphQL = f }(graphQL)
	graphQL = func(string, []string, any) error { return errors.New("gh api: exec: gh not found") }
	os.Remove(cachePath("prs.json"))
	tr := &prTracker{}
	for range 2 { // the second failure has a failed snapshot as prev
		tr.poll()
		snap := tr.snap.Load()
		if snap == nil || snap.Error == "" || !snap.At.IsZero() || len(snap.PRs) != 0 {
			t.Fatalf("failed first poll stored %+v; want an error with no sync time", snap)
		}
	}
	if _, err := os.Stat(cachePath("prs.json")); err == nil {
		t.Error("a failed poll was cached as results")
	}
	logs := captureLog(t)
	body := get(t, serve(&scanner{}, tr, &sessionIndex{byPath: map[string]*Session{}}, nil), "GET", "/prs", local).Body.String()
	if !strings.Contains(body, "No successful sync is available yet") || strings.Contains(body, "Showing results from") || strings.Contains(body, "Synced") {
		t.Errorf("/prs after a failed first poll claims results")
	}
	noRenderErrors(t, logs)
}

func TestCounted(t *testing.T) {
	if counted(1, "worktree", "worktrees") != "1 worktree" || counted(0, "worktree", "worktrees") != "0 worktrees" || counted(3, "worktree", "worktrees") != "3 worktrees" {
		t.Error("counted")
	}
}

func TestPagePlurals(t *testing.T) {
	logs := captureLog(t)
	snap, _ := summarize([]*Repo{{Path: "/x/solo", Worktrees: []*Worktree{{Path: "/x/solo-wt", Folder: "/x", Verdict: "merged", RemoveCmd: "git -C /x/solo worktree remove /x/solo-wt"}}}}, time.Now(), 0)
	snap.Errors = []string{"/x/other: fetch: boom"}
	s := &scanner{}
	s.snap.Store(snap)
	body := get(t, serve(s, &prTracker{}, &sessionIndex{byPath: map[string]*Session{}}, nil), "GET", "/", local).Body.String()
	for _, bad := range []string{"1 worktrees", "1 repositories"} {
		if strings.Contains(body, bad) {
			t.Errorf("/ says %q", bad)
		}
	}
	for _, want := range []string{">1 worktree<", "Couldn't refresh 1 repository.", `class="command-line" data-item data-key="/x/solo-wt"`} {
		if !strings.Contains(body, want) {
			t.Errorf("/ lacks %q", want)
		}
	}
	var buf bytes.Buffer
	sess := &Session{Tool: "claude", ID: "abc"}
	if err := page.ExecuteTemplate(&buf, "session-detail", map[string]any{"S": sess, "Msgs": []Message{{Role: "tools", Tools: 1}}}); err != nil {
		t.Fatal(err)
	}
	if d := buf.String(); !strings.Contains(d, "1 tool call<") || !strings.Contains(d, "Latest 1 message<") {
		t.Errorf("session detail plurals:\n%s", d)
	}
	noRenderErrors(t, logs)
}

func TestPageDetails(t *testing.T) {
	logs := captureLog(t)
	h, x := demoHandler(t)
	first := (*x.list.Load())[0]
	pages := map[string]struct{ want, not []string }{
		// Demo data never gets newer: no freshness clock to go stale.
		"/":         {[]string{`<span class="sr-only">Not available</span>`}, []string{`id="snapshot-time"`, `aria-label="Not available"`}},
		"/prs":      {[]string{`Needs action</span>`, `data-filter-field="org"`, `data-filter-field="repo"`, `id="filter-menu"`}, []string{`id="snapshot-time"`, `kpi-label">Blocked<`}},
		"/sessions": {[]string{"<noscript>", templateEscape(first.ResumeCmd()), `data-filter-field="tool"`, `data-filter-field="kind"`, `id="filter-menu"`}, nil},
	}
	for path, c := range pages {
		body := get(t, h, "GET", path, local).Body.String()
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("GET %s lacks %q", path, w)
			}
		}
		for _, n := range c.not {
			if strings.Contains(body, n) {
				t.Errorf("GET %s has %q", path, n)
			}
		}
	}
	// The Sessions count is in the nav on every tab, for viewers who may see sessions.
	_, tr, xs, _ := newDemo(time.Now())
	prod := serve(&scanner{}, tr, xs, nil)
	count := `>Sessions<span class="tab-count numeric">`
	if !strings.Contains(get(t, h, "GET", "/sessions", local).Body.String(), count) {
		t.Error("GET /sessions: no Sessions count")
	}
	for _, path := range []string{"/", "/prs"} { // /sessions in production would rescan the (empty) test home
		if !strings.Contains(get(t, prod, "GET", path, local).Body.String(), count) {
			t.Errorf("GET %s from this Mac: no Sessions count", path)
		}
		if strings.Contains(get(t, prod, "GET", path, "192.168.1.20:5000").Body.String(), count) {
			t.Errorf("GET %s from another device: Sessions count shown", path)
		}
	}
	// Outside demo, a snapshot time drives the stale notice.
	s := &scanner{}
	snap, _ := summarize(nil, time.Now(), 0)
	s.snap.Store(snap)
	if !strings.Contains(get(t, serve(s, &prTracker{}, xs, nil), "GET", "/", local).Body.String(), `id="snapshot-time"`) {
		t.Error("no snapshot time outside demo")
	}
	noRenderErrors(t, logs)
}

func TestAnchorIsUnique(t *testing.T) {
	a, b := anchor("/x/api.v2"), anchor("/x/api-v2")
	if a == b || a != anchor("/x/api.v2") || !strings.HasPrefix(a, "r-x-api-v2-") {
		t.Errorf("anchors %q and %q", a, b)
	}
}

// Removal controls render only for a viewer on this Mac, only on reclaimable
// worktrees, and the cleanup note stays truthful either way.
func TestPageRemoveControls(t *testing.T) {
	logs := captureLog(t)
	h, _ := demoHandler(t)
	s, _, _, _ := newDemo(time.Now())
	removable := 0
	for _, r := range s.snap.Load().Repos {
		for _, w := range r.Worktrees {
			if reclaimable(w.Verdict) {
				removable++
				if !strings.HasPrefix(w.RemoveCmd, "agentyard remove ") {
					t.Errorf("%s: command %q", w.Path, w.RemoveCmd)
				}
			}
		}
	}
	if removable == 0 {
		t.Fatal("demo lacks a reclaimable worktree")
	}
	const never = "Commands are copied, never run here."
	controls := []string{`id="remove-panel"`, `<button type="button" class="button remove-all" data-remove-all`, `class="button remove-all remove-safe" data-remove-safe`, `data-remove="`, `<meta name="agentyard-page-token"`, `id="remove-confirm"`}

	body := get(t, h, "GET", "/", local).Body.String()
	for _, w := range controls {
		if !strings.Contains(body, w) {
			t.Errorf("GET / from this Mac lacks %q", w)
		}
	}
	// One button in the table row and one in the phone card per reclaimable worktree.
	if got := strings.Count(body, ` data-remove="`); got != 2*removable {
		t.Errorf("%d Remove buttons for %d reclaimable worktrees", got, removable)
	}
	// Every reclaimable worktree has a command, and every command re-checks.
	if got := strings.Count(body, `<div class="command-line"`); got != removable || strings.Contains(body, "git -C ") {
		t.Errorf("%d cleanup commands for %d reclaimable worktrees", got, removable)
	}
	if strings.Contains(body, "--force") {
		t.Error("the page prints a --force command")
	}
	if strings.Contains(body, never) {
		t.Error("cleanup note still says commands are never run here")
	}

	for name, c := range map[string]struct{ path, remote string }{
		"another device": {"/", "192.168.1.20:5000"},
		"prs tab":        {"/prs", local},
	} {
		body := get(t, h, "GET", c.path, c.remote).Body.String()
		for _, w := range controls {
			if strings.Contains(body, w) {
				t.Errorf("%s: GET %s has %q", name, c.path, w)
			}
		}
	}
	other := get(t, h, "GET", "/", "192.168.1.20:5000").Body.String()
	if !strings.Contains(other, never) {
		t.Error("another device: cleanup note lost its wording")
	}
	noRenderErrors(t, logs)
}

func TestPageInUse(t *testing.T) {
	logs := captureLog(t)
	h, _ := demoHandler(t)
	body := get(t, h, "GET", "/", local).Body.String()
	for _, want := range []string{`data-option="inuse"`, `legend-item verdict-inuse`, `data-kpi="inuse">1`, `in use: Claude Code session &#34;Automated coding&#34;`, `in use: Dark mode design tokens`} {
		if !strings.Contains(body, want) {
			t.Errorf("demo lacks %q", want)
		}
	}
	for _, key := range []string{"wt-row", "wt-card"} {
		for _, tc := range []struct {
			verdict string
			use     Use
		}{
			{"inuse", Use{PID: 42, Command: "claude", Session: "live", Kind: "cli"}},
			{"keep", Use{PID: 43, Command: "zsh", Dir: "apps/web"}},
		} {
			w := &Worktree{Path: "/wt", Verdict: tc.verdict, InUse: []Use{tc.use}}
			var out bytes.Buffer
			if err := page.ExecuteTemplate(&out, key, map[string]any{"W": w, "Repo": &Repo{Path: "/repo"}, "Can": true}); err != nil {
				t.Fatal(err)
			}
			// The chip is for other verdicts; an In use row says it in its reason.
			chip := strings.Contains(out.String(), "usage-chip") && strings.Contains(out.String(), `title="in use:`)
			if strings.Contains(out.String(), `data-remove="`) || chip != (tc.verdict != "inuse") {
				t.Fatalf("usage row has remove, or a chip where it should not: %s", out.String())
			}
		}
	}
	noRenderErrors(t, logs)
}

func TestSummaryOffRoutes(t *testing.T) {
	h := serve(&scanner{}, &prTracker{}, &sessionIndex{}, nil)
	rec := get(t, h, "GET", "/summary", local)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "agentyard install") {
		t.Fatalf("off summary page: %d, missing setup panel", rec.Code)
	}
	for _, forbidden := range []string{`id="summarize"`, `class="summary-run-picker"`, `class="summary-project"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("off page contains %s", forbidden)
		}
	}
	rec = get(t, h, "POST", "/api/summary", local)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"state":"off"`) {
		t.Fatalf("off POST: %d %s", rec.Code, rec.Body)
	}
	rec = get(t, h, "GET", "/api/summary/status", local)
	var status map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || status["enabled"] != false || status["started"] != nil || status["latest"] != nil {
		t.Fatalf("off status: %d %s", rec.Code, rec.Body)
	}
}

func TestDemoSummaryRun(t *testing.T) {
	logs := captureLog(t)
	t.Setenv("PATH", t.TempDir()) // no provider process can supply the demo
	s, tr, x, demo := newDemo(time.Now())
	h := serve(s, tr, x, demo)
	latest := demo.summaries.latest.Load()
	old := demo.summaryRuns[1]
	if latest.Projects[0].Topics[0].Sessions[0].Note.Progress == old.Projects[0].Topics[0].Sessions[0].Note.Progress {
		t.Fatal("demo history repeats current progress under a different date")
	}
	body := get(t, h, "GET", "/summary", local).Body.String()
	if !strings.Contains(body, "Fix token refresh race in auth middleware") || !strings.Contains(body, `id="summarize"`) {
		t.Fatal("demo summary or action missing")
	}
	rec := get(t, h, "POST", "/api/summary", local)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"started"`) {
		t.Fatalf("start demo run: %d %s", rec.Code, rec.Body)
	}
	body = get(t, h, "GET", "/summary", local).Body.String()
	if !strings.Contains(body, "Summarizing…") || !strings.Contains(body, `aria-busy="true"`) || !strings.Contains(body, "Fix token refresh race") {
		t.Fatal("running page lost content or busy state")
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		var status struct {
			Running   bool      `json:"running"`
			Latest    time.Time `json:"latest"`
			LastError string    `json:"lastError"`
		}
		rec = get(t, h, "GET", "/api/summary/status", local)
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		if !status.Running {
			if status.Latest.IsZero() || !status.Latest.After(latest.At) || status.LastError != "" {
				t.Fatalf("demo did not finish: %s", rec.Body)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("demo run did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	noRenderErrors(t, logs)
}

func summaryRouteFixture(t *testing.T) (*summarizer, http.Handler, *summarySnapshot) {
	t.Helper()
	at := time.Date(2026, 11, 6, 7, 0, 0, 0, time.UTC)
	wait := "Approve the migration"
	snap := &summarySnapshot{At: at, Provider: "claude", Window: summaryWindow{Start: at.Add(-24 * time.Hour), End: at}, Projects: []*summarySnapshotProject{{Project: "private/repository", Topics: []*summarySnapshotTopic{
		{summaryTopic: summaryTopic{Name: "Migration", Status: "Ready for review", FirstSeen: at.Add(-72 * time.Hour), LastActive: time.Now().Add(-49 * time.Hour)}, CarriedOver: true, OpenDays: 3, IdleDays: 2, Sessions: []*summarySnapshotSession{{Tool: "codex", ID: "saved-session-id", Title: "Private migration title", Cwd: "/saved/worktree", Branch: "feature/migrate", PRURL: "https://github.com/private/repository/pull/9", PRNumber: 9, ResumeCmd: "saved exact resume command", Note: &summarySnapshotNote{State: "waiting_on_you", Progress: "<script>unsafe()</script>", Next: "Ship after approval", WaitsOn: &wait}, Subagents: []*summarySnapshotSession{{Tool: "claude", Title: "Reviewer", Progress: "Checked the migration"}}}}},
		{summaryTopic: summaryTopic{Name: "Hidden private topic"}, Hidden: true},
	}, Unsorted: []*summarySnapshotSession{{Tool: "claude", Title: "Unreadable note title", NotSummarized: true, ResumeCmd: "original resume"}}}}}
	s := &summarizer{enabled: true, provider: "claude", stateDir: t.TempDir(), now: func() time.Time { return at.Add(time.Hour) }}
	s.latest.Store(snap)
	if err := saveSummaryState(s.stateDir, s.historyName(at), snap); err != nil {
		t.Fatal(err)
	}
	h := serve(&scanner{}, &prTracker{}, &sessionIndex{}, nil, s)
	return s, h, snap
}

func TestSummaryPageAndHistory(t *testing.T) {
	logs := captureLog(t)
	s, h, snap := summaryRouteFixture(t)
	old := *snap
	old.At = snap.At.Add(-24 * time.Hour)
	old.Provider = "codex"
	old.Projects = []*summarySnapshotProject{{Project: "Earlier saved project", Topics: []*summarySnapshotTopic{{summaryTopic: summaryTopic{Name: "Earlier topic", Status: "Earlier progress"}}}}}
	failed := &summarySnapshot{At: snap.At.Add(time.Hour), Provider: "claude", Error: "Not logged in"}
	for _, run := range []*summarySnapshot{&old, failed} {
		if err := saveSummaryState(s.stateDir, s.historyName(run.At), run); err != nil {
			t.Fatal(err)
		}
	}
	s.runStatus = summaryRunStatus{Started: failed.At, LastError: failed.Error}
	body := get(t, h, "GET", "/summary", local).Body.String()
	for _, want := range []string{"Private migration title", "<template data-summary-detail>", "Ready for review", "Waiting on you", "Approve the migration", "Ship after approval", "Where it got to", "open since", `last active <time data-ago="words"`, `id="synced"`, ">2 days ago</time>", "saved exact resume command", "feature/migrate", "PR #9", "Checked the migration", "Unsorted sessions", "Not summarized", "Unreadable note title", "Not logged in", " · Failed", "&lt;script&gt;unsafe()&lt;/script&gt;"} {
		if !strings.Contains(body, want) {
			t.Errorf("summary missing %q", want)
		}
	}
	if strings.Contains(body, "Hidden private topic") || strings.Contains(body, "<script>unsafe()") {
		t.Fatal("hidden topic or raw HTML leaked")
	}
	body = get(t, h, "GET", "/summary?at="+old.At.Format(time.RFC3339Nano), local).Body.String()
	if !strings.Contains(body, "Earlier saved project") || strings.Contains(body, "Private migration title") || !strings.Contains(body, "Back to latest") {
		t.Fatal("history did not render saved content")
	}
	body = get(t, h, "GET", "/summary?at="+failed.At.Format(time.RFC3339Nano), local).Body.String()
	if !strings.Contains(body, "Not logged in") || !strings.Contains(body, "Private migration title") {
		t.Fatal("failed saved run did not retain previous successful content")
	}
	noRenderErrors(t, logs)
}

func TestSummaryAccessAndPost(t *testing.T) {
	s, h, snap := summaryRouteFixture(t)
	defer func(v bool) { *flagSessionsLAN = v }(*flagSessionsLAN)
	*flagSessionsLAN = false
	for _, path := range []string{"/summary", "/summary?at=" + snap.At.Format(time.RFC3339Nano)} {
		rec := get(t, h, "GET", path, lanPeer)
		body := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(body, "Sessions are available on this Mac only.") || !strings.Contains(body, `href="/summary"`) {
			t.Fatal("missing restricted page or nav")
		}
		for _, secret := range []string{"Private migration title", "private/repository", "saved-session-id", "saved exact resume command", "2026-11-06", "summary-run-picker", `content="claude"`} {
			// CSS class definitions are shared by all pages; check the picker element.
			if secret == "summary-run-picker" {
				secret = `<select class="summary-run-picker"`
			}
			if strings.Contains(body, secret) {
				t.Errorf("restricted page leaked %q", secret)
			}
		}
	}
	if rec := get(t, h, "GET", "/api/summary/status", lanPeer); rec.Code != 403 || strings.Contains(rec.Body.String(), "latest") {
		t.Fatal("status leaked")
	}
	*flagSessionsLAN = true
	if rec := get(t, h, "GET", "/api/summary/status", lanPeer); rec.Code != 200 {
		t.Fatal("sessions-lan did not allow status")
	}
	token := pageToken(t, h, local)
	for _, tc := range []struct {
		name, remote, origin, token string
		code                        int
	}{
		{"LAN", lanPeer, pageOrigin, token, 403},
		{"LAN CLI", lanPeer, "", "", 403},
		{"foreign origin", local, "https://evil.example", token, 403},
		{"missing token", local, pageOrigin, "", 403},
		{"wrong token", local, pageOrigin, token + "wrong", 403},
		{"browser", local, pageOrigin, token, 200},
		{"CLI", local, "", "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Joining an existing run isolates the HTTP guards from inference.
			s.mu.Lock()
			s.runStatus.Running = true
			s.mu.Unlock()
			req := httptest.NewRequest("POST", "/api/summary", strings.NewReader("ignored body"))
			req.RemoteAddr, req.Host = tc.remote, "localhost:4777"
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.token != "" {
				req.Header.Set(removeTokenHeader, tc.token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.code || (tc.code == 200 && !strings.Contains(rec.Body.String(), `"state":"running"`)) {
				t.Fatalf("POST: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestSummaryNeverRunAndStatus(t *testing.T) {
	s := &summarizer{enabled: true, provider: "codex", stateDir: t.TempDir()}
	h := serve(&scanner{}, &prTracker{}, &sessionIndex{}, nil, s)
	body := get(t, h, "GET", "/summary", local).Body.String()
	if !strings.Contains(body, "first summary") || !strings.Contains(body, `id="summarize"`) || strings.Contains(body, `<select class="summary-run-picker"`) {
		t.Fatal("never-run state incorrect")
	}
	at := time.Now().Truncate(time.Second)
	s.latest.Store(&summarySnapshot{At: at.Add(-time.Hour)})
	s.runStatus = summaryRunStatus{Started: at, Running: true, Sessions: 5, Summarized: 3, LastError: "example error"}
	rec := get(t, h, "GET", "/api/summary/status", local)
	var status map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if len(status) != 8 || status["enabled"] != true || status["provider"] != "codex" || status["running"] != true || status["sessions"] != float64(5) || status["summarized"] != float64(3) || status["lastError"] != "example error" || status["started"] != at.Format(time.RFC3339) || status["latest"] != at.Add(-time.Hour).Format(time.RFC3339) {
		t.Fatalf("wire status: %s", rec.Body)
	}
}

func TestSummaryStartsSavedRun(t *testing.T) {
	at := time.Date(2026, 11, 6, 9, 0, 0, 0, time.UTC)
	s := newTestSummarizer(t, &at, t.TempDir())
	h := serve(&scanner{}, &prTracker{}, &sessionIndex{}, nil, s)
	rec := get(t, h, "POST", "/api/summary", local)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"started"`) {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	waitSummary(t, s)
	snap := s.latest.Load()
	if snap == nil || !snap.Window.Start.Equal(at.Add(-24*time.Hour)) || !snap.Window.End.Equal(at) {
		t.Fatalf("wrong requested window: %+v", snap)
	}
	body := get(t, h, "GET", "/summary", local).Body.String()
	if !strings.Contains(body, "No sessions in this summary.") || !strings.Contains(body, `<select class="summary-run-picker"`) {
		t.Fatal("completed empty run missing saved-run context")
	}
}

func TestSummaryHistoryInvalidTimestamp(t *testing.T) {
	_, h, snap := summaryRouteFixture(t)
	for _, tc := range []struct {
		at   string
		code int
	}{
		{"not-a-time", http.StatusBadRequest},
		{snap.At.Add(-time.Hour).Format(time.RFC3339Nano), http.StatusNotFound},
	} {
		rec := get(t, h, "GET", "/summary?at="+tc.at, local)
		if rec.Code != tc.code {
			t.Fatalf("at=%q: %d, want %d", tc.at, rec.Code, tc.code)
		}
	}
}
