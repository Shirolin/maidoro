<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>Windows 向けアニメ調メイドのデスクトップマスコット型ポモドーロタイマー — 透過オーバーレイ、VP9 アルファ遷移アニメーション、ゼロ CGO 単一実行ファイル</b>
  </p>

  <p>
    <a href="README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <b>日本語</b> | <a href="README.ko.md">한국어</a>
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

## 概要

**Maidoro** は、`github.com/egoist/mygo` と React + TypeScript + Vite で構築された Windows 向けデスクトップマスコット型ポモドーロタイマーです。システム標準の Edge WebView2 ランタイムを活用し、CGO や MSVC ツールチェーンなしで単一実行ファイル（`dist/maidoro.exe`）としてビルドできます。

すべてのデータ・音声合成・アニメーション・設定は 100% ローカルで動作し、アカウント登録や外部サーバーとの通信は一切ありません。

---

## プレビュー

| 集中モード | 休憩モード | ミニモード |
| :---: | :---: | :---: |
| ![Focus Mode](docs/screenshots/focus.png) | ![Break Mode](docs/screenshots/break.png) | ![Mini Mode](docs/screenshots/mini.png) |

| 設定画面（フレームレス統合 UI） | 動作とアニメーション検証 | 統計・振り返り画面 |
| :---: | :---: | :---: |
| ![Settings](docs/screenshots/settings.png) | ![Motion Inspector](docs/screenshots/motion.png) | ![Stats](docs/screenshots/stats.png) |

---

## 主な機能（v0.7.0 時点）

- **信頼できる Go タイマー & フロー計測エンジン**（`internal/timer`）
  - 単調クロック + 壁時計 deadline による高精度なカウントダウン（`25/5`・`50/10`・`90/20` プリセット）とフロー正時計（ストップウォッチ）。
  - スリープ復帰時の正確な再計算（多重補完なし）、60 秒以上のスキップのみ未完了として記録、リセット時は記録しません。
- **滑らかな VP9 アルファ状態遷移アニメーション**
  - `pink-maid` `v0.3.8` では 5 状態（`focus` / `focus-end` / `break` / `long-break` / `celebrate`）の `enter` / `exit` 遷移クリップを `idle` ハブ経由で接続。
  - 2 段階 `staggered` ディゾルブで Porter-Duff 0.75 の中点フラッシュを解消し、待機スロットの事前デコードで切り替え遅延を約 35% 短縮。
  - ドラッグ・つつき・一時停止は遅延ゼロの即時割り込み。遷移クリップを持たないテーマ（`pink-casual` `v0.3.3` など）は `180ms` クロスフェード + `240ms` squash へ自動フォールバック。
  - 足元アンカー（`canvas.anchor: "50% 92%"`）に追従する接地シャドウ。
- **内蔵「動作とアニメーション」インスペクター & CLI 監査**
  - `#/settings` → **ショートカットと詳細 → テーマ開発者ツール**（折りたたみ式）に専用デバッグステージを内蔵：チェッカーボード / 白背景の 2 種背景、足元十字線・バウンディングボックス・`idle` オニオンスキン、10 状態切替、単一クリップの `0.25x / 0.5x / 1x` 再生と 24fps `±1` フレーム送り。
  - プレビュー専用のディゾルブ調整（`settings.json` 非保存）、ブラウザ近似アライメントスキャン、デスクトップマスコット実機でのリハーサルプローブ（`MotionDebugCommand` / `MotionDebugReport`）。
  - `node scripts/audit-transitions.mjs`（`scripts/auditserver` + `ffmpeg` VP9-RGBA + ヘッドレス Edge CDP）で、正確な `dx / dy / dw / dh / IoU` 修正リストと透過フレームのフラッシュ検証を自動化。
- **集中タグ・メモ・手動補完と削除**
  - 設定でタグライブラリを管理し、マスコットカプセルのポップアップからワンクリック切替 & ネイティブフライアウト（`#/note`）で集中メモ（120 文字）を入力可能。自動保存・ホバー表示・統計でのインライン編集、1〜240 分の手動補完登録と 2 ステップ削除に対応。
