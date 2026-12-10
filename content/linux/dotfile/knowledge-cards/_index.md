---
title: "Linux 術語卡"
date: 2026-06-29
description: "dotfile 管理、平鋪式視窗管理、桌面客製化、遠端連線與網路、安裝與除錯相關的術語索引"
weight: 100
tags: ["dotfile", "linux", "knowledge-cards"]
---

Linux 系列（dotfile / 安裝 / 除錯 / 工具）共用的關鍵術語。各卡片會在對應章節深入說明、這裡提供快速查閱入口，install / debug / tools 各篇的術語首現處也會連回這裡。

術語卡會隨教材擴展逐步補充。

## 語言與工具

| 卡片                                                                                         | 主題                                                         |
| -------------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| [Lua Scripting Language（腳本語言）](/linux/dotfile/knowledge-cards/lua-scripting-language/) | Hyprland / Neovim 配置檔使用的腳本語言，配置檔需要的最小知識 |
| [GNU Stow](/linux/dotfile/knowledge-cards/gnu-stow/)                                         | symlink farm manager，dotfile 管理的核心工具之一             |
| [AUR（Arch User Repository）](/linux/dotfile/knowledge-cards/aur/)                           | Arch 社群自建套件庫，paru/yay 為何用來裝官方 repo 沒有的套件 |
| [Quickshell](/linux/dotfile/knowledge-cards/quickshell/)                                     | Qt6/QML 的桌面 shell runtime，Caelestia 的執行引擎           |

## 系統概念

| 卡片                                                                                                                      | 主題                                                                       |
| ------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| [TTY](/linux/dotfile/knowledge-cards/tty/)                                                                                | Linux 核心的純文字終端機介面，桌面故障時的救生通道                         |
| [PTY（Pseudo-Terminal，偽終端機）](/linux/dotfile/knowledge-cards/pty/)                                                   | 核心提供的一對模擬終端機的裝置，行規則為何會改寫穿過它的位元組             |
| [Ring Buffer（環狀緩衝區）](/linux/dotfile/knowledge-cards/ring-buffer-log/)                                              | 固定大小、寫滿覆蓋最舊的紀錄區，log 能回溯多久由寫入速率決定               |
| [initramfs](/linux/dotfile/knowledge-cards/initramfs/)                                                                    | 開機初期掛真 root 之前的臨時根檔系統，ESP 大小要算進它                     |
| [UEFI Boot Chain（開機鏈）](/linux/dotfile/knowledge-cards/uefi-boot-chain/)                                              | 韌體到 kernel 的交棒過程，bootloader 選型與開機故障的依據                  |
| [Partition Identification（分區識別，PARTUUID / FSUUID）](/linux/dotfile/knowledge-cards/partition-identification/)       | 分區的穩定識別方式，fstab / bootloader 怎麼指涉分區                        |
| [字型的可用集合在 process 啟動時決定](/linux/dotfile/knowledge-cards/font-availability-at-startup/)                       | 裝了字型但畫面還是豆腐時的判讀依據                                         |
| [Session Lock](/linux/dotfile/knowledge-cards/session-lock/)                                                              | 工作階段鎖定是 compositor 持有的安全狀態，殺 process 不等於解鎖            |
| [Compositor（合成器）](/linux/dotfile/knowledge-cards/compositor/)                                                        | Wayland 下把畫面合成與視窗管理合一的核心程式，多個系統狀態的持有者         |
| [fontconfig](/linux/dotfile/knowledge-cards/fontconfig/)                                                                  | 字型搜尋、匹配與 fallback 的底層服務，fc-* 工具分工                        |
| [logind Session 與 Seat](/linux/dotfile/knowledge-cards/logind-session-seat/)                                             | 誰持有 VT 與輸入權，SSH 起不了桌面與 loginctl 假象的根因                   |
| [systemd OnFailure](/linux/dotfile/knowledge-cards/systemd-onfailure/)                                                    | 服務進 failed 時觸發另一個 unit，每次失敗都觸發的告警洗爆陷阱              |
| [systemd drop-in](/linux/dotfile/knowledge-cards/systemd-drop-in/)                                                        | 不改原檔疊加設定，升級不覆蓋、一次套所有 service、systemctl edit           |
| [journald（systemd-journald）](/linux/dotfile/knowledge-cards/journald/)                                                  | systemd 的紀錄收集服務，紀錄存在記憶體還是磁碟、總量上限與速率限制         |
| [logrotate](/linux/dotfile/knowledge-cards/logrotate/)                                                                    | 依排程輪替文字 log 檔，postrotate 讓程式重新開檔，兩次觸發之間的增長管不到 |
| [systemd timer](/linux/dotfile/knowledge-cards/systemd-timer/)                                                            | systemd 的排程，錯過的執行可以補跑、輸出進 journal，跟 cron 的取捨         |
| [Mandatory Access Control（強制存取控制）：SELinux 與 AppArmor](/linux/dotfile/knowledge-cards/mandatory-access-control/) | 核心依政策決定程序能存取什麼，權限都對仍被拒絕、搬移與還原後標籤錯掉的成因 |

