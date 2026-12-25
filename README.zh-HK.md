# CirSSH

[English](README.md) | 繁體中文

Windows 用的 SSH 終端機、SFTP 檔案傳送及 AI 助手,全部在一個 `.exe` 之內。

版本 1.1.0 · 由 Cirtron Technology Development Ltd. 開發

## 功能

**終端機**
- 多分頁終端機(xterm.js,256 色),會跟隨視窗大小調整
- 用滑鼠選取文字即可複製;用右鍵、`Ctrl+Shift+V` 或 `Shift+Insert` 貼上
- 在終端機輸出中搜尋(`Ctrl+Shift+F`):標示所有符合項目,可區分大小寫,上一個/下一個
- **已儲存的指令:** 儲存常用指令,按一下就傳送到終端機(見下文)
- 字體大小:`Ctrl` + 滑鼠滾輪,或 `Ctrl+=` / `Ctrl+-` / `Ctrl+0`
- 顏色:三個主題,或自訂文字、背景、游標、選取及 16 種基本顏色
  (即 `ls` 用來顯示資料夾、程式、壓縮檔、連結及彩色背景的顏色),附預覽
- 即使伺服器沒有設定,`ls` 的檔案名稱也會有顏色(可以關閉)
- 在已中斷連線的分頁按 `Enter`(或按 **Reconnect**(重新連線))即可再次連線

**AI 助手**(見下文)
- 請 AI 幫你設定伺服器或除錯:它會執行指令、讀取檔案並建議修改
- 支援經電腦上已安裝的 Claude Code 使用你的 **Claude 訂閱**(不需 API 金鑰)、
  經 Anthropic API 使用 **Claude**,以及任何 **OpenAI 相容** 伺服器(Ollama、
  LM Studio、vLLM、OpenAI、DeepSeek …),所以也可以完全在你自己的網絡內運行
- 唯讀指令會自動執行;任何會修改伺服器的動作都會等你按 **Run**(執行),
  你也可以先修改指令。修改檔案會顯示差異(diff)並保留備份。

**檔案傳送**
- **This PC**(本機)及 **Server**(伺服器)兩個窗格,按 **Files**(檔案)(或按 `Ctrl+Shift+E`)才會顯示,
  平時終端機可以用盡整個視窗。窗格隱藏時,**Files** 按鈕會顯示有多少個傳送正在進行。
- 瀏覽兩邊的檔案;在伺服器上重新命名、刪除、新增資料夾及更改權限
- 在兩個窗格之間拖放檔案及資料夾,或從 Windows 檔案總管拖放到 Server 窗格或終端機上載
- 會複製整個資料夾;傳送佇列顯示進度、速度及剩餘時間,可以取消
- 覆寫前會先詢問:覆寫、略過、全部覆寫、全部略過

**用你自己的編輯器修改伺服器檔案**
- 在 Server 窗格雙按檔案,或按 `F4`,或右鍵 → **Edit**(編輯)
- 檔案會用「記事本」開啟,或用你在設定中選擇的編輯器(例如 Notepad++、VS Code)
- 每次儲存,檔案都會上載回伺服器;擁有者及權限保持不變
- 如果伺服器上的檔案期間被別人改過,覆寫前會先詢問你
- 檔案上限 50 MB;更大的檔案請改為下載

**工作階段及安全**
- 已儲存的工作階段(session),可分資料夾。每個工作階段都有名稱;側邊欄顯示名稱,
  下面是 IP 位址或主機名稱(如果埠不是 22,也會顯示埠)。
- 不用儲存的快速連線:在側邊欄頂部輸入 `user@host:port`
- **匯出/匯入工作階段清單**(見下文),方便搬到另一部電腦或作備份
- 支援密碼、keyboard-interactive、OpenSSH/PEM 金鑰及 PuTTY `.ppk` 金鑰(v2 及 v3)登入,
  有沒有密碼短語(passphrase)都可以
- 已儲存的密碼及密碼短語用 Windows DPAPI 加密:只有你在這部電腦上的 Windows 帳戶才能讀取
- 會檢查主機金鑰:新伺服器會顯示指紋讓你確認;金鑰改變了會拒絕連線
- 每個工作階段可設本機(`-L`)及遠端(`-R`)埠轉發;keep-alive

## 下載

