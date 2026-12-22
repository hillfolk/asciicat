# 브랜치 상세의 워크트리 수정 파일 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 코드 탭 브랜치 구역에서 워크트리가 있는 브랜치를 `+`로 표시하고, 그 상세에 워크트리의 커밋하지 않은 변경을 최근 커밋 위에 보여 준다.

**Architecture:** `branchRow`의 앞 두 칸만 바꾸고, `detailWork`의 `secBranch` 로더가 `Ops.WorktreeStatus`와 `Ops.Log`를 차례로 불러 한 상세로 합친다. 새 메시지 타입·키·캐시는 없다.

**Tech Stack:** Go, bubbletea, testify, `cmdrun.Fake`.

**Spec:** `docs/superpowers/specs/2026-12-22-branch-worktree-changes-design.md`

## Global Constraints

- 표시는 `* `(현재), `+ `(다른 워크트리), `  `(그 밖). `(워크트리: 경로)` 꼬리표는 없앤다.
- 문구: `워크트리  <경로>`, `커밋하지 않은 변경 (N)`, `커밋하지 않은 변경 없음`, `변경을 읽지 못했습니다`, `최근 커밋`.
- 상태 읽기 실패는 상세 실패가 아니다. 로그 읽기 실패는 지금처럼 상세 실패다.
- 새 키, 파일별 diff 없음.

## Review Focus

- 워크트리 폴더가 사라진 브랜치: 상태 읽기가 실패해도 커밋은 보여야 한다. (Task 1 테스트)
- 워크트리가 없는 로컬 브랜치·원격 브랜치: `status`를 부르지 않고 지금과 같은 상세. (Task 1 테스트)
- 현재 브랜치: 워크트리 경로로 `Deps.Root`를 쓴다. (Task 1 테스트)
- 변경이 없는 워크트리: 빈 출력이 "변경 (0)"이 아니라 "변경 없음"으로 보인다. (Task 1 테스트)
- 워크트리 경로로 필터하던 사용자는 이제 못 한다: README에 적는다.

---

### Task 1: 브랜치 줄 기호와 상세의 수정 파일

**Files:**
- Modify: `internal/ui/code/view.go` (`branchRow`, `detailWork`의 `secBranch`)
- Test: `internal/ui/code/tab_test.go`
- Modify: `README.md`, `README.en.md` (코드 탭 설명)

**Interfaces:**
- Consumes: `(*gitinfo.Ops).WorktreeStatus(ctx, path) (safe.Text, error)`, `(*gitinfo.Ops).Log(ctx, ref, n)`, `gitinfo.Branch{Current, Worktree}`, `kit.Deps.Root`.
- Produces: `branchDetail(ctx context.Context, git *gitinfo.Ops, name, wt string) detailMsg` — `wt == ""`이면 커밋만.

- [ ] **Step 1: 실패하는 테스트**
  - `TestActivateLoadsOnce`: `"+ wt"` 포함, `"(워크트리:"` 미포함.
  - `TestBranchDetailShowsWorktreeChanges`: `status --short` 응답이 `" M a.go\n?? n.txt\n"`일 때 `wt` 브랜치 상세에 `워크트리  /other/wt`, `커밋하지 않은 변경 (2)`, `M a.go`, `최근 커밋`, `first commit`. 호출에 `-C /other/wt status --short`.
  - 현재 브랜치(`main`)는 `-C <e.root> status --short`를 부른다.
  - `feat/x`·`origin/only-remote` 상세는 `status --short`를 부르지 않고 `최근 커밋` 제목도 없다.
  - 빈 상태: `커밋하지 않은 변경 없음`.
  - 상태 오류: `변경을 읽지 못했습니다`와 `first commit`이 함께 보인다.
- [ ] **Step 2:** `go test ./internal/ui/code/` → 새 테스트 FAIL.
- [ ] **Step 3:** `branchRow`와 `branchDetail` 구현, `detailWork`에서 호출.
- [ ] **Step 4:** `go test ./... && golangci-lint run` → PASS.
- [ ] **Step 5:** README 두 개의 코드 탭 문단에 `+` 표시와 상세 내용을 적는다.
