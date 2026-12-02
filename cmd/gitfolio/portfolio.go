package main

import (
	"cmp"
	"context"
	"fmt"
	"html"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const portfolioUsage = "gitfolio portfolio [file.md|file.pdf] [--from file.md] [--replace] [--json]"

// cmdPortfolio writes the user's portfolio from their git history: the developer type and tech stack
// periods aline.team works out, and the repositories as collected on this computer, as config portfolio
// sets it. Markdown, to edit into a real portfolio, or a PDF laid out here (page) and printed with a
// Chrome-family browser: by the file's name, else asked at a terminal (Markdown elsewhere). --from
// prints a Markdown file instead (one written here and edited, say), as it reads.
// With --json and no file, the Markdown itself is printed, for a program to show and save.
func cmdPortfolio(dir string, args []string) error {
	jsonMode(args)
	args = withoutJSON(args)
	lang := detectLang(os.Getenv)
	var out, from string
	replace := false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--from" && i+1 < len(args):
			i++
			from = args[i]
		case args[i] == "--replace":
			replace = true
		case !strings.HasPrefix(args[i], "-") && out == "":
			out = args[i]
		default:
			return wrongWord("portfolio", args[i], []string{"--from", "--replace"}, portfolioUsage)
		}
	}
	var missing []string
	switch {
	case out != "":
	case from != "":
		out = strings.TrimSuffix(from, filepath.Ext(from)) + ".pdf"
	case jsonOut:
		p, missing, err := portfolioOf(dir, lang, false)
		if err != nil {
			return err
		}
		return printJSON(map[string]any{"markdown": p.markdown(), "missing": missing})
	case interactive() && askPDF(lang):
		out = "portfolio.pdf"
	default:
		out = "portfolio.md"
	}
	pdf := strings.EqualFold(filepath.Ext(out), ".pdf")
	if from != "" && !pdf {
		return failure("usage", portfolioUsage)
	}
	out, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	dest := out
	if real, err := filepath.EvalSymlinks(out); err == nil {
		dest = real // a link: the file it points to is written, not the link replaced
	}
	if _, err := os.Stat(out); err == nil && !replace { // never over an edited portfolio unasked
		if !interactive() {
			return failure("portfolioExists", tildePath(out))
		}
		if !askYesNo(lang, "portfolioOverwrite", false, tildePath(out)) {
			return nil
		}
	}
	var md, base string
	var p portfolioDoc
	if from != "" {
		b, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		md = string(b)
		if base, err = filepath.Abs(filepath.Dir(from)); err != nil { // its pictures are found next to it
			return err
		}
	} else if p, missing, err = portfolioOf(dir, lang, false); err != nil {
		return err
	}
	format, saved := "md", "portfolioSaved"
	if pdf {
		format, saved = "pdf", "portfolioSavedPDF"
		page := p.page()
		if from != "" {
			page = portfolioPage(lang, md, base)
		}
		err = printPDF(page, dest)
	} else {
		md = p.markdown()
		mode := os.FileMode(0o644)
		if st, err := os.Stat(dest); err == nil {
			mode = st.Mode().Perm() // one written over keeps who may read it
		}
		if err = writeFile(dest, []byte(md)); err == nil { // in one step, as the PDF: one that fails leaves the old file
			err = os.Chmod(dest, mode)
		}
	}
	if err != nil {
		return err
	}
	if jsonOut {
		if missing == nil { // --from: printed as it is
			missing = []string{}
		}
		return printJSON(map[string]any{"path": out, "format": format, "missing": missing})
	}
	say(lang, saved, tildePath(out))
	return nil
}

// askPDF asks which format to write when no file is named: Markdown (the default) or PDF.
func askPDF(lang string) bool {
	for {
		switch strings.ToLower(prompt(tr(lang, "portfolioAsk"))) {
		case "", "md", "m", "markdown", "1":
			return false
		case "pdf", "p", "2":
			return !stdinClosed
		}
		if stdinClosed {
			return false
		}
		notice(tr(lang, "portfolioFormat"))
	}
}

