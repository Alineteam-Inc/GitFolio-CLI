package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPortfolioMarkdown(t *testing.T) {
	n := func(v int) *int { return &v }
	d := devTypeCache{Year: 2026, Detail: devType{Title: "SPRINTER", Description: "Ships fast.", HashTags: "#fast #steady",
		Position: "BACKEND", Agility: n(72), AgilityAI: n(75), Stability: n(60)}}
	u := techUsages{
		Languages: []techUsage{{Name: "Go", StartDate: "2025-03-02T10:00:00", EndDate: "2026-10-05T09:00:00", CareerMonths: n(20), ProjectCount: n(3)}},
		Libraries: []techUsage{{Name: "a|b", StartDate: "2026-01-01"}},
	}
	repos := []Repo{{ID: "t", Name: "tool"}, {ID: "a", Name: "app", Provider: "GITHUB", Namespace: "me/app"}, {ID: "e", Name: "empty"}}
	commits := []Commit{
		{Repo: "t", Hash: "3", Date: "2025-05-01T12:00:00Z", CreationType: creationHuman, Files: []FileStat{{Name: "x.py", Add: 3, Del: 1}}},
		{Repo: "a", Hash: "1", Date: "2026-09-01T12:00:00Z", CreationType: creationHuman, Files: []FileStat{{Name: "main.go", Add: 10, Del: 2, Created: true}}},
		{Repo: "a", Hash: "2", Date: "2026-09-02T12:00:00Z", CreationType: creationHumanCoAI, Files: []FileStat{{Name: "main.go", Add: 1200}, {Name: "README.md", Add: 5}}},
	}
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	doc := newPortfolio("en", now, portfolioSettings{}, d, repos, commits, nil)
	doc.stack = u
	got := doc.markdown()
	want := `# Development portfolio

Made by GitFolio from my git history on 2026-10-21. Repositories: 2, commits: 3, period: 2025-05 ~ 2026-09.

## Developer type

**SPRINTER** · main position Backend · 2026, by aline.team

Ships fast.

#fast #steady

| Score (out of 100) | Own work | Work with AI |
| --- | ---: | ---: |
| Dev Speed | 72 | 75 |
| Stability | 60 | - |
| Contribution | - | - |
| Adaptability | - | - |
| Consistency | - | - |

Type with AI: -

## Tech stack

From the first to the last commit of the repositories using each, as aline.team works it out.

| Kind | Name | Period | Months | Repositories |
| --- | --- | --- | ---: | ---: |
| Language | Go | 2025-03 ~ 2026-10 | 20 | 3 |
| Library | a\|b | 2026-01 ~ - | - | - |

## Featured projects

### app

GitHub me/app · 2026-09-01 ~ 2026-09-02

- Commits: 2 (with AI: 50%)
- Lines: +1,215 / -2, new files: 1
- Languages by changed lines: Go 100%

### tool

2025-05-01 ~ 2025-05-01

- Commits: 1 (with AI: 0%)
- Lines: +3 / -1, new files: 0
- Languages by changed lines: Python 100%
`
	if got != want {
		t.Errorf("portfolio =\n%s\nwant\n%s", got, want)
	}
	if got := newPortfolio("en", time.Now(), portfolioSettings{}, devTypeCache{}, nil, nil, nil).markdown(); strings.Contains(got, "##") {
		t.Errorf("an empty portfolio has sections:\n%s", got)
	}

	// As config portfolio sets it: who the user is first, a hidden repository gone with its commits, the
	// featured one with what it is and what was done, the other in a table, and nothing about AI.
	repos[0].Portfolio = repoPortfolio{Hidden: true}
	repos[1].Portfolio = repoPortfolio{Featured: true, Description: "The app.", Works: []string{"Sign-in", "Payments"}, WorksSet: true}
	repos = append(repos, Repo{ID: "w", Name: "web", Provider: "GITLAB", Namespace: "me/web"})
	commits = append(commits, Commit{Repo: "w", Hash: "4", Date: "2026-08-01T12:00:00Z", Message: "feat: never shown, not featured",
		CreationType: creationHuman, Files: []FileStat{{Name: "a.ts", Add: 2}}})
	doc = newPortfolio("en", now, portfolioSettings{Name: "Dev Kim", Headline: "Backend developer", Intro: "I build APIs.",
		ShareURL: "https://aline.team/s/abc", HideAI: true, FeaturedSet: true}, d, repos, commits, nil)
	doc.stack, doc.github = techUsages{}, "devkim"
	want = `# Dev Kim

**Backend developer**

I build APIs.

Made by GitFolio from my git history on 2026-10-21. Repositories: 2, commits: 3, period: 2026-08 ~ 2026-09.

[github.com/devkim](https://github.com/devkim) · Verified profile on aline.team: https://aline.team/s/abc

## Developer type

**SPRINTER** · main position Backend · 2026, by aline.team

Ships fast.

#fast #steady

| Score (out of 100) | |
| --- | ---: |
| Dev Speed | 72 |
| Stability | 60 |
| Contribution | - |
| Adaptability | - |
| Consistency | - |

## Featured projects

### app

GitHub me/app · 2026-09-01 ~ 2026-09-02

The app.

- Commits: 2
- Lines: +1,215 / -2, new files: 1
- Languages by changed lines: Go 100%

Main work:

- Sign-in
- Payments

## Other repositories

| Repository | Period | Main language | Commits |
| --- | --- | --- | ---: |
| web (GitLab me/web) | 2026-08 ~ 2026-08 | TypeScript | 1 |
`
	if got := doc.markdown(); got != want {
		t.Errorf("portfolio as set =\n%s\nwant\n%s", got, want)
	}
	for in, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -4321: "-4,321"} {
		if got := thousands(in); got != want {
			t.Errorf("thousands(%d) = %q, want %q", in, got, want)
		}
	}
}

