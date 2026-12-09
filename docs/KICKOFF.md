# BiliGo 開案交接文件（KICKOFF）

> 建立日期：2026-12-04
> 來源專案：BiliFlow（github.com/aneterw/BiliFlow，v0.5.4，HEAD `bc184c6`）
> 本文件是 BiliGo 與 BiliFlow 之間的唯一決策交接；新對話開工前先讀這份。

---

## 1. 專案定位

- **BiliFlow 已達現階段目標**（搜尋分頁、UP 主清單、播放返回來源頁、解析度優先排序、CDN 輪換、玻璃 UI、v0.5.4 發佈），之後**擱置維護、不再大改**。
- **BiliGo = 全部用 Go 重寫的後繼專案**：功能完整對等 BiliFlow，但體積從 128.7MB 大幅下降，只做 Bilibili。
- YouTube 之後**可能**加入，但其流解析（SABR / PoToken）與 B 站差異大，**不是**「邏輯相似所以低成本」的項目；架構上僅預留 extractor 介面，成本另計。

## 2. 決策記錄

| 項目 | 決定 | 理由 / 取捨 |
|---|---|---|
| 語言 / 框架 | **Go + MyGo** | Go 單一執行檔；MyGo（egoist/mygo，MIT）原生 GPU 繪製（D3D11）或 WebView2 前端，另有 Liquid Glass plugin |
| UI | **先 Web 後原生** | v0.1 直接沿用 BiliFlow 玻璃 UI（html/css/js），只換 js_api 呼叫層 → UI 零重寫、外觀不打折；穩定後再評估轉 MyGo 原生 |
| 播放器 | **libmpv + cgo** | 最接近現狀：試播退讓、解析度優先排序、CDN 輪換演算法直接搬；DLL 用精簡 build 控制體積 |
| v0.1 範圍 | **完整對等 BiliFlow** | 全部 37 個 js_api 功能移植（見 §5、§7） |
| 平台 | **僅 Bilibili（Windows 先行）** | 不做多平台；YouTube 只留介面 |
| 專案位置 | `C:\Users\Aneter-MiniPC\BiliGo` | 本目錄，獨立 git repo；GitHub remote 建立時再說 |

## 3. 參考資料

| 資料 | 說明 |
|---|---|
| MyGo — mygo.run / github.com/egoist/mygo | MIT、~7MB、v0.8.x（新框架，成熟度風險）、原生 D3D11 或 WebView2、Liquid Glass plugin |
| MyDouyin — github.com/margbug01/MyDouyin | **Apache-2.0，可合法參考**；Go + MyGo，Windows 安裝包實測 9.26MB（portable exe 29.6MB）；B 站模式：DASH → 本地代理 → HLS；Media Foundation + D3D11 硬解；YouTube 用純 Go SABR + 按需隱藏 WebView 鑄 PoToken |
| BiliFlow repo | 邏輯來源（唯讀參考，原封擱置） |

## 4. 體積解剖（BiliFlow 128.7MB → BiliGo 目標 <30MB）

| 組成 | 大小 | BiliGo 對應方案 |
|---|---|---|
| `libmpv-2.dll` | 98.1MB | 精簡 build（僅需的解協議/解碼器），估 15~30MB |
| `ffmpeg` / `ffprobe` | 210.8MB raw（安裝包內壓縮） | **整個拿掉**：ffprobe 只用於試播探測，拿掉後靠「試播退讓」既有機制（本來就是最終防線） |
| Python 直譯器 + 依賴 | ~70MB（numpy+openblas 26MB、Pillow 10.7MB 未被 import，屬候選清除） | Go 原生，無直譯器、無 numpy/PIL |
| 玻璃 UI + i18n | 小 | 原封沿用 |

## 5. 移植對照表

### 5.1 `main.py` → js_api（37 個方法，Go 綁定需求規格）

