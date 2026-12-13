#!/usr/bin/env bash
# Stop hook: .go·go.mod 가 바뀐 턴 끝에 gofmt·vet·test 를 돌려 실패를 Claude 에게 되돌린다(exit 2).
# PostToolUse 가 아닌 이유: 편집마다 돌리면 느리다(약 30초).
set -uo pipefail
GLOBS=('*.go' 'go.mod' '*testdata/*')   # 이 파일이 바뀌었을 때만 돈다(testdata 는 테스트가 읽는다)
# CLAUDE.md "확인" 의 세 명령. vet 은 세 OS 로(platform_*.go 가 OS 마다 다르다). test 가 i18n 완전성(TestMessagesComplete)도 본다.
LINT=(bash -c 'set -o pipefail; f=$(gofmt -l ./cmd); [ -z "$f" ] || { for x in $f; do echo "$x: gofmt 안 됨 → gofmt -w $x"; done; exit 1; }
  for os in darwin linux windows; do GOOS=$os go vet ./... 2>&1 | sed "s/^/[GOOS=$os] /" || exit 1; done
  go test ./... 2>&1')
HIT='gofmt|\.go:[0-9]+|--- FAIL|^FAIL|panic:'   # 되돌릴 줄: gofmt 대상, vet·컴파일·테스트 위치, 실패한 테스트

input=$(cat)
# 되돌린 뒤의 두 번째 Stop 은 통과시킨다 — 고치지 못해도 무한 루프가 되지 않게. jq 없는 기기도 있어 grep 으로 본다.
grep -qE '"stop_hook_active"[[:space:]]*:[[:space:]]*true' <<<"$input" && exit 0
cd "${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel 2>/dev/null)}" || exit 0   # Codex 에는 CLAUDE_PROJECT_DIR 이 없다
[ -n "$(git status --porcelain -- "${GLOBS[@]}" 2>/dev/null)" ] || exit 0

# 마지막 통과 때와 변경 내용이 같으면 건너뛴다 — 커밋 안 된 변경이 남은 채 질문만 한 턴에 lint 를 다시 돌리지 않게.
sig=$({ git diff HEAD -- "${GLOBS[@]}"; git ls-files -o --exclude-standard -- "${GLOBS[@]}"
        git ls-files -oz --exclude-standard -- "${GLOBS[@]}" | xargs -0 cat; } 2>/dev/null | git hash-object --stdin)
ok=$(git rev-parse --git-path lint-stop.ok)

# 한 폴더에서 한 번에 하나만 — 두 세션(Claude·Codex)의 gradle 이 build/ 를 같이 쓰면 가짜 컴파일 오류가 난다.
lock=$(git rev-parse --git-path lint-stop.lock) got=
for _ in $(seq 60); do
  mkdir "$lock" 2>/dev/null && { got=1; break; }
  [ -n "$(find "$lock" -maxdepth 0 -mmin +4 2>/dev/null)" ] && rmdir "$lock" 2>/dev/null   # 타임아웃으로 죽은 hook 이 남긴 잠금
  sleep 2
done
[ -n "$got" ] || exit 0   # 다른 세션이 아직 lint 중이다. 다음 턴에 다시 본다
trap 'rmdir "$lock" 2>/dev/null' EXIT
[ "$(cat "$ok" 2>/dev/null)" = "$sig" ] && exit 0   # 기다리는 동안 다른 세션이 같은 상태를 이미 통과시켰을 수 있다

out=$("${LINT[@]}" 2>&1) && { echo "$sig" > "$ok"; exit 0; }
errs=$(grep -E "$HIT" <<<"$out" | sed "s|$PWD/||" | head -30)
[ -n "$errs" ] || exit 0   # 위반·컴파일 오류가 아닌 실패(네트워크 등)는 이 hook 의 몫이 아니다
printf 'gofmt·vet·test 실패 — 고친 뒤 끝낼 것:\n%s\n' "$errs" >&2
exit 2