// portfolioOf is the portfolio as config portfolio sets it. In local mode the statistics go first, as
// for gitfolio stats. A part it has nothing for now is left out, and named in missing: "devType"
// (aline.team could not give one, or has none yet), "techStack" (none, or without the dependencies,
// which could not be read). For AI tools (ai) the repositories are as config ai lets them see them:
// who the user is stays out, and so does what the user wrote of a repository shown under another
// name, and the work picked from its commit messages unless they may see those.
func portfolioOf(dir, lang string, ai bool) (p portfolioDoc, missing []string, err error) {
	c, err := newClient(dir)
	if err != nil {
		return p, nil, err
	}
	if !c.ensureLogin() {
		return p, nil, failure("loginFirst")
	}
	local, err := sendIfLocal(dir, lang, c)
	if err != nil {
		return p, nil, err
	}
	repos, commits, err := loadRepoCommits(dir)
	if err != nil {
		return p, nil, err
	}
	cfg, err := loadConfig(dir)
	if err != nil {
		return p, nil, err
	}
	set := cfg.Portfolio
	if ai {
		repos = aiView(lang, repos)
		for i := range repos {
			f := &repos[i].Portfolio
			if repos[i].AI.Name != "" {
				f.Description, f.Works, f.WorksSet = "", nil, true
			} else if repos[i].AI.Messages == "" && !f.WorksSet {
				f.WorksSet = true
			}
		}
		set.Name, set.ShareURL = "", ""
	}
	missing = []string{}
	d, _, err := devTypeNow(dir, lang, c, local)
	if err != nil { // what was kept may be another account's, last year's or in another language
		warn(lang, "portfolioNoType", err)
		d = devTypeCache{}
	}
	if d.Detail.Title == "" {
		missing = append(missing, "devType")
	}
	deps, err := loadDeps(dir)
	if err != nil {
		warn(lang, "portfolioNoStack", err)
	}
	p = newPortfolio(lang, time.Now(), set, d, repos, commits, deps) // the stack of the repositories shown
	if !ai {
		p.name, p.github = cmp.Or(set.Name, d.More.Username), githubLogin(cfg, c.creds)
	}
	if u := p.stack; err != nil || len(u.Languages)+len(u.Frameworks)+len(u.Libraries) == 0 {
		missing = append(missing, "techStack")
	}
	return p, missing, nil
}

// portfolioDoc is what the portfolio shows: the repositories not hidden from it (config portfolio hide)
// and everything counted from their commits alone, the featured ones apart from the others.
type portfolioDoc struct {
	lang             string
	now              time.Time
	set              portfolioSettings
	name, github     string // who the user is: the name set or aline.team's, and the GitHub account
	d                devTypeCache
	stack            techUsages
	featured, others []portfolioEntry // the latest work first
	commits, ai      int              // commits, and those made with AI tools
	first, last      time.Time
	months           []int          // commits per month, from first's month to last's
	lines            map[string]int // changed lines per language
	agents           map[string]int // commits per AI agent
}

type portfolioEntry struct {
	r     Repo
	s     repoStatus
	works []string // of a featured one
}

func newPortfolio(lang string, now time.Time, set portfolioSettings, d devTypeCache, repos []Repo, commits []Commit, deps []Dependency) portfolioDoc {
	p := portfolioDoc{lang: lang, now: now, set: set, name: set.Name, d: d, lines: map[string]int{}, agents: map[string]int{}}
	repos = slices.DeleteFunc(slices.Clone(repos), func(r Repo) bool { return r.Portfolio.Hidden })
	p.stack = localStack(repos, repoTechsOf(repos, commits, deps))
	by := commitsByRepo(commits)
	stats := map[string]repoStatus{}
	perMonth := map[int]int{}
	monthOf := func(t time.Time) int { return t.Local().Year()*12 + int(t.Local().Month()) - 1 }
	var list []portfolioEntry
	for _, r := range repos {
		s := statusOf(r, by[r.ID], nil, syncState{})
		if stats[r.ID] = s; s.commits == 0 {
			continue
		}
		list = append(list, portfolioEntry{r: r, s: s})
		p.commits += s.commits
		p.ai += s.ai
		if p.first.IsZero() || s.first.Before(p.first) {
			p.first = s.first
		}
		if s.last.After(p.last) {
			p.last = s.last
		}
		for l, n := range s.lines {
			p.lines[l] += n
		}
		for a, n := range s.agents {
			p.agents[a] += n
		}
		for _, c := range by[r.ID] {
			if t, err := time.Parse(time.RFC3339, c.Date); err == nil {
				perMonth[monthOf(t)]++
			}
		}
	}
	if p.commits > 0 {
		for m := monthOf(p.first); m <= monthOf(p.last); m++ {
			p.months = append(p.months, perMonth[m])
		}
	}
	slices.SortStableFunc(list, func(a, b portfolioEntry) int { return b.s.last.Compare(a.s.last) })
	pick := pickFeatured(set, repos, stats, now)
	for _, e := range list {
		if !pick[e.r.ID] {
			p.others = append(p.others, e)
			continue
		}
		if e.works = e.r.Portfolio.Works; !e.r.Portfolio.WorksSet {
			e.works = autoWorks(by[e.r.ID])
		}
		p.featured = append(p.featured, e)
	}
	return p
}

