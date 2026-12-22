---
title: "PATH"
date: 2026-12-11
description: "指令在登入 shell 裡找得到，換一種執行方式（cron、sudo、systemd、另一個 shell）就 command not found 或執行到另一個版本，或要決定把程式所在的目錄加進 PATH 的哪個位置時"
weight: 59
autolink: false
tags: ["dotfile", "linux", "shell", "knowledge-cards"]
---

`PATH` 是一個環境變數，值是用冒號隔開的一串目錄：shell 執行一個不含 `/` 的指令名稱時，照這串目錄的順序找同名的可執行檔，執行第一個找到的那一支。各種執行方式給的初值不同：登入 shell 的值由 [Shell Startup Files（shell 啟動檔）](/linux/dotfile/knowledge-cards/shell-startup-files/) 設定，sudo 用 `/etc/sudoers` 的 `secure_path`，[cron](/devops/infra/knowledge-cards/cron/) 交給使用者 crontab 的工作的只有 `/usr/bin:/bin`。

## 跟其他概念的關係

`PATH` 決定一個指令名稱對到哪一個檔，所以同一個名稱在兩個 `PATH` 底下可以對到兩支不同的程式；指令寫成含 `/` 的路徑（絕對路徑或 `./job.sh`）時，shell 不查 `PATH`。`PATH` 的值由啟動這個 shell 或程式的一方交給它：[systemd timer](/linux/dotfile/knowledge-cards/systemd-timer/) 啟動的 service 拿到 systemd 給的值，cron 的工作拿到 cron 給的值，在啟動檔裡追加的目錄只有讀了那個啟動檔的 shell 拿得到。[dash](/linux/dotfile/knowledge-cards/dash-shell/) 與 bash 依 `PATH` 找指令的規則相同，兩者的差別在語法與讀哪些啟動檔。

## 可觀察訊號與例子

- `echo "$PATH"` 印出目前這個 shell 的值；`command -v <名稱>` 印出這個名稱實際對到的路徑，對不到時什麼都不印、以非 0 結束。
- 找不到指令時，dash 印出 `<腳本或 /bin/sh>: <行號>: <名稱>: not found`，結束狀態是 127：`PATH` 裡每一個目錄都沒有這個名稱。
- 2026-12 在 Debian 12 上，同一個使用者以三種方式執行時讀到的值：cron 是 `/usr/bin:/bin`；`sudo -u demo` 是 `/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`；`su - demo`（登入 shell）含 `/usr/local/bin:/usr/bin:/bin:/usr/local/games:/usr/games`。裝在 `/usr/local/bin` 的程式因此手動執行找得到，放進使用者的 crontab 印出 `not found`（[cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)）。

## 判斷條件與後果

- **程式所在的目錄不在這次執行拿到的 `PATH` 裡**：用名稱呼叫時印出 `not found`，原因是 shell 只到 `PATH` 列的目錄找。手動執行時看不到這個差別，因為手動執行用的是登入 shell 的值。
- **兩個目錄裡有同名的程式**（`/usr/local/bin/python3` 與 `/usr/bin/python3`）：排在前面的那一支被執行，沒有任何訊息；症狀是版本不同或缺套件的錯誤，不是 `not found`。原因是 shell 找到第一支就停。
- **`PATH` 寫在哪裡**：寫在啟動檔裡只影響讀那個啟動檔的 shell；要讓 cron 或 systemd 啟動的工作拿到，寫在那個程式自己的設定（crontab 的 `PATH=` 那一行、unit 的 `Environment=`）或腳本開頭。三種寫在 crontab 與腳本裡的改法各自管到哪些呼叫、依什麼條件選，在 [cron 交給工作的環境與手動執行的差別](/linux/debug/cron-job-environment/) 的〈工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑〉；在自己的啟動檔裡把 `PATH` 集中在一處設定、去掉重複的寫法，在 [PATH、Plugin 與 Prompt](/linux/dotfile/02-shell-config/path-plugin-prompt/) 的〈PATH 管理〉。
