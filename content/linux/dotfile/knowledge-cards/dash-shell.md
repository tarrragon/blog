---
title: "dash"
date: 2026-12-11
description: "Debian 或 Ubuntu 上 crontab 那一行、sh -c 或 #!/bin/sh 的腳本印出 [[: not found、source: not found，或 &>> 的輸出沒有進檔案，要知道 /bin/sh 是哪一個 shell、它認不認得 bash 的寫法時"
weight: 60
tags: ["dotfile", "linux", "shell", "knowledge-cards"]
---

dash（Debian Almquist shell）是 Debian 與 Ubuntu 把 `/bin/sh` 指過去的 shell，實作的是 POSIX 規定的 sh 語法，不含 bash 加上的擴充（`[[ ]]`、`source`、`&>>`、陣列）。系統裡交給 `/bin/sh` 的指令都由它執行：[cron](/devops/infra/knowledge-cards/cron/) 執行 crontab 每一行、`sh -c '…'`、第一行寫 `#!/bin/sh` 的腳本。它跟 bash 一樣依 [PATH](/linux/dotfile/knowledge-cards/path-env/) 找指令，差別在認得的語法。

## 跟其他概念的關係

bash 指的是互動終端機上多半在用的那一個 shell，語法是 POSIX sh 再加上擴充；dash 指只實作 POSIX sh 的那一個，`/bin/sh` 在 Debian 系上是它。同一行指令在兩者底下結果不同的位置，集中在 bash 的擴充：[Redirection（轉向）](/linux/dotfile/knowledge-cards/shell-redirection/) 的 `&>>` 在 dash 底下被讀成另一個意思，`[[` 與 `source` 在 dash 裡不是內建指令。dash 以非互動方式執行（cron、`sh -c`）時不讀 [Shell Startup Files（shell 啟動檔）](/linux/dotfile/knowledge-cards/shell-startup-files/)，在啟動檔裡設定的變數因此不在它的環境裡。

## 可觀察訊號與例子

- `ls -l /bin/sh` 在 Debian 12 上印出 `/bin/sh -> dash`。
- dash 找不到指令時印出 `/bin/sh: 1: <名稱>: not found`（`1` 是行號），以 127 結束：`[[ -f x ]]` 印出 `[[: not found`，`source ./env` 印出 `source: not found`。
- `指令 &>>log` 在 dash 底下被讀成兩段：放到背景執行的 `指令 &`，以及一個只有轉向、沒有指令的 `>>log`。指令的輸出不進 log，後一段只開啟 log 就以 0 結束，接在後面的 `|| echo` 不執行，也沒有任何錯誤訊息（以 dash 直接執行確認，見 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)〈工作目錄、/bin/sh 與終端機：手動執行正常、cron 底下結果不同的寫法〉）。

## 判斷條件與後果

- **一行指令由 `/bin/sh` 執行（crontab 那一行、`sh -c`、`#!/bin/sh` 的腳本、`system()` 這類函式）**：在 Debian 系上由 dash 執行，bash 的擴充語法照上面的方式失敗。`[[` 與 `source` 會印出 `not found`，看得到；`&>>` 不報錯而輸出消失，看不到，所以這一種最難發現。可攜的寫法是 `>>log 2>&1` 與 `.`。
- **腳本第一行寫 `#!/bin/bash`、以路徑直接執行、有執行權限**：腳本的內容由 bash 執行，不受 dash 影響；寫成 `sh 腳本` 呼叫時，第一行的指定不起作用，又回到 dash。
- **crontab 最上面設了 `SHELL=/bin/bash`**：寫在它後面的每一行由 bash 執行，bash 的語法都能用；代價是主機上沒有 bash（精簡的容器映像）時這些行全部執行不了。