// pickFeatured are the repositories the portfolio features, by ID: the ones the user chose, or, until
// one is chosen, the three with the most commits, those worked on in the last year first.
func pickFeatured(set portfolioSettings, repos []Repo, stats map[string]repoStatus, now time.Time) map[string]bool {
	pick := map[string]bool{}
	var shown []Repo
	for _, r := range repos {
		switch {
		case r.Portfolio.Hidden || stats[r.ID].commits == 0:
		case !set.FeaturedSet:
			shown = append(shown, r)
		case r.Portfolio.Featured:
			pick[r.ID] = true
		}
	}
	recent := func(r Repo) int {
		if now.Sub(stats[r.ID].last) < 365*24*time.Hour {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(shown, func(a, b Repo) int {
		return cmp.Or(cmp.Compare(recent(a), recent(b)), cmp.Compare(stats[b.ID].commits, stats[a.ID].commits))
	})
	for _, r := range shown[:min(len(shown), 3)] {
		pick[r.ID] = true
	}
	return pick
}

// featureSubject is the subject of a commit that adds something: "feat(api): ...", or one starting with
// such a verb, in the three languages GitFolio speaks.
var featureSubject = regexp.MustCompile(`(?i)^(?:feat(?:ure)?(?:\([^)]*\))?!?:\s*(.+)|((?:add|adds|added|implement|implements|implemented|introduce|introduces|support|supports)\s.+|.*(?:추가|구현|도입|지원|追加|実装|導入|対応).*))$`)

// autoWorks picks up to three things done in a repository from its commit messages as stored (blocked
// words masked): the subjects of the largest commits that add something, the latest first.
func autoWorks(commits []Commit) []string {
	type work struct {
		text string
		size int
		date string
	}
	var found []work
	seen := map[string]bool{}
	for _, c := range commits {
		subject, _, _ := strings.Cut(strings.TrimSpace(c.Message), "\n")
		m := featureSubject.FindStringSubmatch(strings.TrimSpace(subject))
		if m == nil {
			continue
		}
		r := []rune(strings.TrimRight(strings.TrimSpace(cmp.Or(m[1], m[2])), "."))
		if len(r) == 0 || seen[strings.ToLower(string(r))] {
			continue
		}
		seen[strings.ToLower(string(r))] = true
		r[0] = unicode.ToUpper(r[0])
		if len(r) > portfolioLimits["workLength"] {
			r = append(r[:portfolioLimits["workLength"]-1], '…')
		}
		text := string(r)
		w := work{text: text, date: c.Date}
		for _, f := range c.Files {
			w.size += f.Add + f.Del
		}
		found = append(found, w)
	}
	slices.SortStableFunc(found, func(a, b work) int { return cmp.Compare(b.size, a.size) })
	found = found[:min(len(found), 3)]
	slices.SortStableFunc(found, func(a, b work) int { return cmp.Compare(b.date, a.date) })
	var works []string
	for _, w := range found {
		works = append(works, w.text)
	}
	return works
}

// githubLogin is the user's GitHub account, from a work email aline.team verified that is GitHub's
// address for it (id+login@users.noreply.github.com); "" without one.
func githubLogin(cfg Config, creds Credentials) string {
	for _, e := range cfg.Emails {
		local, domain, _ := strings.Cut(e, "@")
		if _, login, ok := strings.Cut(local, "+"); ok && login != "" && domain == "users.noreply.github.com" && verified(creds, e) {
			return login
		}
	}
	return ""
}

// positions are aline.team's main positions (dominantPosition) in words; one not here shows as its code.
var positions = map[string]map[string]string{
	"BACKEND":   {"en": "Backend", "ko": "백엔드", "ja": "バックエンド"},
	"FRONTEND":  {"en": "Frontend", "ko": "프런트엔드", "ja": "フロントエンド"},
	"FULLSTACK": {"en": "Full stack", "ko": "풀스택", "ja": "フルスタック"},
	"MOBILE":    {"en": "Mobile", "ko": "모바일", "ja": "モバイル"},
	"ML":        {"en": "Machine learning", "ko": "머신러닝", "ja": "機械学習"},
	"DATA":      {"en": "Data", "ko": "데이터", "ja": "データ"},
	"GAME":      {"en": "Game", "ko": "게임", "ja": "ゲーム"},
	"EMBEDDED":  {"en": "Embedded", "ko": "임베디드", "ja": "組み込み"},
}

func positionName(lang, code string) string {
	return cmp.Or(positions[code][lang], positions[code]["en"], code)
}

// where is the repository's place on its git service ("GitHub me/app"), "" without one.
func (e portfolioEntry) where() string {
	if e.r.Namespace == "" {
		return ""
	}
	return strings.TrimSpace(providerNames[e.r.Provider] + " " + e.r.Namespace)
}

// mainLanguage is the language most of the repository's changed lines are in, "-" for none.
func (e portfolioEntry) mainLanguage() string {
	if l := topLanguages(e.s.lines, 1); len(l) > 0 {
		return l[0]
	}
	return "-"
}

// topLanguages are the languages by changed lines, the most first, at most n.
func topLanguages(lines map[string]int, n int) []string {
	names := slices.SortedFunc(maps.Keys(lines), func(a, b string) int {
		return cmp.Or(cmp.Compare(lines[b], lines[a]), cmp.Compare(a, b))
	})
	return names[:min(len(names), n)]
}

// markdown lays the portfolio out as Markdown: who the user is as a developer, the tech stack, then the
// repositories, the latest work first: the featured ones each with what was done, the others in a table.
func (p portfolioDoc) markdown() string {
	lang := p.lang
	period := "-"
	if p.commits > 0 {
		period = p.first.Local().Format("2006-01") + " ~ " + p.last.Local().Format("2006-01")
	}
	var b strings.Builder
	b.WriteString("# " + cmp.Or(p.name, tr(lang, "portfolioTitle")) + "\n\n")
	if p.set.Headline != "" {
		b.WriteString("**" + p.set.Headline + "**\n\n")
	}
	if p.set.Intro != "" {
		b.WriteString(p.set.Intro + "\n\n")
	}
	fmt.Fprintf(&b, tr(lang, "portfolioMade"), p.now.Format(time.DateOnly), len(p.featured)+len(p.others), thousands(p.commits), period)
	var links []string
	if p.github != "" {
		links = append(links, "[github.com/"+p.github+"](https://github.com/"+p.github+")")
	}
	if p.set.ShareURL != "" {
		links = append(links, fmt.Sprintf(tr(lang, "portfolioVerified"), p.set.ShareURL))
	}
	if len(links) > 0 {
		b.WriteString("\n" + strings.Join(links, " · ") + "\n")
	}

	if t := p.d.Detail; t.Title != "" {
		about := "\n"
		for _, s := range []string{t.Description, t.HashTags} {
			if s = strings.TrimSpace(s); s != "" {
				about += s + "\n\n"
			}
		}
		position := cmp.Or(positionName(lang, t.Position), "-")
		if p.set.HideAI {
			fmt.Fprintf(&b, "\n"+tr(lang, "portfolioTypeNoAI"), t.Title, position, p.d.Year, about,
				number(t.Agility), number(t.Stability), number(t.Contribution), number(t.Adaptability), number(t.Consistency))
		} else {
			fmt.Fprintf(&b, "\n"+tr(lang, "portfolioType"), t.Title, position, p.d.Year, about,
				number(t.Agility), number(t.AgilityAI), number(t.Stability), number(t.StabilityAI), number(t.Contribution), number(t.ContribAI),
				number(t.Adaptability), number(t.AdaptAI), number(t.Consistency), number(t.ConsistAI), cmp.Or(t.TitleAI, "-"))
		}
	}

	var rows strings.Builder
	for _, g := range []struct {
		kind  string
		items []techUsage
	}{{"portfolioLanguage", p.stack.Languages}, {"portfolioFramework", p.stack.Frameworks}, {"portfolioLibrary", p.stack.Libraries}} {
		for _, t := range g.items {
			fmt.Fprintf(&rows, "| %s | %s | %s ~ %s | %s | %s |\n", tr(lang, g.kind), mdCell(t.Name),
				yearMonth(t.StartDate), yearMonth(t.EndDate), number(t.CareerMonths), number(t.ProjectCount))
		}
	}
	if rows.Len() > 0 {
		b.WriteString("\n" + tr(lang, "portfolioStack") + rows.String())
	}

	if len(p.featured) > 0 {
		b.WriteString("\n" + tr(lang, "portfolioFeatured"))
	}
	for _, e := range p.featured {
		span := e.s.first.Local().Format(time.DateOnly) + " ~ " + e.s.last.Local().Format(time.DateOnly)
		if w := e.where(); w != "" {
			span = w + " · " + span
		}
		about := span
		if e.r.Portfolio.Description != "" {
			about += "\n\n" + e.r.Portfolio.Description
		}
		if p.set.HideAI {
			fmt.Fprintf(&b, "\n"+tr(lang, "portfolioRepoNoAI"), e.r.Name, about, thousands(e.s.commits),
				thousands(e.s.add), thousands(e.s.del), thousands(e.s.created), e.s.languageShares(5))
		} else {
			fmt.Fprintf(&b, "\n"+tr(lang, "portfolioRepo"), e.r.Name, about, thousands(e.s.commits),
				e.s.aiShare(), thousands(e.s.add), thousands(e.s.del), thousands(e.s.created), e.s.languageShares(5))
		}
		if len(e.works) > 0 { // a list of its own, after a line of text
			b.WriteString("\n" + tr(lang, "portfolioWorks") + "\n- " + strings.Join(e.works, "\n- ") + "\n")
		}
	}
	if len(p.others) > 0 {
		b.WriteString("\n" + tr(lang, map[bool]string{true: "portfolioOthers", false: "portfolioRepos"}[len(p.featured) > 0]))
	}
	for _, e := range p.others {
		name := mdCell(e.r.Name)
		if w := e.where(); w != "" {
			name += " (" + mdCell(w) + ")"
		}
		fmt.Fprintf(&b, "| %s | %s ~ %s | %s | %s |\n", name, e.s.first.Local().Format("2006-01"), e.s.last.Local().Format("2006-01"),
			e.mainLanguage(), thousands(e.s.commits))
	}
	return b.String()
}

// mdCell is s as a table cell's text.
func mdCell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

// portfolioLimits are how long the texts of config portfolio may be, in characters, and how many works
// a repository may list: what the two pages of the PDF hold.
var portfolioLimits = map[string]int{"name": 40, "headline": 60, "intro": 300, "description": 160, "worksLines": 4, "workLength": 100}

const configPortfolioUsage = "gitfolio config portfolio [name <text>|--reset | headline <text> | intro <text> | share-url <url> | show-ai on|off | feature <repo> on|off | hide <repo> on|off | describe <repo> <text> | works <repo> [<line>...|--auto]] [--json]"

// cmdConfigPortfolio shows or changes what the portfolio says of the user and of each repository. The
// repository is named as gitfolio status names it, or by a path in it. An empty text, or --reset, takes
// a text away: the name is then the account's on aline.team again.
func cmdConfigPortfolio(dir string, args []string) error {
	lang := detectLang(os.Getenv)
	cfg, err := loadConfig(dir)
	if err != nil {
		return err
	}
	repos, err := loadRepos(dir) // under the lock already, as every gitfolio config
	if err != nil {
		return err
	}
	commits, err := readCommits(dir)
	if err != nil {
		return err
	}
	if len(args) > 0 {
		if err := setPortfolio(&cfg, repos, commits, args); err != nil {
			return err
		}
		if err := saveRepos(dir, repos); err != nil {
			return err
		}
		if err := saveConfig(dir, cfg); err != nil {
			return err
		}
	}
	v := portfolioSettingsOf(dir, cfg, repos, commits)
	if jsonOut {
		return printJSON(v)
	}
	if len(args) > 0 {
		say(lang, "portfolioSet")
		return nil
	}
	var featured, hidden []string
	for _, r := range v.Repositories {
		if r.Featured {
			featured = append(featured, r.Name)
		}
		if r.Hidden {
			hidden = append(hidden, r.Name)
		}
	}
	list := func(s []string) string { return cmp.Or(strings.Join(s, ", "), "-") }
	sayKV(lang, "portfolioSettings", cmp.Or(v.Name, "-"), cmp.Or(v.Headline, "-"), cmp.Or(v.Intro, "-"), cmp.Or(v.ShareURL, "-"),
		map[bool]string{true: "on", false: "off"}[v.ShowAI], list(featured), list(hidden))
	return nil
}

// setPortfolio changes one setting of the portfolio (configPortfolioUsage).
func setPortfolio(cfg *Config, repos []Repo, commits []Commit, args []string) error {
	words := []string{"name", "headline", "intro", "share-url", "show-ai", "feature", "hide", "describe", "works"}
	if !slices.Contains(words, args[0]) {
		return wrongWord("config portfolio", args[0], words, configPortfolioUsage)
	}
	if len(args) < 2 {
		return failure("usage", configPortfolioUsage)
	}
	text := func(words []string, limit string) (string, error) { // one line: an empty one, or --reset, takes it away
		s := strings.Join(strings.Fields(strings.Join(words, " ")), " ")
		if s == "--reset" {
			s = ""
		}
		if n := utf8.RuneCountInString(s); n > portfolioLimits[limit] {
			return "", failure("portfolioTooLong", n, portfolioLimits[limit])
		}
		return s, nil
	}
	onOff := func(words []string) (bool, error) {
		if len(words) != 1 || (words[0] != "on" && words[0] != "off") {
			return false, failure("usage", configPortfolioUsage)
		}
		return words[0] == "on", nil
	}
	set := &cfg.Portfolio
	var err error
	switch args[0] {
	case "name":
		set.Name, err = text(args[1:], "name")
	case "headline":
		set.Headline, err = text(args[1:], "headline")
	case "intro":
		set.Intro, err = text(args[1:], "intro")
	case "share-url":
		var u string
		if u, err = text(args[1:], "intro"); err == nil && u != "" && !alineTeamURL(u, cfg.APIURL) {
			err = failure("shareUrlNotAlineTeam")
		}
		if err == nil {
			set.ShareURL = u
		}
	case "show-ai":
		var on bool
		if on, err = onOff(args[1:]); err == nil {
			set.HideAI = !on
		}
	default: // of one repository
		r, ferr := findRepo(repos, args[1])
		if ferr != nil {
			return ferr
		}
		f := &repos[slices.IndexFunc(repos, func(x Repo) bool { return x.ID == r.ID })].Portfolio
		switch args[0] {
		case "feature":
			var on bool
			if on, err = onOff(args[2:]); err != nil {
				break
			}
			if !set.FeaturedSet { // the ones picked until now stay, so the page changes by this one alone
				stats := map[string]repoStatus{}
				for id, c := range commitsByRepo(commits) {
					stats[id] = statusOf(Repo{ID: id}, c, nil, syncState{})
				}
				pick := pickFeatured(*set, repos, stats, time.Now())
				for i := range repos {
					repos[i].Portfolio.Featured = pick[repos[i].ID]
				}
				set.FeaturedSet = true
			}
			f.Featured = on
		case "hide":
			f.Hidden, err = onOff(args[2:])
		case "describe":
			f.Description, err = text(args[2:], "description")
		case "works":
			if slices.Equal(args[2:], []string{"--auto"}) {
				f.Works, f.WorksSet = nil, false
				break
			}
			var works []string
			for _, a := range args[2:] {
				w, werr := text([]string{a}, "workLength")
				if werr != nil {
					return werr
				}
				if w != "" {
					works = append(works, w)
				}
			}
			if len(works) > portfolioLimits["worksLines"] {
				return failure("portfolioTooManyWorks", len(works), portfolioLimits["worksLines"])
			}
			f.Works, f.WorksSet = works, true
		}
	}
	return err
}

// alineTeamURL reports whether s is an https address on aline.team, where the user's shared profile is;
// a build from source also takes one on the server it is set to.
func alineTeamURL(s, apiURL string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "aline.team" || strings.HasSuffix(host, ".aline.team") {
		return true
	}
	if base, err := apiBase(apiURL); err == nil && sourceBuild() {
		if b, err := url.Parse(base); err == nil {
			return host == strings.ToLower(b.Hostname())
		}
	}
	return false
}

// portfolioView is config portfolio --json: the settings as the portfolio reads them now. name is the
// one shown, aline.team's unless the user set one (nameFromAlineTeam); featuredAuto tells the featured
// repositories are the ones GitFolio picks, none chosen yet; limits are portfolioLimits.
type portfolioView struct {
	Name              string             `json:"name"`
	NameFromAlineTeam bool               `json:"nameFromAlineTeam"`
	Headline          string             `json:"headline"`
	Intro             string             `json:"intro"`
	ShareURL          string             `json:"shareUrl"`
	ShowAI            bool               `json:"showAI"`
	FeaturedAuto      bool               `json:"featuredAuto"`
	Limits            map[string]int     `json:"limits"`
	Repositories      []portfolioRepoSet `json:"repositories"`
}

// portfolioRepoSet is one registered repository in portfolioView, hidden ones too. works are the ones
// shown: the user's, or of a featured repository the ones picked from its commit messages (worksAuto).
type portfolioRepoSet struct {
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Featured    bool     `json:"featured"`
	Hidden      bool     `json:"hidden"`
	Description string   `json:"description"`
	Works       []string `json:"works"`
	WorksAuto   bool     `json:"worksAuto"`
	Commits     int      `json:"commits"`
	LastCommit  string   `json:"lastCommit"`
}

func portfolioSettingsOf(dir string, cfg Config, repos []Repo, commits []Commit) portfolioView {
	set := cfg.Portfolio
	v := portfolioView{Name: set.Name, Headline: set.Headline, Intro: set.Intro, ShareURL: set.ShareURL, ShowAI: !set.HideAI,
		FeaturedAuto: !set.FeaturedSet, Limits: portfolioLimits, Repositories: []portfolioRepoSet{}}
	if v.Name == "" { // the name kept with the developer type, when it is this account's
		var d devTypeCache
		creds, _ := loadCredentials(dir)
		if loadJSON(filepath.Join(dir, devTypeFile), &d) == nil && d.Account == creds.Email && d.More.Username != "" {
			v.Name, v.NameFromAlineTeam = d.More.Username, true
		}
	}
	by := commitsByRepo(commits)
	stats := map[string]repoStatus{}
	for _, r := range repos {
		stats[r.ID] = statusOf(r, by[r.ID], nil, syncState{})
	}
	pick := pickFeatured(set, repos, stats, time.Now())
	for _, r := range repos {
		f, s := r.Portfolio, stats[r.ID]
		works := f.Works
		if !f.WorksSet && pick[r.ID] {
			works = autoWorks(by[r.ID])
		}
		v.Repositories = append(v.Repositories, portfolioRepoSet{Path: r.Path, Name: r.Name, Featured: pick[r.ID], Hidden: f.Hidden,
			Description: f.Description, Works: append([]string{}, works...), WorksAuto: !f.WorksSet, Commits: s.commits, LastCommit: localDay(s.last)})
	}
	return v
}

// providerNames are the git services as people write them; any other host is shown by its path alone.
var providerNames = map[string]string{"GITHUB": "GitHub", "GITLAB": "GitLab", "BITBUCKET": "Bitbucket", "DEVOPS": "Azure DevOps"}

// yearMonth is "2026-10" of a date such as "2026-10-05T09:00:00", "-" for none.
func yearMonth(s string) string { return cmp.Or(s[:min(len(s), 7)], "-") }

// number is a count or score aline.team may leave out: "-" then.
func number(v *int) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprint(*v)
}

// thousands writes n with a comma between each three digits: 1,780.
func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// portfolioPage is the Markdown as a page to print: GitFolio's own simple reading of it (headings,
// paragraphs, lists, tables, quotes, code, links and pictures), enough for what it writes and for the
// same written by hand. Anything else shows as text. base is the folder relative pictures are in.
func portfolioPage(lang, md, base string) string {
	var body strings.Builder
	title := "Portfolio"
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	starts := func(t string) bool {
		return t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "|") || strings.HasPrefix(t, ">") ||
			strings.HasPrefix(t, "```") || mdItem.MatchString(t) || mdRule.MatchString(t)
	}
	for i := 0; i < len(lines); {
		t := strings.TrimSpace(lines[i])
		switch {
		case t == "":
			i++
		case strings.HasPrefix(t, "```"):
			j := i + 1
			for j < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[j]), "```") {
				j++
			}
			body.WriteString("<pre><code>" + html.EscapeString(strings.Join(lines[i+1:min(j, len(lines))], "\n")) + "</code></pre>\n")
			i = j + 1
		case mdHeading.MatchString(t):
			m := mdHeading.FindStringSubmatch(t)
			if len(m[1]) == 1 && title == "Portfolio" {
				title = m[2]
			}
			fmt.Fprintf(&body, "<h%d>%s</h%[1]d>\n", len(m[1]), inline(m[2]))
			i++
		case mdRule.MatchString(t):
			body.WriteString("<hr>\n")
			i++
		case strings.HasPrefix(t, "|"):
			var rows [][]string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, mdRow(strings.TrimSpace(lines[i])))
			}
			body.WriteString(mdTable(rows))
		case mdItem.MatchString(t):
			tag := "ul"
			if m := mdItem.FindStringSubmatch(t); m[1] != "-" && m[1] != "*" && m[1] != "+" {
				tag = "ol"
			}
			body.WriteString("<" + tag + ">\n")
			for ; i < len(lines) && mdItem.MatchString(strings.TrimSpace(lines[i])); i++ {
				body.WriteString("<li>" + inline(mdItem.FindStringSubmatch(strings.TrimSpace(lines[i]))[2]) + "</li>\n")
			}
			body.WriteString("</" + tag + ">\n")
		case strings.HasPrefix(t, ">"):
			var quote []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
				quote = append(quote, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
			}
			body.WriteString("<blockquote><p>" + inline(strings.Join(quote, " ")) + "</p></blockquote>\n")
		default:
			var para []string
			for ; i < len(lines) && (len(para) == 0 || !starts(strings.TrimSpace(lines[i]))); i++ {
				para = append(para, strings.TrimSpace(lines[i]))
			}
			body.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
		}
	}
	baseTag := ""
	if base != "" {
		baseTag = `<base href="` + html.EscapeString(fileURL(base)+"/") + `">`
	}
	return `<!doctype html><html lang="` + lang + `"><head><meta charset="utf-8"><title>` + html.EscapeString(title) +
		"</title>" + baseTag + "<style>" + portfolioCSS + "</style></head><body>\n" + body.String() + "</body></html>\n"
}

