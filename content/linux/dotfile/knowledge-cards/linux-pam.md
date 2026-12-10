---
title: "Linux-PAM（Pluggable Authentication Modules）"
date: 2026-12-11
description: "讀到 /etc/pam.d 的設定、cron 或 sshd 啟動的工作拿到 /etc/environment 的變數、journal 裡出現 pam_unix 開關 session 的紀錄，或在資安文件讀到 PAM 而不確定它指哪一個時"
weight: 61
tags: ["dotfile", "linux", "authentication", "knowledge-cards"]
---

Linux-PAM（Pluggable Authentication Modules）是 Linux 處理認證、帳號檢查、密碼變更與 session 開關的模組框架：`login`、`sudo`、`sshd`、[cron](/devops/infra/knowledge-cards/cron/) 這些程式不自己實作這些步驟，而是呼叫 PAM，由 `/etc/pam.d/<服務名稱>` 列出的模組依序處理。例如 `pam_unix` 對 `/etc/shadow` 檢查密碼，`pam_env` 讀 `/etc/environment` 把變數放進 session 的環境，`pam_systemd` 把這個 session 登記給 [logind Session 與 Seat（VT 與輸入權的持有者）](/linux/dotfile/knowledge-cards/logind-session-seat/)。資安產品文件裡的 PAM 可能是另一個意思：特權存取管理（Privileged Access Management），指管理管理員帳號與憑證的產品類別，跟這個框架無關。

## 跟其他概念的關係

PAM 在登入的當下作用：檢查使用者的身分、打開 session 並設定 session 的環境；[Mandatory Access Control（強制存取控制）：SELinux 與 AppArmor](/linux/dotfile/knowledge-cards/mandatory-access-control/) 管的是進來之後的程式能碰哪些檔案與資源，兩者在不同的時間點作用。PAM 也是一條把變數交給程式的路徑：`pam_env` 放進環境的變數，經由 PAM 開 session 的程式（cron、sshd 的登入）拿得到，不經 PAM 的程式（systemd 啟動的 service）拿不到。這條路徑跟 [Shell Startup Files（shell 啟動檔）](/linux/dotfile/knowledge-cards/shell-startup-files/) 是兩條路：`pam_env` 在 session 打開時由模組放進變數，啟動檔由 shell 在啟動時自己讀；cron 的工作拿得到 `pam_env` 放進的變數，拿不到啟動檔設的變數。

## 可觀察訊號與例子

- `/etc/pam.d/cron` 在 Debian 12 上有兩行 `pam_env`（一行讀 `/etc/environment`，一行帶 `envfile=/etc/default/locale`），cron 的工作因此拿到 `LANG=en_US.UTF-8` 這類變數（2026-12 實測，[cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)）。
- journal 裡 `pam_unix(cron:session): session opened for user demo` 這類行，括號裡的 `cron` 是呼叫 PAM 的服務名稱，對應 `/etc/pam.d/cron`。

## 判斷條件與後果

- **變數寫在 `/etc/environment`，工作由經 PAM 開 session 的程式啟動**：工作拿得到這個變數，原因是 `pam_env` 在 session 打開時放進去。例外是呼叫 PAM 的程式之後自己蓋掉的變數：Debian 的 cron 用自己決定的 `SHELL`、`HOME`、`PATH`、`LOGNAME` 蓋掉 PAM 讀進的值，所以 `/etc/environment` 裡的 `PATH` 進不了 cron 的工作。
- **工作由不經 PAM 的程式啟動（systemd 的 service）**：`/etc/environment` 的變數不會自動出現，要寫在那個程式自己的設定裡（unit 的 `Environment=` 或 `EnvironmentFile=`）。
- **文件寫 PAM 而上下文是特權帳號、憑證保管庫或資安產品比較**：指的是 Privileged Access Management；上下文是 `/etc/pam.d`、登入或 session 時，指的是這個框架。
