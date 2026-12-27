<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>Windows / macOS / Linux용 애니메이션 메이드 데스크톱 펫 뽀모도로 타이머 — 투명 오버레이, 알파 전환 애니메이션, 제로 CGO 네이티브 빌드</b>
  </p>

  <p>
    <a href="README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <b>한국어</b>
  </p>

  <p>
    <a href="https://github.com/Shirolin/maidoro/releases/latest"><img src="https://img.shields.io/github/v/release/Shirolin/maidoro?color=success&label=Release" alt="Release" /></a>
    <a href="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml"><img src="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/Platform-Windows_%7C_macOS_%7C_Linux-0078D6?logoColor=white" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27%2B_%C2%B7_Zero_CGO-00ADD8?logo=go&logoColor=white" alt="Go + MyGo" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue.svg" alt="License" /></a>
  </p>

  <p>
    <code>Go + MyGo (Zero CGO)</code> · <code>React 19 + Vite 6</code> · <code>VP9 Alpha Transitions</code> · <code>100% Local</code> · <code>GPL-3.0-or-later</code>
  </p>
</div>

---

## 개요

**Maidoro**는 `github.com/egoist/mygo`와 React + TypeScript + Vite로 제작된 Windows 데스크톱 펫 뽀모도로 타이머입니다. 시스템에 내장된 Edge WebView2 런타임을 활용하여 CGO나 MSVC 툴체인 없이 단일 실행 파일(`dist/maidoro.exe`)로 컴파일할 수 있습니다.

모든 데이터, 오디오 합성, 애니메이션, 설정은 100% 로컬에서 동작하며 로그인이나 외부 서버 통신이 없습니다.

---

## 미리보기

| 집중 모드 | 휴식 모드 | 미니 모드 |
| :---: | :---: | :---: |
| ![Focus Mode](docs/screenshots/focus.png) | ![Break Mode](docs/screenshots/break.png) | ![Mini Mode](docs/screenshots/mini.png) |

| 설정 화면 (프레임리스 통합 UI) | 동작 및 애니메이션 점검 | 통계 및 회고 화면 |
| :---: | :---: | :---: |
| ![Settings](docs/screenshots/settings.png) | ![Motion Inspector](docs/screenshots/motion.png) | ![Stats](docs/screenshots/stats.png) |

---

## 주요 기능 (v0.9.0 기준)