## 容器與 prod 對齊

| 卡片                                                                                                           | 主題                                                                         |
| -------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| [環境 as code 的三個尺度](/linux/dotfile/knowledge-cards/environment-as-code-scope/)                           | dotfile / Dockerfile / IaC 的分界與 repo 歸屬標準                            |
| [Golden Path / paved road](/linux/dotfile/knowledge-cards/paved-road-golden-path/)                             | 鋪好的預設路徑消除重複決策、org 的 developer portal vs 個人的 repo+腳本+路標 |
| [Prod Parity Principle（生產環境對等原則）](/linux/dotfile/knowledge-cards/prod-parity-principle/)             | 本機 runtime 對齊的是凍結舊環境而非最新版                                    |
| [Image Tag Pinning](/linux/dotfile/knowledge-cards/image-tag-pinning/)                                         | tag 要釘到 OS 世代才凍結得住，浮動 tag 是不可重現的來源                      |
| [glibc 與 musl](/linux/dotfile/knowledge-cards/glibc-vs-musl/)                                                 | 兩種 libc 的差異，prod 是 Debian 就別用 alpine                               |
| [Package Manager 抽象層](/linux/dotfile/knowledge-cards/package-manager-abstraction/)                          | dotfile 跨 distro 可攜，綁發行版的只有裝套件那一層                           |
| [發行版打包粒度](/linux/dotfile/knowledge-cards/distro-package-granularity/)                                   | 同一指令跨發行版拉的套件數差一量級，node 一裝拉 300+                         |
| [apt 安裝的交易原子性](/linux/dotfile/knowledge-cards/apt-transaction-atomicity/)                              | 批次安裝全有或全無，一個沒打包的名字讓整批都不裝                             |
| [Docker Named Volume Ownership（掛載點擁有者）](/linux/dotfile/knowledge-cards/docker-named-volume-ownership/) | 空 volume 首次掛載沿用 image 內該路徑 owner，非 root 寫不進的根因            |
| [Runtime Secret Injection（機密注入）](/linux/dotfile/knowledge-cards/runtime-secret-injection/)               | token / 金鑰不進 image layer 也不進 repo，runtime 注入才對                   |
| [OOM Killer and Exit Code 137（OOM killer 與退出碼 137）](/linux/dotfile/knowledge-cards/oom-exit-code-137/)   | 137=128+SIGKILL、cgroup 記憶體上限、可用量比設定小的根因                     |

## 遠端連線與網路

| 卡片                                                                                                              | 主題                                                                      |
| ----------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| [TCP Connection Roaming（連線與漫遊）](/linux/dotfile/knowledge-cards/tcp-connection-roaming/)                    | TCP 綁 4-tuple、換 IP 即斷，SSH 為何不能漫遊、mosh 為何用 UDP             |
| [Connection Refused vs. Timeout（連線被拒與逾時）](/linux/dotfile/knowledge-cards/connection-refused-vs-timeout/) | 逾時=可達性層、被拒=服務層，兩種症狀相反的除錯方向                        |
| [Mosh Local Echo Prediction（本地回顯預測）](/linux/dotfile/knowledge-cards/mosh-local-echo-prediction/)          | 高延遲下打字即時的機制、跟 CJK 顯示的衝突、怎麼驗真的走 mosh              |
| [SSH Key Storage（SSH 金鑰儲放與 authorized_keys）](/linux/dotfile/knowledge-cards/ssh-key-storage/)              | 私鑰在客戶端 / 公鑰在伺服器、per-device 金鑰、deploy vs full key          |
| [git credential helper](/linux/dotfile/knowledge-cards/git-credential-helper/)                                    | git 怎麼不手打帳密取得 HTTPS 認證、gh auth login 與手設 !helper 同一機制  |
| [Terminal CJK Input（終端 CJK 雙寬字與即時輸入）](/linux/dotfile/knowledge-cards/terminal-cjk-input/)             | 雙寬字顯示錯位、raw 模式擋 IME 組字、貼上繞法                             |
| [SIGHUP（斷線即死訊號）](/linux/dotfile/knowledge-cards/sighup-hangup-signal/)                                    | 連線掛斷送前景程序的訊號、直接掛 SSH 的任務活不過斷線、session 層為何存在 |

## 文化與術語

| 卡片                                                           | 主題                                           |
| -------------------------------------------------------------- | ---------------------------------------------- |
| [Rice（桌面視覺客製化）](/linux/dotfile/knowledge-cards/rice/) | Linux 桌面社群的視覺客製化文化，詞源和涵蓋範圍 |

## Backlog

