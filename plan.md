# ModBeak 2 開發計畫

以 ModBeak v1.2.0（Flutter）為準，用 Go + Wails v3 重寫：

1. **Scan 功能與操作完整保留**，不增不減，清單見第一節
2. **新增 Simulator**（ModSim 的角色），沿用 Scan 的視窗與操作

用途是看數值、驗證文件、除錯。v1 原始碼在 `v1` 分支（本機 `../ModBeak-v1`）；本文件沒寫到的行為，以 v1 為準。

示意圖在 `design/`，可互動版本用瀏覽器開 `design/mockup/preview/Main.html`（雙擊數值開啟寫入對話框），並排畫面開 `AllDevices.html`。

## 一、Scan：v1 功能對照清單

實作完成並與 v1 並排比對過才勾選。

> 狀態（2026-12-16）：本節全部已實作，並以自動測試與實際操作畫面驗證；尚未與 v1 並排連同一台設備比對，所以都還沒勾選。
>
> 與 v1 的差異：
> - AVG 只計設備的回應時間；v1 會把 Min request gap 的等待也算進去
> - FC02、FC04 在 Scan 為唯讀；v1 會送出寫入再失敗

### 裝置

- [ ] TCP（Host、Port）、RTU（序列埠、Baud、Data bits 7/8、Stop bits 1/2、Parity N/E/O）
- [ ] 序列埠列表含描述，可重新整理；已存但找不到的埠保留並標示離線
- [ ] Name（留空用 Host 或埠名）、Timeout、Poll interval（整台裝置一輪）、Min request gap
- [ ] Serialize requests（TCP 可關；RTU 固定循序）、Auto-reconnect
- [ ] Test 按鈕，顯示 OK 與毫秒數，或失敗原因
- [ ] Connect、Disconnect、Edit、Remove
- [ ] 斷線只記一筆錯誤，每 3 秒重連；手動連線或斷線會取消重連

### 側欄

- [ ] 裝置與 watch 樹狀清單，可展開收合；裝置狀態燈
- [ ] Watch 列顯示 FC、範圍、格式；燈號綠（成功）、紅（失敗）、灰（未連線）
- [ ] 選單 Edit、Remove；裝置下方 New watch
- [ ] 寬度可拖曳（180–480）、拖到底收合、雙擊還原、記住設定
- [ ] 標題列左側按鈕與 Ctrl+B 可收合／展開側欄（v1 以外新增）
- [ ] 點 watch 會還原並移到最上層；新增裝置後自動選取

### Watch 視窗

- [ ] 自由拖曳、縮放、最小化、最大化（雙擊標題）、關閉（隱藏，不刪除）
- [ ] Cascade、Tile rows、Tile cols、Grid；Show all、Close all、Reset counters
- [ ] 最小化的視窗收在底部，點擊還原
- [ ] 工具列切換 This device／All devices，記住選擇（v1 以外新增，示意圖 `design/06-同時顯示.png`）
  - This device（預設）：只顯示選取裝置的視窗，與 v1 相同
  - All devices：所有裝置與模擬器的視窗放在同一個工作區，可自由拖曳與排列；側欄全部展開
  - 點視窗時，側欄選取與上方標題列切到該視窗所屬的裝置，Connect／Disconnect 只影響該裝置
  - 排列、Show all、Close all、Reset counters 套用到目前顯示範圍
  - 工具列外觀以程式為準，不照示意圖：範圍為分段切換，排列為四個圖示，動作靠右用灰字，不放 New watch（頂列與側欄已有）
  - 模擬器視窗標題加 `SIM` 標記，避免誤寫到實體設備；最小化的視窗加上裝置名稱
- [ ] 參數列直接編輯 ADDR、QTY、ID、FC、FORMAT；Enter 或失焦才套用，下一輪輪詢生效
- [ ] LIVE／PAUSED、未連線提示、等待第一次輪詢提示
- [ ] 底部 OK、ERR、AVG、最後一次錯誤

### TABLE

- [ ] 位址 1 起算，由上而下再往右排，每格顯示實際位址；隨視窗高度重排
- [ ] UInt16、Int16、Hex、Binary、UInt32／Int32／Float32 BE／LE、ASCII（可設每列字數）、Bool
- [ ] 切換格式立即重新解讀，不重新讀取
- [ ] 雙擊數值開啟寫入，依格式提示範圍，輸入錯誤當場顯示
- [ ] Binary 以 16 個位元寫入：Clear all、Set all、Invert，即時顯示 Bin、Hex、Dec
- [ ] Coil 點一下切換，先顯示結果，等待確認時變淡，失敗則還原並提示
- [ ] 寫入後立刻重讀

### COMM

- [ ] 只顯示屬於此 watch 的封包：讀取、範圍內的寫入，以及對應的回應
- [ ] TCP 以 Transaction ID 配對，RTU 以前一筆 TX 配對
- [ ] 時間（毫秒）、TX／RX、unit 與 FC 摘要、完整 hex；例外標紅

### ERRORS

- [ ] 依裝置列出，分 CONN 與 POLL，含時間、watch、訊息
- [ ] 分頁顯示錯誤數，可 Clear

### 其他

- [ ] Import、Export JSON；變更後自動儲存
- [ ] 深淺色並記住選擇、版本號與 About
- [ ] 紀錄上限：封包 2000 筆、錯誤 500 筆

## 二、Simulator：新增功能

模擬器出現在側欄 Simulators 區，操作方式與裝置相同。

