<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>Windows / macOS / Linux 対応アニメ調メイドのデスクトップマスコット型ポモドーロタイマー — 透過オーバーレイ、アルファ遷移アニメーション、ゼロ CGO ネイティブビルド</b>
  </p>

  <p>
    <a href="README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <b>日本語</b> | <a href="README.ko.md">한국어</a>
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

## 主な機能（v0.9.0 時点）

- **集中体験の拡張（Issue #1–#10）**
  - **ラウンド延長 & フロー延長（#1）**：残り 1 分または 0 分待機中に `+5 min` で延長し、同じ記録に合算。設定「集中リズム」の「フロー延長」（初期値オフ）を有効にすると、0 分で柔らかい通知後に `+MM:SS` のカウントアップへ移行し、手動完了で休憩へ入ります。
  - **今日のタスクキュー（#2）**：`#/tasks` 独立フライアウトで単層タスク（タイトル・予定ポモドーロ数・タグ・並べ替え/削除/完了済み整理）を管理。選択中のタスクは 1 ラウンド完了ごとに自動 +1 され、タイトル/タグが記録に反映されます。`tasks.json` に保存し旧バックアップと互換。
  - **フルスクリーン / 会議の自動退避（#3）**：フルスクリーンアプリやホワイトリストの会議・録画プロセス検出時にマスコットを隠して通知音をミュートし、終了後に復元。会議・録画プロセス 7 件を内蔵し 3 スイッチは初期オン。自動退避と手動非表示は独立し、メモリ内検出のみ・ゼロ CGO。
  - **やさしい休憩ガイド（#4）**：オフ / 軽量カード / ソフトマスク（初期値はオフ）から選択。4-7-8 呼吸（2 回・計 38 秒）と 20-20-20 遠望（20 秒）を内蔵し、フォーカスを奪わずロックもしません。スキップまたは 2 分延期が常に可能。
  - **ローカル実績バッジウォール（#5）**：6 枚のバッジ（初対面 / 朝の相伴 / 深夜の見守り / フローの忍び / 七日之約 / 百錬成鋼）をローカル記録からリアルタイム算出。既存ユーザーはサイレントに点灯し通知を連発しません。テーマパックは `variants`（`minBondLevel` / `festival`）と `hiddenDialogues` で絆・祭日の彩蛋を追加可能。
  - **集中時間帯の分布分析（#6）**：統計の「集中リズム」カードで 24 時間・6 時間帯・曜日分布とゴールデン集中時間帯の要約を表示。直近 30/90 日・全期間とタグ絞り込みに対応し、新規依存なし。
  - **サウンド体験のアップグレード（#7）**：純 Web Audio の集中用ティック音（専用音量・集中時のみ）、ローカルカスタム環境音ループ（MP3/WAV/OGG/FLAC、≤ 50 MiB、集中に合わせてフェード、欠落やデコード失敗時は穏やかにフォールバック）、フェードイン付き通知音（任意）。
  - **トレイ進捗 & 集中アシスト連携（#8、一部実装）**：64×64 の動的トレイ進捗リング（5% 刻みスロットル、明暗タスクバー対応）と多言語ツールチップを実装。Windows は管理者権限なしでフォーカス アシスト / おやすみモードを自動切替できる公式 API を提供していないため、設定の該当スイッチは説明付きの無効表示です。
  - **集中シーンプリセット（#9）**：「ディープコーディング 50/10」「静心リーディング 25/5」「フロースプリント（ストップウォッチ）」の 3 テンプレートを内蔵し、16 件まで作成・編集・削除可能。設定画面とマスコット右クリックからワンクリック適用し、時間・モード・タグ・環境音・ティック・集中ガードを原子的に反映。手動微調整はテンプレートへ書き戻さず、実行中の切替でも現在ラウンドは維持。
  - **ローカル Markdown 日報の書き出し（#10）**：設定「詳細」でローカルフォルダとファイル名テンプレート（既定 `YYYY-MM-DD.md`、`YYYY`/`MM`/`DD` 対応）を指定。1 ラウンド完了ごとに自動同期し、統計の「ノートに同期」から手動実行も可能。`<!-- maidoro:start -->…<!-- maidoro:end -->` ブロックのみを原子的に置換し、手書き内容を保持します。

- **信頼できる Go タイマー & フロー計測エンジン**（`internal/timer`）
  - 単調クロック + 壁時計 deadline による高精度なカウントダウン（`25/5`・`50/10`・`90/20` プリセット）とフロー正時計（ストップウォッチ）。
  - スリープ復帰時の正確な再計算（多重補完なし）、60 秒以上のスキップのみ未完了として記録、リセット時は記録しません。
  - **ロック / アイドル時の自動一時停止**：画面ロック、スリープ、または設定したアイドル時間経過後に現在のラウンドを一時停止します（初期値オン、アイドル初期値 5 分）。アイドル時は最後の入力時点まで戻し、全画面・プレゼン・会議中は離席扱いしません。再開は手動です。