| 分組 | 方法 |
|---|---|
| 設定 / 主題 / i18n（9） | `get_config` `save_config` `apply_theme` `reset_config` `get_strings` `set_language` `get_rid_categories` `get_themes` `get_theme_css` |
| 搜尋（5） | `search_hot` `search_videos` `search_up` `get_last_results` `clear_last_results` |
| 訂閱（4） | `get_subscriptions` `add_subscription` `remove_subscription` `get_bili_subscriptions` |
| 觀看歷史（4） | `get_watch_history` `add_watch_history` `remove_watch_history` `clear_watch_history` |
| 關鍵字歷史（3） | `get_keyword_history` `remove_keyword_history` `clear_keyword_history` |
| 播放器（7） | `play_video` `stop_playback` `get_libmpv_status` `libmpv_status` `pause_internal` `seek_internal` `reposition_internal` |
| 路徑 / 驗證（3） | `browse_file` `validate_path` `validate_settings_paths` |
| 生命週期（2） | `_on_shown` `_on_closing` |

### 5.2 `core/` → Go 模組

| BiliFlow 模組 | 職責 | BiliGo |
|---|---|---|
| `search.py` | WBI 簽名、關鍵字搜尋（page_size=30）、熱門分類、UP 主清單（ps=40） | Go 重寫 |
| `play.py` | 影片資訊/流解析、**試播退讓、解析度優先排序、CDN 輪換、fps≤60 後備**、yt_dlp 備援（line 14/127，Go 版可砍） | Go 重寫 + golden test |
| `results.py` | 結果整理 | Go 重寫 |
| `libmpv_player.py` | 內部播放器（rect 定位、pause/seek/reposition） | cgo 綁定 libmpv |
| `player.py` | 外部播放器（mpv / VLC） | Go 重寫 |
| `watch_history.py` / `history.py` | 觀看歷史 / 關鍵字歷史 | Go 重寫 |
| `subscriptions.py` / `subs_sync.py` | 訂閱 / 訂閱同步（`fetch_followings`） | Go 重寫 |
| `settings.py` / `themes.py` / `i18n.py` | 設定 / 主題 CSS / 三語 | Go 重寫（i18n JSON 原封沿用） |
| `validate.py` / `paths.py` / `winutil.py` | 路徑驗證 / 路徑管理 / Windows 工具 | Go 重寫 |

## 6. 分階段路線圖

| Phase | 內容 | 驗收 |
|---|---|---|
| **0 — Spike** | MyGo webview 起窗 + libmpv cgo 播放一條 URL + 極簡搜尋框 | 「搜尋→播放」最小閉環跑通；驗證 MyGo v0.8 可用性 |
| **1 — 核心移植** | 搜尋/歷史/訂閱/設定/i18n + js_api 綁定 + 搬 UI 三件套 | **Golden test：同輸入輸出須與 BiliFlow 一致**（尤其 `play.py` 選流） |
| **2 — 播放器** | 試播退讓、解析度優先、CDN 輪換、三播放模式、播放後返回來源頁 | §7 清單逐項過 |
| **3 — 打包發佈** | Go 單 exe + 精簡 libmpv DLL + 圖示 | 安裝包 <30MB、功能不打折 |
| **4 —（可選）YouTube** | extractor 介面實作 | 另立計畫評估成本 |

## 7. 功能對等驗收清單（v0.1 = 全部勾完）

- [ ] 關鍵字搜尋 + 分頁列（page_size=30；方向鈕 `«»` 滑動 ±6 不載入、點頁碼才載入）
- [ ] 熱門分類（rid）搜尋
- [ ] UP 主清單 + 分頁（ps=40、每頁 40、返回來源頁確定性）
- [ ] 觀看歷史（增 / 刪 / 清）、關鍵字歷史（增 / 刪 / 清）
- [ ] 訂閱（增 / 刪 / 批次同步）
- [ ] 設定（播放器路徑、cookies、主題、語言）+ 路徑驗證
- [ ] 主題切換（theme CSS）+ i18n 三語（zh-TW / zh-CN / en，含 `data-i18n-title`）
- [ ] 播放：內部 libmpv（矩形定位 / pause / seek / reposition）+ 外部 mpv / VLC
- [ ] **選流鐵律：akam 必須排在解析度之前、不可移除**（mpv curl 必 403，ffprobe/urllib 探測擋不住）
- [ ] 解析度優先排序 `(akam, -height, av01, -tbr)`；AV1 為同解析度 tie-break
- [ ] fps ≤60 後備規則（`_prefer_fps60` 最外層）
- [ ] CDN 輪換：非 akam 串流涵蓋最高解析度才停，attempts=3、每次 +0.5s
- [ ] 播放後返回來源頁（`playerOriginPage` 邏輯，雙觸發冪等）
- [ ] 搜尋列 UI：玻璃膠囊輸入框 + 圓形放大鏡鈕（載入旋轉）、置中三欄網格