從本 repository 的 [Releases](../../releases) 頁面下載 `CirSSH.exe`。它可在
Windows 10/11 x64 上運行,不需安裝(見[系統需求](#系統需求))。

## 開始使用

1. 把 `CirSSH.exe` 複製到電腦上並執行。不需安裝。
2. 按 *Sessions*(工作階段)旁的 **+**,輸入 **Name**(名稱)及 **Host**(主機:IP 位址或主機名稱),
   用戶名稱及登入方式可選填。按 **Save & connect**(儲存並連線)。
3. 第一次連線時,核對伺服器的指紋,然後按 **Trust & connect**(信任並連線)。如有需要,輸入密碼;
   剔選 *Save*(儲存)可以保留密碼,它會用你的 Windows 帳戶加密。
4. 按分頁工具列上的 **Files** 顯示檔案窗格。在兩個窗格之間拖放檔案即可傳送。
5. 在 Server 窗格雙按檔案即可編輯。在編輯器中儲存,檔案就會上載。

下次在側邊欄雙按該工作階段即可連線。

## 設定

按視窗左上角的滑桿按鈕開啟設定。

| 設定 | 預設 | 作用 |
|---------|---------|--------------|
| Font size(字體大小) | 14 | 所有分頁的終端機字體大小(8–32)。`Ctrl` + 滑鼠滾輪也可以改。 |
| Font(字體) | Cascadia Mono, Consolas… | 終端機字體;留空即用預設清單 |
| Colours(顏色) | CirSSH dark | 終端機主題:CirSSH dark、Light、Solarized dark,或 **Custom…**(自訂)逐一揀選顏色(見下文) |
| History lines(歷史行數) | 10000 | 每個終端機可向上捲動的行數(500–100000) |
| Blinking cursor(閃爍游標) | 開 | |
| Copy text when selected(選取即複製) | 開 | 用滑鼠選取文字時複製到剪貼簿 |
| Colour file names in `ls`(`ls` 檔案名稱顏色) | 開 | 登入後,如果伺服器顯示 bash/zsh 的 `$` 或 `#` 提示符號而 `ls` 未有 alias,CirSSH 會靜靜地執行 `alias ls='ls --color=auto'`。這個指令不會顯示出來。 |
| Editor(編輯器) | 記事本 | 用來編輯伺服器檔案的程式;按 **Browse…**(瀏覽)揀選例如 `notepad++.exe` 或 `Code.exe` |
| Double-click(雙按) | Edit the file(編輯檔案) | 在 Server 窗格雙按檔案時的動作:編輯或下載 |

**自訂顏色:** 選 *Colours → Custom…*。它會由你原本的主題開始;*Start from*(由…開始)可複製
另一個主題。20 種顏色都可以更改;預覽會顯示 `ls` 及 `grep` 的輸出。`ls` 用亮藍色顯示資料夾、
亮綠色顯示程式、亮紅色顯示壓縮檔、亮青色顯示連結、亮洋紅色顯示圖片(粗體文字用亮色)。
彩色背景用基本顏色:例如 `/tmp` 這類共用資料夾會以綠色背景顯示。

## 鍵盤

| 按鍵 | 動作 |
|------|--------|
| **分頁** | |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | 下一個/上一個分頁 |
| `Ctrl+Shift+W` | 關閉分頁(用滑鼠中鍵按分頁也會關閉) |
| 在已中斷連線的分頁按 `Enter` | 重新連線 |
| **終端機** | |
| `Ctrl+Shift+C` | 複製選取的文字 |
| `Ctrl+Shift+V`、`Shift+Insert`、右鍵 | 貼上 |
| `Ctrl+Shift+F` | 搜尋;然後 `Enter` / `Shift+Enter`(或 `F3` / `Shift+F3`)找下一個/上一個,`Esc` 關閉 |
| `Ctrl` + 滑鼠滾輪、`Ctrl+=` / `Ctrl+-` / `Ctrl+0` | 放大/縮小/預設字體(所有分頁) |
| `Ctrl+Shift+Space` | 已儲存指令選單;輸入文字篩選,`↑`/`↓` 及 `Enter` 傳送,`Esc` 關閉 |
| `Ctrl+Shift+E` | 顯示/隱藏檔案窗格(等同 **Files** 按鈕) |
| `Ctrl+Shift+A` | 顯示/隱藏 AI 助手(等同 **AI** 按鈕) |
| **AI 助手** | |
| `Enter` / `Shift+Enter` | 傳送/換行 |
| `Esc` | 返回終端機 |
| **檔案窗格** | |
| `Enter` / 雙按 | 開啟資料夾;如果是檔案:開啟它(This PC)或編輯它(Server;或下載,見設定) |
| `Backspace` | 上一層資料夾 |
| `F2` / `Del` / `F5` | 重新命名/刪除/重新整理 |
| `F4`(Server 窗格) | 用你的編輯器編輯選取的檔案 |
| `Ctrl+A`、`Ctrl`/`Shift` + 按一下、方向鍵 | 選取 |

## 系統需求

Windows 10/11 x64。CirSSH 使用 Microsoft Edge **WebView2** 執行環境,Windows 11 及
較新的 Windows 10 已內置。如果沒有,CirSSH 會提議安裝。

## 資料

儲存在 `%APPDATA%\CirSSH\`:

| 檔案 | 內容 |
|------|----------|
| `sessions.json` | 已儲存的工作階段(密碼只以 DPAPI 加密資料儲存) |
| `known_hosts`   | 已信任的主機金鑰(OpenSSH 格式) |
| `settings.json` | 設定對話框中的偏好設定 |
| `snippets.json` | 已儲存的指令 |
| `ai.json`       | AI 伺服器及選項(API 金鑰只以 DPAPI 加密資料儲存) |

Claude Code 在一個空資料夾 `%LOCALAPPDATA%\CirSSH\claude-work\` 內運行,對話進行期間,
這資料夾也存放每個對話的工具設定。Claude Code 照常把自己的對話紀錄存放在 `%USERPROFILE%\.claude\`。

用 **Edit** 開啟的檔案,編輯期間會複製到 `%TEMP%\CirSSH-edit\`。超過 7 天的副本會在
CirSSH 啟動時刪除。

如果伺服器的金鑰因正當理由改變(例如重新安裝),請在 `known_hosts` 刪除它那一行;
錯誤訊息會列出行號。

## 已儲存的指令

按終端機上方的 **Commands**(指令)(或按 `Ctrl+Shift+Space`)查看已儲存的指令。
按一下其中一個,或用方向鍵揀選後按 `Enter`,即可傳送到終端機。

- **＋ New command…**(新增指令)儲存一個新指令。如果終端機內有選取的文字,會自動填入。
- **Run immediately**(立即執行)(每個指令各自設定):剔選時,指令後會自動按 Enter。不剔選時,
  指令只會輸入到提示符號後,你可以修改後才自己按 Enter。
- **Show for:**(顯示於)*All sessions*(所有工作階段,預設)或 *Only*(只限)某一個已儲存的工作階段;
  這種指令只會在該工作階段的分頁中出現。刪除工作階段時,它的指令也會一併刪除。
- 一個指令可以有多行;會以一次貼上的方式傳送。
- 在指令上按右鍵(或按 ✎)可編輯、複製或刪除。

## AI 助手

按終端機上方的 **AI**(或按 `Ctrl+Shift+A`),在終端機旁開啟助手。
描述你想設定甚麼或出了甚麼問題(「nginx 傳回 502」、「磁碟滿了」、「每日備份
/var/www」)。AI 會用指令查看情況,解釋它的發現,並建議修正方法。
每個分頁有自己的對話;**⟳** 開始新對話。

**設定方法:** Settings(設定)→ *AI assistant*(AI 助手)→ **＋ Claude Code (訂閱)**、**＋ Claude API** 或 **＋ OpenAI-compatible**(OpenAI 相容)。

| | Claude Code(訂閱) | Claude API | OpenAI 相容 |
|---|---|---|---|
| 需要 | 這部電腦上已安裝並登入 Claude Code | API 金鑰(console.anthropic.com) | 一部伺服器,例如 Ollama |
| Server URL(伺服器網址) | — | 留空 | 例如 `http://ollama-host:11434/v1`(Ollama 必須以 `/v1` 結尾) |
| Model(模型) | 留空即用 Claude Code 的預設,或 `opus` / `sonnet` / `fable` / `haiku` | `claude-opus-5-5`(預設)或其他 Claude 模型 | 按 **Load models**(載入模型)然後揀選一個 |
| API key(API 金鑰) | — | 需要 | 只在伺服器要求時才需要 |
| 費用 | 計入你訂閱的用量上限 | 按 token 收費 | 免費(用你自己的硬件) |

按 **Test**(測試)檢查設定(Claude Code 還會顯示登入了哪個帳戶)。第一個伺服器是預設;可在面板頂部切換伺服器。
本機模型請揀選支援工具呼叫(tool calling)的模型(例如 Qwen 3、Llama 3.1+、Mistral)。

**甚麼會自動執行,甚麼會等你**
- 只是查看的指令(`ls`、`cat`、`grep`、`df`、`ps`、`systemctl status`、`journalctl`、
  `nginx -t`、`docker ps` …)會立即執行,輸出傳回 AI。在設定中取消剔選 *Run read-only
  commands without asking*(唯讀指令不用詢問即執行),這些指令也要你批准。
- 其他所有指令都會等待:**Run**(執行,可先修改指令)或 **Skip**(略過),並可附加註解
  傳給 AI。帶有 `sudo`、重新導向、`$( )` 或未知程式的指令一定會等待。危險指令(`rm -r`、`mkfs`、`dd`、
  `reboot`、清除防火牆規則 …)會以紅色 ⚠ 標示。
- **Change file**(修改檔案)卡片會顯示修改的差異;**Edit content**(編輯內容)讓你先改文字。
  舊檔案會以 `name.cirssh-bak-YYYYmmdd-HHMMSS` 保留在旁邊。沒有寫入權限的檔案會用
  `sudo` 寫入。
- 一個請求做了 40 步後,AI 會暫停並問你是否繼續。**Stop**(停止)隨時結束請求
  (正在執行的指令也會停止)。
- 如果面板隱藏時有步驟在等待,面板會自動開啟,**AI** 按鈕會顯示數目。

**指令在哪裏執行**(在面板頂部切換;預設值在設定中)

| | 獨立通道(預設) | 在 terminal |
|---|---|---|
| 方式 | 每個指令用自己的 SSH 通道,輸出顯示在面板中 | 在你的提示符號後輸入;你會看到它執行 |
| 你的終端機 | 不受影響;你可以繼續工作 | AI 工作期間請不要輸入 |
| `cd`、`sudo -i`、`su`、虛擬環境 | 不會在指令之間延續 | 會延續,就像你自己輸入一樣 |
| 互動程式 | 不可以(沒有終端機) | 可以,但 AI 無法回答提示 |
| 適用於 | 任何伺服器 | 在一般提示符號下的 bash、zsh、sh |

**Claude 訂閱(Claude Code):** 從
[claude.com/claude-code](https://claude.com/claude-code) 安裝 Claude Code(Windows 原生安裝程式會把
`claude.exe` 放在 `%USERPROFILE%\.local\bin`,CirSSH 會在那裏找到它),在終端機執行一次 `claude`
並用你的 Claude 帳戶登入,然後在設定中加入 **Claude Code (訂閱)**。CirSSH 會在背景啟動
`claude`,每個分頁一個,並**關閉 Claude Code 所有內置工具**:它不能在你的電腦上執行任何東西。
它唯一的工具是 CirSSH 的執行指令/讀取檔案/修改檔案,這些都會經過上面相同的批准卡片。
CirSSH 從不讀取你的 Claude 登入資料;如果 Claude Code 是用 API 金鑰而不是訂閱登入,**Test** 會告訴你。
Stop 會結束背景的 `claude`;下一個訊息會繼續同一個對話。

Gemini 及 Meta Muse 暫時未能這樣使用:Google 已把訂閱用戶由 Gemini CLI 轉到新的
Antigravity CLI(2026 年 6 月),而 Muse Code 仍未有 Windows 版本或背景模式。
兩者仍可經 OpenAI 相容 API(用金鑰)使用。

**sudo:** 當指令以 `sudo` 開頭而伺服器要求密碼時,CirSSH 會問你。
密碼只會在該連線期間保存在記憶體中,**從不傳送給 AI**。

**私隱:** AI 伺服器會收到你的訊息、它執行的指令的輸出、它讀取的檔案,
以及你附加的終端機文字(剔選 *Attach terminal*(附加終端機):選取的文字,或最後 200 行)。已儲存的
密碼、金鑰及 sudo 密碼從不傳送。用本機 Ollama 伺服器時,沒有任何資料會離開你的網絡。
API 金鑰用 DPAPI 加密儲存,之後不會再顯示。

## 匯出及匯入工作階段

- **匯出:** 按 *Sessions* 旁的 **⋯** → **Export all sessions…**(匯出所有工作階段);或在資料夾上按右鍵 →
  **Export folder…**(匯出資料夾);或在某個工作階段上按右鍵 → **Export…**(匯出)。你可選擇 `.json` 檔案的儲存位置。
- **匯入:** **⋯** → **Import sessions…**(匯入工作階段),然後揀選已匯出的檔案。清單中已有的工作階段
  (名稱、主機、埠及用戶相同)不會重複加入;資料夾會保留。
- **密碼及密碼短語從不匯出。** DPAPI 把它們綁定在一部電腦的一個 Windows 帳戶上,
  所以在別處本來也無法讀取。匯入後,第一次連線時會要求你輸入。
- 金鑰檔案路徑會照原樣匯出。如果在新電腦上找不到金鑰檔案,CirSSH 會告訴你
  哪些工作階段需要它;編輯這些工作階段揀選金鑰即可。

## 建置(在 Linux 上交叉編譯;不需 cgo 或 mingw)

你需要:

- [Go](https://go.dev/dl/) 1.26 或更新版本
- [Node.js](https://nodejs.org/) 20.19 或更新版本,連 npm
- Wails CLI v2.17.2:`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`
  (它會安裝在 `$(go env GOPATH)/bin`,這個資料夾應在你的 `PATH` 中)

```bash
git clone <this repository's URL> CirSSH
cd CirSSH
./scripts/build-windows.sh        # test + build → build/bin/CirSSH.exe
```

`build-windows.sh` 會檢查能否找到 `go`、`npm` 及 `wails`,建置前端(第一次會在 `frontend/`
執行 `npm install`),然後執行 `go test ./...`、`GOOS=windows go vet ./...`
及 `wails build -platform windows/amd64`。

在 Windows 上,於專案資料夾執行 `wails build -clean -trimpath -ldflags "-s -w"` 應該有相同效果
(未測試)。

- `frontend/.npmrc` 設定了 `legacy-peer-deps`,因為 Vite 8 的可選 devtools peers 會有衝突。
- 修改了 UI 用到的 Go 方法後,執行 `wails generate module` 更新 `frontend/wailsjs/`。
- 用 `cd frontend && npx svelte-check` 檢查 UI 的型別。
- 圖示、版本資料及安裝程式見 [build/README.md](build/README.md)。

## 結構

```
main.go, app.go          Wails 入口;UI 呼叫的 App 方法
internal/sshconn         連線、驗證流程、known_hosts、.ppk/OpenSSH 金鑰載入
internal/terminal        PTY shell 工作階段
internal/transfer        SFTP 瀏覽 + 上載/下載佇列
internal/edit            「Edit」:下載到暫存區、開啟編輯器、每次儲存都上載
internal/localfs         本機檔案清單(Windows 上的磁碟機)
internal/forward         -L / -R 埠轉發
internal/store           sessions.json、snippets.json(已儲存的指令)、匯出/匯入
internal/settings        settings.json
internal/ai              AI 助手:Claude(anthropic-sdk-go)、Claude Code(背景 CLI + 在 127.0.0.1
                         上的小型 MCP 工具伺服器)及 OpenAI 相容供應者、agent 循環、
                         指令分類器、指令執行器(通道/終端機)、檔案讀寫
internal/secret          DPAPI 加密
internal/testsrv         測試用的程序內 SSH/SFTP 伺服器
frontend/src             Svelte 5 + TypeScript UI
  App.svelte             視窗佈局、分頁、檔案總管拖放、提示
  components/            Sidebar、TabView(終端機 + 搜尋)、AIPanel、SnippetMenu、FilePane、TransferList、對話框
  lib/ai.svelte.ts       每個分頁的 AI 對話狀態
  lib/state.svelte.ts    共用 UI 狀態(工作階段、分頁、設定、提示訊息)
  lib/themes.ts          終端機顏色主題
scripts/                 build-windows.sh、make-icon.py
build/                   圖示、Windows manifest/版本資料,輸出在 build/bin
```

## 測試

`go test ./...` 會對一個程序內的 SSH/SFTP 伺服器執行端對端測試。它需要已建置的
前端(`frontend/dist`),所以剛 clone 下來時,請先執行一次 `./scripts/build-windows.sh`,或
`cd frontend && npm install && npm run build`。

- 用密碼、金鑰及 `.ppk` 檔案(連密碼短語)登入;主機金鑰接受/拒絕/已改變
- 資料夾上載及下載,逐個位元組比對;覆寫/略過;取消
- `-L` 埠轉發來回測試
- Edit:儲存時上載、保留權限、伺服器副本改變時詢問、拒絕資料夾及
  大檔案、清理舊的暫存副本
- 工作階段及設定檔:儲存、重新載入、驗證(工作階段必須有名稱及主機)
- 已儲存的指令:儲存時整理及命名、綁定到某工作階段或全部、隨工作階段刪除
- 工作階段匯出/匯入:檔案中沒有密碼或 ID、重複項目不會再加入、壞項目
  略過、報告找不到的金鑰檔案、拒絕其他程式或較新版本的檔案
- UI 使用 App 的方式:連線、記住密碼、上載、編輯、中斷連線、取消登入
- AI:唯讀/需要批准/危險的分類器;在通道上的指令(結束碼、
  逾時、停止、輸出上限、有及沒有密碼的 sudo)及在終端機中的指令(標記之間的
  輸出);連備份、差異及 sudo 的檔案讀寫;用腳本模型測試 agent 循環(自動執行、批准、略過、
  修改過的指令、停止、40 步暫停);Claude 及 OpenAI 請求在本機測試伺服器重播;
  API 金鑰已加密,從不傳回 UI
- Claude Code:一個假的 `claude`(即測試程式本身)講 stream-json,並經 MCP 呼叫工具:
  內置工具已關閉、在 SSH 伺服器上自動及經批准的指令、連註解略過、並行呼叫、
  停止後繼續、登入錯誤、版本太舊;MCP 伺服器拒絕沒有或錯誤的 token

## 已知限制

- 未在真正的 Windows 電腦上試過:DPAPI 密碼儲存、磁碟機清單、從檔案總管拖放檔案、
  啟動編輯器、`Ctrl+Shift+Space`、`Ctrl+Shift+A`,以及 WebView2 內的 `Ctrl` + 滑鼠滾輪。
- Server 窗格不會跟隨終端機的目前資料夾;請自行在窗格中前往該資料夾。
- 只測試過 Linux/Unix 伺服器;未測試 Windows OpenSSH 伺服器。
- `ls` 顏色功能只適用於 bash 及 zsh;其他 shell(及網絡設備)不受影響。
  如果伺服器的 `HISTCONTROL` 不忽略以空格開頭的指令,alias 那一行會
  留在 shell 歷史中。
- AI 助手只在錄製及模擬的 AI 伺服器(及模擬的 Claude Code)上測試過,
  未用真正的 Claude 金鑰、Windows 上真正的 Claude Code 或真正的 Ollama 伺服器測試。
- 用 npm 安裝的 Claude Code(`claude.cmd`)應該可以使用(未測試),但 Stop 可能令它的 node 程序繼續運行;
  請使用原生安裝程式(`claude.exe`)。小型本機模型往往處理不好工具呼叫。
- 唯讀檢查很謹慎,但不是完美的:按 **Run** 前請先看清楚指令。
- 已儲存的密碼只留在儲存它的電腦上;匯出的工作階段檔案不包括密碼。

## 開發者及聯絡

| | |
|---|---|
| 開發者 | Cirtron Technology Development Ltd. |
| 電郵 | [info@cirtron.com](mailto:info@cirtron.com) |
| 網站 | [https://www.cirtron.com](https://www.cirtron.com) |

## 授權

專有軟件。Copyright © 2026 Cirtron Technology Development Ltd. 版權所有。
未經書面許可,不得複製、修改或分發。

CirSSH 使用了一些開源元件,它們保留各自的授權,包括 Wails、
golang.org/x/crypto、pkg/sftp、anthropic-sdk-go、xterm.js 及 Svelte。它們的授權檔案在
Go 模組快取(`go mod download`)及執行 `npm install` 後的 `frontend/node_modules` 內。