- **滑らかな VP9 アルファ状態遷移アニメーション**
  - `pink-maid` `v0.3.18` では 5 状態（`focus` / `focus-end` / `break` / `long-break` / `celebrate`）の `enter` / `exit` 遷移クリップを `idle` ハブ経由で接続。
  - 2 段階 `staggered` ディゾルブで Porter-Duff 0.75 の中点フラッシュを解消し、待機スロットの事前デコードで切り替え遅延を約 35% 短縮。
  - ドラッグ・つつき・一時停止は遅延ゼロの即時割り込み。遷移クリップを持たないカスタムテーマは `180ms` クロスフェード + `240ms` squash へ自動フォールバック。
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
- **ローカル制御 API・CLI・Webhook・SMTC・Sidecar プラグイン**（初期設定オフ、詳細：[docs/automation-and-plugins.md](docs/automation-and-plugins.md)）
  - `127.0.0.1` 限定 HTTP + SSE 制御 API（Host 検証 + Bearer Token）および独立 CLI `maidoro-cli`。
  - イベント絞り込み・HMAC-SHA256 署名・リトライ対応のアウトバウンド Webhook。
  - Windows SMTC による外部メディアプレーヤーの自動再生・一時停止連携。
  - 独立プロセス Sidecar プラグイン宿主（最小権限トークン、`settingsSchema` 自動フォーム、プライベート KV、Windows Job Object 終了管理、サンプル：`plugins/example-hello/`）。
- **ホットリロード対応 `.zip` テーマパック**
  - `%APPDATA%\Maidoro\themes\` 優先（次に実行ファイル同階層の `themes/`、最後に内蔵テーマ）で読み込み、ファイル変更を自動検知。`theme.json` の `transitions` スキーマと Zip Slip 防止（上限 256 MiB）に対応。

---

## ビルドと実行

### 必要環境

- **Windows 10 / 11**：Microsoft Edge WebView2 Runtime（Windows 11 は標準搭載）
- **macOS 13+**（`arm64` / `amd64`）：システム内蔵 WKWebView。CI 生成 `.dmg` は ad-hoc 署名のため、初回起動時にブロックされた場合は `xattr -dr com.apple.quarantine /Applications/Maidoro.app` を実行してください
- **Linux**（`amd64` / `arm64`、X11 / XWayland 対応）：`libgtk-4-1`、`libwebkitgtk-6.0-4`、`gstreamer1.0-plugins-good`、`gstreamer1.0-plugins-bad` が必要（集中ガード・自動非表示・システムメディア連携は現在 Windows 専用）
- **ビルド環境**：Go **1.27+**、[Bun](https://bun.sh/)、任意で `ffmpeg`

```bash
# 現在のプラットフォーム向けにビルド（macOS は自動的に HEVC-Alpha .mov へ変換）
bun scripts/build.mjs

# mygo build でパッケージ生成（macOS .dmg / Linux .deb + .tar.gz）
bun scripts/build.mjs --package

# Windows 向けラッパー（scripts/build.mjs を呼び出し）
pwsh -File scripts/build.ps1

# Go ユニットテストのみ実行
go test -v ./...

# フロントエンド単体プレビュー（内蔵 Mock）
cd frontend && bun install && bun run dev
```

---

## 既知の制限

- **Windows SmartScreen 警告**：コード署名のないローカルビルド `maidoro.exe` は初回起動時に SmartScreen の警告が表示される場合があります（「詳細情報 → 実行」で起動できます）。
- **グローバルショートカットの競合**：他のアプリや OS に占有されているキーは登録に失敗し、ログ出力のみで他機能は継続動作します。
- **WebView2 依存**：軽量版 Windows 10 など WebView2 Runtime 未導入の環境では、別途インストールが必要です。
- **システムのおやすみモード連携（#8）**：Windows 10/11 は管理者権限なしでフォーカス アシスト / おやすみモードを自動切替する公式 API を第三者に開放していません。Maidoro はトレイ進捗アイコンのみ提供し、設定のスイッチは説明付きの無効表示です。必要時は Windows の設定から手動で有効にしてください。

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
- 行動規範：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- 脆弱性報告とセキュリティ境界：[SECURITY.md](SECURITY.md)
- ローカル API・プラグイン開発ドキュメント：[docs/automation-and-plugins.md](docs/automation-and-plugins.md)
- 変更履歴：[CHANGELOG.md](CHANGELOG.md)
- サードパーティライセンス（Nunito SIL OFL 1.1 等）：[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)
- ライセンス：ソースコードは **GNU General Public License v3.0 or later**（`GPL-3.0-or-later`、[LICENSE](LICENSE)）、内蔵オリジナルキャラクター素材（`pink-maid` / `pink-casual`）は **CC BY-NC-SA 4.0**（[LICENSE-ASSETS.md](LICENSE-ASSETS.md)）で提供されます。
