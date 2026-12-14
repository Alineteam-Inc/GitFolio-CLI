# GitFolio

**Your development work, written up as a portfolio — from your own git history, without sharing a line of code.**

[Latest release](https://github.com/Alineteam-Inc/GitFolio-CLI/releases/latest) · [한국어](#한국어)

## What GitFolio is

Most of a developer's best work sits in private or company repositories that nobody outside can look
at. GitFolio turns that history into facts you can use: what you worked on, for how long, in which
languages and frameworks, what kind of work it was, and how much of it you did with AI.

- **A command line tool** (macOS, Linux, Windows) by [Alineteam Inc.](https://aline.team). It reads the
  metadata of the commits you authored and pushed, on your computer — never source code.
- **With [aline.team](https://aline.team)'s API** it works out your developer type (five scores, with and
  without AI) and how long you used each technology.
- **With your AI coding tool** (Claude Code, Codex and others that run MCP servers) it gives the AI those
  facts, so the AI can interview you briefly and write your portfolio, resume or tech stack career —
  only from GitFolio's numbers and your answers.
- **You decide what leaves your computer.** GitFolio starts in local mode: nothing goes out on its own.
  Syncing after every push, and what AI tools see, are your choices
  ([what leaves your computer](#what-leaves-your-computer)).

## Install

```sh
# macOS 13 or later (Linux too, with Homebrew)
brew install Alineteam-Inc/tap/gitfolio

# Linux, or macOS without Homebrew
curl -fsSL https://raw.githubusercontent.com/Alineteam-Inc/GitFolio-CLI/main/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/Alineteam-Inc/GitFolio-CLI/main/install.ps1 | iex
```

- **Needs `git`.** When it is missing, `gitfolio init` offers to install it.
- **Checked download:** the install scripts check the SHA-256 checksum before installing.
- **PDF portfolio:** needs Chrome, Edge or Chromium. Markdown needs nothing.
- **Update:** `gitfolio update`. GitFolio also looks for a new release once a day and asks before updating.

### With an AI coding tool (optional)

Install the CLI first, then add the plugin:

```sh
# Claude Code
/plugin marketplace add Alineteam-Inc/GitFolio-CLI
/plugin install gitfolio@alineteam

# Codex
codex plugin marketplace add Alineteam-Inc/GitFolio-CLI
codex plugin add gitfolio@alineteam
```

Then ask: *"Set up GitFolio for this repository."* (in Codex: *"Use GitFolio to set up GitFolio for this
repository."*)

Any other tool that runs MCP servers: add the command `gitfolio mcp`. The plugin's tools and skills are in
[plugins/gitfolio](plugins/gitfolio).

## Get started

```sh
gitfolio init
```

It takes you through four steps, and collects no commits until you finish them.

1. **Read the data policy** and agree to it.
2. **Log in** with a code sent to your email (new here? the same code signs you up).
3. **Choose repositories.** You confirm which git emails are yours; the repositories with your commits in
   your code folders are then listed, all chosen: take out what you do not want collected. GitFolio adds
   a git hook to the chosen ones, on this computer only.
4. **Choose what goes out:** what AI coding tools may see of the repositories, whether to sync with
   aline.team after every push (no means local mode, the default), and whether to detect dependencies.

Your profile on the web is at [aline.team/profile](https://aline.team/profile).

With an AI tool, the plugin's `setup` skill takes the same four steps in conversation.

## Use it

```sh
gitfolio portfolio    # your portfolio: Markdown to edit, or a PDF with charts (it asks which)
gitfolio stats        # your developer type and five scores
gitfolio stack        # how long you used each language, framework and library
gitfolio work         # what you did per repository, and how much of it with AI
gitfolio status       # what GitFolio collected, per repository
```

Or ask your AI tool, for example:

- *"Write my career description for this job posting"* (paste it) — it asks a few questions per
  project, then writes from GitFolio's numbers and your answers.
- *"Write my tech stack career for my resume."*
- *"Explain my developer type and how to read my scores."*
- *"Why are my recent commits missing on aline.team?"*

## What leaves your computer

GitFolio works only after you log in, only on repositories you chose, and only with commits you authored
and pushed.

**Never collected:** source code and file contents · where repositories are on your computer · remote
addresses and credentials · other people's commits and emails.

| | When | What goes to aline.team |
|---|---|---|
| **Local mode** (default) | Only when you look up your type or portfolio, or run `gitfolio sync` | Daily counts per repository: your commits and substantive commits, changed files per language, files you created and later changes to them, files that show a tool (`Dockerfile`, `*.tf`, …), languages used. **No** hashes, messages, paths or branches. |
| **Automatic sync** (only if you turn it on) | After every push | Also each of your commits: repository (git service and `owner/repo`), hash, branch, time, message (masked on your computer), whether AI agents helped and which. For each file: its path in the repository, lines added and deleted, whether the commit created it. |

- **Other people's commits** to files you created are only counted, on your computer: the commits are
  never sent. With automatic sync, the path and time of their first change to such a file go too.
- **Until aline.team takes the daily counts,** local mode sends the commit records of automatic sync
  instead (`--dry-run` may still show the counts).
- **Emails:** aline.team takes commits only under an email you verified (`gitfolio email verify`,
  `gitfolio email github`, or a GitLab noreply address of an account
  [linked on aline.team](https://aline.team/settings/manage-git)). All go under one, your primary work email.
- **Account:** your email and verified work emails; GitFolio version, OS and CPU type with every request;
  screen language and time zone at login.
- **Dependencies (opt-in):** only package manager files you approve are read, only when you ask, never
  on push. Only the names of dependencies in modules your commits changed are sent: no versions, no
  paths. `gitfolio deps off` removes them on aline.team too.
- **AI coding tools** see what you allow per repository (`gitfolio config ai`): its real name (default),
  another name, or nothing; commit messages and branch names only if you turn them on. Never file paths,
  folder names, hashes or emails. What they see goes to your AI tool's provider.

**Check it yourself**

```sh
gitfolio sync --dry-run    # what would be sent
gitfolio history           # every git command GitFolio ran (recorded by git itself)
gh attestation verify <archive> -R Alineteam-Inc/GitFolio-CLI    # a release was built from this source
```

HTTPS only, to Alineteam Inc. (United States). [Terms](https://aline.team/terms) ·
[Privacy Policy](https://aline.team/privacy)

## Commands

```sh
# Set up
gitfolio init                     # data policy, login, repositories, AI tools, sync mode
gitfolio login | whoami | logout  # log in with GitHub or an email code / show the account / log out
gitfolio add | remove <path>      # register / unregister a repository (--purge: also delete its data, here and on aline.team)
gitfolio ignore <path>            # stop offering a repository (nothing is added by itself; --undo offers it again)
gitfolio list                     # registered repositories, hooks and dependency files

# See your work
gitfolio status [name]            # per repository: commits collected and sent, lines, AI use, languages
gitfolio stats [--refresh]        # your developer type and five scores from aline.team
gitfolio stack                    # how long you used each language, framework and library (worked out here)
gitfolio work [--from 2025-06]    # per repository: commits, lines, share made with AI and by which agent
gitfolio portfolio [file.md|file.pdf]  # Markdown or PDF (--from file.md: print your edited one; --replace: write over a file)
gitfolio config portfolio         # what the portfolio says: name, headline, introduction, featured repositories

# Control what goes out
gitfolio sync [--dry-run]         # send what aline.team does not have yet (--dry-run: just show it)
gitfolio config autosync on|off   # on: sync after every push; off (default): local mode
gitfolio config ai                # what AI coding tools see of each repository (name, messages, branches)
gitfolio config mask add <word>   # hide a customer or project name in commit messages
gitfolio deps [on|off|scan]       # dependency detection: per-file approval, read on request
gitfolio email add <email>        # another work email of yours (verified with an emailed code)
gitfolio email github             # verify your GitHub emails as work emails at once
gitfolio schedule 09:00           # daily sync, with automatic sync (off: schedule off)
gitfolio history                  # git commands GitFolio ran

# Everything else
gitfolio mcp                      # serve GitFolio to AI coding tools (Claude Code, Codex) over stdio
gitfolio <command> --json         # for programs: one JSON document on stdout
gitfolio update                   # install the newest release now
gitfolio uninstall                # unregister all, put back earlier hooks, log out (data on aline.team stays)
gitfolio help                     # the full list
```

A mistyped command, word or flag gets the ones you may have meant (`gitfolio sync --dryrun` →
`gitfolio sync --dry-run`).

## License and name

The code is under the [Apache License 2.0](LICENSE): use it, change it, fork it. A fork or other
derived work must keep [LICENSE](LICENSE) and [NOTICE](NOTICE), which name Alineteam Inc. as the
original author, and must mark the files it changed. The **name "GitFolio", "aline.team", their logos
and the developer type icons (`gitfolio stats`) are not part of the license** — a modified or forked
version must use its own name, logo and icons and must not suggest that Alineteam made or endorses it.
Using the aline.team API is subject to the [aline.team Terms of Service](https://aline.team/terms).
Releases up to v0.4.1 were published under MIT.

© 2026 Alineteam Inc.

---

## 한국어

**내 git 이력으로 만드는 개발 포트폴리오 — 코드는 한 줄도 내보내지 않습니다.**

### GitFolio는

개발자의 가장 좋은 작업은 대개 밖에서 볼 수 없는 비공개·회사 저장소에 있습니다. GitFolio는 그 이력을 쓸 수 있는
사실로 바꿉니다. 무엇을, 얼마나 오래, 어떤 언어·프레임워크로, 어떤 성격의 작업을 했고, 그중 얼마를 AI와 함께 했는지입니다.

- **명령줄 도구**(macOS·Linux·Windows, [Alineteam Inc.](https://aline.team))입니다. 내가 작성하고 push한 커밋의
  메타데이터를 이 컴퓨터에서 읽습니다. 소스 코드는 읽지 않습니다.
- **[aline.team](https://aline.team) API로** 개발자 유형(능력치 다섯 가지, AI 포함·미포함)과 기술별 사용 기간을 계산합니다.
- **AI 코딩 도구와 함께**(Claude Code, Codex 등 MCP를 쓰는 도구) 이 사실을 AI에게 넘겨, AI가 짧게 묻고 포트폴리오·이력서·
  기술 스택 커리어를 쓰게 합니다. GitFolio의 숫자와 내 답만으로 씁니다.
- **무엇이 컴퓨터 밖으로 나갈지는 내가 정합니다.** GitFolio는 로컬 모드로 시작해, 스스로는 아무것도 보내지
  않습니다. push할 때마다 동기화할지, AI 도구에 무엇을 보일지는 내가 고릅니다
  ([컴퓨터 밖으로 나가는 것](#컴퓨터-밖으로-나가는-것)).

### 설치

```sh
# macOS 13 이상 (Linux도 Homebrew가 있으면)
brew install Alineteam-Inc/tap/gitfolio

# Linux, 또는 Homebrew가 없는 macOS
curl -fsSL https://raw.githubusercontent.com/Alineteam-Inc/GitFolio-CLI/main/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/Alineteam-Inc/GitFolio-CLI/main/install.ps1 | iex
```

- **`git`이 필요합니다.** 없으면 `gitfolio init`이 설치할지 묻습니다.
- **검증된 설치:** 설치 스크립트는 SHA-256 체크섬을 확인한 뒤 설치합니다.
- **PDF 포트폴리오:** Chrome·Edge·Chromium 중 하나가 필요합니다. Markdown은 필요 없습니다.
- **업데이트:** `gitfolio update`. 하루 한 번 새 버전을 확인하고, 업데이트하기 전에 먼저 묻습니다.

**AI 코딩 도구에 연결 (선택)** — CLI를 먼저 설치한 뒤 플러그인을 추가합니다.

```sh
# Claude Code
/plugin marketplace add Alineteam-Inc/GitFolio-CLI
/plugin install gitfolio@alineteam

# Codex
codex plugin marketplace add Alineteam-Inc/GitFolio-CLI
codex plugin add gitfolio@alineteam
```

그다음 *"이 저장소에 GitFolio 설정해 줘"* 라고 요청합니다(Codex에서는 *"GitFolio로 이 저장소에 GitFolio 설정해 줘"*).

MCP 서버를 쓰는 다른 도구에는 `gitfolio mcp` 명령을 추가하면 됩니다. 플러그인의 도구와 스킬은
[plugins/gitfolio](plugins/gitfolio)에 있습니다.

### 시작하기

```sh
gitfolio init
```

네 단계로 진행하며, 끝내기 전에는 커밋을 수집하지 않습니다.

1. **데이터 정책을 읽고** 동의합니다.
2. **로그인합니다.** 이메일로 받은 코드를 입력합니다(처음이면 같은 코드로 가입).
3. **저장소를 고릅니다.** 어떤 git 이메일이 내 것인지 확인하면, 코드 폴더에서 내 커밋이 있는 저장소를 모두 선택한
   채로 보여 줍니다. 수집하지 않을 것만 빼면 됩니다. 고른 저장소에는 git 훅을 이 컴퓨터에만 추가합니다.
4. **밖으로 나갈 것을 정합니다.** AI 코딩 도구에 저장소를 어디까지 보일지, push할 때마다 aline.team과 동기화할지
   (아니요 = 로컬 모드, 기본), 의존성을 분석할지입니다.

웹 프로필은 [aline.team/profile](https://aline.team/profile)에서 봅니다.

AI 도구에서는 플러그인의 `setup` 스킬이 같은 네 단계를 대화로 진행합니다.

### 쓰기

```sh
gitfolio portfolio    # 포트폴리오: 고쳐 쓸 Markdown 또는 그래프가 든 PDF (형식을 물음)
gitfolio stats        # 개발자 유형과 능력치 다섯 가지
gitfolio stack        # 언어·프레임워크·라이브러리별 사용 기간
gitfolio work         # 저장소별로 한 작업과 그중 AI와 함께 한 비율
gitfolio status       # 저장소별로 모은 내용
```

또는 AI 도구에 이렇게 요청합니다.

- *"이 채용 공고에 맞춰 경력기술서 써 줘"*(공고 붙여넣기) — 프로젝트마다 몇 가지를 물은 뒤 GitFolio의 숫자와 내 답으로 씁니다.
- *"이력서에 넣을 기술 스택 커리어 써 줘"*
- *"내 개발자 유형과 점수를 설명해 줘"*
- *"최근 커밋이 aline.team에 안 보이는 이유가 뭐야?"*

### 컴퓨터 밖으로 나가는 것

GitFolio는 로그인한 뒤, 내가 고른 저장소에서, 내가 작성하고 push한 커밋만 다룹니다.

**수집하지 않는 것:** 소스 코드와 파일 내용 · 내 컴퓨터의 저장소 위치 · 원격 저장소 주소와 인증 정보 ·
다른 사람의 커밋과 이메일

| | 언제 | aline.team으로 가는 것 |
|---|---|---|
| **로컬 모드** (기본) | 유형·포트폴리오를 볼 때와 `gitfolio sync`를 실행할 때만 | 저장소별 일 단위 수치: 내 커밋 수와 실질 커밋 수, 언어별 변경 파일 수, 내가 만든 파일과 그 이후 변경 수, 도구를 알 수 있는 파일(`Dockerfile`, `*.tf` 등), 사용한 언어. 해시·메시지·경로·브랜치는 **없습니다**. |
| **자동 동기화** (켰을 때만) | push할 때마다 | 여기에 더해 내 커밋마다: 저장소(git 서비스와 `소유자/저장소`), 해시, 브랜치, 시각, 메시지(이 컴퓨터에서 마스킹), AI 에이전트 사용 여부와 종류. 파일마다: 저장소 안 경로, 추가·삭제 줄 수, 이 커밋에서 새로 만든 파일인지. |

- **다른 사람의 커밋:** 내가 만든 파일을 다른 사람이 고친 커밋은 이 컴퓨터에서 세기만 하고 보내지 않습니다.
  자동 동기화에서는 그 파일을 다른 사람이 처음 고친 경로와 시각도 보냅니다.
- **aline.team이 일 단위 수치를 받기 전까지는** 로컬 모드에서도 자동 동기화의 커밋 기록을 대신 보냅니다
  (`--dry-run`에는 수치로 보일 수 있음).
- **이메일:** aline.team은 내가 인증한 이메일로 쓴 커밋만 받습니다(`gitfolio email verify`, `gitfolio email github`,
  또는 [aline.team에 연동한](https://aline.team/settings/manage-git) 계정의 GitLab noreply 주소). 모두 대표 작업
  이메일 하나로 보냅니다.
- **계정:** 계정 이메일과 인증한 작업 이메일, 요청마다 GitFolio 버전·OS·CPU 종류, 로그인할 때 화면 언어와 시간대
- **의존성 (선택):** 내가 승인한 패키지 매니저 파일만, 요청할 때만 읽고 push 때는 읽지 않습니다. 내 커밋이 바꾼
  모듈의 의존성 이름만 보냅니다(버전·경로 제외). `gitfolio deps off`로 끄면 aline.team에서도 지웁니다.
- **AI 코딩 도구**는 저장소마다 내가 허용한 만큼만 봅니다(`gitfolio config ai`). 저장소 실제 이름(기본), 다른 이름,
  또는 아무것도 보이지 않게 할 수 있고, 커밋 메시지와 브랜치 이름은 켰을 때만 보입니다. 파일 경로·폴더 이름·
  해시·이메일은 보이지 않습니다. 도구가 본 내용은 AI 도구 제공사에 전달됩니다.

**직접 확인**

```sh
gitfolio sync --dry-run    # 보낼 내용
gitfolio history           # GitFolio가 실행한 모든 git 명령 (git이 직접 기록)
gh attestation verify <파일> -R Alineteam-Inc/GitFolio-CLI    # 릴리스가 이 소스로 빌드됐는지
```

HTTPS로만 Alineteam Inc.(미국)에 보냅니다. [이용약관](https://aline.team/terms) ·
[개인정보처리방침](https://aline.team/privacy)

### 명령

```sh
# 설정
gitfolio init                     # 데이터 정책, 로그인, 저장소, AI 도구, 동기화 방식
gitfolio login | whoami | logout  # GitHub 또는 이메일 코드로 로그인 / 계정 확인 / 로그아웃
gitfolio add | remove <경로>      # 저장소 등록 / 해제 (--purge: 이 컴퓨터와 aline.team의 데이터도 삭제)
gitfolio ignore <경로>            # 저장소를 더 권하지 않음 (저절로 추가하지 않음, --undo는 다시 권함)
gitfolio list                     # 등록 저장소, 훅, 의존성 파일

# 내 작업 보기
gitfolio status [이름]            # 저장소별 모은 커밋·보낸 수, 줄 수, AI 사용, 언어
gitfolio stats [--refresh]        # aline.team의 개발자 유형과 능력치 다섯 가지
gitfolio stack                    # 언어·프레임워크·라이브러리별 사용 기간 (이 컴퓨터에서 계산)
gitfolio work [--from 2025-06]    # 저장소별 커밋, 줄 수, AI와 함께 만든 비율과 에이전트
gitfolio portfolio [파일.md|파일.pdf]  # Markdown 또는 PDF (--from 파일.md: 고친 파일을 PDF로, --replace: 있는 파일 위에 씀)
gitfolio config portfolio         # 포트폴리오에 넣을 것: 이름, 직무, 소개, 주요 프로젝트

# 밖으로 나가는 것 정하기
gitfolio sync [--dry-run]         # aline.team에 없는 것만 전송 (--dry-run: 보여 주기만)
gitfolio config autosync on|off   # on: push할 때마다 동기화, off(기본): 로컬 모드
gitfolio config ai                # AI 코딩 도구가 저장소별로 볼 수 있는 범위 (이름, 메시지, 브랜치)
gitfolio config mask add <단어>   # 커밋 메시지 속 고객사·프로젝트명 가리기
gitfolio deps [on|off|scan]       # 의존성 분석: 파일별 승인, 요청할 때만 읽기
gitfolio email add <이메일>       # 다른 작업 이메일 추가 (메일로 온 코드로 인증)
gitfolio email github             # GitHub 이메일을 작업 이메일로 한 번에 인증
gitfolio schedule 09:00           # 자동 동기화일 때 매일 동기화 (해제: schedule off)
gitfolio history                  # GitFolio가 실행한 git 명령

# 그 밖에
gitfolio mcp                      # AI 코딩 도구(Claude Code, Codex)에 GitFolio를 MCP 서버로 제공
gitfolio <명령> --json            # 프로그램용: 표준 출력에 JSON 하나
gitfolio update                   # 최신 버전을 바로 설치
gitfolio uninstall                # 등록 해제, 원래 훅 복원, 로그아웃 (aline.team의 데이터는 그대로)
gitfolio help                     # 전체 명령
```

명령·단어·플래그를 잘못 입력하면 비슷한 것을 안내합니다(`gitfolio sync --dryrun` → `gitfolio sync --dry-run`).

### 라이선스와 이름

코드는 [Apache License 2.0](LICENSE)입니다. 자유롭게 쓰고, 고치고, 포크할 수 있습니다. 포크하거나 고쳐 만든 것은
원작자 Alineteam Inc.를 밝힌 [LICENSE](LICENSE)와 [NOTICE](NOTICE)를 함께 배포하고, 고친 파일에 고쳤다고 표시해야
합니다. **"GitFolio"·"aline.team" 이름과 로고, 개발자 유형 아이콘(`gitfolio stats`)은 라이선스에 포함되지
않습니다.** 고치거나 포크한 버전은 다른 이름·로고·아이콘을 써야 하고, Alineteam이 만들었거나 보증한 것처럼 보여서는
안 됩니다. aline.team API 사용은 [aline.team 이용약관](https://aline.team/terms)을 따릅니다. v0.4.1까지의 릴리스는
MIT로 배포했습니다.

© 2026 Alineteam Inc.
