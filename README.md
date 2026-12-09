# BiliGo

BiliGo 是一款輕量級的 Bilibili 桌面播放器（Go 撰寫），提供關鍵字搜尋、UP 主頻道、訂閱同步、觀看歷史與內建 libmpv 播放。**版本：V0.5.0**

> 本專案為第三方個人專案，與嗶哩嗶哩官方無任何關聯。使用前請閱讀 [LICENSE.md](LICENSE.md) 的免責聲明；安裝程式會要求你明確同意後才會安裝。

## About

- **語言**：Go 1.21+ / WebView UI（內嵌 HTML + JS）
- **平台**：Windows 10/11（x64）
- **授權**：MIT + 使用免責聲明
- **作者**：Aneter（[GitHub](https://github.com/aneterw)）
- **專案首頁**：https://github.com/aneterw/BiliGo

## 功能特色

- 🔍 關鍵字搜尋（分頁、顯示播放數 / 彈幕 / 收藏數 / 发布日期）
- 👤 UP 主頻道：頭像、粉絲數、影片數，影片方格與搜尋結果一致
- 📺 官方訂閱（B站帳號，自動分頁抓完整清單）+ APP 本機訂閱
- 📚 觀看歷史 / 搜尋歷史（網格版面，可點擊續播）
- 🎨 三種主題：深色、暖沙色日間、跟隨系統
- 🌐 三語系：繁體中文 / 简体中文 / English
- ▶️ 內建 libmpv 播放器 / 外部 mpv；Escape 一鍵返回影片列表
- 🔐 QR 碼登入 / 匯入 Netscape `cookies.txt`
- 🔄 `bili_ticket` 背景自動刷新（HMAC 簽章），`SESSDATA` 失效時提示重新登入
- 🖼️ 登入後頂部帳號鍵直接顯示 B站頭像與暱稱

## 安裝

1. 下載 `BiliGo_Setup_0.5.0.exe`（建議）或 `dist-biligo-portable.zip`。
2. 執行安裝程式：**必須在授權頁勾選「我接受授權合約」才能繼續**。
3. 可攜式版本解壓後直接執行 `biligo.exe`，請確認 `libmpv-2.dll` 與 exe 在同一資料夾。

## 帳號與 Cookie

- 於「設定 → 帳號登入」使用 QR 碼，或匯入瀏覽器/yt-dlp 匯出的 `cookies.txt`。
- Cookie 只保存在本機 `%APPDATA%\BiliGo\biligo_config.json`，不會上傳。
- `SESSDATA` 有效期以 cookie 第二段時間戳為準（QR 登入通常約 6 個月）；`bili_ticket` 約 3 天，App 會在剩餘不足 6 小時自動刷新並寫回設定。
- 「驗證帳號」圖示可隨時向 B站確認登入是否仍有效；失效時會提示重新掃碼。

## 鍵盤快捷鍵（播放器）

| 按鍵 | 功能 |
|------|------|
| Space | 播放 / 暫停 |
| ← / → | 快退 / 快轉 10 秒 |
| ↑ / ↓ | 音量 +5% / -5% |
| M | 靜音切換 |
| F | 全螢幕切換 |
| Esc | 關閉播放器並返回影片列表 |

## 從原始碼建置

```powershell
# 一般版（mock player，便於開發）
.\build.ps1

# 正式版（需要 C:/mpv/include 與 C:/mpv/lib/libmpv.a）
.\build.ps1 -WithMpv

# 製作安裝程式（需要 Inno Setup 6）
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" installer.iss
```

輸出：
- `dist\biligo.exe`（程式）
- `dist\libmpv-2.dll`（播放器執行期 DLL）
- `dist-biligo-portable.zip`（可攜式包）
- `dist\BiliGo_Setup_0.5.0.exe`（安裝包）

## 專案結構

```
main.go                 程式入口、綁定服務、背景刷新票據
internal/bili/          B站 API（WBI 簽名、搜尋、播放、訂閱、票據刷新）
internal/service/       業務邏輯（搜尋、播放器、歷史、訂閱、登入、設定）
internal/storage/       本機 JSON 儲存（歷史、訂閱、Session）
internal/mpv/           libmpv cgo 綁定（含 mock）
internal/theme/         深色 / 暖沙日間主題 CSS
internal/i18n/          三語系
ui/                     內嵌前端（index.html / app.js）
installer.iss           Inno Setup 安裝腳本（含授權同意頁）
LICENSE.md              MIT 授權與使用免責聲明
```

## 授權與免責

本軟體僅供個人試用，以「現況」提供，不附任何保證。使用後發生的一切後果（包含但不限於帳號風控、Cookie 洩漏、資料或裝置損壞）皆由使用者自行承擔，開發者不負任何責任。詳見 [LICENSE.md](LICENSE.md)。