// The page GitFolio prints reads its own Markdown and the same written by hand, and lets nothing run.
func TestPortfolioPage(t *testing.T) {
	md := "# Me & <you>\n\nIntro with **bold**, *it*, `a <b>`, [site](https://example.com) and [x](javascript:alert(1)).\n" +
		"Still the same paragraph.\n\n| Kind | Count |\n| --- | ---: |\n| a\\|b | 3 |\n\n- one\n- two\n\n1. first\n\n> quoted\n\n```\n<script>x</script>\n```\n\n---\n\n![me](me.png)\n<script>alert(1)</script>\n"
	got := portfolioPage("ko", md, "/home/me/cv")
	for _, want := range []string{
		`<html lang="ko">`, "<title>Me &amp; &lt;you&gt;</title>", `<base href="file:///home/me/cv/">`,
		"<h1>Me &amp; &lt;you&gt;</h1>",
		"<p>Intro with <strong>bold</strong>, <em>it</em>, <code>a &lt;b&gt;</code>, <a href=\"https://example.com\">site</a> and [x](javascript:alert(1)). Still the same paragraph.</p>",
		"<thead><tr><th>Kind</th><th class=\"num\">Count</th></tr></thead>", "<tr><td>a|b</td><td class=\"num\">3</td></tr>",
		"<ul>\n<li>one</li>\n<li>two</li>\n</ul>", "<ol>\n<li>first</li>\n</ol>", "<blockquote><p>quoted</p></blockquote>",
		"<pre><code>&lt;script&gt;x&lt;/script&gt;</code></pre>", "<hr>", `<img alt="me" src="me.png">`, "&lt;script&gt;alert(1)&lt;/script&gt;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("page has no %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<script>") {
		t.Errorf("page runs a script:\n%s", got)
	}
}

