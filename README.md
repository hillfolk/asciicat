# asciicat

**한국어** · [English](README.en.md)

새로운 Go CLI 애플리케이션을 빠르게 시작하기 위한 템플릿입니다. [Cobra](https://github.com/spf13/cobra) 기반의 명령어 구조와 [Bubble Tea](https://github.com/charmbracelet/bubbletea) 진행 상황 TUI, 그리고 터미널이 아닐 때 자동으로 평문 출력으로 전환되는 폴백을 기본으로 제공합니다. 여기에 `version` 커맨드·단위 테스트·golangci-lint·GitHub Actions CI·[GoReleaser](https://goreleaser.com) 멀티플랫폼 배포·보안 강화 Docker 이미지까지 갖춰, 복제 직후 바로 프로덕션 파이프라인을 시작할 수 있습니다.

## 목적

CLI 앱을 만들 때마다 반복되는 뼈대 — 명령어 라우팅, 진행 상황 표시, 출력 방식 분리, HTTP 클라이언트, 시그널 처리 — 를 미리 갖춰 둔 출발점입니다. 핵심 설계는 **출력 방식과 비즈니스 로직의 분리**입니다.

- 작업 로직은 `progress.Reporter` 인터페이스에만 의존하므로 출력 방식을 전혀 알 필요가 없습니다.
- 같은 로직이 터미널에서는 인터랙티브 TUI로, CI/파이프에서는 평문 로그로 출력됩니다.

## 요구 사항

- Go 1.26 이상

## 설치 및 빌드

```bash
# 의존성 정리
go mod tidy

# 빌드 (Makefile 사용 — 버전 메타데이터 자동 주입)
make build

# 직접 빌드
go build -o bin/asciicat .

# 또는 바로 실행
go run . run
```

자주 쓰는 작업은 `Makefile`에 모여 있습니다. `make help`로 전체 타깃을 확인하세요.

| 타깃 | 설명 |
| --- | --- |
| `make build` | `ldflags`로 버전/커밋/빌드일자를 주입해 `bin/`에 빌드 |
| `make test` | 레이스 detector로 테스트 실행 |
| `make test-cover` | 커버리지 프로파일 생성 후 총계 출력 |
| `make lint` | golangci-lint 실행 |
| `make release-snapshot` | GoReleaser 로컬 스냅샷 빌드 |

## 사용법

### `run` — 데모 파이프라인 실행

4단계 데모 파이프라인(`fetch source → transform → validate → publish`)을 진행 상황과 함께 실행합니다.

```bash
# 터미널에서 실행하면 Bubble Tea TUI가 표시됨
asciicat run

# 평문 출력 강제 (CI 등에서 유용)
asciicat run --no-tui
```

| 플래그 | 설명 |
| --- | --- |
| `--no-tui` | TUI를 끄고 stderr로 평문 출력을 강제합니다. |

출력 모드는 자동으로 선택됩니다.

- **stdout이 터미널**이고 `--no-tui`가 없으면 → Bubble Tea TUI (스피너 · 진행 바 · 단계별 체크)
- 그 외(파이프, 리다이렉트, CI, `--no-tui`)에는 → stderr 평문 라인 출력

`q` / `ctrl-c` / `esc` 또는 `SIGINT` · `SIGTERM`으로 언제든 취소할 수 있으며, 취소 시그널은 `context`를 통해 핸들러까지 전파됩니다.

### `version` — 빌드 정보 출력

```bash
asciicat version   # 버전 · 커밋 · 빌드일자 · Go 버전 · OS/Arch
asciicat --version # 버전만 간단히
```

버전 값은 소스에 박지 않고 빌드 시점에 `ldflags`로 주입됩니다(`cmd/version.go`의 `version`/`commit`/`date`). `make build`·GoReleaser·Dockerfile이 모두 동일한 경로로 값을 채우므로 git 태그·커밋과 항상 일치합니다.

## 테스트 · 린트 · 배포

```bash
make test          # go test -race ./...
make lint          # golangci-lint (.golangci.yml)
make release-snapshot   # GoReleaser 로컬 스냅샷
```

- **테스트:** `internal/progress`의 `RecordingReporter`(이벤트 기록용 Reporter)를 사용하면 터미널 없이 핸들러의 진행 이벤트를 검증할 수 있습니다. `app/handler/handler_test.go`가 정상 경로와 취소 경로 예시를 담고 있습니다.
- **CI:** `.github/workflows/ci.yml`이 push/PR마다 build·test·coverage(Codecov)·lint를 실행합니다.
- **배포:** `v*` 태그를 push하면 `.github/workflows/release.yml`이 GoReleaser를 돌려 멀티플랫폼 바이너리, `.deb`/`.rpm`/`.apk` 패키지, 셸 완성 스크립트를 만듭니다(`.goreleaser.yaml`). Homebrew tap은 `skip_upload`로 비활성 상태이며, `OWNER/homebrew-tap` 저장소를 만든 뒤 활성화하세요.
- **Docker:** `Dockerfile`은 distroless(`nonroot`) 기반 정적 바이너리 이미지를 만듭니다.

  ```bash
  docker build -t asciicat .
  docker run --rm asciicat version
  ```

## 프로젝트 구조

```
.
├── main.go                      # 진입점 — cmd.Execute() 호출
├── cmd/
│   ├── root.go                  # 루트 Cobra 명령어
│   ├── run.go                   # run 서브커맨드 + TTY 감지/폴백 로직
│   └── version.go               # version 서브커맨드 + ldflags 빌드 메타데이터
├── app/
│   ├── app.go                   # 앱 전역 상태 홀더(플레이스홀더)
│   ├── handler/
│   │   └── handler.go           # SampleHandler — 데모 파이프라인 로직
│   └── client/
│       └── client.go            # resty 기반 HTTP 클라이언트 래퍼
├── internal/
│   └── progress/
│       ├── reporter.go          # Reporter / Handler 인터페이스, Step 모델
│       ├── events.go            # Bubble Tea 메시지 타입
│       ├── plain.go             # PlainReporter — 평문 라인 출력
│       ├── tui.go               # Model(MVU) + TUIReporter — Bubble Tea TUI
│       └── recording.go         # RecordingReporter — 테스트용 이벤트 기록 Reporter
├── Makefile                     # build/test/lint/release 공통 타깃
├── Dockerfile                   # distroless nonroot 멀티스테이지 이미지
├── .goreleaser.yaml             # GoReleaser 릴리스 설정
├── .golangci.yml                # golangci-lint 설정
└── .github/workflows/           # ci.yml (build·test·lint) · release.yml (GoReleaser)
```

## 아키텍처

### Reporter 추상화

진행 상황 보고는 `internal/progress/reporter.go`의 인터페이스로 추상화되어 있습니다.

```go
type Reporter interface {
    StartStep(name string, total int)
    Advance()
    CompleteStep()
    Fail(err error)
    Done()
}

type Handler interface {
    Handle(ctx context.Context, r Reporter) error
}
```

`Handler`(작업 로직)는 `Reporter` 인터페이스만 알면 됩니다. 구현체는 두 가지입니다.

- **`TUIReporter`** (`tui.go`): 이벤트를 Bubble Tea 메시지로 변환해 `Program.Send()`로 전달합니다. 핸들러는 별도 고루틴에서 실행되고, TUI는 메인 고루틴에서 Model-Update-View 루프를 돕니다.
- **`PlainReporter`** (`plain.go`): 동일한 호출을 `io.Writer`로의 라인 출력으로 변환합니다. 동시 호출에 대비해 뮤텍스로 보호됩니다.

`cmd/run.go`가 TTY 여부에 따라 둘 중 하나를 골라 주입하므로, 새 출력 방식(예: JSON 로그)을 추가하려면 `Reporter`를 새로 구현하기만 하면 됩니다.

### 자신만의 로직 추가하기

`app/handler/handler.go`의 `SampleHandler`를 참고해 `Reporter`를 호출하는 핸들러를 작성하고, `cmd/`에 새 서브커맨드를 추가한 뒤 연결하면 됩니다. 외부 API를 호출해야 하면 `app/client`의 resty 래퍼를 사용하세요.

```go
client := client.NewClient("https://api.example.com")
resp, err := client.R().Get("/v1/items")
```

## 주요 의존성

| 패키지 | 용도 |
| --- | --- |
| [spf13/cobra](https://github.com/spf13/cobra) | CLI 명령어 구조 |
| [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | TUI 프레임워크 (Elm/MVU 아키텍처) |
| [charmbracelet/bubbles](https://github.com/charmbracelet/bubbles) | 스피너 · 진행 바 컴포넌트 |
| [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | 터미널 스타일링 |
| [go-resty/resty](https://github.com/go-resty/resty) | HTTP 클라이언트 |
| [mattn/go-isatty](https://github.com/mattn/go-isatty) | TTY 감지 |
| [stretchr/testify](https://github.com/stretchr/testify) | 테스트 어서션 |

## 이 템플릿으로 새 프로젝트 시작하기

모듈 경로는 플레이스홀더 `github.com/hillfolk/asciicat`로 설정되어 있습니다. `OWNER`(및 원하면 저장소/바이너리 이름)를 실제 값으로 치환하세요.

```bash
# OWNER 를 실제 GitHub 사용자/조직명으로 일괄 치환
grep -rl 'hillfolk/asciicat' . --exclude-dir=.git | \
  xargs sed -i '' 's#hillfolk/asciicat#myname/myapp#g'   # Linux: sed -i 없이 ''
go mod tidy
```

치환 대상: `go.mod`, 모든 `.go` import, `.goreleaser.yaml`/`Dockerfile`/`Makefile`의 `ldflags` 패키지 경로, Homebrew tap의 `owner`.

그 다음:

1. `cmd/root.go`의 `Use` / `Short` / `Long` 설명을 갱신합니다.
2. `SampleHandler`를 실제 작업 로직으로 교체합니다.
3. 릴리스를 쓰려면 GitHub에 `CODECOV_TOKEN` 시크릿(선택)과, Homebrew 배포 시 `OWNER/homebrew-tap` 저장소를 준비합니다.