var (
	mdHeading = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*$`)
	mdRule    = regexp.MustCompile(`^(-{3,}|\*{3,}|_{3,})$`)
	mdItem    = regexp.MustCompile(`^([-*+]|\d+[.)])\s+(.*)$`)
	mdAlign   = regexp.MustCompile(`^:?-+:?$`)
	mdImage   = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)\)`)
	mdLink    = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	mdBold    = regexp.MustCompile(`\*\*(.+?)\*\*`)
	mdItalic  = regexp.MustCompile(`\*([^*\s][^*]*)\*`)
)

// mdRow splits a table row into its cells; "\|" stays in its cell.
func mdRow(line string) []string {
	line = strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(line, `\|`, "\x00"), "|"), "|")
	cells := strings.Split(line, "|")
	for i, c := range cells {
		cells[i] = strings.ReplaceAll(strings.TrimSpace(c), "\x00", "|")
	}
	return cells
}

// mdTable is a table whose second row is the "| --- | ---: |" line: a header above it, and the cells
// of a column ending in ":" aligned right. Without that line every row is a body row.
func mdTable(rows [][]string) string {
	var b strings.Builder
	b.WriteString("<table>\n")
	right := map[int]bool{}
	if len(rows) > 1 && !slices.ContainsFunc(rows[1], func(c string) bool { return !mdAlign.MatchString(c) }) {
		for i, c := range rows[1] {
			right[i] = strings.HasSuffix(c, ":")
		}
		b.WriteString("<thead>" + mdTableRow(rows[0], "th", right) + "</thead>\n")
		rows = rows[2:]
	}
	b.WriteString("<tbody>\n")
	for _, r := range rows {
		b.WriteString(mdTableRow(r, "td", right) + "\n")
	}
	b.WriteString("</tbody></table>\n")
	return b.String()
}