func TestPortfolio(t *testing.T) {
	f := &fakeAline{token: testToken, devType: map[string]any{"devTypeTitle": "KEEPER", "agilityStat": 50, "username": "Dev <Kim>",
		"agilityReasoning": "Commits on most days.", "userEmail": "dev@example.com"}}
	ts := httptest.NewServer(f.handler())
	defer ts.Close()
	t.Setenv("GITFOLIO_API_URL", ts.URL)
	t.Setenv("GITFOLIO_LANG", "en")
	defer func(i func() bool) { interactive = i }(interactive)
	interactive = func() bool { return false }
	var buf bytes.Buffer
	defer func(o, e io.Writer) { out, errOut = o, e }(out, errOut)
	out, errOut = &buf, &buf
	dir, work := t.TempDir(), t.TempDir()
	t.Chdir(work)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(saveCredentials(dir, Credentials{Token: testToken, Email: "dev@example.com", Server: ts.URL}))
	must(saveConfig(dir, Config{})) // automatic sync: no sync runs first
	must(saveRepos(dir, []Repo{{ID: "a", Name: "app", Provider: "GITHUB", Namespace: "me/app"}}))
	must(writeCommits(dir, []Commit{{Repo: "a", Hash: "1", Date: "2026-09-01T12:00:00Z", Message: "feat: start", CreationType: creationHuman,
		Files: []FileStat{{Name: "main.go", Add: 1}}}}))

	must(cmdPortfolio(dir, nil))
	md, err := os.ReadFile(filepath.Join(work, "portfolio.md"))
	must(err)
	for _, want := range []string{"# Dev <Kim>\n", "**KEEPER**", "| Dev Speed | 50 | - |", "| Language | Go | 2026-09 ~ 2026-09 | 0 | 1 |", "### app", "- Start\n"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("portfolio.md has no %q:\n%s", want, md)
		}
	}
	if err := cmdPortfolio(dir, nil); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("an existing portfolio was written over without asking: %v", err)
	}
	// --replace (a program that asked the user) writes over it in one step, leaving nothing beside it.
	must(os.WriteFile(filepath.Join(work, "portfolio.md"), []byte("edited"), 0o644))
	must(cmdPortfolio(dir, []string{"--replace"}))
	if md, _ := os.ReadFile(filepath.Join(work, "portfolio.md")); !strings.Contains(string(md), "**KEEPER**") {
		t.Errorf("--replace left:\n%s", md)
	}
	if left, _ := filepath.Glob(filepath.Join(work, "portfolio.md.*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if runtime.GOOS != "windows" { // a link is written through, and a file written over keeps its mode
		must(os.WriteFile(filepath.Join(work, "mine.md"), []byte("edited"), 0o600))
		must(os.Symlink(filepath.Join(work, "mine.md"), filepath.Join(work, "link.md")))
		must(cmdPortfolio(dir, []string{"link.md", "--replace"}))
		if fi, err := os.Lstat(filepath.Join(work, "link.md")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("the link was replaced: %v %v", fi, err)
		}
		if md, err := os.ReadFile(filepath.Join(work, "mine.md")); err != nil || !strings.Contains(string(md), "**KEEPER**") {
			t.Errorf("mine.md through the link:\n%s", md)
		}
		if fi, _ := os.Stat(filepath.Join(work, "mine.md")); fi.Mode().Perm() != 0o600 {
			t.Errorf("mine.md mode %v", fi.Mode())
		}
	}
	// For a program: the Markdown itself without a file, else the file written; and what is missing.
	v, err := jsonStdout(t, func() error { return cmdPortfolio(dir, []string{"--json"}) })
	if missing, _ := v["missing"].([]any); err != nil || !strings.Contains(fmt.Sprint(v["markdown"]), "**KEEPER**") || missing == nil || len(missing) != 0 {
		t.Errorf("portfolio --json = %v, %v", v, err)
	}
	v, err = jsonStdout(t, func() error { return cmdPortfolio(dir, []string{"cv.md", "--json"}) })
	if err != nil || v["path"] != filepath.Join(work, "cv.md") || v["format"] != "md" {
		t.Errorf("portfolio cv.md --json = %v, %v", v, err)
	}
	jsonOut = false
	for _, args := range [][]string{{"--from", "a.md", "b.md"}, {"--all"}, {"a.md", "b.md"}} {
		if err := cmdPortfolio(dir, args); err == nil || !strings.Contains(err.Error(), "Usage") {
			t.Errorf("portfolio %v: %v", args, err)
		}
	}

	if runtime.GOOS == "linux" { // other systems also look in their usual folders, where one may be
		path := os.Getenv("PATH")
		t.Setenv("CHROME_PATH", "")
		t.Setenv("PATH", "")
		if err := cmdPortfolio(dir, []string{"cv.pdf", "--json"}); errorCode(err) != "portfolioNoBrowser" {
			t.Errorf("a PDF without a browser: %v", err)
		}
		jsonOut = false
		t.Setenv("PATH", path) // the stand-in browser below runs cat
	}
	t.Setenv("CHROME_PATH", filepath.Join(work, "no-such-browser"))
	if err := cmdPortfolio(dir, []string{"cv.pdf"}); err == nil {
		t.Error("a PDF without a browser")
	}
	must(os.WriteFile(filepath.Join(work, "cv.pdf"), []byte("the old one"), 0o644)) // a PDF that fails leaves it
	if err := cmdPortfolio(dir, []string{"cv.pdf", "--replace"}); err == nil {
		t.Error("a PDF without a browser, with --replace")
	}
	if b, _ := os.ReadFile(filepath.Join(work, "cv.pdf")); string(b) != "the old one" {
		t.Errorf("a PDF that failed left %q", b)
	}
	if runtime.GOOS == "windows" {
		return // the stand-in browser below is a shell script
	}
	browser := filepath.Join(t.TempDir(), "chrome")
	must(os.WriteFile(browser, []byte("#!/bin/sh\nfor a; do case \"$a\" in --print-to-pdf=*) printf '%%PDF-1.4' > \"${a#--print-to-pdf=}\";; file:*) page=\"$a\";; esac; done\n"+
		"cat \"${page#file://}\" > \""+filepath.Join(work, "page.html")+"\"\n"), 0o755))
	t.Setenv("CHROME_PATH", browser)
	must(os.WriteFile(filepath.Join(work, "edited.md"), []byte("# My CV\n\nHand written.\n"), 0o644))
	must(cmdPortfolio(dir, []string{"--from", "edited.md"}))
	if pdf, err := os.ReadFile(filepath.Join(work, "edited.pdf")); err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Errorf("edited.pdf = %q, %v", pdf, err)
	}
	if page, _ := os.ReadFile(filepath.Join(work, "page.html")); !strings.Contains(string(page), "<h1>My CV</h1>") {
		t.Errorf("the browser printed:\n%s", page)
	}
	if left, _ := filepath.Glob(filepath.Join(work, "gitfolio-portfolio-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}

	// At a terminal with no file named, the format is asked: a wrong answer is asked again.
	defer func(r *bufio.Reader) { stdin = r }(stdin)
	interactive, stdin = func() bool { return true }, bufio.NewReader(strings.NewReader("docx\npdf\n"))
	must(cmdPortfolio(dir, nil))
	if _, err := os.Stat(filepath.Join(work, "portfolio.pdf")); err != nil || !strings.Contains(buf.String(), "Answer md or pdf") {
		t.Errorf("asked for pdf: %v\n%s", err, buf.String())
	}
	// That PDF is the page laid out here, not the Markdown printed: the name aline.team has, the type with
	// its picture and why a score is what it is. Nothing of the account but the name is kept for it.
	page, _ := os.ReadFile(filepath.Join(work, "page.html"))
	for _, want := range []string{"<h1>Dev &lt;Kim&gt;</h1>", `<svg class="art"`, "KEEPER type", "<small>Commits on most days.</small>", "<li>Start</li>"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page has no %s:\n%s", want, page)
		}
	}
	if kept, _ := os.ReadFile(filepath.Join(dir, devTypeFile)); bytes.Contains(kept, []byte("userEmail")) || !bytes.Contains(kept, []byte("agilityReasoning")) {
		t.Errorf("devtype.json keeps:\n%s", kept)
	}
}

