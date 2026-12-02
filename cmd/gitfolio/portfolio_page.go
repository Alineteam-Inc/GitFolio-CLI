package main

import (
	"cmp"
	"fmt"
	"html"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// page is the portfolio as a page to print, about two sheets: who the user is, the numbers, the commits
// per month, the developer type and the tech stack over time, then the featured projects, the other
// repositories and the work with AI tools. Drawn here as HTML and SVG, nothing runs in it. What a reader
// could not check or would misread stays out: changed lines, and how aline.team works the type out.
func (p portfolioDoc) page() string {
	lang, e := p.lang, html.EscapeString
	t := func(key string, args ...any) string { return fmt.Sprintf(tr(lang, key), args...) }
	title := tr(lang, "portfolioTitle")
	foot := title
	if p.name != "" {
		foot = p.name + " · " + title
	}
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	d := p.d.Detail

	b.WriteString("<header>" + artSVG(d.Title))
	w(`<div class="who"><h1>%s</h1><div class="role">`, e(cmp.Or(p.name, title)))
	var role []string
	if d.Title != "" {
		role = append(role, t("pfTypeOf", e(d.Title)))
	}
	if p.commits > 0 {
		role = append(role, t("pfActiveFor", span(lang, len(p.months))))
	}
	b.WriteString(e(p.set.Headline))
	if len(role) > 0 {
		sep := ""
		if p.set.Headline != "" {
			sep = " · "
		}
		w(`<span class="dim">%s%s</span>`, sep, strings.Join(role, " · "))
	}
	b.WriteString(`</div></div><div class="contact">`)
	if p.github != "" {
		w(`<a href="https://github.com/%s">github.com/%[1]s</a><br>`, e(p.github))
	}
	if p.set.ShareURL != "" {
		w(`<a class="verified" href="%s">%s</a>`, e(p.set.ShareURL), t("pfVerified"))
	}
	b.WriteString("</div></header>\n")
	if p.set.Intro != "" {
		w(`<p class="summary">%s</p>`+"\n", e(p.set.Intro))
	}

	if p.commits > 0 {
		period := dotMonth(p.first) + " – " + dotMonth(p.last)
		active := 0
		for _, n := range p.months {
			if n > 0 {
				active++
			}
		}
		tiles := [][2]string{
			{span(lang, len(p.months)), period},
			{thousands(p.commits), t("pfCommitsRepos", len(p.featured)+len(p.others))},
			{t("pfPerMonth", (p.commits+active/2)/max(active, 1)), t("pfPerMonthNote")},
		}
		if top := topLanguages(p.lines, 2); len(top) > 0 {
			for i, l := range top {
				top[i] = cmp.Or(map[string]string{"TypeScript": "TS", "JavaScript": "JS"}[l], l)
			}
			tiles = append(tiles, [2]string{e(strings.Join(top, " · ")), t("pfMainLanguages")})
		}
		if !p.set.HideAI {
			tiles = append(tiles, [2]string{fmt.Sprintf("%d%%", (p.ai*100+p.commits/2)/p.commits), t("pfWithAI")})
		}
		w(`<div class="stats" style="grid-template-columns:repeat(%d,1fr)">`, len(tiles))
		for _, tile := range tiles {
			w(`<div class="stat"><b>%s</b><span>%s</span></div>`, tile[0], tile[1])
		}
		b.WriteString("</div>\n")
		w("<h2>%s <small>%s</small></h2>\n<div class=\"chart\">%s</div>\n", t("pfActivity"), t("pfMonthly", period), activitySVG(p.months, p.first))
	}

	if d.Title != "" {
		w("<h2>%s <small>%s</small></h2>\n<div class=\"type\"><div>", t("pfType"), t("pfByAline"))
		w(`<div class="name">%s`, e(d.Title))
		if d.Position != "" {
			w(` <span class="dim">· %s</span>`, t("pfPosition", e(positionName(lang, d.Position))))
		}
		b.WriteString("</div>")
		if d.Description != "" {
			w("<p>%s</p>", e(d.Description))
		}
		if tags := strings.Fields(d.HashTags); len(tags) > 0 {
			b.WriteString(`<div class="chips">`)
			for _, tag := range tags {
				w(`<span class="chip">%s</span>`, e(tag))
			}
			b.WriteString("</div>")
		}
		if !p.set.HideAI && d.TitleAI != "" {
			w(`<p class="note">%s</p>`, t("pfTypeAI", e(d.TitleAI)))
		}
		b.WriteString("</div><div>")
		m := p.d.More
		names := strings.Split(tr(lang, "pfScores"), "|")
		for i, s := range []struct {
			v, ai *int
			why   string
		}{{d.Agility, d.AgilityAI, m.AgilityWhy}, {d.Stability, d.StabilityAI, m.StabilityWhy}, {d.Contribution, d.ContribAI, m.ContributionWhy},
			{d.Adaptability, d.AdaptAI, m.AdaptabilityWhy}, {d.Consistency, d.ConsistAI, m.ConsistencyWhy}} {
			if s.v == nil {
				continue
			}
			ai := ""
			if !p.set.HideAI && s.ai != nil {
				ai = fmt.Sprintf("AI %d", *s.ai)
			}
			w(`<div class="score"><span>%s</span><div class="bar"><u style="width:%d%%"></u></div><span class="n">%d</span><span class="n faint">%s</span>`,
				names[i], min(max(*s.v, 0), 100), *s.v, ai)
			if s.why != "" {
				w("<small>%s</small>", e(s.why))
			}
			b.WriteString("</div>")
		}
		w(`<div class="legend">%s</div></div></div>`+"\n", t(map[bool]string{true: "pfLegend", false: "pfLegendAI"}[p.set.HideAI]))
	}

	if rows, also := p.techRows(); len(rows) > 0 {
		w("<h2>%s <small>%s</small></h2>\n<div class=\"chart\">%s</div>\n", t("pfStack"), t("pfStackNote"), timelineSVG(rows))
		if len(also) > 0 {
			w(`<p class="note">%s</p>`+"\n", t("pfAlso", e(strings.Join(also, " · "))))
		}
	}

	b.WriteString(`<div class="break">` + "\n")
	if len(p.featured) > 0 {
		w("<h2>%s</h2>\n", t("pfFeatured"))
	}
	when := func(en portfolioEntry) string {
		last := dotMonth(en.s.last)
		if p.now.Sub(en.s.last) < 90*24*time.Hour {
			last = t("pfOngoing")
		}
		return dotMonth(en.s.first) + " – " + last
	}
	for _, en := range p.featured {
		w(`<div class="project"><div class="top"><h3>%s`, e(en.r.Name))
		if where := en.where(); where != "" {
			w(`<span class="where">%s</span>`, e(where))
		}
		w(`</h3><span class="when">%s</span></div>`, when(en))
		if en.r.Portfolio.Description != "" {
			w("<p>%s</p>", e(en.r.Portfolio.Description))
		}
		if len(en.works) > 0 {
			b.WriteString("<ul>")
			for _, work := range en.works {
				w("<li>%s</li>", e(work))
			}
			b.WriteString("</ul>")
		}
		bar, shares := languageBar(en.s.lines)
		w(`<div class="meta">%s<span>%s</span><span>|</span><span>%s</span>`, bar, shares, t("pfCommits", thousands(en.s.commits)))
		if !p.set.HideAI {
			w(`<span>|</span><span>%s</span>`, t("pfAIShare", en.s.aiShare()))
		}
		b.WriteString("</div></div>\n")
	}
	if len(p.others) > 0 {
		cols := strings.Split(tr(lang, "pfColumns"), "|")
		w("<h2>%s</h2>\n<table><tr><th>%s</th><th>%s</th><th>%s</th><th class=\"num\">%s</th></tr>\n",
			t(map[bool]string{true: "pfOthers", false: "pfRepos"}[len(p.featured) > 0]), cols[0], cols[1], cols[2], cols[3])
		// Two pages hold so many: the ones with the most commits, in the same order, and the rest in a line.
		shown, more, moreCommits := p.others, 0, 0
		if len(shown) > othersShown {
			top := slices.Clone(p.others)
			slices.SortStableFunc(top, func(a, b portfolioEntry) int { return cmp.Compare(b.s.commits, a.s.commits) })
			left := map[string]bool{}
			for _, en := range top[othersShown:] {
				left[en.r.ID], more, moreCommits = true, more+1, moreCommits+en.s.commits
			}
			shown = slices.DeleteFunc(slices.Clone(p.others), func(en portfolioEntry) bool { return left[en.r.ID] })
		}
		for _, en := range shown {
			name := e(en.r.Name)
			if where := en.where(); where != "" {
				name += ` <span class="faint">· ` + e(where) + "</span>"
			}
			w("<tr><td>%s</td><td>%s</td><td>%s</td><td class=\"num\">%s</td></tr>\n", name, when(en), e(en.mainLanguage()), thousands(en.s.commits))
		}
		b.WriteString("</table>\n")
		if more > 0 {
			w("<p class=\"note\">%s</p>\n", t("pfMore", more, thousands(moreCommits)))
		}
	}
	if !p.set.HideAI && p.ai > 0 {
		w("<h2>%s</h2>\n<div class=\"ai\"><div><p>%s</p>", t("pfAITools"),
			t("pfAISummary", thousands(p.commits), thousands(p.ai), (p.ai*100+p.commits/2)/p.commits))
		if p.d.More.AILeverage != "" {
			w("<p>%s</p>", e(p.d.More.AILeverage))
		}
		if d.Title != "" {
			w(`<p class="note">%s</p>`, t("pfAINote"))
		}
		b.WriteString("</div>")
		if len(p.agents) > 0 {
			cols := strings.Split(tr(lang, "pfToolColumns"), "|")
			w(`<table><tr><th>%s</th><th class="num">%s</th></tr>`, cols[0], cols[1])
			agents := slices.SortedFunc(maps.Keys(p.agents), func(x, y string) int {
				return cmp.Or(cmp.Compare(p.agents[y], p.agents[x]), cmp.Compare(x, y))
			})
			for _, a := range agents[:min(len(agents), 5)] {
				w(`<tr><td>%s</td><td class="num">%s</td></tr>`, e(agentTitle(a)), thousands(p.agents[a]))
			}
			b.WriteString("</table>")
		}
		b.WriteString("</div>\n")
	}
	w(`<div class="method">%s`, t("pfAbout", p.now.Format(time.DateOnly)))
	if d.Title != "" {
		b.WriteString(" " + t("pfAboutType"))
	}
	if p.set.ShareURL != "" {
		w(` %s`, t("pfAboutLink", `<a href="`+e(p.set.ShareURL)+`">`+e(p.set.ShareURL)+"</a>"))
	}
	b.WriteString("</div>\n</div>\n")

	return `<!doctype html><html lang="` + lang + `"><head><meta charset="utf-8"><title>` + e(foot) + "</title><style>" +
		`@page { size: A4; margin: 13mm 14mm 15mm; font-family: ` + designFont + `; font-size: 7.5pt; color: #8b949e; ` +
		`@bottom-left { content: "` + cssString(foot) + `"; } @bottom-right { content: counter(page) " / " counter(pages); } }` + "\n" +
		"body { font-family: " + designFont + "; }\n" + designCSS + "</style></head><body>\n" + b.String() + "</body></html>\n"
}

// cssString is s inside a quoted CSS string in a style element: nothing in it ends the string or the element.
func cssString(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '"' || r == '\\' || r == '<' || r == '>' || r == '&' || r < 0x20 {
			fmt.Fprintf(&b, `\%x `, r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// dotMonth is t's month as "2026.10".
func dotMonth(t time.Time) string { return t.Local().Format("2006.01") }

// span is a number of months in words: "3 yr 8 mo".
func span(lang string, months int) string {
	if months < 1 {
		return "<" + fmt.Sprintf(tr(lang, "pfMonths"), 1)
	}
	var parts []string
	if y := months / 12; y > 0 {
		parts = append(parts, fmt.Sprintf(tr(lang, "pfYears"), y))
	}
	if m := months % 12; m > 0 {
		parts = append(parts, fmt.Sprintf(tr(lang, "pfMonths"), m))
	}
	return strings.Join(parts, " ")
}

// agentTitle is an AI agent's name as people write it, from GitFolio's own ("claude-code": Claude Code).
func agentTitle(a string) string {
	words := strings.Split(a, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// devTypeHex are aline.team's colors of the type pictures (devTypeArt).
var devTypeHex = map[rune]string{'g': "#39D353", 'b': "#6699CC", 'y': "#D9E0A3", 's': "#7CB687", 'w': "#E8F0EA"}

// artSVG is the type's picture, "" for a type without one.
func artSVG(title string) string {
	art := devTypeArt[title]
	if art == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="art" viewBox="0 0 11 %d" shape-rendering="crispEdges">`, len(art))
	for y, row := range art {
		for x, c := range row {
			if c != '.' {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="1" height="1" fill="%s"/>`, x, y, devTypeHex[c])
			}
		}
	}
	return b.String() + "</svg>"
}

// activitySVG draws the commits of each month as a bar, the months from first's on, darker the more
// commits, with the year under each January.
func activitySVG(months []int, first time.Time) string {
	const width, height = 600.0, 40.0
	top := float64(max(slices.Max(months), 1))
	bw := width / float64(max(len(months), 12)) // a short history keeps bars a year's wide, from the left
	gap := min(1.5, bw*0.15)
	start := first.Local().Year()*12 + int(first.Local().Month()) - 1
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g">`, width, height+11)
	for i, n := range months {
		x := float64(i) * bw
		if n > 0 {
			h := max(2, float64(n)/top*height)
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="1.5" fill="#1a7f37" fill-opacity="%.2f"/>`,
				x+gap, height-h, bw-2*gap, h, 0.35+0.65*float64(n)/top)
		}
		january := (start+i)%12 == 0
		if january || (i == 0 && float64(12-start%12)*bw > 24) { // the first year too, unless the next one would sit on it
			fmt.Fprintf(&b, `<text x="%.1f" y="%g" font-size="7.6" fill="#8b949e">%d</text>`, x+gap, height+10, (start+i)/12)
		}
	}
	return b.String() + "</svg>"
}

// techRow is one tech of the timeline: its kind (1 language, 2 framework, 3 library), the months it runs
// from and to (year*12 + month-1) and how long it was used, in words.
type techRow struct {
	name     string
	kind     int
	from, to int
	months   string
}

// techRows are the techs the timeline draws: of each kind the ones with the most changed lines, then the
// longest used (five languages, three frameworks, two libraries), and the next ones as "name (how long)".
func (p portfolioDoc) techRows() (rows []techRow, also []string) {
	monthOf := func(s string) (int, bool) { // "2026-10-05T09:00:00"
		if len(s) < 7 {
			return 0, false
		}
		y, err := strconv.Atoi(s[:4])
		m, err2 := strconv.Atoi(s[5:7])
		return y*12 + m - 1, err == nil && err2 == nil
	}
	used := func(t techUsage) int {
		if t.CareerMonths == nil {
			return 0
		}
		return *t.CareerMonths
	}
	for kind, g := range []struct {
		items []techUsage
		n     int
	}{{p.stack.Languages, 5}, {p.stack.Frameworks, 3}, {p.stack.Libraries, 2}} {
		items := slices.Clone(g.items)
		slices.SortStableFunc(items, func(a, b techUsage) int { // languages by the lines changed in them first
			return cmp.Or(cmp.Compare(p.lines[b.Name], p.lines[a.Name]), cmp.Compare(used(b), used(a)))
		})
		for _, t := range items {
			from, ok := monthOf(t.StartDate)
			to, ok2 := monthOf(t.EndDate)
			switch {
			case !ok || !ok2:
			case g.n > 0:
				rows = append(rows, techRow{t.Name, kind + 1, from, to, span(p.lang, used(t))})
				g.n--
			case len(also) < 8:
				also = append(also, t.Name+" ("+span(p.lang, used(t))+")")
			}
		}
	}
	return rows, also
}

// timelineSVG draws each tech as a bar from its first to its last month over the years, its name before
// and how long it was used after.
func timelineSVG(rows []techRow) string {
	const width, left, right, rowHeight = 600.0, 84.0, 60.0, 13.0
	first, last := rows[0].from, rows[0].to
	for _, r := range rows {
		first, last = min(first, r.from), max(last, r.to)
	}
	first, last = first/12*12, (last/12+1)*12
	x := func(m int) float64 { return left + float64(m-first)/float64(last-first)*(width-left-right) }
	bottom := float64(len(rows)) * rowHeight
	step := 1
	if years := (last - first) / 12; years > 20 {
		step = 5
	} else if years > 10 {
		step = 2
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %g %g">`, width, bottom+14)
	for m := first; m < last; m += 12 * step {
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1[1]f" y1="0" y2="%g" stroke="#e3e6ea"/><text x="%.1f" y="%g" font-size="7.6" fill="#8b949e">%d</text>`,
			x(m), bottom, x(m)+3, bottom+11, m/12)
	}
	for i, r := range rows {
		y := float64(i) * rowHeight
		name := r.name
		if n := []rune(name); len(n) > 16 {
			name = string(n[:15]) + "…"
		}
		fmt.Fprintf(&b, `<text x="0" y="%g" font-size="8.6" fill="#1f2328">%s</text>`, y+10, html.EscapeString(name))
		fmt.Fprintf(&b, `<rect x="%.1f" y="%g" width="%.1f" height="7" rx="3.5" fill="%s"/>`,
			x(r.from), y+4, max(4, x(r.to+1)-x(r.from)), [...]string{"", "#2a78d6", "#eb6834", "#1baf7a"}[r.kind])
		fmt.Fprintf(&b, `<text x="%g" y="%g" font-size="7.6" fill="#59636e" text-anchor="end">%s</text>`, width, y+10, html.EscapeString(r.months))
	}
	return b.String() + "</svg>"
}

// languageColors are the colors languages go by on git services; another language is gray.
var languageColors = map[string]string{
	"Go": "#00ADD8", "TypeScript": "#3178c6", "JavaScript": "#f1e05a", "Python": "#3572A5", "Rust": "#dea584", "Java": "#b07219",
	"Kotlin": "#A97BFF", "Swift": "#F05138", "C": "#555555", "C++": "#f34b7d", "C#": "#178600", "Ruby": "#701516", "PHP": "#4F5D95",
	"Shell": "#89e051", "HTML": "#e34c26", "CSS": "#563d7c", "SQL": "#e38c00", "Dart": "#00B4AB", "Scala": "#c22d40",
	"Objective-C": "#438eff", "Elixir": "#6e4a7e", "Lua": "#000080", "R": "#198CE7", "PowerShell": "#012456", "Zig": "#ec915c",
}

// languageBar is a repository's languages by changed lines: a bar of the five largest, and the three
// largest in words ("Go 71% · SQL 12%").
func languageBar(lines map[string]int) (bar, shares string) {
	total := 0
	for _, n := range lines {
		total += n
	}
	if total == 0 {
		return "", "-"
	}
	var b strings.Builder
	var words []string
	b.WriteString(`<span class="langbar">`)
	for i, l := range topLanguages(lines, 5) {
		pct := (lines[l]*100 + total/2) / total
		fmt.Fprintf(&b, `<i style="width:%d%%;background:%s"></i>`, max(pct, 1), cmp.Or(languageColors[l], "#b1bac4"))
		if i < 3 && pct > 0 {
			words = append(words, fmt.Sprintf("%s %d%%", html.EscapeString(l), pct))
		}
	}
	return b.String() + "</span>", cmp.Or(strings.Join(words, " · "), "-")
}

// othersShown is how many repositories the table after the featured projects lists.
const othersShown = 5

// designFont are the fonts of the page, the text beside its pages' numbers too: each system's own, for the three languages.
const designFont = `-apple-system, "Segoe UI", "Apple SD Gothic Neo", "Malgun Gothic", "Noto Sans CJK KR", "Noto Sans KR", ` +
	`"Hiragino Sans", "Yu Gothic", "Noto Sans CJK JP", sans-serif`

const designCSS = `@page :first { @bottom-left { content: none; } }
* { box-sizing: border-box; }
body { margin: 0; font-size: 9.4pt; line-height: 1.48; color: #1f2328; }
a { color: inherit; text-decoration: none; border-bottom: 1px solid #c8ccd1; }
p { margin: 3pt 0; }
.dim { color: #59636e; } .faint { color: #8b949e; }
header { display: flex; gap: 12pt; align-items: center; padding-bottom: 9pt; border-bottom: 2px solid #1f2328; }
header .art { width: 44pt; height: 44pt; flex: none; }
header .who { flex: 1; }
header h1 { font-size: 21pt; margin: 0; letter-spacing: -0.5pt; line-height: 1.15; }
header .role { font-size: 10.5pt; margin-top: 2pt; }
header .contact { text-align: right; font-size: 8.6pt; line-height: 1.6; }
.verified { display: inline-block; margin-top: 3pt; padding: 1pt 7pt; border: 1px solid #1a7f37; border-radius: 9pt; color: #1a7f37;
  font-size: 7.8pt; font-weight: 600; }
.summary { margin: 9pt 0 0; font-size: 9.6pt; }
.stats { display: grid; gap: 6pt; margin: 9pt 0 2pt; }
.stat { background: #f6f8fa; border-radius: 6pt; padding: 6pt 8pt; overflow: hidden; }
.stat b { display: block; font-size: 13pt; letter-spacing: -0.3pt; line-height: 1.25; white-space: nowrap; }
.stat span { font-size: 7.6pt; color: #59636e; }
h2 { font-size: 9.6pt; letter-spacing: 1.2pt; color: #59636e; margin: 13pt 0 6pt; padding-bottom: 3pt; border-bottom: 1px solid #e3e6ea;
  break-after: avoid; display: flex; justify-content: space-between; align-items: baseline; }
h2 small { letter-spacing: 0; font-weight: 400; font-size: 7.6pt; color: #8b949e; }
.chart svg { width: 100%; display: block; }
.type { display: grid; grid-template-columns: 1fr 1.1fr; gap: 16pt; }
.type .name { font-size: 12.5pt; font-weight: 700; }
.type .name span { font-weight: 400; font-size: 9.6pt; }
.chips { display: flex; flex-wrap: wrap; gap: 3pt; margin-top: 4pt; }
.chip { background: #f6f8fa; border-radius: 8pt; padding: 0.5pt 6pt; font-size: 8pt; }
.score { display: grid; grid-template-columns: 5.4em 1fr 2em 3em; gap: 0 6pt; align-items: center; margin: 1.5pt 0; font-size: 8.6pt; }
.score small { grid-column: 2 / 5; font-size: 7.2pt; color: #8b949e; }
.bar { height: 5.5pt; background: #f6f8fa; border-radius: 3pt; overflow: hidden; }
.bar u { display: block; height: 100%; background: #1a7f37; border-radius: 3pt; }
.score .n { text-align: right; font-variant-numeric: tabular-nums; }
.legend, .note { font-size: 7.4pt; color: #8b949e; }
.legend { margin-top: 3pt; }
.break { break-before: page; }
.break > h2:first-child { margin-top: 0; }
.project { break-inside: avoid; padding: 7pt 0; border-bottom: 1px solid #e3e6ea; }
.project .top { display: flex; justify-content: space-between; align-items: baseline; gap: 8pt; }
.project h3 { font-size: 10.8pt; margin: 0; }
.project .where { font-size: 8pt; color: #8b949e; font-weight: 400; margin-left: 5pt; }
.project .when { font-size: 8.4pt; color: #59636e; white-space: nowrap; }
.project p { margin: 2pt 0; }
.project ul { margin: 2pt 0 4pt; padding-left: 12pt; }
.project li { margin: 0.5pt 0; }
.project .meta { display: flex; align-items: center; gap: 8pt; font-size: 8pt; color: #59636e; }
.langbar { display: flex; width: 90pt; height: 5pt; border-radius: 3pt; overflow: hidden; }
.langbar i { display: block; height: 100%; }
table { width: 100%; border-collapse: collapse; font-size: 8.6pt; }
th { text-align: left; font-weight: 600; color: #59636e; border-bottom: 1px solid #e3e6ea; padding: 3pt 4pt; }
td { padding: 3pt 4pt; border-bottom: 1px solid #e3e6ea; }
tr { break-inside: avoid; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.ai { display: grid; grid-template-columns: 1.2fr 1fr; gap: 16pt; align-items: start; }
.method { margin-top: 12pt; padding: 7pt 9pt; background: #f6f8fa; border-radius: 6pt; font-size: 7.8pt; color: #59636e; break-inside: avoid; }
.method b { color: #1f2328; }
`