func mdTableRow(cells []string, tag string, right map[int]bool) string {
	var b strings.Builder
	b.WriteString("<tr>")
	for i, c := range cells {
		attr := ""
		if right[i] {
			attr = ` class="num"`
		}
		b.WriteString("<" + tag + attr + ">" + inline(c) + "</" + tag + ">")
	}
	return b.String() + "</tr>"
}

// inline turns code spans, pictures, links, bold and italic into HTML, everything else escaped.
// A link to a script is left as text.
func inline(s string) string {
	var b strings.Builder
	parts := strings.Split(s, "`")
	for i, p := range parts {
		if i%2 == 1 && i < len(parts)-1 {
			b.WriteString("<code>" + html.EscapeString(p) + "</code>")
			continue
		}
		if i%2 == 1 { // a backtick never closed
			b.WriteString("`")
		}
		p = html.EscapeString(p)
		p = mdImage.ReplaceAllStringFunc(p, func(m string) string {
			g := mdImage.FindStringSubmatch(m)
			if unsafeLink(g[2]) {
				return m
			}
			return `<img alt="` + g[1] + `" src="` + g[2] + `">`
		})
		p = mdLink.ReplaceAllStringFunc(p, func(m string) string {
			g := mdLink.FindStringSubmatch(m)
			if unsafeLink(g[2]) {
				return m
			}
			return `<a href="` + g[2] + `">` + g[1] + `</a>`
		})
		p = mdBold.ReplaceAllString(p, "<strong>$1</strong>")
		p = mdItalic.ReplaceAllString(p, "<em>$1</em>")
		b.WriteString(p)
	}
	return b.String()
}