// When aline.team cannot give the developer type, the portfolio goes without one: the type kept here may
// be another account's, last year's or in another language.
func TestPortfolioWithoutAnotherAccountsType(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", http.StatusServiceUnavailable) }))
	defer ts.Close()
	t.Setenv("GITFOLIO_API_URL", ts.URL)
	t.Setenv("GITFOLIO_LANG", "en")
	defer func(o, e io.Writer) { out, errOut = o, e }(out, errOut)
	out, errOut = io.Discard, io.Discard
	dir := t.TempDir()
	if err := saveCredentials(dir, Credentials{Token: testToken, Email: "dev@example.com", Server: ts.URL}); err != nil {
		t.Fatal(err)
	}
	other := devTypeCache{Year: time.Now().Year(), Account: "someone@else.example", Lang: "en", Detail: devType{Title: "ARCHITECT"}}
	if err := saveJSON(filepath.Join(dir, devTypeFile), other); err != nil {
		t.Fatal(err)
	}
	p, missing, err := portfolioOf(dir, "en", false)
	if md := p.markdown(); err != nil || strings.Contains(md, "ARCHITECT") || !slices.Contains(missing, "devType") {
		t.Errorf("portfolio with aline.team down: %v, missing %v\n%s", err, missing, md)
	}
}

