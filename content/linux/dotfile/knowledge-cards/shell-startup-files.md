---
title: "Shell Startup Files（shell 啟動檔）"
date: 2026-12-11
description: "在終端機裡設好的變數、別名或 PATH，換成 cron、腳本、sh -c 或另一種 shell 執行就沒有了，或要決定一個設定寫進 ~/.profile、~/.bashrc 還是 ~/.zshenv 時"
weight: 62
tags: ["dotfile", "linux", "shell", "knowledge-cards"]
---

Shell Startup Files（shell 啟動檔）是 shell 啟動時讀進來執行的設定檔，裡面的 `export`、別名與 [PATH](/linux/dotfile/knowledge-cards/path-env/) 的追加只對讀了它的那個 shell 與它啟動的程式生效（英文資料也稱 rc file、profile）。讀哪幾個檔，由 shell 的種類與啟動方式決定：登入 shell 讀 `/etc/profile` 與 `~/.profile`（bash 優先讀 `~/.bash_profile`），互動而非登入的 bash 讀 `~/.bashrc`，zsh 每次啟動都讀 `~/.zshenv`、互動時再讀 `~/.zshrc`；非互動、非登入的 `sh -c '…'` 與 `bash 腳本` 不讀上面這些檔。

## 跟其他概念的關係

啟動檔是使用者自己的終端機拿到環境的主要路徑，其他執行方式各有自己的路徑：[cron](/devops/infra/knowledge-cards/cron/) 的工作由 cron 給的值加上 [Linux-PAM（Pluggable Authentication Modules）](/linux/dotfile/knowledge-cards/linux-pam/) 讀進的 `/etc/environment` 組成，systemd 的 service 由 unit 檔的 `Environment=` 給，兩者都不讀啟動檔。[dash](/linux/dotfile/knowledge-cards/dash-shell/) 當 `/bin/sh` 以非互動方式執行 crontab 那一行時，同樣不讀。所以「終端機裡正常、換一種方式執行就不正常」的差別，多半落在啟動檔設定、而另一條路徑沒有給的那幾個變數上。dotfile 管理工具（[GNU Stow](/linux/dotfile/knowledge-cards/gnu-stow/)）管的是這些檔放在哪裡、怎麼同步，跟它們什麼時候被讀是兩件事。

## 可觀察訊號與例子

- `echo $0` 印出 `-bash` 這類開頭帶 `-` 的名稱時，這個 shell 是登入 shell。
- 2026-12 在 Debian 12 上，cron 以 `/bin/sh -c` 執行 `env | sort` 寫進檔案的結果只有 `HOME`、`LANG`、`LOGNAME`、`PATH`、`PWD`、`SHELL` 六個變數，`/etc/profile` 設定的 `PATH` 不在裡面（[cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)）。
- 用 `bash script.sh` 或 `zsh script.sh` 執行的腳本不讀 `~/.zshrc`，在那裡設的別名與函式在腳本裡沒有定義（[用 eza 取代 ls 之後，ls 在背景指令與管線裡卡住或列錯的排查：沒有路徑引數而 stdin 不是終端機時改讀 stdin 的觸發條件、管線與 /dev/null 與一般檔案與終端機當 stdin 的實測，以及依終端機分流的 ls 函式](/work-log/eza-reads-stdin-when-not-a-tty/)）。

## 判斷條件與後果

- **設定只給自己的互動終端機用（別名、提示字元）**：寫在互動 shell 讀的檔（`~/.bashrc`、`~/.zshrc`），原因是非互動的執行用不到它們，寫在每次都讀的檔會讓腳本也帶上這些設定。
- **設定要給登入之後啟動的所有程式（`PATH` 的追加、語系）**：寫在登入 shell 讀的檔（`~/.profile`）或 zsh 每次都讀的 `~/.zshenv`；代價是這些檔的內容跟著每一個 zsh 腳本執行，放進去的指令要快、要沒有輸出。
- **設定要給 cron、systemd 或別人的程式啟動的工作**：寫在啟動檔裡沒有作用，原因是那些執行方式不讀啟動檔；要寫在那個程式自己的設定或腳本開頭，cron 的寫法在 [cron 交給工作的環境與手動執行的差別](/linux/debug/cron-job-environment/) 的〈cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的〉。