func unsafeLink(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(u, "javascript:") || strings.HasPrefix(u, "data:text")
}

// fileURL is the file: URL of an absolute path, on Windows too (file:///C:/Users/...).
func fileURL(p string) string {
	return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(p), "/")}).String()
}

const portfolioCSS = `@page { size: A4; margin: 16mm 15mm; }
body { font-family: -apple-system, "Segoe UI", "Apple SD Gothic Neo", "Malgun Gothic", "Noto Sans CJK KR", "Noto Sans KR",
  "Hiragino Sans", "Yu Gothic", "Noto Sans CJK JP", sans-serif; font-size: 10.5pt; line-height: 1.55; color: #1f2328; }
h1 { font-size: 22pt; margin: 0 0 4pt; }
h2 { font-size: 14pt; margin: 18pt 0 6pt; padding-bottom: 3pt; border-bottom: 1px solid #d0d7de; }
h3 { font-size: 11.5pt; margin: 12pt 0 2pt; }
h2, h3 { break-after: avoid; }
p, ul, ol, table, blockquote, pre { margin: 0 0 7pt; }
ul, ol { padding-left: 16pt; }
table { border-collapse: collapse; font-size: 9.5pt; }
th, td { border: 1px solid #d0d7de; padding: 3pt 6pt; text-align: left; vertical-align: top; }
th { background: #f6f8fa; }
td.num, th.num { text-align: right; }
tr { break-inside: avoid; }
code, pre { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 9pt; background: #f6f8fa; }
pre { padding: 6pt; white-space: pre-wrap; }
blockquote { margin-left: 0; padding-left: 9pt; border-left: 3px solid #d0d7de; color: #59636e; }
img { max-width: 100%; }
a { color: #0969da; text-decoration: none; }
hr { border: 0; border-top: 1px solid #d0d7de; }
`

