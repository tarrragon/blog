---
title: "cron"
date: 2026-06-26
description: "Unix/Linux 的排程工作系統，按時間表自動執行指令。接手維運時要盤點所有 cron job"
weight: 32
tags: ["infra", "knowledge-cards"]
aliases: ["/infra/knowledge-cards/cron/"]
---

cron 是 Unix/Linux 系統內建的排程工作管理器，按預定的時間表自動執行指令。一個 cron job 定義「什麼時間跑什麼指令」，系統背景的 cron daemon 負責到時間就執行，管理 cron 通常透過 [SSH](/devops/infra/knowledge-cards/ssh/) 存取伺服器。

## 跟其他概念的關係

cron 在接手維運時是容易被忽略的隱藏工作——它不像 web 服務有明顯的入口，但可能負責資料庫備份、快取清除、報表產出、日誌清理等關鍵任務。漏掉一個 cron job 可能讓備份停止、快取永不過期、報表不再更新，而且不會立刻有人發現；常見的資料庫備份工具見 [mysqldump](/devops/infra/knowledge-cards/mysqldump/)。

## crontab 格式

```text
# 分 時 日 月 週  指令
0  3  *  *  *    /usr/bin/php /var/www/backup.php
*/5 * *  *  *    /usr/bin/curl -fsS -m 10 https://example.com/cron/heartbeat
0  0  1  *  *    /usr/bin/find /tmp -mtime +7 -delete
```

五個時間欄位依序是分鐘（0-59）、小時（0-23）、日（1-31）、月（1-12）、星期幾（0-7，0 和 7 都是星期日）。`*` 代表「每一個」，`*/5` 代表「每 5 個」。上面是使用者 crontab 的格式；系統層的 `/etc/crontab` 與 `/etc/cron.d` 的檔在時間欄位與指令之間多一欄執行的使用者，漏掉這一欄時 cron 多半略過整個檔，`/etc/cron.daily` 這類目錄放的則是腳本。檔案要符合的條件與工作一次都沒有執行時的查法，在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/) 的〈系統層的排程位置：/etc/crontab、/etc/cron.d 與 /etc/cron.daily 的格式、檔案要符合的條件與 PATH〉與它的下一節。

指令部分裡沒有跳脫的 `%` 會被 cron 換成換行，所以 `date +%F` 寫在 crontab 那一行時要寫成 `date +\%F`（實測見 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/) 的〈crontab 指令行裡的百分號：換成換行與第一個 % 之後的標準輸入〉）。範例第二行每 5 分鐘送一次心跳，收到它只代表主機上的 cron 還在跑；要讓心跳代表某個工作成功，`curl` 要接在那個工作指令的 `&&` 之後。

## 可觀察訊號

接手維運時盤點 cron job：

```bash
# 當前使用者的 crontab
crontab -l

# 所有使用者的 crontab（需要 root）
for user in $(cut -f1 -d: /etc/passwd); do
  crontab -u "$user" -l 2>/dev/null && echo "=== $user ==="
done

# 系統級 cron
cat /etc/crontab
ls /etc/cron.d/ /etc/cron.hourly/ /etc/cron.daily/ /etc/cron.weekly/ /etc/cron.monthly/
```

沒有 SSH 時（cPanel 環境），在 cPanel 的「Cron 工作」頁面查看和匯出。

## 判斷條件與後果

cron job 跑失敗時不會有使用者看到錯誤畫面，所以除了排程頻率，另外兩項設定決定失敗是否被人看見。失敗通知：cron 預設把工作印出的輸出寄 email，依工作有沒有輸出決定是否寄信，不看結束狀態（exit status），所以工作以非 0 結束而沒有任何輸出時 cron 不寄信，工作成功而印了一行時 cron 每次都寄信；主機的 email 沒配好時這封信寄不出去（Debian 上沒有 MTA 時輸出直接丟掉，exim4 的預設設定只投遞到本機信箱），失敗沒有人收到。日誌記錄：指令的 stdout/stderr 沒有導到 log 檔時，事後查不到它哪一次失敗、為什麼失敗。遷移或升級主機時，cron job 不會跟著程式碼一起搬，新主機上漏設的排程就此停止，同樣沒有錯誤畫面，備份停了或報表不再更新要等到有人需要那份資料時才發現；這種停止只有主機以外的 [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/) 發現得了。

cron 交給使用者 crontab 與 `/etc/cron.d` 的工作的 `PATH` 比登入 shell 與 sudo 的短：Debian 12 上，crontab 裡沒有設 `PATH` 時的值是 `/usr/bin:/bin`，而同一台主機的登入 shell（`/etc/profile`）與 sudo（`/etc/sudoers` 的 `secure_path`）的 `PATH` 都含 `/usr/local/bin`；這兩個值由發行版的檔案決定，其他發行版要在自己的主機上讀。所以裝在 `/usr/local/bin` 的程式，手動執行時 shell 找得到，寫在這兩種位置時 sh 回 `not found`，手動驗證時看不到這個差別。cron 給的 `PATH` 怎麼讀、怎麼改，以及工作目錄、終端機這些跟手動執行不同的地方在 Debian 12 上的實測，在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)；只在失敗時寄一行的 crontab 寫法與主機以外的心跳，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。

用 systemd 的主機上，同一類定期工作也可以寫成 [systemd timer](/linux/dotfile/knowledge-cards/systemd-timer/)：多寫一個檔，換到的是關機期間錯過的執行開機後補跑、輸出進 journal、失敗有狀態可以接告警。

雲端替代品：AWS CloudWatch Events / EventBridge、GCP Cloud Scheduler、Azure Logic Apps。這些服務提供 web UI 管理、失敗通知、執行歷史，但需要額外設定。

## 鄰卡

- [SSH](/devops/infra/knowledge-cards/ssh/) — 盤點和管理 cron 需要 SSH 存取
- [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/) — 排程停掉時由主機以外發現