## 8. 風險清單

| 風險 | 說明 | 對策 |
|---|---|---|
| MyGo 很新 | v0.8.x，API 可能變動 | Phase 0 spike 先驗證；鎖版本 |
| libmpv cgo | cgo 編譯、DLL 隨包、跨平台限制 | 只做 Windows；精簡 build 事先驗證播放相容性 |
| WBI 簽名 / B 站 API 改版 | 隨時可能失效 | 模組化隔離，方便單點更新；比對 BiliFlow 現行實作 |
| Golden test 漂移 | BiliFlow 擱置後 B 站行為變化 | 以「同輸入同輸出」測試為準，不以線上實況為準 |
| YouTube 成本被低估 | SABR / PoToken 與 B 站完全不同 | 不列入 v0.1 |

## 9. BiliFlow 減肥備忘（擱置中，隨時可做、與 BiliGo 互不衝突）

三步驟、**只動打包層不動邏輯**，不會對現有效果打折：
1. **精簡 libmpv build**（98.1MB → 15~30MB）— 唯一有非零風險的一步，換 build 後需跑一次代表性影片（DASH/HLS/akam）回歸
2. **砍 ffmpeg/ffprobe** — 安裝包縮一大截；拿掉探測後靠既有「試播退讓」機制，行為本來就是最終防線
3. **清無用依賴**（numpy+openblas 26MB、Pillow 10.7MB 未被 import）— 純刪除

驗證方式：既有 mock 測試（秒級）+ 只跑一次真實解析/播放。**現階段擱置，BiliFlow 維持 v0.5.4 原樣。**

## 10. 交接檔案清單

### A. 交接核心（本文件）
- `BiliGo/docs/KICKOFF.md` — 本檔，唯一決策交接文件。

### B. 原封搬過去（Phase 1 開工時複製，Web UI 路線資產）
| 來源（BiliFlow） | 說明 |
|---|---|
| `ui/index.html`、`ui/style.css`、`ui/app.js` | 玻璃 UI 三件套，之後只改 js_api 呼叫層 |
| `i18n/zh-TW.json`、`i18n/zh-CN.json`、`i18n/en.json` | 三語字串 |
| `assets/` 圖示 | 應用圖示等 |

### C. 只作參考、不搬（Go 重寫的對照來源，唯讀）
- `main.py`（37 個 js_api = 需求規格）
- `core/play.py`（選流鐵律 + golden test 基準）、`core/search.py`、`core/libmpv_player.py`、`core/player.py`、`core/results.py`、`core/watch_history.py`、`core/history.py`、`core/subscriptions.py`、`core/subs_sync.py`、`core/settings.py`、`core/themes.py`、`core/i18n.py`、`core/validate.py`、`core/paths.py`、`core/winutil.py`
- 排序/輪換測試腳本（如 `test_resolution_first.py`）→ 搬成 BiliGo golden test

### D. 不搬
`requirements.txt`、`BiliFlow.spec`、`installer.iss`、`dist/` 產物、git 歷史 — BiliFlow 原封擱置。

---

### 開工備忘（給新對話）
1. 工作目錄：`C:\Users\Aneter-MiniPC\BiliGo`（已 `git init`，尚無 remote、尚無 commit）
2. 第一件事：Phase 0 spike（MyGo webview + libmpv cgo 最小閉環）
3. 未經使用者明確要求：不 commit、不 push、不建 GitHub repo
4. 語言：回覆一律繁體中文；程式碼/路徑/識別符保持英文