- **집중 경험 확장 (Issue #1–#10)**
  - **현재 라운드 연장 & 플로우 오버타임(#1)**: 남은 1분 또는 0분 대기 중 `+5 min`으로 연장하고 같은 기록에 합산합니다. 설정 「집중 리듬」의 「플로우 오버타임」(기본 꺼짐)을 켜면 0분에 부드러운 알림 후 `+MM:SS` 카운트업으로 전환되어 완료 시 휴식으로 이어집니다.
  - **오늘의 할 일 대기열(#2)**: `#/tasks` 독립 플라이아웃에서 단일 계층 작업(제목·예상 뽀모도로·태그·정렬/삭제/완료 정리)을 관리합니다. 선택한 작업은 라운드 완료마다 자동 +1되고 제목/태그가 기록에 반영됩니다. `tasks.json`에 저장하며 구버전 백업과 호환됩니다.
  - **전체 화면 / 회의 자동 회피(#3)**: 전체 화면 앱이나 화이트리스트 회의·녹화 프로세스를 감지하면 펫을 숨기고 알림음을 음소거하며 종료 후 복원합니다. 회의·녹화 프로세스 7개 내장, 3개 스위치 기본 켜짐. 자동 회피와 수동 숨김은 독립적이며 메모리 내 감지, 제로 CGO.
  - **부드러운 휴식 가이드(#4)**: 끄기 / 경량 카드 / 소프트 마스크(기본 끄기) 중 선택. 4-7-8 호흡(2회, 총 38초)과 20-20-20 눈 휴식(20초)을 내장하며 포커스를 빼앗거나 화면을 잠그지 않습니다. 언제든 건너뛰기 또는 2분 연기 가능.
  - **로컬 업적 배지 월(#5)**: 6개 배지(첫 만남 / 아침 동행 / 심야 수호 / 플로우 잠행 / 칠일의 약속 / 백련성강)를 로컬 기록에서 실시간 계산합니다. 기존 사용자는 조용히 점등되어 알림이 쇄도하지 않으며, 테마 팩은 `variants`(`minBondLevel` / `festival`)와 `hiddenDialogues`로 유대·축제 이스터에그를 추가할 수 있습니다.
  - **집중 시간대 분포(#6)**: 통계의 「집중 리듬」 카드에서 24시간·6구간·요일 분포와 골든 집중 시간대 요약을 제공합니다. 최근 30/90일/전체 및 태그 필터를 지원하며 새 의존성은 없습니다.
  - **사운드 경험 업그레이드(#7)**: 순수 Web Audio 집중 틱 소리(별도 볼륨, 집중 중에만), 로컬 사용자 지정 환경음 루프(MP3/WAV/OGG/FLAC, ≤ 50 MiB, 집중에 맞춰 페이드, 누락·디코드 실패 시 완만한 폴백), 선택적 페이드인 알림음.
  - **트레이 진행률 & 집중 지원 연동(#8, 부분 구현)**: 64×64 동적 트레이 진행 링(5% 단위 쓰로틀, 밝음/어두움 작업 표시줄 대응)과 다국어 툴팁을 구현했습니다. Windows는 관리자 권한 없이 집중 지원 / 방해 금지를 자동 전환하는 공식 API를 제3자에게 제공하지 않으므로, 설정의 해당 스위치는 설명과 함께 비활성 상태입니다.
  - **집중 장면 프리셋(#9)**: 「딥 코딩 50/10」「차분한 독서 25/5」「플로우 스프린트(스톱워치)」 3개 템플릿을 내장하고 최대 16개까지 생성·편집·삭제할 수 있습니다. 설정 화면과 펫 우클릭 메뉴에서 원클릭 적용하며 시간·모드·태그·환경음·틱·집중 가드를 원자적으로 반영합니다. 수동 미세 조정은 템플릿에 덮어쓰지 않고, 실행 중 전환해도 현재 라운드는 유지됩니다.
  - **로컬 Markdown 일지 저장(#10)**: 설정 「고급」에서 로컬 폴더와 파일명 템플릿(기본 `YYYY-MM-DD.md`, `YYYY`/`MM`/`DD` 지원)을 지정합니다. 라운드 완료마다 자동 동기화하고 통계의 「노트에 동기화」로 수동 실행도 가능합니다. `<!-- maidoro:start -->…<!-- maidoro:end -->` 블록만 원자적으로 교체하여 직접 쓴 내용을 보존합니다.

- **권위 있는 Go 뽀모도로 & 플로우 스톱워치 엔진**(`internal/timer`)
  - 단조 시계와 벽시계 deadline 기반으로 정밀한 카운트다운(`25/5` · `50/10` · `90/20` 프리셋)과 플로우 스톱워치를 지원합니다.
  - 절전 모드 복귀 시 중복 정산 없이 정확하게 계산하며, 60초 이상 건너뛰기만 미완료로 기록하고 초기화는 기록하지 않습니다.
  - **잠금 / 자리 비움 자동 일시정지**: 화면 잠금, 절전, 또는 설정한 자리 비움 시간이 지나면 현재 라운드를 일시정지합니다(기본 켜짐, 기본 5분). 자리 비움은 마지막 입력 시점으로 되돌리며, 전체 화면·발표·회의 중에는 자리 비움으로 보지 않습니다. 다시 시작은 직접 해야 합니다.
- **매끄러운 VP9 알파 상태 전환 애니메이션**
  - `pink-maid` `v0.3.18`은 5개 상태(`focus` / `focus-end` / `break` / `long-break` / `celebrate`)의 `enter` / `exit` 전환 클립을 `idle` 허브를 통해 연결합니다.
  - 2단계 `staggered` 디졸브로 Porter-Duff 0.75 중간 투명 플래시를 제거하고, 예비 슬롯 사전 디코딩으로 전환 지연을 약 35% 줄였습니다.
  - 드래그·찌르기·일시정지는 지연 없이 즉시 전환되며, 전환 클립이 없는 커스텀 테마는 `180ms` 크로스페이드 + `240ms` squash 애니메이션으로 자동 폴백합니다.
  - 발밑 앵커(`canvas.anchor: "50% 92%"`)에 정확히 밀착하는 지면 그림자를 제공합니다.
- **내장 「동작 및 애니메이션」 인스펙터 & CLI 자동 감사**
  - `#/settings` → **단축키 및 고급 → 테마 개발자 도구**(접기식) 내장 디버그 스테이지: 체커보드 / 흰색 2종 배경, 발밑 십자선·바운딩 박스·`idle` 어니언 스킨, 10개 상태 전환, 단일 클립 `0.25x / 0.5x / 1x` 배속 및 24fps `±1` 프레임 이동.
  - 프리뷰 전용 디졸브 튜닝(`settings.json` 미저장), 브라우저 근사 정렬 스캔, 실제 데스크톱 펫 리허설 프로브(`MotionDebugCommand` / `MotionDebugReport`).
  - `node scripts/audit-transitions.mjs`(`scripts/auditserver` + `ffmpeg` VP9-RGBA + 헤드리스 Edge CDP)로 정확한 `dx / dy / dw / dh / IoU` 수정 목록과 투명 프레임 플래시 검증을 자동화합니다.
- **집중 태그 · 메모 · 수동 추가 및 삭제**
  - 설정에서 태그 라이브러리를 관리하고, 펫 캡슐 팝업에서 빠르게 전환하며 네이티브 플라이아웃(`#/note`)으로 집중 메모(최대 120자)를 작성할 수 있습니다. 자동 저장·호버 카드·통계 인라인 편집, 1–240분 수동 기록 추가 및 2단계 삭제를 지원합니다.
- **무의존 5트랙 백색소음 믹서**(`frontend/src/utils/ambient.ts`)
  - Web Audio로 빗소리·벽난로·바람·카페·핑크 노이즈를 실시간 합성하며 집중 시 자동 페이드인, 휴식/일시정지 시 자동 페이드아웃을 지원합니다.
- **유대 레벨 · 연속 집중 · 시간대별 대사**
  - 기록을 바탕으로 Lv.1–Lv.5 유대 레벨, 연속 집중 일수(Streak), 아침/낮/저녁/심야 인사 및 휴식 중 건강 알림을 제공합니다.
- **부드러운 집중 가드 (창 인식)**(`internal/guard`)
  - 제로 CGO Windows API로 전면 창을 메모리 내에서만 비교(기본 꺼짐, 저장·전송 없음). 유예 시간 초과 시 가볍게 알려주며 「이번 라운드 허용」을 지원합니다.
- **통합 설정 & 통계 창**(`#/settings`)
  - 4개 그룹 구성(집중 리듬 / 사운드 및 집중 가드 / 외관 및 펫 / 단축키 및 고급), 라이트 / 다크 / 시스템 연동, 크기(60%–180%)·불투명도(60%–100%), 기본값 표시 및 초기화, 분리된 유지관리·위험 작업 영역(2단계 확인), 90일 히트맵, 주간 회고(전주 대비), 일보/주보 Markdown 복사, UTF-8 BOM CSV, JSON 백업/복원(병합/덮어쓰기).
- **로컬 제어 API · CLI · Webhook · SMTC · Sidecar 플러그인** (기본 꺼짐, 상세: [docs/automation-and-plugins.md](docs/automation-and-plugins.md))
  - `127.0.0.1` 전용 HTTP + SSE 제어 API(Host 검증 + Bearer Token) 및 독립 CLI `maidoro-cli`.
  - 이벤트 필터링·HMAC-SHA256 서명·재시도를 지원하는 아웃바운드 Webhook.
  - Windows SMTC 기반 외부 미디어 플레이어 자동 재생/일시정지 연동.
  - 독립 프로세스 Sidecar 플러그인 호스트(권한 범위 임시 토큰, `settingsSchema` 자동 폼, 프라이빗 KV, Windows Job Object 정리, 예제: `plugins/example-hello/`).
- **핫 리로드 `.zip` 테마 팩**
  - `%APPDATA%\Maidoro\themes\` → 실행 파일 옆 `themes/` → 내장 테마 순으로 우선 로드하며 변경 사항을 자동 반영합니다. `theme.json`의 `transitions` 스키마와 Zip Slip 방지(최대 256 MiB)를 지원합니다.

---

## 빌드 및 실행

### 요구 사항

- **Windows 10 / 11**: Microsoft Edge WebView2 Runtime (Windows 11 기본 포함)
- **macOS 13+** (`arm64` / `amd64`): 시스템 내장 WKWebView. CI `.dmg`는 ad-hoc 서명이므로 첫 실행 시 Gatekeeper 경고가 뜨면 `xattr -dr com.apple.quarantine /Applications/Maidoro.app`을 실행하세요
- **Linux** (`amd64` / `arm64`, X11 / XWayland 지원): `libgtk-4-1`, `libwebkitgtk-6.0-4`, `gstreamer1.0-plugins-good`, `gstreamer1.0-plugins-bad` 필요 (집중 가드·자동 숨김·시스템 미디어 연동은 현재 Windows 전용)
- **빌드 도구**: Go **1.27+**, [Bun](https://bun.sh/), 선택 사항 `ffmpeg`

```bash
# 현재 플랫폼 빌드 (macOS는 HEVC-Alpha .mov로 자동 변환)
bun scripts/build.mjs

# mygo build로 패키지 생성 (macOS .dmg / Linux .deb + .tar.gz)
bun scripts/build.mjs --package

# Windows 래퍼 (scripts/build.mjs 호출)
pwsh -File scripts/build.ps1

# Go 단위 테스트만 실행
go test -v ./...

# 프론트엔드 단독 미리보기 (내장 Mock)
cd frontend && bun install && bun run dev
```

---

## 알려진 제한 사항

- **Windows SmartScreen 경고**: 코드 서명이 없는 로컬 빌드 `maidoro.exe`는 처음 실행할 때 SmartScreen 경고가 표시될 수 있습니다(「추가 정보 → 실행」으로 실행).
- **전역 단축키 충돌**: 다른 앱이나 OS가 이미 사용 중인 단축키는 등록에 실패하고 로그만 남기며 나머지 기능은 정상 동작합니다.
- **WebView2 의존성**: 경량화 Windows 10 등 WebView2 Runtime이 없는 환경에서는 별도 설치가 필요합니다.
- **시스템 방해 금지 연동(#8)**: Windows 10/11은 관리자 권한 없이 집중 지원 / 방해 금지를 자동 전환하는 공식 API를 제3자 앱에 제공하지 않습니다. Maidoro는 트레이 진행 아이콘만 제공하며 설정의 방해 금지 스위치는 설명과 함께 비활성 상태입니다. 필요 시 Windows 설정에서 직접 켜세요.

---

## 🤝 후원 및 지원

Maidoro가 집중 시간을 조금 더 따뜻하고 편안하게 만들어 주었다면, 지속적인 유지보수에 힘을 보태 주세요:

- **Afdian (爱发电)**: <https://ifdian.net/a/shirolin>
- **Ko-fi**: <https://ko-fi.com/shirolin>
- **GitHub Star**: [Shirolin/maidoro](https://github.com/Shirolin/maidoro) 오른쪽 상단의 ⭐ Star를 눌러 더 많은 분들이 발견할 수 있도록 응원해 주세요.

Issue와 Pull Request도 언제든 환영합니다! 제출 전에 [CONTRIBUTING.md](CONTRIBUTING.md)를 확인해 주세요.

---

## 기여 · 보안 · 라이선스

- 개발 가이드 및 PR 규칙: [CONTRIBUTING.md](CONTRIBUTING.md)
- 행동 강령: [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- 취약점 제보 및 보안 경계: [SECURITY.md](SECURITY.md)
- 로컬 API 및 플러그인 문서: [docs/automation-and-plugins.md](docs/automation-and-plugins.md)
- 변경 이력: [CHANGELOG.md](CHANGELOG.md)
- 서드파티 라이선스(Nunito SIL OFL 1.1 등): [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)
- 라이선스: 소스 코드는 **GNU General Public License v3.0 or later**(`GPL-3.0-or-later`, [LICENSE](LICENSE)), 내장 오리지널 캐릭터 에셋(`pink-maid` / `pink-casual`)은 **CC BY-NC-SA 4.0**([LICENSE-ASSETS.md](LICENSE-ASSETS.md))으로 별도 라이선스됩니다.
