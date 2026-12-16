# CLAUDE.md — ModBeak

Modbus TCP／RTU 的掃描（Scan）與模擬（Simulator）工具。v2 用 Go + Wails v3 重寫，畫面是 React + TypeScript。

## 開工順序

1. 讀 `plan.md`：功能清單、行為與階段都在裡面，從第一個未勾選的項目開始
2. Scan 的行為以 v1 為準，原始碼在 `v1` 分支（本機 worktree：`../ModBeak-v1`）
3. 畫面與色碼以 `design/` 的示意圖為準

## 指令

- 開發：`wails3 dev`
- 建置：`wails3 build`，輸出在 `bin/`
- Go 測試：`go test ./...`
- 前端：在 `frontend/` 執行 `npm run typecheck`、`npm test`
- 用瀏覽器測畫面：`wails3 task common:build:server`，執行 `bin/ModBeak-server` 後開 http://localhost:8080
- 改了 `internal/app` 的公開方法後要重新產生 bindings（`wails3 build` 會自動做）

## 規則

- 通訊、格式轉換、設定檔都在 Go 端；前端只顯示 Go 給的字串，不自行解碼
- `internal/modbus` 由 scan 與 sim 共用，兩邊不得各寫一份封包處理
- 介面位址一律從 1 起算，送上線路前才減 1
- v1 的設定檔只讀不寫；v2 存 `config.v2.json`，第二個執行中的程式用 `config.v2-2.json`
- 介面文字用英文，與 v1 相同；黃色只用於選取、TRUE 與主要按鈕，紅色只用於錯誤