// Ctrl-C while the browser prints stops it, not GitFolio: the folder with the page and the browser's
// profile is removed all the same.
func TestPrintPDFInterrupted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in browser is a shell script")
	}
	work := t.TempDir()
	browser := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(browser, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHROME_PATH", browser)
	go func() {
		time.Sleep(300 * time.Millisecond)
		p, _ := os.FindProcess(os.Getpid())
		p.Signal(os.Interrupt)
	}()
	start := time.Now()
	if err := printPDF("<p>x</p>", filepath.Join(work, "cv.pdf")); err == nil || time.Since(start) > 4*time.Second {
		t.Errorf("printPDF after Ctrl-C: %v after %v", err, time.Since(start))
	}
	if left, _ := filepath.Glob(filepath.Join(work, "gitfolio-portfolio-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// The page is drawn from the user's own words and commit messages: none of them runs or breaks out of
// where it is put, a hidden repository shows nowhere, and with AI turned off nothing tells of it.
func TestPortfolioPageDesign(t *testing.T) {
	n := func(v int) *int { return &v }
	d := devTypeCache{Year: 2026, Detail: devType{Title: "EXPLORER", Position: "FULLSTACK", HashTags: "#a #b", Agility: n(72), AgilityAI: n(81), TitleAI: "BUILDER"},
		More: devTypeMore{AgilityWhy: "Commits <often>.", AILeverage: "More new files with AI."}}
	repos := []Repo{{ID: "a", Name: "app<b>", Provider: "GITHUB", Namespace: "me/app"}, {ID: "s", Name: "secret-client"}, {ID: "o", Name: "old"}}
	repos[0].Portfolio = repoPortfolio{Featured: true, Description: "An <i>app</i>.", Works: []string{"<script>alert(1)</script>"}, WorksSet: true}
	repos[1].Portfolio = repoPortfolio{Hidden: true}
	commits := []Commit{
		{Repo: "a", Hash: "1", Date: "2025-11-03T12:00:00Z", CreationType: creationHumanCoAI, AIAgents: []string{"claude-code"}, Files: []FileStat{{Name: "main.go", Add: 90}, {Name: "x.sql", Add: 10}}},
		{Repo: "a", Hash: "2", Date: "2026-10-01T12:00:00Z", CreationType: creationHuman, Files: []FileStat{{Name: "main.go", Add: 5}}},
		{Repo: "s", Hash: "3", Date: "2020-01-01T12:00:00Z", CreationType: creationHuman, Files: []FileStat{{Name: "a.rb", Add: 500}}},
		{Repo: "o", Hash: "4", Date: "2024-02-01T12:00:00Z", CreationType: creationHuman, Files: []FileStat{{Name: "a.py", Add: 1}}},
	}
	set := portfolioSettings{Name: `Kim "</style><script>x()</script>`, Headline: "Dev & more", Intro: "<b>Hi</b>", ShareURL: "https://aline.team/s/a?b=1&c=2", FeaturedSet: true}
	p := newPortfolio("ko", time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC), set, d, repos, commits, nil)
	p.github = "devkim"
	p.stack = techUsages{Languages: []techUsage{{Name: "Go", StartDate: "2025-11-03T12:00:00", EndDate: "2026-10-01T12:00:00", CareerMonths: n(12)}}}
	page := p.page()
	for _, want := range []string{
		`<html lang="ko">`, "<h1>Kim &#34;&lt;/style&gt;&lt;script&gt;x()&lt;/script&gt;</h1>", "Dev &amp; more", "&lt;b&gt;Hi&lt;/b&gt;",
		`href="https://aline.team/s/a?b=1&amp;c=2"`, `href="https://github.com/devkim"`, "주 포지션 풀스택", "<small>Commits &lt;often&gt;.</small>",
		"AI 81", "BUILDER", "app&lt;b&gt;", "An &lt;i&gt;app&lt;/i&gt;.", "<li>&lt;script&gt;alert(1)&lt;/script&gt;</li>", "Go 90%", "2025.11 – 진행 중",
		"<b>1개(33%)</b>", "Claude Code", "More new files with AI.", "<td>old</td>", "1년", "개발 속도",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page has no %s", want)
		}
	}
	for _, not := range []string{"<script", "secret-client", "Ruby", "2020", "+105"} {
		if strings.Contains(page, not) {
			t.Errorf("page has %s", not)
		}
	}
	if i := strings.Index(page, "</style>"); i < 0 || strings.Contains(page[:i], "<script") || strings.Count(page, "</style>") != 1 {
		t.Errorf("the name leaves the style:\n%s", page[:min(len(page), 900)])
	}
	if t.Failed() {
		t.Logf("page:\n%s", page[strings.Index(page, "<body>"):])
	}

	p.set.HideAI = true
	if body := p.page(); strings.Contains(body[strings.Index(body, "<body>"):], "AI") || strings.Contains(body, "BUILDER") || strings.Contains(body, "Claude") {
		t.Errorf("with AI off the page tells of it:\n%s", body[strings.Index(body, "<body>"):])
	}
	// Nothing collected yet: a page all the same, without a chart of nothing.
	if page := newPortfolio("en", time.Now(), portfolioSettings{}, devTypeCache{}, nil, nil, nil).page(); strings.Contains(page, "<svg") || !strings.Contains(page, "About this document") {
		t.Errorf("an empty page:\n%s", page[strings.Index(page, "<body>"):])
	}
}

// config portfolio: what it takes and refuses, and what a program reads back after each change.
func TestConfigPortfolio(t *testing.T) {
	t.Setenv("GITFOLIO_LANG", "en")
	defer func(o, e io.Writer) { out, errOut = o, e; jsonOut = false }(out, errOut)
	out, errOut = io.Discard, io.Discard
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	day := func(ago int) string { return time.Now().AddDate(0, 0, -ago).UTC().Format(time.RFC3339) }
	must(saveCredentials(dir, Credentials{Token: testToken, Email: "dev@example.com"}))
	must(saveJSON(filepath.Join(dir, devTypeFile), devTypeCache{Account: "dev@example.com", More: devTypeMore{Username: "Dev Kim"}}))
	root, _ := filepath.Abs("/r") // a path as each system writes one: a repository is named by its path too
	var repos []Repo
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		repos = append(repos, Repo{ID: id, Name: id, Path: filepath.Join(root, id)})
	}
	must(saveRepos(dir, repos))
	var commits []Commit
	for id, n := range map[string]int{"a": 5, "b": 4, "c": 3, "d": 2} { // e has none; d the fewest
		for i := range n {
			commits = append(commits, Commit{Repo: id, Hash: fmt.Sprint(id, i), Date: day(i + 1), Message: fmt.Sprintf("feat(%s): thing %d.\n\nbody", id, i),
				CreationType: creationHuman, Files: []FileStat{{Name: "x.go", Add: 10 * (i + 1)}}})
		}
	}
	must(writeCommits(dir, commits))
	type view = portfolioView
	run := func(args ...string) (v view, err error) {
		t.Helper()
		m, err := jsonStdout(t, func() error { // under the lock, as gitfolio config runs: it takes none itself
			return withLock(dir, func() error { return cmdConfig(dir, append([]string{"portfolio", "--json"}, args...)) })
		})
		if err != nil {
			return v, err
		}
		b, _ := json.Marshal(m)
		must(json.Unmarshal(b, &v))
		return v, nil
	}
	featured := func(v view) (s string) {
		for _, r := range v.Repositories {
			if r.Featured {
				s += r.Name
			}
		}
		return s
	}

	v, err := run()
	must(err)
	if none := portfolioSettingsOf(t.TempDir(), Config{}, nil, nil); none.Name != "" || none.NameFromAlineTeam {
		t.Errorf("no developer type kept, yet a name of aline.team's: %+v", none)
	}
	if v.Name != "Dev Kim" || !v.NameFromAlineTeam || !v.ShowAI || !v.FeaturedAuto || featured(v) != "abc" || v.Limits["intro"] != 300 || len(v.Repositories) != 5 {
		t.Errorf("before any setting: %+v", v)
	}
	if r := v.Repositories[0]; r.Path != filepath.Join(root, "a") || r.Commits != 5 || r.LastCommit == "" || !r.WorksAuto || !slices.Equal(r.Works, []string{"Thing 2", "Thing 3", "Thing 4"}) {
		t.Errorf("a: %+v", r) // the largest three that add something, the latest first
	}
	if r := v.Repositories[3]; r.Works == nil || len(r.Works) != 0 || !r.WorksAuto {
		t.Errorf("d, not featured, has works picked: %+v", r)
	}

	// The first one chosen keeps the three picked until then: the page changes by that one alone.
	if v, err = run("feature", filepath.Join(root, "d"), "on"); err != nil || featured(v) != "abcd" || v.FeaturedAuto {
		t.Errorf("feature d on: %+v, %v", v, err)
	}
	if v, err = run("feature", "a", "off"); err != nil || featured(v) != "bcd" {
		t.Errorf("feature a off: %+v, %v", v, err)
	}
	if v, err = run("hide", "b", "on"); err != nil || featured(v) != "cd" || !v.Repositories[1].Hidden {
		t.Errorf("hide b on: %+v, %v", v, err)
	}
	if v, err = run("works", "c", " Sign-in  flow ", ""); err != nil || !slices.Equal(v.Repositories[2].Works, []string{"Sign-in flow"}) || v.Repositories[2].WorksAuto {
		t.Errorf("works c: %+v, %v", v.Repositories[2], err)
	}
	if v, err = run("works", "c"); err != nil || len(v.Repositories[2].Works) != 0 || v.Repositories[2].WorksAuto {
		t.Errorf("works c, none: %+v, %v", v.Repositories[2], err)
	}
	if v, err = run("works", "c", "--auto"); err != nil || len(v.Repositories[2].Works) != 3 || !v.Repositories[2].WorksAuto {
		t.Errorf("works c --auto: %+v, %v", v.Repositories[2], err)
	}
	if v, err = run("describe", "c", "The", "c", "tool."); err != nil || v.Repositories[2].Description != "The c tool." {
		t.Errorf("describe c: %+v, %v", v.Repositories[2], err)
	}
	if v, err = run("describe", "c", ""); err != nil || v.Repositories[2].Description != "" {
		t.Errorf("describe c, emptied: %+v, %v", v.Repositories[2], err)
	}
	if v, err = run("name", "Kim"); err != nil || v.Name != "Kim" || v.NameFromAlineTeam {
		t.Errorf("name: %+v, %v", v, err)
	}
	if v, err = run("name", "--reset"); err != nil || v.Name != "Dev Kim" || !v.NameFromAlineTeam {
		t.Errorf("name --reset: %+v, %v", v, err)
	}
	if v, err = run("headline", "Backend developer"); err != nil || v.Headline != "Backend developer" {
		t.Errorf("headline: %+v, %v", v, err)
	}
	if v, err = run("intro", "I build\nAPIs."); err != nil || v.Intro != "I build APIs." {
		t.Errorf("intro: %+v, %v", v, err)
	}
	if v, err = run("show-ai", "off"); err != nil || v.ShowAI {
		t.Errorf("show-ai off: %+v, %v", v, err)
	}
	if v, err = run("share-url", "https://aline.team/s/abc"); err != nil || v.ShareURL != "https://aline.team/s/abc" {
		t.Errorf("share-url: %+v, %v", v, err)
	}
	for _, u := range []string{"http://aline.team/s/abc", "https://aline.team.evil.example/s", "https://evil.example/aline.team", "https://x@evil.example", "javascript:alert(1)"} {
		if _, err := run("share-url", u); errorCode(err) != "shareUrlNotAlineTeam" || strings.Contains(err.Error(), "gitfolio") {
			t.Errorf("share-url %s: %v", u, err)
		}
	}
	if v, err = run("share-url", ""); err != nil || v.ShareURL != "" {
		t.Errorf("share-url, emptied: %+v, %v", v, err)
	}
	for code, args := range map[string][]string{
		"portfolioTooLong":      {"headline", strings.Repeat("가", 61)},
		"portfolioTooManyWorks": {"works", "c", "1", "2", "3", "4", "5"},
		"notRegistered":         {"hide", "/r/none", "on"},
		"usage":                 {"hide", "c", "maybe"},
		"didYouMeanWord":        {"headlin", "x"},
	} {
		if _, err := run(args...); errorCode(err) != code {
			t.Errorf("config portfolio %v: %v, want %s", args, err, code)
		}
	}
	if _, err := run("works", "c", strings.Repeat("x", 101)); errorCode(err) != "portfolioTooLong" {
		t.Errorf("a work too long: %v", err)
	}
	// What was refused changed nothing, and what was set is what the portfolio reads.
	cfg, _ := loadConfig(dir)
	repos, _ = loadRepos(dir)
	if s := cfg.Portfolio; s.Headline != "Backend developer" || !s.HideAI || !s.FeaturedSet || repos[2].Portfolio.Works != nil || !repos[1].Portfolio.Hidden {
		t.Errorf("saved: %+v, %+v", s, repos)
	}
	jsonOut = false
	must(cmdConfig(dir, []string{"portfolio"})) // as text
}