- [x] TCP（監聽位址、埠）；Start、Stop
- [ ] RTU（序列埠參數同裝置）：已實作，以模擬的序列線測過，待實體序列埠測試
- [x] 視窗與 Scan 共用：同樣的參數列、格式、TABLE、COMM、ERRORS、排列方式
- [x] 支援 FC 01–06、15、16，可同時接受多個用戶端
- [x] 雙擊數值直接設定；Coil、DI、HR、IR 四區都能設定
- [x] 設定時可選 Auto：Fixed、+1 / s、Random（單一暫存器格式）
- [x] 用戶端寫入的值立即顯示
- [x] 底部顯示 REQ、WRITE、EXC；標題列顯示連線數
- [x] 只有視窗開出的範圍存在，其他位址回例外 02；不支援的功能碼回例外 01；數量不合法回例外 03
- [x] 視窗沒有開到的 ID 不回應
- [x] 同一台模擬器的多個視窗共用同一份資料
- [x] 設定值存入設定檔，重開後保留
- [x] 預設監聽 `127.0.0.1:1502`；埠被占用時說明原因

不做：波形、CSV 回放、故障注入、點表、暫存器命名、單位與倍率。

## 三、UI

- 版面、用詞與 v1 相同；主色由青綠改為鸚鵡黃，字體與間距放大，工具列圖示改為文字
- 黃色用於選取、TRUE、主要按鈕；紅色只用於錯誤
- 字型隨程式打包，離線可用
- 色碼以 `design/mockup/build.js` 為準

## 四、技術

Wails v3.1.0、React 18、TypeScript、Tailwind 4、zustand、`go.bug.st/serial`，版本與建置設定沿用 Pinion。

```
main.go
internal/
  modbus/   編解碼、MBAP／RTU 封包、CRC、例外碼（兩邊共用）
  codec/    數值格式轉換
  scan/     連線、輪詢、寫入、重連
  sim/      監聽、資料區、Auto
  store/    設定檔
  app/      提供給前端的服務
frontend/src/
```

- 不沿用 `mbclient`、`mbserver`：`mbserver` 位址錯誤時不回例外碼、封包太短會 panic、沒有 RTU；`mbclient` 的 Transaction ID 固定為 0，也不保留原始封包
- 格式轉換在 Go 端做；前端收到原始值與顯示字串，切換格式不重新讀取設備
- 設定檔沿用 v1 的 JSON 結構再加上模擬器，v1 的檔案可直接匯入
- v2 與 v1 的設定檔分開存放：v2 在同一資料夾另存 `config.v2.json`，第一次啟動且該檔不存在時，自動匯入 v1 的 `config.json`，不修改原檔（v1 存檔會丟掉不認得的欄位，共用會遺失模擬器設定）
- 可同時開兩個程式（例如一個開 Scan、一個開 Simulator）：先開的用 `config.v2.json`；之後開的依序改用 `config.v2-2.json`、`config.v2-3.json`，並在標題顯示 `#2`、`#3`，避免互相覆蓋
- `LE` 為交換兩個暫存器（CDAB）

### 儲存庫與版本

- 沿用原 ModBeak 儲存庫，以 v2.0.0 發布，保留完整歷史，不 force push
- 從 `main` 開 `v1` 分支保留 Flutter 版，需要時在此修正並發布 v1.2.x
- 在 `v2` 分支開發：先用一個 commit 移除 Flutter 檔案，再放入 Go 專案
- 開發期間 `main` 維持 v1；階段 3 的並排比對與其餘階段驗收通過後，才合併 `v2` 並打 `v2.0.0` tag
- App 識別碼沿用 `com.ka1hung.modbeak`

## 五、階段

### 階段 1：協定與 Simulator 核心

- [x] 建立 `v1`、`v2` 分支，在 `v2` 移除 Flutter 檔案
- [x] Wails 專案、`modbus`、`codec`（移植 v1 的 codec、CRC、RTU 測試）
- [x] `sim`：TCP、RTU

驗收：用 v1 連上模擬器，所有功能碼讀寫正常。

### 階段 2：Scan 核心

- [x] `scan`：TCP、RTU、輪詢、寫入、重連、封包與錯誤紀錄（移植 v1 的 client、poll loop 測試）

驗收：自動測試涵蓋逾時、例外、強制斷線後重連。

### 階段 3：Scan 畫面

- [ ] 完成第一節清單
- [x] 首次啟動自動匯入 v1 設定，確認 v1 原檔未變動

驗收：v1 與 v2 並排連同一台設備，逐項比對。

### 階段 4：Simulator 畫面

- [ ] 完成第二節清單（只差 RTU 實體序列埠）

驗收：切到 All devices，v2 的 Scan 連 v2 的 Simulator 並排顯示，兩邊互相寫入都同步。

### 階段 5：發布

- [ ] 實體 RS-485 設備測試
- [ ] Windows、macOS、Linux 打包，tag 觸發發布，流程比照 v1（Windows 本機建置已通過；流程檔已備妥，尚未在 GitHub 執行）
- [ ] 帶 `-beta` 等後綴的 tag 發布為預發布版（v1 流程固定為正式版；已寫入流程檔，尚未執行）

## 六、圖片

操作畫面不需要圖片。App 圖示若要重畫，給 Gemini 的提示詞：

> Flat vector app icon, side profile of a cockatiel head facing left, pale yellow face, bright yellow crest of three pointed feathers, round orange cheek, dark brown beak, on a charcoal #17181B rounded square, bold simple shapes, readable at 16px, no text, no gradient, 1024x1024