- **依存ゼロの 5 トラック環境音ミキサー**（`frontend/src/utils/ambient.ts`）
  - Web Audio で雨・暖炉・風・カフェ・ピンクノイズをリアルタイム合成。集中時の自動フェードイン、休憩・一時停止時の自動フェードアウトに対応。
- **絆レベル・連続記録・時間帯別セリフ**
  - 履歴から Lv.1〜Lv.5 の絆レベル、連続集中日数（Streak）、朝・昼・夜・深夜の挨拶、休憩中の健康リマインダーを自動生成。
- **やさしい集中ガード（ウィンドウ認識）**（`internal/guard`）
  - ゼロ CGO の Windows API で前面ウィンドウをメモリ内照合（初期設定オフ、保存・送信なし）。猶予時間超過時に穏やかに通知し、「このラウンドは免除」にも対応。
- **統合設定 & 統計ウィンドウ**（`#/settings`）
  - 4 カテゴリ構成（集中リズム / サウンドと集中ガード / 外観とマスコット / ショートカットと詳細）、ライト / ダーク / システム連動、サイズ（60%–180%）・不透明度（60%–100%）、既定値表示とリセット、独立したメンテナンス・危険操作エリア（2 段階確認付き）、90 日ヒートマップ、週次レビュー（前週比）、日報 / 週報 Markdown コピー、UTF-8 BOM CSV、JSON バックアップ / 復元（マージ / 上書き）。
- **ホットリロード対応 `.zip` テーマパック**
  - `%APPDATA%\Maidoro\themes\` 優先（次に実行ファイル同階層の `themes/`、最後に内蔵テーマ）で読み込み、ファイル変更を自動検知。`theme.json` の `transitions` スキーマと Zip Slip 防止（上限 256 MiB）に対応。

---

## ビルドと実行

### 必要環境

- Windows 10 / 11（Microsoft Edge WebView2 Runtime が必要。Windows 11 は標準搭載）
- Go **1.27+**
- [Bun](https://bun.sh/)（`frontend/` のビルド用）
- PowerShell 7（`pwsh`）
- 任意：Microsoft Edge・`ffmpeg`（CLI アニメーション監査を実行する場合）

```powershell
# 単一実行ファイルのビルド（フロントエンド → go test → dist/maidoro.exe）
pwsh -File scripts/build.ps1

# Go ユニットテストのみ実行
go test -v ./...

# CLI 遷移アニメーション監査（ffmpeg + ヘッドレス Edge CDP）
node scripts/audit-transitions.mjs

# フロントエンド単体プレビュー（内蔵 Mock）
cd frontend && bun install && bun run dev
```

---

## 既知の制限

- **Windows SmartScreen 警告**：コード署名のないローカルビルド `maidoro.exe` は初回起動時に SmartScreen の警告が表示される場合があります（「詳細情報 → 実行」で起動できます）。
- **グローバルショートカットの競合**：他のアプリや OS に占有されているキーは登録に失敗し、ログ出力のみで他機能は継続動作します。
- **WebView2 依存**：軽量版 Windows 10 など WebView2 Runtime 未導入の環境では、別途インストールが必要です。

---

## 🤝 サポート・スポンサー

Maidoro が毎日の集中時間を少し心地よくできたなら、継続的なメンテナンスへの応援をお願いします：

- **Afdian (愛発電)**：<https://ifdian.net/a/shirolin>
- **Ko-fi**：<https://ko-fi.com/shirolin>
- **GitHub Star**：[Shirolin/maidoro](https://github.com/Shirolin/maidoro) の右上にある ⭐ Star を付けて、プロジェクトを広めるお手伝いをしていただけると嬉しいです。

Issue や Pull Request も歓迎しています！送信前に [CONTRIBUTING.md](CONTRIBUTING.md) をご確認ください。

---

## コントリビュート・セキュリティ・ライセンス

- 開発ガイドと PR 規約：[CONTRIBUTING.md](CONTRIBUTING.md)
- 脆弱性報告とセキュリティ境界：[SECURITY.md](SECURITY.md)
- ライセンス：**GNU General Public License v3.0 or later**（`GPL-3.0-or-later`）— 詳細は [LICENSE](LICENSE) を参照してください。