func TestGithubLoginOfPortfolio(t *testing.T) {
	creds := Credentials{Email: "me@example.com", Verified: []string{"me@example.com", "123+devkim@users.noreply.github.com"}}
	for want, emails := range map[string][]string{
		"devkim": {"me@example.com", "123+devkim@users.noreply.github.com"},
		"":       {"me@example.com", "9+other@users.noreply.github.com", "old@users.noreply.github.com", "1-x@users.noreply.gitlab.com"}, // not verified, or not GitHub's numbered address
	} {
		if got := githubLogin(Config{Emails: emails}, creds); got != want {
			t.Errorf("githubLogin(%v) = %q, want %q", emails, got, want)
		}
	}
}

// What AI tools get of the portfolio follows config ai: not who the user is, not what the user wrote of
// a repository they see under another name, and no work picked from messages they may not read.
func TestPortfolioForAITools(t *testing.T) {
	f := &fakeAline{token: testToken, devType: map[string]any{"devTypeTitle": "KEEPER", "username": "Dev Kim"}}
	ts := httptest.NewServer(f.handler())
	defer ts.Close()
	t.Setenv("GITFOLIO_API_URL", ts.URL)
	t.Setenv("GITFOLIO_LANG", "en")
	defer func(o, e io.Writer) { out, errOut = o, e }(out, errOut)
	out, errOut = io.Discard, io.Discard
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(saveCredentials(dir, Credentials{Token: testToken, Email: "dev@example.com", Server: ts.URL, Verified: []string{"1+devkim@users.noreply.github.com"}}))
	must(saveConfig(dir, Config{Emails: []string{"1+devkim@users.noreply.github.com"},
		Portfolio: portfolioSettings{Headline: "Backend developer", ShareURL: "https://aline.team/s/abc"}}))
	must(saveRepos(dir, []Repo{
		{ID: "a", Name: "acme-billing", AI: aiExposure{Name: anonymousName}, Portfolio: repoPortfolio{Description: "Billing for Acme."}},
		{ID: "b", Name: "open", Portfolio: repoPortfolio{Description: "An open tool."}},
		{ID: "c", Name: "read", AI: aiExposure{Messages: "subjects"}},
	}))
	var commits []Commit
	for _, id := range []string{"a", "b", "c"} {
		commits = append(commits, Commit{Repo: id, Hash: id, Date: "2026-09-01T12:00:00Z", Message: "feat: " + id + "-secret-work", CreationType: creationHuman,
			Files: []FileStat{{Name: "main.go", Add: 1}}})
	}
	must(writeCommits(dir, commits))
	p, _, err := portfolioOf(dir, "en", true)
	must(err)
	md := p.markdown()
	for _, not := range []string{"Dev Kim", "devkim", "aline.team/s/abc", "acme", "Billing for Acme", "a-secret-work", "b-secret-work"} {
		if strings.Contains(md, not) {
			t.Errorf("AI tools read %q:\n%s", not, md)
		}
	}
	for _, want := range []string{"**Backend developer**", "### Repository 1", "An open tool.", "- C-secret-work"} {
		if !strings.Contains(md, want) {
			t.Errorf("AI tools do not read %q:\n%s", want, md)
		}
	}
	p, _, err = portfolioOf(dir, "en", false) // the user's own: all of it
	must(err)
	md = p.markdown()
	for _, want := range []string{"# Dev Kim", "github.com/devkim", "aline.team/s/abc", "### acme-billing", "Billing for Acme.", "- A-secret-work"} {
		if !strings.Contains(md, want) {
			t.Errorf("the portfolio has no %q:\n%s", want, md)
		}
	}
}

// More repositories than two pages hold: the table lists the ones with the most commits, and counts the rest.
func TestPortfolioPageCountsTheRest(t *testing.T) {
	var repos []Repo
	var commits []Commit
	for i := range 3 + othersShown + 2 { // three are featured, and two more than the table lists
		id := fmt.Sprint("r", i)
		repos = append(repos, Repo{ID: id, Name: id})
		for j := range 20 - i {
			commits = append(commits, Commit{Repo: id, Hash: fmt.Sprint(id, j), Date: "2026-09-01T12:00:00Z", CreationType: creationHuman})
		}
	}
	page := newPortfolio("en", time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), portfolioSettings{}, devTypeCache{}, repos, commits, nil).page()
	last, left := fmt.Sprint("<td>r", 3+othersShown-1, "</td>"), fmt.Sprint("<td>r", 3+othersShown, "</td>")
	rest := fmt.Sprintf("and 2 more repositories with %d commits", 20-(3+othersShown)+20-(3+othersShown+1))
	if !strings.Contains(page, last) || strings.Contains(page, left) || !strings.Contains(page, rest) {
		t.Errorf("the table of other repositories lacks %s, has %s, or does not say %q:\n%s", last, left, rest, page[strings.Index(page, "<table>"):])
	}
}
