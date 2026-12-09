package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// cmdMCP serves GitFolio to AI coding tools (Claude Code, Codex and others) as an MCP server: JSON-RPC
// 2.0 messages, one per line, on stdin and stdout. Its tools read what is collected on this computer,
// the tech stack worked out here and the developer type from aline.team, and set GitFolio up as the
// user asks: login, work emails, repositories, the sync mode and what AI tools see. Anything said for
// people goes to stderr, never into the protocol.
func cmdMCP(dir string, args []string) error {
	if len(args) > 0 {
		return failure("usage", "gitfolio mcp")
	}
	out = errOut
	return serveMCP(dir, os.Stdin, os.Stdout)
}

// mcpVersions are the protocol versions GitFolio speaks, the newest first; a client asking for one of
// them gets it, any other the newest.
var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type mcpTool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`
	run         func(dir string, args map[string]any) (any, error)
}

var mcpTools = []mcpTool{
	{
		Name:  "status",
		Title: "Collected repositories",
		Description: "The repositories GitFolio collects on this computer and what it holds for each: the user's commits, " +
			"how many of them aline.team has, lines changed, files created, the share made with AI, languages by changed " +
			"lines, first and last commit, whether its git hooks are on (pushes are collected only then). Also whether " +
			"GitFolio is logged in (if not, start it with login_start or login_github), the sync mode, the last sync, this " +
			"GitFolio's version and a newer release if one is known, and the git version. Reads this computer only.",
		run: mcpStatus,
	},
	{
		Name:  "devtype",
		Title: "Developer type",
		Description: "The user's developer type from aline.team: the type, its description and hashtags, the main position, " +
			"five scores from 0 to 100 (agility, stability, contribution, adaptability, consistency) for the work made " +
			"without AI and with it, the type with AI, and aline.team's reasoning for each score in the screen's language. " +
			"The saved type unless refresh is true. In local mode the " +
			"statistics are sent to aline.team first, as gitfolio stats does.",
		InputSchema: object(map[string]any{"refresh": prop("boolean", "Ask aline.team again instead of using the saved one.")}),
		Annotations: mcpWrites, // sends in local mode
		run:         mcpDevType,
	},
	{
		Name:  "stack",
		Title: "Tech stack periods",
		Description: "How long the user used each language, framework and library, from the first to the last commit of " +
			"the repositories using it, worked out on this computer as aline.team does, from the repositories AI tools may see.",
		run: mcpStack,
	},
	{
		Name:  "tech",
		Title: "Experience with a tech",
		Description: "The user's experience with each tech of the repository they work in now (the folder you run in), " +
			"as the stack tool counts it over the repositories AI tools may see: repositories, months from first to last " +
			"commit, active months. With tech, that one tech and where it comes from: per repository, the span, active " +
			"months and commits that touch it, and the subjects of the largest of them where the user lets AI tools see " +
			"messages. Use it to ground what the user says they know.",
		InputSchema: object(map[string]any{"tech": prop("string", "A tech by its name in stack, e.g. Go or React. Leave out for the current repository's.")}),
		run:         mcpTech,
	},
	{
		Name:  "work",
		Title: "Work by repository",
		Description: "What the user's work in each repository was made of, counted on this computer, for a period if given: " +
			"active period and months, commits, commit types (feature, fix, refactor, test, docs, ...) and kinds of work " +
			"(source, test, docs, build, ci_deploy, database, config) as percentages, languages, lines, files created, " +
			"the share made with AI, and branch names where the user lets them show. No paths, file or folder names. " +
			"Use it as the facts of a portfolio; ask the user what the work was about.",
		InputSchema: object(periodProps(nil)),
		run:         mcpWork,
	},
	{
		Name:  "timeline",
		Title: "Career timeline",
		Description: "Month by month, for a period if given: the user's commits, the repositories worked in, languages by " +
			"changed lines and commit types. Counted on this computer, for a tech stack career or a timeline of their work.",
		InputSchema: object(periodProps(nil)),
		run:         mcpTimeline,
	},
	{
		Name:  "commits",
		Title: "Commits of a repository",
		Description: "The user's commits in one repository, newest first, for a period and commit type if given: date, type, " +
			"kinds of work, lines, whether made with AI, and the commit message subject (and body where the user allows " +
			"the full messages). Only for repositories whose messages the user lets AI tools see (ai_settings); never " +
			"hashes, paths or file names, and branch names only where shown. Messages are already masked by the user's " +
			"blocked words. Use it to name what the user achieved; take 100 at a time.",
		InputSchema: object(periodProps(map[string]any{
			"repository": prop("string", "The repository, as status names it."),
			"type":       prop("string", "Only this commit type: feature, fix, refactor, performance, test, docs, chore, ci, hotfix, revert."),
			"limit":      prop("integer", "How many, 1 to 500. Default 100."),
			"offset":     prop("integer", "How many to skip: nextOffset of the last answer."),
		}), "repository"),
		run: mcpCommits,
	},
	{
		Name:  "ai_settings",
		Title: "What AI tools see",
		Description: "How each repository appears to AI tools, as the user set it: by its real name, anonymous or another " +
			"name, and whether its commit messages (off, subjects, full) and branch names are shown. Hidden repositories " +
			"are only counted. Set these with set_ai_exposure when the user or their codebase's rules say so.",
		run: mcpAISettings,
	},
	{
		Name:  "set_ai_exposure",
		Title: "Set what AI tools see",
		Description: "Change what AI tools may see of one repository through GitFolio. Do it only as the user asks or as the " +
			"rules of their codebase say (for example a CLAUDE.md or AGENTS.md that keeps company names or commit messages " +
			"private). The repository is named as ai_settings shows it, or by a path in it. Paths, folders and file names " +
			"are never shown, whatever is set.",
		InputSchema: object(map[string]any{
			"repository": prop("string", "The repository as ai_settings names it, or a path in it."),
			"name":       prop("string", "real, anonymous, or another name to show instead."),
			"messages":   map[string]any{"type": "string", "enum": []string{"off", "subjects", "full"}, "description": "What of the commit messages to show."},
			"branches":   prop("boolean", "Show branch names."),
			"hidden":     prop("boolean", "Hide the repository from AI tools altogether."),
		}, "repository"),
		Annotations: map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		run:         mcpSetExposure,
	},
	{
		Name:  "portfolio",
		Title: "Portfolio",
		Description: "The user's portfolio from their git history in Markdown, as gitfolio portfolio writes it: developer " +
			"type, tech stack (hidden ones left out) and repositories, the latest work first. Nothing is written to a file. " +
			"In local mode the statistics are sent to aline.team first, for the developer type, as gitfolio stats does.",
		Annotations: mcpWrites, // sends in local mode
		run:         mcpPortfolio,
	},
}

// object is a tool's input: these properties, the named ones required.
func object(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// prop is one input of a tool: its JSON type and what it means.
func prop(typ, description string) map[string]any {
	return map[string]any{"type": typ, "description": description}
}

// periodProps are the inputs of a tool over a period of the history, of one repository or all, with
// more of its own (or other words for these).
func periodProps(more map[string]any) map[string]any {
	p := map[string]any{
		"from":       prop("string", "First year, month or day: 2025, 2025-06 or 2025-06-15. Empty: from the start."),
		"to":         prop("string", "Last year, month or day, included. Empty: until now."),
		"repository": prop("string", "One repository, as status names it. Empty: all."),
	}
	maps.Copy(p, more)
	return p
}

var mcpSetupTools = []mcpTool{
	{
		Name:  "login_start",
		Title: "Log in: send a code",
		Description: "Start GitFolio for the user: sends a one-time code to their email; an email without an aline.team " +
			"account is signed up. The email is the user's own and required: ask them for it, never guess it. " + agreeFirst +
			" Then the user gives you the code (login_verify) or enters it in the GitFolio app or a terminal (enterCode " +
			"in the result). Already logged in: nothing is sent.",
		InputSchema: object(map[string]any{
			"email":  prop("string", "The user's email, as they gave it."),
			"agreed": prop("boolean", "The user agreed to the data policy, terms and privacy policy."),
		}, "email"),
		Annotations: mcpWrites,
		run:         mcpLoginStart,
	},
	{
		Name:  "login_verify",
		Title: "Log in: check the code",
		Description: "Finish logging in with the code from the email login_start sent, when the user gives it to you. An " +
			"email without an account is signed up only with signup: true, once the user saw signupNotice (login_start) " +
			"and agreed. A wrong code can be given again a few times.",
		InputSchema: object(map[string]any{
			"email":         prop("string", "The email login_start sent the code to."),
			"code":          prop("string", "The digits from the email, as the user typed them."),
			"signup":        prop("boolean", "A new account: the user agreed to sign up (terms of service, privacy policy)."),
			"notifications": prop("boolean", "A new account: the user wants aline.team service emails. Only if they said yes."),
		}, "email", "code"),
		Annotations: mcpWrites,
		run:         mcpLoginVerify,
	},
	{
		Name:  "login_github",
		Title: "Log in with GitHub",
		Description: "Start GitFolio for the user with their GitHub account instead of an email code: GitHub gives a code " +
			"the user enters at verificationUri and approves there; their GitHub account's primary verified email is the " +
			"aline.team account. " + agreeFirst + " Then, once the user says they approved, call github_check. Already " +
			"logged in: nothing happens.",
		InputSchema: object(map[string]any{
			"agreed":        prop("boolean", "The user agreed to the data policy, terms and privacy policy."),
			"signup":        prop("boolean", "Sign up an account if there is none: only after github_check said there is none and the user agreed to signupNotice."),
			"notifications": prop("boolean", "With signup: the user wants aline.team service emails. Only if they said yes."),
		}),
		Annotations: mcpWrites,
		run:         mcpLoginGithub,
	},
	{
		Name:  "connect_github",
		Title: "Verify work emails with GitHub",
		Description: "Connect the user's GitHub account to their aline.team account: its verified emails and its noreply " +
			"address become verified work emails at once, instead of a code to each email. GitHub gives a code the user " +
			"enters at verificationUri and approves there; then call github_check.",
		Annotations: mcpWrites,
		run:         mcpConnectGithub,
	},
	{
		Name:  "github_check",
		Title: "Check the GitHub approval",
		Description: "Look once at the GitHub login or connection the user is approving: still pending (ask the user whether " +
			"they approved, and call again a few seconds later), or done, with what it did.",
		Annotations: mcpWrites,
		run:         mcpGithubCheck,
	},
	{
		Name:  "email_start",
		Title: "Add a work email",
		Description: "Add another email the user commits with (a repository's git user.email that is not their account email) " +
			"and send it a code; aline.team takes a repository's commits only under verified emails. Then the user gives " +
			"you the code (email_verify) or enters it in the GitFolio app or a terminal (enterCode in the result).",
		InputSchema: object(map[string]any{"email": prop("string", "The work email, as the user gave it.")}, "email"),
		Annotations: mcpWrites,
		run:         mcpEmailStart,
	},
	{
		Name:  "email_verify",
		Title: "Add a work email: check the code",
		Description: "Finish verifying a work email with the code from the email email_start sent, when the user gives it " +
			"to you. A wrong code can be given again a few times.",
		InputSchema: object(map[string]any{
			"email": prop("string", "The work email email_start sent the code to."),
			"code":  prop("string", "The digits from the email, as the user typed them."),
		}, "email", "code"),
		Annotations: mcpWrites,
		run:         mcpEmailVerify,
	},
	{
		Name:  "add_repository",
		Title: "Register a repository",
		Description: "Register a git repository on this computer with GitFolio: collects the user's own pushed commits and " +
			"installs a git hook (pre-push) that collects each push. The hook stays in this computer's .git folder: " +
			"nothing is added to the repository or its remote. Only repositories the user chose; tell them about the hook first. Afterwards agree with them how it appears to " +
			"AI tools (set_ai_exposure).",
		InputSchema: object(map[string]any{
			"path": prop("string", "A path in the repository. Empty: the current folder."),
		}),
		Annotations: mcpWrites,
		run:         mcpAddRepository,
	},
	{
		Name:  "set_sync_mode",
		Title: "Choose the sync mode",
		Description: "local (the default): nothing goes out on its own; GitFolio calls the aline.team API, with daily totals, " +
			"only when its devtype or portfolio is asked for. automatic: the user's commits go to aline.team right after each git push, the past ones " +
			"with the next push or sync. Ask the user; leave it local unless they choose automatic.",
		InputSchema: object(map[string]any{"mode": map[string]any{"type": "string", "enum": []string{"automatic", "local"}}}, "mode"),
		Annotations: mcpWrites,
		run:         mcpSetSyncMode,
	},
}

// agreeFirst is how login_start and login_github get the user's agreement before anything is sent.
const agreeFirst = "Call it first without agreed: it sends nothing and gives GitFolio's data policy, what starting it does " +
	"on this computer and on aline.team (setupActions: account, git hooks, local data, sending, scheduler), and the " +
	"terms of service and privacy policy. Show the user these and call again with agreed: true once they agree."

// mcpWrites marks a tool that changes something here or on aline.team, nothing it cannot undo.
var mcpWrites = map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true}

func init() {
	mcpTools = append(mcpSetupTools, mcpTools...)
	for i := range mcpTools {
		if mcpTools[i].Annotations == nil {
			local := slices.Contains([]string{"status", "stack", "tech", "work", "timeline", "commits", "ai_settings"}, mcpTools[i].Name) // this computer only
			mcpTools[i].Annotations = map[string]any{"readOnlyHint": true, "openWorldHint": !local}
		}
		if mcpTools[i].InputSchema == nil {
			mcpTools[i].InputSchema = object(map[string]any{})
		}
	}
}

func serveMCP(dir string, r io.Reader, w io.Writer) error {
	dec, enc := json.NewDecoder(r), json.NewEncoder(w)
	reply := func(id json.RawMessage, result any, code int, msg string) error {
		m := map[string]any{"jsonrpc": "2.0", "id": id}
		if code != 0 {
			m["error"] = map[string]any{"code": code, "message": msg}
		} else {
			m["result"] = result
		}
		return enc.Encode(m)
	}
	for {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		var notRequest *json.UnmarshalTypeError // JSON of another shape (a batch, a number for the method): read past
		if err := dec.Decode(&req); errors.Is(err, io.EOF) {
			return nil
		} else if errors.As(err, &notRequest) {
			if err := reply(json.RawMessage("null"), nil, -32600, "invalid request"); err != nil {
				return err
			}
			continue
		} else if err != nil { // the stream cannot be read past this
			return reply(json.RawMessage("null"), nil, -32700, "parse error: "+err.Error())
		}
		if len(req.ID) == 0 { // a notification: nothing is answered
			continue
		}
		var err error
		switch req.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(req.Params, &p)
			v := mcpVersions[0]
			if slices.Contains(mcpVersions, p.ProtocolVersion) {
				v = p.ProtocolVersion
			}
			err = reply(req.ID, map[string]any{
				"protocolVersion": v,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "gitfolio", "title": "GitFolio", "version": version},
				"instructions": "GitFolio collects the metadata of the user's own pushed commits (no source code) and aline.team " +
					"works out a developer type and tech stack from it. Everything here is the user's own.",
			}, 0, "")
		case "ping":
			err = reply(req.ID, map[string]any{}, 0, "")
		case "tools/list":
			err = reply(req.ID, map[string]any{"tools": mcpTools}, 0, "")
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			if json.Unmarshal(req.Params, &p) != nil {
				err = reply(req.ID, nil, -32602, "invalid params")
				break
			}
			i := slices.IndexFunc(mcpTools, func(t mcpTool) bool { return t.Name == p.Name })
			if i < 0 && p.Name == "policy" { // ponytail: the setup skill before 1.1 asks for it first; drop once those plugins are gone
				err = reply(req.ID, mcpResult(policyFirst(dir), nil), 0, "")
				break
			}
			if i < 0 {
				err = reply(req.ID, nil, -32602, "unknown tool: "+p.Name)
				break
			}
			err = reply(req.ID, mcpResult(mcpTools[i].run(dir, p.Arguments)), 0, "")
		default:
			err = reply(req.ID, nil, -32601, "method not found: "+req.Method)
		}
		if err != nil {
			return err
		}
	}
}

// mcpResult is a tool's answer: its value as JSON text (Markdown as is), or the error the user would see.
func mcpResult(v any, err error) map[string]any {
	if err != nil {
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": err.Error()}}, "isError": true}
	}
	text, ok := v.(string)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			return mcpResult(nil, err)
		}
		text = string(b)
	}
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": false}
}

func mcpStatus(dir string, _ map[string]any) (any, error) {
	var repos []Repo
	var commits []Commit
	var st syncState
	var cfg Config
	if err := withLock(dir, func() error { // a push may be writing them
		var err error
		if repos, err = loadRepos(dir); err != nil {
			return err
		}
		if commits, err = readCommits(dir); err != nil {
			return err
		}
		if st, err = loadSync(dir); err != nil {
			return err
		}
		cfg, err = loadConfig(dir)
		return err
	}); err != nil {
		return nil, err
	}
	type repo struct {
		Name         string         `json:"name"`
		Service      string         `json:"service,omitempty"`
		Namespace    string         `json:"repository,omitempty"` // owner/repo on the service, never a path here
		Commits      int            `json:"commits"`
		Sent         string         `json:"onAlineTeam"`
		FileChanges  int            `json:"fileChanges"`
		LinesAdded   int            `json:"linesAdded"`
		LinesDeleted int            `json:"linesDeleted"`
		FilesCreated int            `json:"filesCreated"`
		WithAI       string         `json:"withAI"`
		Languages    map[string]int `json:"changedLinesByLanguage"`
		FirstCommit  string         `json:"firstCommit,omitempty"`
		LastCommit   string         `json:"lastCommit,omitempty"`
		Waiting      bool           `json:"waitingForVerifiedEmail,omitempty"` // which email: gitfolio email
		Hooks        string         `json:"hooks"`                             // on, off, or manual: pushes are not collected unless on
	}
	seen := map[string]Repo{}
	for _, v := range aiView(detectLang(os.Getenv), repos) {
		seen[v.ID] = v
	}
	hooks := make([]string, len(repos))
	sideBySide(len(repos), func(i int) { hooks[i] = hookStatus(repos[i].Path) })
	list := []repo{} // none: [], as the other tools say it
	for i, r := range repos {
		v, ok := seen[r.ID]
		if !ok {
			continue
		}
		s := statusOf(r, commits, nil, st)
		list = append(list, repo{v.Name, providerNames[r.Provider], v.Namespace, s.commits, s.sentCount(r, st), s.changes,
			s.add, s.del, s.created, s.aiShare(), s.lines, localDay(s.first), localDay(s.last), st.Waiting[r.Provider+"/"+r.Namespace] != "", hooks[i]})
	}
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	// The error masked as commit messages are: a failed request names its URL, the address of a repository
	// that may be hidden from AI tools. A failed file names its path: the home folder in it shows as ~.
	lastErr := newMasker(cfg.Mask).apply(st.LastError)
	if home, err := os.UserHomeDir(); err == nil && home != "" { // as a folder: not /home/al in /home/alice, nor every / for a home of /
		sep := string(filepath.Separator)
		lastErr = strings.NewReplacer(home+sep, "~"+sep, filepath.ToSlash(home)+"/", "~/").Replace(lastErr)
	}
	res := map[string]any{"loggedIn": c.loggedIn(), "repositories": list, "syncMode": syncMode(cfg), "lastSync": st.LastSync,
		"lastSyncError": lastErr}
	maps.Copy(res, versions(dir))
	return res, nil
}

func mcpDevType(dir string, args map[string]any) (any, error) {
	lang := detectLang(os.Getenv)
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	local, err := sendIfLocal(dir, lang, c)
	if err != nil {
		return nil, err
	}
	refresh, _ := args["refresh"].(bool)
	d, saved, err := devTypeNow(dir, lang, c, refresh || local)
	if err != nil {
		return nil, err
	}
	if d.Detail.Title == "" {
		return nil, errors.New(strings.TrimSpace(tr(lang, "statsEmpty")))
	}
	res := map[string]any{"year": d.Year, "saved": saved, "fetchedAt": d.FetchedAt, "type": d.Detail}
	// Why each score is what it is, and the type with AI described: devtype.json keeps just what gitfolio
	// stats shows, so a saved type asks aline.team for them; one fetched now has them already.
	var raw map[string]any
	if d.answer != nil && json.Unmarshal(d.answer, &raw) == nil ||
		d.answer == nil && c.call("GET", fmt.Sprintf("/cli/devtype?yearPeriod=%d", d.Year), nil, &raw) == nil {
		why := map[string]string{}
		for k, v := range raw {
			s, _ := v.(string)
			if s != "" && (strings.Contains(k, "Reasoning") || k == "devTypeDescriptionAi" || k == "devTypeHashTagsAi") {
				why[k] = s
			}
		}
		if len(why) > 0 {
			res["reasoning"] = why
		}
	}
	return res, nil
}

func mcpStack(dir string, _ map[string]any) (any, error) {
	return techUsagesNow(dir, detectLang(os.Getenv), true)
}

func mcpPortfolio(dir string, _ map[string]any) (any, error) {
	p, _, err := portfolioOf(dir, detectLang(os.Getenv), true)
	if err != nil {
		return nil, err
	}
	return p.markdown(), nil
}

// aiView is the registered repositories as AI tools see them (config ai): hidden ones left out, the
// others under the name the user chose, without their path here, and without their address on the
// git service unless they go by their own name.
func aiView(lang string, repos []Repo) []Repo {
	var view []Repo
	repos = slices.Clone(repos)
	numberAnonymous(repos) // as saveRepos will: one saved before numbers were kept reads the same
	for _, r := range repos {
		if r.AI.Hidden {
			continue
		}
		switch r.AI.Name {
		case "":
		case anonymousName:
			r.Name, r.Namespace = fmt.Sprintf(tr(lang, "aiAnonymous"), r.AI.Number), ""
		default:
			r.Name, r.Namespace = r.AI.Name, ""
		}
		r.Path = ""
		view = append(view, r)
	}
	return view
}

// aiRepo finds the repository an AI tool means: by the name it sees, or by a path in it (where the tool
// works). Never by its own name: that would tell what a hidden or renamed repository is called.
func aiRepo(lang string, repos []Repo, arg string) (int, bool) {
	view := aiView(lang, repos)
	if n := slices.IndexFunc(view, func(v Repo) bool { return v.Name == arg }); n >= 0 {
		if slices.ContainsFunc(view[n+1:], func(v Repo) bool { return v.Name == arg }) {
			return -1, false // two shown by that name: it tells not which
		}
		return slices.IndexFunc(repos, func(r Repo) bool { return r.ID == view[n].ID }), true
	}
	top, err := topLevel(arg)
	if err != nil {
		return -1, false
	}
	i := repoIndex(repos, top)
	return i, i >= 0
}

// setExposure changes one setting of what AI tools see of a repository: name (real, anonymous or
// another name), messages (off, subjects, full), branches (on, off), or hidden (true, false).
func setExposure(e *aiExposure, key, value string) bool {
	switch key {
	case "name":
		switch value = strings.TrimSpace(value); value {
		case "", anonymousName:
			return false
		case "real":
			e.Name = ""
		case "anonymous":
			e.Name = anonymousName
		default:
			e.Name = value
		}
	case "messages":
		if !slices.Contains([]string{"off", "subjects", "full"}, value) {
			return false
		}
		e.Messages = strings.TrimPrefix(value, "off")
	case "branches", "hidden":
		on := value == "on" || value == "true"
		if !on && value != "off" && value != "false" {
			return false
		}
		if key == "branches" {
			e.Branches = on
		} else {
			e.Hidden = on
		}
	default:
		return false
	}
	return true
}

// exposureText is how a repository's settings read: "as itself, messages off, branches off".
func exposureText(lang string, r Repo, seenAs string) string {
	if r.AI.Hidden {
		return tr(lang, "aiHiddenWord")
	}
	return fmt.Sprintf(tr(lang, "aiExposure"), seenAs, cmp.Or(r.AI.Messages, "off"), map[bool]string{true: "on", false: "off"}[r.AI.Branches])
}

const configAIUsage = "gitfolio config ai [name <repo> real|anonymous|<name> | messages <repo> off|subjects|full | branches <repo> on|off | hide <repo> | show <repo>]"

// cmdConfigAI shows or changes what AI coding tools see of each repository through gitfolio mcp.
// The repository is named as gitfolio status names it, or by a path in it.
func cmdConfigAI(dir string, args []string) error {
	lang := detectLang(os.Getenv)
	repos, err := loadRepos(dir)
	if err != nil {
		return err
	}
	seen := map[string]string{}
	for _, v := range aiView(lang, repos) {
		seen[v.ID] = v.Name
	}
	if len(args) == 0 && jsonOut {
		return aiSettingsJSON(repos)
	}
	if len(args) == 0 {
		var b strings.Builder
		for _, r := range repos {
			fmt.Fprintf(&b, "%s: %s\n", r.Name, exposureText(lang, r, seen[r.ID]))
		}
		sayKV(lang, "aiTitle", b.String())
		return nil
	}
	words := []string{"name", "messages", "branches", "hide", "show"}
	if !slices.Contains(words, args[0]) || len(args) < 2 {
		return wrongWord("config ai", args[0], words, configAIUsage)
	}
	r, err := findRepo(repos, args[1])
	if err != nil {
		return err
	}
	i := slices.IndexFunc(repos, func(x Repo) bool { return x.ID == r.ID })
	key, value := args[0], strings.Join(args[2:], " ")
	switch key {
	case "hide", "show":
		key, value = "hidden", map[bool]string{true: "true", false: "false"}[key == "hide"]
	}
	if (key != "hidden" && len(args) < 3) || !setExposure(&repos[i].AI, key, value) {
		return failure("usage", configAIUsage)
	}
	if err := saveRepos(dir, repos); err != nil {
		return err
	}
	if jsonOut {
		return aiSettingsJSON(repos)
	}
	for _, v := range aiView(lang, repos) {
		seen[v.ID] = v.Name
	}
	say(lang, "aiSet", repos[i].Name, exposureText(lang, repos[i], seen[repos[i].ID]))
	return nil
}

// aiSettingsJSON is config ai --json: every repository, hidden ones too, with what AI tools see of it in
// config ai's words. A new repository is real, off, off, not hidden.
func aiSettingsJSON(repos []Repo) error {
	type setting struct {
		Repository string `json:"repository"` // as gitfolio status names it
		Path       string `json:"path"`
		Name       string `json:"name"` // real, anonymous or the other name
		Messages   string `json:"messages"`
		Branches   string `json:"branches"`
		Hidden     bool   `json:"hidden"`
	}
	list := []setting{}
	for _, r := range repos {
		name := cmp.Or(map[string]string{"": "real", anonymousName: "anonymous"}[r.AI.Name], r.AI.Name)
		list = append(list, setting{r.Name, r.Path, name, cmp.Or(r.AI.Messages, "off"),
			map[bool]string{true: "on", false: "off"}[r.AI.Branches], r.AI.Hidden})
	}
	return printJSON(map[string]any{"repositories": list})
}

func mcpAISettings(dir string, _ map[string]any) (any, error) {
	lang := detectLang(os.Getenv)
	repos, err := loadRepos(dir)
	if err != nil {
		return nil, err
	}
	type setting struct {
		Repository string `json:"repository"`
		Name       string `json:"name"` // real, anonymous or alias
		Messages   string `json:"messages"`
		Branches   string `json:"branches"`
	}
	view, list := aiView(lang, repos), []setting{}
	for _, v := range view { // aiView changes the name, not the settings
		name := map[string]string{"": "real", anonymousName: "anonymous"}[v.AI.Name]
		list = append(list, setting{v.Name, cmp.Or(name, "alias"), cmp.Or(v.AI.Messages, "off"),
			map[bool]string{true: "on", false: "off"}[v.AI.Branches]})
	}
	return map[string]any{"repositories": list, "hidden": len(repos) - len(view)}, nil
}

func mcpSetExposure(dir string, args map[string]any) (any, error) {
	lang := detectLang(os.Getenv)
	arg, _ := args["repository"].(string)
	var changed Repo
	err := withLock(dir, func() error {
		repos, err := loadRepos(dir)
		if err != nil {
			return err
		}
		i, ok := aiRepo(lang, repos, arg)
		if !ok || i < 0 {
			return failure("notRegistered", arg)
		}
		for _, key := range []string{"name", "messages", "branches", "hidden"} {
			v, ok := args[key]
			if !ok || v == nil { // null: not set, which some clients send for every field
				continue
			}
			if !setExposure(&repos[i].AI, key, fmt.Sprint(v)) {
				return errors.New("invalid " + key + ": " + fmt.Sprint(v))
			}
		}
		changed = repos[i]
		return saveRepos(dir, repos)
	})
	if err != nil {
		return nil, err
	}
	if changed.AI.Hidden {
		return "Hidden from AI tools.", nil
	}
	return mcpAISettings(dir, nil)
}

// setupActions lists what starting GitFolio does, for a login not yet agreed to and init --policy --json.
func setupActions(lang, dir string) string {
	return strings.TrimSpace(fmt.Sprintf(tr(lang, "setupActions"), tildePath(dir)))
}

// policyFirst is what login_start and login_github give until the user agrees: GitFolio's data policy,
// what starting it does and aline.team's terms. Nothing is sent before.
func policyFirst(dir string) map[string]any {
	lang := detectLang(os.Getenv)
	return map[string]any{
		"agreementNeeded": true,
		"dataPolicy":      strings.TrimSpace(tr(lang, "policy")),
		"setupActions":    setupActions(lang, dir),
		"termsOfService":  "https://aline.team/terms",
		"privacyPolicy":   "https://aline.team/privacy",
		"signingUp":       "An email without an aline.team account is signed up, which means agreeing to the terms of service and the privacy policy.",
		"aiTools":         "What GitFolio's tools return becomes part of this conversation; gitfolio config ai (set_ai_exposure) sets what they show.",
		"next":            "Nothing was sent. Show the user all of this in their language and call again with agreed: true once they agree.",
	}
}

func mcpLoginStart(dir string, args map[string]any) (any, error) {
	email, _ := args["email"].(string)
	email = strings.ToLower(strings.TrimSpace(email))
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	if c.loggedIn() {
		if strings.EqualFold(c.creds.Email, email) {
			return map[string]any{"loggedIn": true, "next": "Already logged in with this email."}, nil
		}
		return nil, errors.New("this computer is logged in with another email; the user can run gitfolio logout in a terminal first")
	}
	if agreed, _ := args["agreed"].(bool); !agreed {
		return policyFirst(dir), nil
	}
	if !validEmail(email) {
		return nil, errors.New("not an email address: " + email)
	}
	s, err := c.startSignIn(email)
	if err != nil {
		return nil, err
	}
	if err := withLock(dir, func() error { return keepCode(dir, "login", email, &s) }); err != nil {
		return nil, err
	}
	// The code is entered here (login_verify), in the app or in a terminal (login --code): all finish it alike.
	terminal := "gitfolio login --email " + email + " --code <code>"
	if !s.exists {
		terminal += " --signup (and --notify for aline.team service emails, only if the user wants them)"
	}
	res := map[string]any{"codeSentTo": email, "newAccount": !s.exists, "codeDigits": s.length,
		"enterCode": map[string]string{"here": "login_verify", "app": "the GitFolio app, in Account", "terminal": terminal},
		"next": "Ask the user for the code from that email and call login_verify, or let them enter it in the GitFolio " +
			"app or a terminal (enterCode) and check with status that they are logged in. Then register their " +
			"repositories with add_repository, choose the sync mode with set_sync_mode, and agree with them what AI " +
			"tools may see of each repository (set_ai_exposure)."}
	if !s.exists {
		lang := detectLang(os.Getenv)
		res["signupNotice"], res["notifyQuestion"] = fmt.Sprintf(tr(lang, "signupNotice"), email), tr(lang, "notifyAsk")
	}
	return res, nil
}

// mcpAfterLogin is what an AI tool does next once the user is logged in.
const mcpAfterLogin = "Register the user's repositories with add_repository, choose the sync mode with set_sync_mode, " +
	"and agree with the user what AI tools may see of each repository (set_ai_exposure)."

func mcpLoginVerify(dir string, args map[string]any) (any, error) {
	email, _ := args["email"].(string)
	code, _ := args["code"].(string)
	signup, _ := args["signup"].(bool)
	notify, _ := args["notifications"].(bool)
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	if c.loggedIn() { // entered in the app or a terminal meanwhile
		return map[string]any{"loggedIn": true, "email": c.creds.Email}, nil
	}
	lang := detectLang(os.Getenv)
	res, err := finishKeptLogin(dir, c, lang, strings.ToLower(strings.TrimSpace(email)), strings.TrimSpace(code), signup, notify)
	var f *failErr
	switch {
	case errors.As(err, &f) && f.key == "signupConsent":
		return nil, fmt.Errorf("%s\n%sShow the user this and call again with signup: true once they agree "+
			"(notifications: true only if they want aline.team service emails); the code stays valid.", f.msg, f.extra["signupNotice"])
	case wrongCode(err):
		return nil, errors.New("wrong code: ask the user again")
	case codeEnded(err):
		return nil, errors.New("the code expired or was tried too often: call login_start again")
	case err != nil:
		return nil, err
	}
	r := map[string]any{"loggedIn": true, "newAccount": res.Account.Created, "next": mcpAfterLogin}
	if res.Account.Created {
		r["webLogin"] = strings.TrimSpace(tr(lang, "passwordMail"))
	}
	return r, nil
}

// githubKept keeps the GitHub flow of purpose (login, connect) for github_check, or forgets it (s nil).
func githubKept(dir, purpose string, s *githubStart) error {
	var kept *codeStart
	if s != nil {
		kept = &codeStart{req: map[string]any{"connectId": s.ConnectID}}
	}
	return withLock(dir, func() error { return keepCode(dir, "github", purpose, kept) })
}

// githubStarted is what a tool that started a GitHub flow answers: where the user enters which code.
func githubStarted(s githubStart) map[string]any {
	return map[string]any{"userCode": s.UserCode, "verificationUri": s.VerificationURI, "expiresAt": s.ExpiresAt,
		"next": "Tell the user to open verificationUri, enter userCode and approve GitFolio, then call github_check once they did."}
}

func mcpLoginGithub(dir string, args map[string]any) (any, error) {
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	if c.loggedIn() {
		return map[string]any{"loggedIn": true, "email": c.creds.Email}, nil
	}
	if agreed, _ := args["agreed"].(bool); !agreed {
		return policyFirst(dir), nil
	}
	signup, _ := args["signup"].(bool)
	notify, _ := args["notifications"].(bool)
	s, err := c.githubBegin("/cli/login/github", githubLoginBody(signup, notify), false)
	if err != nil {
		return nil, err
	}
	return githubStarted(s), githubKept(dir, "login", &s)
}

func mcpConnectGithub(dir string, _ map[string]any) (any, error) {
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	if !c.loggedIn() {
		return nil, errors.New("not logged in: call login_start or login_github first")
	}
	s, err := c.githubBegin("/cli/github", nil, true)
	if err != nil {
		return nil, err
	}
	return githubStarted(s), githubKept(dir, "connect", &s)
}

func mcpGithubCheck(dir string, _ map[string]any) (any, error) {
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	for _, purpose := range []string{"login", "connect"} {
		s, ok, err := keptCode(dir, "github", purpose)
		if err != nil {
			return nil, err
		}
		id, _ := s.req["connectId"].(string)
		if !ok || id == "" {
			continue
		}
		var login githubLoginAnswer
		var connect githubConnectAnswer
		path, out := "/cli/login/github", any(&login)
		if purpose == "connect" {
			path, out = "/cli/github", &connect
		}
		status, _, err := c.githubLook(path, id, purpose == "connect", out)
		if err == nil && status == "PENDING" {
			return map[string]any{"status": "PENDING", "next": "Not approved yet: ask the user whether they did, and call github_check again a few seconds later."}, nil
		}
		if kerr := githubKept(dir, purpose, nil); err == nil { // done, or a look that failed: started again
			err = kerr
		}
		if purpose == "connect" {
			gh, emails, err := c.githubConnected(status, connect, err)
			if err != nil {
				return nil, err
			}
			all, err := addGithubEmails(dir, c, gh, emails)
			return map[string]any{"connected": true, "github": gh, "verifiedWorkEmails": all}, err
		}
		res, gh, err := c.githubLoggedIn(status, login, err)
		if errorCode(err) == "githubNoAccount" {
			lang := detectLang(os.Getenv)
			return nil, fmt.Errorf("%s\n%sShow the user this and, once they agree, call login_github with signup: true "+
				"(notifications: true only if they want aline.team service emails); GitHub gives a new code.",
				strings.TrimSpace(err.Error()), fmt.Sprintf(tr(lang, "signupNotice"), tr(lang, "githubEmail")))
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"loggedIn": true, "email": res.Account.Email, "newAccount": res.Account.Created, "github": gh,
			"next": mcpAfterLogin}, nil
	}
	return nil, errors.New("no GitHub login or connection is under way: call login_github or connect_github first")
}

func mcpEmailStart(dir string, args map[string]any) (any, error) {
	email, _ := args["email"].(string)
	email = strings.ToLower(strings.TrimSpace(email))
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	if !c.loggedIn() {
		return nil, errors.New("not logged in: call login_start first")
	}
	if noreply(email) { // as email verify: no code can reach it
		return nil, c.noreplyFailure(email)
	}
	if err := withLock(dir, func() error {
		cfg, err := loadConfig(dir)
		if err != nil {
			return err
		}
		if bad := addEmails(&cfg, []string{email}); len(bad) > 0 {
			return errors.New("not an email address: " + email)
		}
		return saveConfig(dir, cfg)
	}); err != nil {
		return nil, err
	}
	s, done, err := c.startEmailCheck(email)
	if err != nil {
		return nil, err
	}
	if done {
		return map[string]any{"verified": true}, nil
	}
	if err := withLock(dir, func() error { return keepCode(dir, "email", email, &s) }); err != nil {
		return nil, err
	}
	return map[string]any{"codeSentTo": email, "codeDigits": s.length,
		"enterCode": map[string]string{"here": "email_verify", "app": "the GitFolio app, in Account › Git author emails",
			"terminal": "gitfolio email verify " + email + " --code <code>"},
		"next": "Ask the user for the code from that email and call email_verify, or let them enter it in the GitFolio " +
			"app or a terminal (enterCode) and check with status that nothing waits for this email any more."}, nil
}

func mcpEmailVerify(dir string, args map[string]any) (any, error) {
	email, _ := args["email"].(string)
	code, _ := args["code"].(string)
	email = strings.ToLower(strings.TrimSpace(email))
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	if !c.loggedIn() {
		return nil, errors.New("not logged in: call login_start first")
	}
	if verified(c.creds, email) { // entered in the app or a terminal meanwhile
		return map[string]any{"verified": true, "email": email}, nil
	}
	switch err := finishEmailCode(dir, c, email, strings.TrimSpace(code)); {
	case wrongCode(err):
		return nil, errors.New("wrong code: ask the user again")
	case codeEnded(err):
		return nil, errors.New("the code expired or was tried too often: call email_start again")
	case err != nil:
		return nil, err
	}
	return map[string]any{"verified": true, "email": email,
		"next": "The next push or sync sends the repositories that waited for this email."}, nil
}

func mcpAddRepository(dir string, args map[string]any) (any, error) {
	p, _ := args["path"].(string)
	c, err := newClient(dir)
	if err != nil {
		return nil, err
	}
	if !c.loggedIn() {
		return nil, errors.New("not logged in: call login_start first")
	}
	top, err := repoTop(cmp.Or(p, "."))
	if err != nil {
		return nil, err
	}
	var n int
	if err := withLock(dir, func() error { n, err = registerRepo(dir, newRepo(top), true); return err }); err != nil {
		return nil, err
	}
	hooks := "pre-push; a hook it already had still runs first, and gitfolio remove puts it back"
	return map[string]any{"repository": filepath.Base(top), "commitsCollected": n, "hooksInstalled": hooks,
		"next": "Agree with the user how this repository appears to AI tools (set_ai_exposure): by its real name (default), " +
			"anonymous or another name; its commit messages and branch names stay hidden unless they allow them. " +
			"Follow the rules of the codebase if it has any about company names or commit messages."}, nil
}

func mcpSetSyncMode(dir string, args map[string]any) (any, error) {
	mode, _ := args["mode"].(string)
	if mode != "automatic" && mode != "local" {
		return nil, errors.New("mode is automatic or local")
	}
	on := map[string]string{"automatic": "on", "local": "off"}[mode]
	if err := withLock(dir, func() error { return changeConfig(dir, []string{"autosync", on}) }); err != nil {
		return nil, err
	}
	return map[string]any{"syncMode": mode}, nil
}