// printPDF prints the page to out with a Chrome-family browser, without a window. The page and the
// browser's throwaway profile sit in a folder next to out, where a sandboxed browser (snap) can also
// read and write; it is removed afterwards.
func printPDF(page, out string) error {
	browser := findBrowser()
	if browser == "" {
		return failure("portfolioNoBrowser")
	}
	tmp, err := os.MkdirTemp(filepath.Dir(out), "gitfolio-portfolio-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src, pdf := filepath.Join(tmp, "portfolio.html"), filepath.Join(tmp, "portfolio.pdf")
	if err := os.WriteFile(src, []byte(page), 0o600); err != nil {
		return err
	}
	// Ctrl-C stops the browser rather than GitFolio, so the folder above still goes.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	args := []string{"--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
		"--user-data-dir=" + filepath.Join(tmp, "profile"), "--no-pdf-header-footer", "--print-to-pdf-no-header",
		"--print-to-pdf=" + pdf, fileURL(src)}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 { // as root (a container) Chrome runs only without its sandbox
		args = append([]string{"--no-sandbox"}, args...)
	}
	cmd := exec.CommandContext(ctx, browser, args...)
	cmd.WaitDelay = time.Second // once it is stopped, its own processes may still hold the output open
	output, runErr := cmd.CombinedOutput()
	if fi, err := os.Stat(pdf); err != nil || fi.Size() == 0 {
		return failure("portfolioPDFFailed", filepath.Base(browser), cmp.Or(lastLine(string(output)), fmt.Sprint(runErr)))
	}
	return os.Rename(pdf, out)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// findBrowser finds a Chrome-family browser: CHROME_PATH, then where each system installs one.
func findBrowser() string {
	if p := os.Getenv("CHROME_PATH"); p != "" {
		return p
	}
	var paths []string
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, app := range []string{"Google Chrome", "Microsoft Edge", "Chromium", "Brave Browser"} {
			for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
				paths = append(paths, filepath.Join(root, app+".app", "Contents", "MacOS", app))
			}
		}
	case "windows":
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			if root != "" {
				paths = append(paths, filepath.Join(root, `Google\Chrome\Application\chrome.exe`),
					filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`))
			}
		}
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}
