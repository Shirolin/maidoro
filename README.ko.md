<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>Windows용 애니메이션 메이드 데스크톱 펫 뽀모도로 타이머 — 투명 오버레이, VP9 알파 전환 애니메이션, 제로 CGO 단일 실행 파일</b>
  </p>

  <p>
    <a href="README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <b>한국어</b>
  </p>

  <p>
    <a href="https://github.com/Shirolin/maidoro/releases/latest"><img src="https://img.shields.io/github/v/release/Shirolin/maidoro?color=success&label=Release" alt="Release" /></a>
    <a href="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml"><img src="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/Platform-Windows_10%2F11-0078D6?logo=windows&logoColor=white" alt="Platform" />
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

## 주요 기능 (v0.7.0 기준)

- **권위 있는 Go 뽀모도로 & 플로우 스톱워치 엔진**(`internal/timer`)
  - 단조 시계와 벽시계 deadline 기반으로 정밀한 카운트다운(`25/5` · `50/10` · `90/20` 프리셋)과 플로우 스톱워치를 지원합니다.
  - 절전 모드 복귀 시 중복 정산 없이 정확하게 계산하며, 60초 이상 건너뛰기만 미완료로 기록하고 초기화는 기록하지 않습니다.
- **매끄러운 VP9 알파 상태 전환 애니메이션**
  - `pink-maid` `v0.3.8`은 5개 상태(`focus` / `focus-end` / `break` / `long-break` / `celebrate`)의 `enter` / `exit` 전환 클립을 `idle` 허브를 통해 연결합니다.
  - 2단계 `staggered` 디졸브로 Porter-Duff 0.75 중간 투명 플래시를 제거하고, 예비 슬롯 사전 디코딩으로 전환 지연을 약 35% 줄였습니다.
  - 드래그·찌르기·일시정지는 지연 없이 즉시 전환되며, 전환 클립이 없는 테마(`pink-casual` `v0.3.3` 등)는 `180ms` 크로스페이드 + `240ms` squash 애니메이션으로 자동 폴백합니다.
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
- **핫 리로드 `.zip` 테마 팩**
  - `%APPDATA%\Maidoro\themes\` → 실행 파일 옆 `themes/` → 내장 테마 순으로 우선 로드하며 변경 사항을 자동 반영합니다. `theme.json`의 `transitions` 스키마와 Zip Slip 방지(최대 256 MiB)를 지원합니다.

---

## 빌드 및 실행

### 요구 사항

- Windows 10 / 11 (Microsoft Edge WebView2 Runtime 필요, Windows 11 기본 포함)
- Go **1.27+**
- [Bun](https://bun.sh/) (`frontend/` 빌드용)
- PowerShell 7 (`pwsh`)
- 선택: Microsoft Edge, `ffmpeg` (CLI 애니메이션 감사 실행 시)

```powershell
# 단일 실행 파일 빌드 (프론트엔드 → go test → dist/maidoro.exe)
pwsh -File scripts/build.ps1

# Go 단위 테스트만 실행
go test -v ./...

# CLI 전환 애니메이션 감사 (ffmpeg + 헤드리스 Edge CDP)
node scripts/audit-transitions.mjs

# 프론트엔드 단독 미리보기 (내장 Mock)
cd frontend && bun install && bun run dev
```

---

## 알려진 제한 사항

- **Windows SmartScreen 경고**: 코드 서명이 없는 로컬 빌드 `maidoro.exe`는 처음 실행할 때 SmartScreen 경고가 표시될 수 있습니다(「추가 정보 → 실행」으로 실행).
- **전역 단축키 충돌**: 다른 앱이나 OS가 이미 사용 중인 단축키는 등록에 실패하고 로그만 남기며 나머지 기능은 정상 동작합니다.
- **WebView2 의존성**: 경량화 Windows 10 등 WebView2 Runtime이 없는 환경에서는 별도 설치가 필요합니다.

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
- 취약점 제보 및 보안 경계: [SECURITY.md](SECURITY.md)
- 라이선스: **GNU General Public License v3.0 or later** (`GPL-3.0-or-later`) — 자세한 내용은 [LICENSE](LICENSE)를 참조하세요.