| 項目                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | 類型   | 前置條件 | 規模 |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | -------- | ---- |
| 建 `set -e（errexit）` 卡：腳本裡的指令以非 0 結束時整支腳本跟著結束，它在哪些位置不生效（`if` 的條件、`&&` 與 `\|\|` 串起來的指令裡最後一個以外的），賦值 `x=$(…)` 裡的命令替換失敗時那一行也讓腳本結束（sqlite 那篇的還原檢查以 `2>&1) \|\| true` 接住，才印得出 `FAIL`），`pipefail` 補的是管線前段的失敗；排程腳本用 exit status 回報失敗時依賴它。linux/debug 的 cron-failure-mail-and-heartbeat〈只在失敗時寄一行的寫法〉與 backend 的 sqlite/hands-on/scheduled-backup-and-restore-check 的三支腳本建好之後連過來。卡的定義段寫出 `set -euo pipefail` 常被稱為 unofficial bash strict mode；建好之後另外連回 backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal、backend/07-security-data-protection/hands-on/restic-sidecar-password-operations、linux/install/observable-bootstrap | 知識卡 | 無       | 小   |
| 建 `MTA（Mail Transfer Agent，郵件傳送代理）` 卡：收下郵件、投遞到本機信箱或轉送到別台主機的程式，本機的程式經由 `/usr/sbin/sendmail` 介面把信交給它。建好之後連回 linux/debug 的 cron-failure-mail-and-heartbeat 與 service-failure-monitoring〈第二層：推去哪裡（關鍵是能離開這台機器）〉                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | 知識卡 | 無       | 小   |
| 建 `Exit Status（結束狀態）` 卡：0 代表成功、非 0 代表失敗，`$?` 讀出上一個指令的值，127 代表找不到指令，126 代表找到了而不能執行，128+n 代表被訊號 n 結束（137 連 OOM Killer and Exit Code 137 那張卡）；exit code 與退出碼指的是同一個值。建好之後連回 linux/debug 的 cron-failure-mail-and-heartbeat 與 cron-job-environment（127 那一處）                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | 知識卡 | 無       | 小   |
| 建 `PAM（Pluggable Authentication Modules，可插拔認證模組）` 卡：Linux 處理登入、認證與 session 開關的模組框架，`/etc/pam.d/<服務>` 決定那個服務載入哪些模組（例如 `pam_env` 讀 `/etc/environment`）。站上另有 Privileged Access Management 也縮寫成 PAM（security vendor 頁），卡的名稱與定義段要分開這兩個意思。建好之後連回 linux/debug 的 cron-job-environment〈cron 交給工作的環境變數〉與 cron-failure-mail-and-heartbeat〈主機寄不出信時信的去向〉                                                                                                                                                                                                                                                                                                                                                                        | 知識卡 | 無       | 小   |
| 建 `dash（Debian 的 /bin/sh）` 卡：Debian 與 Ubuntu 的 `/bin/sh` 指向 dash，它只實作 POSIX sh 的語法，`[[ ]]`、`source`、`&>>` 這類 bash 的寫法在它底下不照預期執行；cron 與 `sh -c` 用的都是它。建好之後連回 linux/debug 的 cron-job-environment〈工作目錄、/bin/sh 與終端機〉與 cron-failure-mail-and-heartbeat〈只在失敗時寄一行的寫法〉                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | 知識卡 | 無       | 小   |
| 建 `PATH（指令搜尋路徑）` 卡：shell 依 `PATH` 列的目錄與順序找指令名稱，同名的程式以排在前面的目錄為準；登入 shell、sudo（`secure_path`）、cron 各自給不同的值。建好之後連回 linux/debug 的 cron-job-environment〈cron 給的 PATH〉與 linux/dotfile/02-shell-config/path-plugin-prompt〈PATH 管理〉                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | 知識卡 | 無       | 小   |
| 建 `Shell Startup Files（shell 啟動檔）` 卡：登入 shell 讀 `/etc/profile` 與 `~/.profile`，互動的 bash 讀 `~/.bashrc`，zsh 讀 `~/.zshenv`、`~/.zshrc` 這幾個檔；非互動、非登入的 `sh -c`（cron、腳本）不讀它們。建好之後連回 linux/debug 的 cron-job-environment〈cron 交給工作的環境變數〉與 work-log 的 eza-reads-stdin-when-not-a-tty                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | 知識卡 | 無       | 小   |
| 建 `Redirection（轉向）` 卡：shell 把指令的標準輸出或標準錯誤接到檔案或另一個描述符（`>`、`>>`、`2>&1`），寫的順序決定結果；`&>>` 是 bash 的寫法，dash 不認。建好之後連回 linux/debug 的 cron-failure-mail-and-heartbeat〈只在失敗時寄一行的寫法〉與 cron-job-environment〈工作目錄、/bin/sh 與終端機〉                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | 知識卡 | 無       | 小   |
