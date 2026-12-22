---
title: "cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳"
date: 2026-12-09
weight: 7
description: "用 cron 排程跑備份、還原演練或清理腳本，要在腳本失敗時收到一封只有一行的信、在 cron 或主機整個停掉時也收到通知，或信沒有寄到而要找出原因時回來讀"
tags: ["linux", "cron", "monitoring", "alerting", "debugging"]
---

**事件說明**：2026-12-09 在 macOS 的 OrbStack 上，以兩台 Debian 12（12.15，arm64）虛擬機實測 cron 寄信的條件、只在失敗時寄一行的 crontab 寫法與心跳：一台跑 cron（Debian 套件 cron 3.0pl1-162，另外裝了 curl 7.88.1 與 exim4 4.96），另一台（主機名稱 `nas`）用 `python3 -m http.server` 提供一個內容是 `ok` 的 `ping/job` 檔，代表心跳服務。

這篇整理一支腳本裝進 cron 之後，腳本失敗與排程本身停擺時，人從哪裡得知。內容依序是：

- cron 寄信的條件與收件者：cron 依工作有沒有輸出決定是否寄信，跟結束狀態（exit status：指令結束時交給呼叫它的程式的數字，0 代表成功；其他中文資料常寫作退出碼）無關；`MAILTO` 不設、設成空字串與設成收件者時，cron 各把信寄到哪裡。
- 主機寄不出信時信的去向：主機沒有負責投遞郵件的程式（MTA）時 cron 把輸出丟掉，Debian 的 exim4 預設只投遞到本機信箱，`MAILTO` 設成外部地址時信被退回本機。
- 只在失敗時寄一行的 crontab 寫法：括號、`>>log 2>&1` 與 `|| echo` 各自的作用，腳本開頭的 `set -euo pipefail` 與 bash 的 `-e` 不起作用的位置，以及 log 目錄不存在時的結果。
- 排程本身停掉時的心跳：cron 停掉時主機上不再出現這個工作的執行紀錄，主機上也沒有任何程式發出通知；主機以外的心跳（heartbeat）服務（工作每次成功時送來一個訊號，約定的時間內沒收到就通知的服務）發現得了 cron 停掉、crontab 被清掉與主機關機，主機上不經過 cron 的檢查只發現得了前兩種。
- 送心跳的 `curl -fsS -m 10`：`-f` 讓 `curl` 在伺服器回 HTTP 錯誤時以非 0 結束、`-m 10` 讓沒有回應的請求 10 秒後失敗、`-sS` 關掉進度表而保留錯誤訊息。
- 腳本失敗、心跳送不出去、log 目錄不存在、cron 或主機停掉、主機寄不出信、工作卡住不結束、腳本印了錯誤卻以 0 結束，這幾種情形下，人各從 cron 寄出的信、心跳服務的通知或兩者得知，以及 log 裡看得到哪些原因。

cron 與 systemd timer 各自適合的條件在 [systemd timer](/linux/dotfile/knowledge-cards/systemd-timer/) 卡的〈判斷條件與後果〉；改用 systemd timer 時以 `OnFailure=` 接告警的寫法，以及推播到手機的 ntfy 這類把通知送出主機的管道，在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/)；心跳服務的挑選、週期與寬限的設法在 [第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/)；crontab 的時間欄位與盤點主機上的排程在 [cron](/devops/infra/knowledge-cards/cron/) 卡；cron 交給工作的環境（`PATH` 只有 `/usr/bin:/bin`、`SHELL` 是 `/bin/sh`、工作目錄是家目錄、沒有終端機、crontab 指令行裡的 `%` 被換成換行）跟手動執行的差別，以及在手動執行時重現這個環境的寫法，在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)（下文稱 cron 環境那一篇）。本篇的輸出，以及 journal 的標籤 `CRON`、`/etc/default/cron`、`/var/mail` 與 exim4 的路徑，取自 Debian 的 cron 3.0pl1 與 exim4；RHEL 系用的 cronie 是另一個分支，這些位置在 cronie 的主機上這次沒有對照。本篇不寫把信送出主機的設定步驟（smarthost、msmtp 的帳號與 TLS），只寫寄不出去時信的去向與送出之後的驗法；執行時間可能超過排程間隔的工作要怎麼防止兩次同時執行，本篇也不寫。

## cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO

cron 在每個工作結束時，把工作寫到標準輸出與標準錯誤（stdout、stderr）的內容收集起來，有內容就交給主機的 MTA 寄出（cron(8)：「any output is mailed to the owner of the crontab」）。cron 依工作有沒有輸出決定寄不寄信；結束狀態（0 代表成功，其他值代表失敗）不在條件裡。這次在主機裝好 exim4（〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉）之後，在 `demo` 這個使用者的 crontab（以 `crontab -e` 編輯；root 的 crontab 用 `sudo crontab -e`）放了三行，讓 cron 執行一次：

```text
* * * * * echo out-exit0
* * * * * false
* * * * * sh -c 'echo out-exit3; exit 3'
```

| crontab 的那一行                 | 結束狀態 | 輸出 | 結果                                                         |
| -------------------------------- | -------- | ---- | ------------------------------------------------------------ |
| `echo out-exit0`                 | 0        | 一行 | 寄出一封，內文是 `out-exit0`                                 |
| `false`                          | 1        | 無   | 沒有信                                                       |
| `sh -c 'echo out-exit3; exit 3'` | 3        | 一行 | 寄出一封，內文只有 `out-exit3`，信的內文與標頭都沒有結束狀態 |

照 cron 依有沒有輸出決定是否寄信的條件，工作失敗而沒有任何輸出時 cron 不寄信，工作成功而印了一行 `OK` 時 cron 每次都寄信。成功與失敗都寄信時，收件的人要打開每一封讀內文才分得出成敗，失敗的那一封夾在每天的成功信之間。讓 cron 只在工作以非 0 結束時收到輸出的寫法在〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉。

每封信的主旨是 `Cron <使用者@主機> <crontab 那一行的指令>`，標頭的 `X-Cron-Env` 列出 crontab 裡設的變數與 cron 補上的預設值（經由 PAM 讀進的 `LANG` 這類變數不在其中），這次是 `SHELL=/bin/sh`、`HOME=/home/demo`、`PATH=/usr/bin:/bin` 與 `LOGNAME=demo`；工作在 cron 底下找不到指令時，讀這幾行就知道它拿到的 [PATH](/linux/dotfile/knowledge-cards/path-env/)；這個 `PATH` 跟登入 shell 與 sudo 的差別、不經過信的讀法與改法，在 [cron 交給工作的環境與手動執行的差別](/linux/debug/cron-job-environment/)（cron 環境那一篇）。

信的主旨與內文不帶結束狀態，是 cron 預設的記錄等級下的結果。`-L` 的值是幾個記錄選項的位元相加：值含 1 時 cron 記下每個工作的啟動（預設值是 1），含 4 時 cron 記下以非 0 結束的工作（cron(8)）。在 `/etc/default/cron` 的 `EXTRA_OPTS` 裡加上 4 這個位元（例如 `-L 5`，即 1 加 4）時，cron 在 journal（[journald（systemd-journald）](/linux/dotfile/knowledge-cards/journald/) 收集的系統紀錄）記下以非 0 結束的工作與它的結束狀態，有輸出而寄出的信，主旨尾端多一個 `(failed)`（`-L` 的位元取自 cron(8)，主旨的 `(failed)` 取自 Debian cron 原始碼的 `do_command.c`；這次沒有改這個設定實測）。這個設定只改變記錄與主旨，cron 仍然只在工作有輸出時寄信；它用在事後要從 journal 查哪幾次以非 0 結束的情形，成功時印出輸出的工作照樣每次寄信，所以取代不了〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉。cron 依 `-L` 記錄時，判斷的是整個 crontab 行的結束狀態：照那一節寫的那一行，腳本失敗時由 `echo` 以 0 結束整行，設成 `-L 5` 時 cron 也不會記下這次失敗，主旨沒有 `(failed)`（Debian cron 原始碼的 `do_command.c`）。

`MAILTO` 是寫在 crontab 裡的環境變數，控制信寄給誰（crontab(5)）：

- **不設**：寄給執行這個工作的使用者，信投遞到這台主機上那個使用者的本機信箱（Debian 是 `/var/mail/<使用者>`）。使用者的 crontab 寄給擁有者；`/etc/crontab` 與 `/etc/cron.d` 的工作寄給那一行使用者欄位寫的帳號，以 `www-data` 執行的工作寄給 `www-data`，不寄給檔案的擁有者 root（Debian cron 原始碼 `do_command.c`：`MAILTO` 沒有值時收件者取 `LOGNAME`；這次沒有實跑系統 crontab）。crontab(5) 沒有說明這個預設值服務的情境；從機制推論，它的效果是登入這台主機的人讀得到自己的工作印出的內容，對應的是使用者會登入同一台主機讀信的環境。
- **`MAILTO=""`**：不寄信。拿它擋掉成功時的信，`|| echo` 印的那一行失敗通知也一起收不到，失敗只剩心跳服務發現得了；只想讓成功時不寄信，用〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉讓成功時沒有輸出。
- **使用者名稱或信箱地址**：寄給它；多個收件者用逗號隔開，逗號後面不留空格。值裡有空格這類字元時，cron 只在 journal 記一行 `UNSAFE MAIL`，不寄信（Debian cron 原始碼 `do_command.c` 的 `safe_p`；這次沒有實跑）。

```text
# 不寄信
MAILTO=""
# 寄給指定的信箱；someone@example.com 換成收通知的人收得到的信箱
MAILTO=someone@example.com
```

收通知的人不登入這台主機時，`MAILTO` 要設成他收得到的信箱，主機也要能把信送出去（〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉）。

crontab 裡的環境變數設定作用在寫在它後面的每一行，直到同一個變數再設定一次為止：這次在同一份 crontab 依序寫了 `MAILTO=""`、`MAILTO=someone@example.com`、`MAILTO=demo`，各自下面那一行的信分別是沒有寄、寄往外部地址、寄到 `demo`。所以要套用到整份 crontab 的設定寫在最上面。

本篇的工作都寫在使用者的 crontab；寫在 `/etc/crontab`、`/etc/cron.d` 與 `/etc/cron.daily` 這類系統層位置的工作，格式與檔案要符合的條件跟使用者的 crontab 不同，拿到哪一個 `PATH` 依位置而定，在 [cron 交給工作的環境與手動執行的差別](/linux/debug/cron-job-environment/)（cron 環境那一篇）的〈系統層的排程位置：/etc/crontab、/etc/cron.d 與 /etc/cron.daily 的格式、檔案要符合的條件與 PATH〉。

## 主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機

cron 把信交給主機上的 MTA（mail transfer agent：收下郵件、投遞到本機信箱或轉送到別台主機的程式），由 MTA 投遞。Debian 的 cron 套件把 MTA 列在 `Recommends: default-mta | mail-transport-agent`（`apt-cache show cron`），apt 預設會一起安裝 Recommends，所以照一般方式裝 cron 會帶進 exim4；以 `--no-install-recommends` 安裝、或映像本身沒有 MTA 時，主機上沒有 MTA。這次先以 `apt-get install --no-install-recommends cron` 安裝，主機上沒有任何 MTA 套件，也沒有 `/usr/sbin/sendmail`。這時工作有輸出的話，cron 在 journal 記下一行，把輸出丟掉：

```text
CRON[2440]: (CRON) info (No MTA installed, discarding output)
```

cron 記下的這一行與每個工作的 `(demo) CMD (…)` 紀錄要用 `journalctl -t CRON`（`-t` 依 syslog 識別字篩選）讀：cron 替每個工作分出的子程序名稱改成大寫的 `CRON`（cron(8)），這兩種紀錄記在 `CRON` 這個識別字底下；這次 `journalctl -u cron` 只列出 cron 本身啟動與 PAM（Linux 處理登入與 session 開關的模組框架）開關 session 的那幾行。沒有輸出的 `false` 連 `No MTA installed` 這一行都沒有，journal 裡只有它的 `CMD` 紀錄。

裝了 exim4 之後，Debian 預設的設定類型是 `local delivery only; not on a network`（`/etc/exim4/update-exim4.conf.conf` 的 `dc_eximconfig_configtype='local'`），從選項名稱讀得出它服務的是不接網路、只在本機投遞的主機。這個設定下，寄給本機使用者的信投遞到 `/var/mail/<使用者>`；`MAILTO` 設成外部地址時，exim4 不轉送，在 `/var/log/exim4/mainlog` 記下：

```text
** someone@example.com R=nonlocal: Mailing to remote domains not supported
```

退信（主旨 `Mail delivery failed: returning message to sender`）投遞到 crontab 擁有者的本機信箱，外部的信箱什麼都沒收到。

mainlog 裡記錄收信與投遞的那幾行，在時間與信件 ID 之後有一個兩字元的旗標，標出那封信的處理結果：`<=` 是收下、`=>` 是投遞出去、`**` 是投遞失敗並退信、`==` 是暫時投遞不了而留在佇列裡稍後重試（Exim 規格書〈Log files〉一章的〈Log line flags〉；`exim -bp` 列得出佇列）。

把信送出主機的設定是：把 exim4 改成經由轉送用的外部郵件伺服器（smarthost）寄出；換成 msmtp 這類只負責轉送的程式；exim4 的設定類型 `internet site`，由這台主機直接用 SMTP 寄到收件者的郵件伺服器，這一種要能從這台主機連出 25 埠，連不出去時信留在佇列、mainlog 記 `==`（從 Exim 規格書的旗標推論）。exim4 的兩種在 `dpkg-reconfigure exim4-config` 裡改：它第一個問的是 `General type of mail configuration`，選項有 `internet site; mail is sent and received directly using SMTP`、`mail sent by smarthost; received via SMTP or fetchmail`、`mail sent by smarthost; no local mail`、這台主機目前的 `local delivery only; not on a network` 與 `no configuration at this time`，這一題的答案決定接下來問哪些問題，全部的答案存進 `/etc/exim4/update-exim4.conf.conf`（exim4 套件的 `/usr/share/doc/exim4-base/README.Debian.gz` 的 2.1.1 節；2026-12-10 在另一台同版本的 Debian 12 上執行到讀出這一題的選項，沒有改成其中任何一種）。這三種設定這次都沒有實跑，設定步驟不在本篇；[服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第二層：推去哪裡（關鍵是能離開這台機器）〉只列出 msmtp 這個選項與信以外的推播管道。

主機送不出信、又要在腳本失敗的當下收到通知時，另一條路是讓腳本失敗時向心跳服務的 `/fail` 網址送一次請求，心跳服務立刻通知（`/fail` 的用法在 [第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/) 的〈healthchecks 的 ping 網址、週期、寬限與 /fail〉；這次沒有實跑）。

設好寄信之後，讓 cron 執行一行有輸出的指令：

```text
# 這一行每分鐘寄一封信，驗完就從 crontab 拿掉
* * * * * echo cron-mail-test
```

外部信箱收到這封，才代表信送得出主機；用 exim4 時 mainlog 這時出現 `=>` 與那個外部地址，用 msmtp 時看它自己設定的 log。

## 只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`

把工作包在括號裡、括號的輸出全部轉進 log、再接 `|| echo` 的寫法，讓 cron 只在括號裡的指令串以非 0 結束時收到輸出；cron 寄信的條件仍然是有沒有輸出：括號裡整串指令的輸出全部寫進 log，cron 收不到輸出就不寄信；括號裡的指令串以非 0 結束時，`||` 之後的 `echo` 印出一行，cron 收到這一行而寄信。這次的 crontab：

```text
HB=http://nas:8080/ping/job
* * * * * ( /usr/local/bin/demo-job.sh && curl -fsS -m 10 "$HB" ) >>/var/log/demo/job.log 2>&1 || echo "demo-job FAIL: see /var/log/demo/job.log"
```

`demo-job.sh` 代表任何一支排程腳本：旗標檔 `/tmp/demo-job-fail` 存在時印一行 `FAIL` 並以 1 結束，否則印一行 `OK`。開頭的 `set -euo pipefail` 讓腳本中途有指令失敗時也以非 0 結束，作用與 `-e` 不起作用的位置寫在本節後段「這個寫法依賴腳本用結束狀態回報失敗」那一段。

```bash
#!/usr/bin/env bash
# demo-job.sh：旗標檔存在時印 FAIL 並以 1 結束，否則印 OK
set -euo pipefail
if [ -e /tmp/demo-job-fail ]; then echo "demo-job FAIL: flag file present"; exit 1; fi
echo "demo-job OK: $(date -u +%FT%TZ)"
```

那一行 crontab 的各部分：

- **括號**：括號裡的指令在一個子 shell 裡執行，後面的轉向（redirection）套用到括號裡的每一個指令，所以 `curl` 的錯誤訊息也寫進 log。轉向只套用到括號這一組；`||` 之後的 `echo` 在括號外面，它印的那一行不進 log，照樣交給 cron。
- **`>>/var/log/demo/job.log 2>&1`**：`>>` 把標準輸出附加到 log 的結尾，每一次執行的紀錄都留著；`2>&1` 把標準錯誤導到同一個檔。log 因此一直變長，長期執行要另外輪替（[logrotate](/linux/dotfile/knowledge-cards/logrotate/) 卡寫了依大小或時間切檔、保留幾份的做法）。這一行由 cron 交給 `/bin/sh` 執行，Debian 上它是 dash；bash 的 `&>>log` 在 dash 底下被拆成背景執行加一個空的轉向，輸出不進 log，`|| echo` 也不再執行，所以這裡寫 `>>log 2>&1`（以 dash 直接執行確認；cron 用 `/bin/sh` 帶來的其他差別，`[[ ]]` 與 `source` 在 dash 底下印出 `not found`，在 [cron 交給工作的環境與手動執行的差別](/linux/debug/cron-job-environment/)（cron 環境那一篇）的〈工作目錄、/bin/sh 與終端機：手動執行正常、cron 底下結果不同的寫法〉）。
- **`&&`**：腳本以 0 結束才執行 `curl`，心跳只在成功時送出（〈排程本身停掉時的心跳：curl 的 -f、-m 10 與 -sS〉）。
- **`|| echo …`**：括號裡的指令串以非 0 結束時執行，印出的那一行是 cron 收到的唯一輸出，信的內文就是它；這一行裡有 log 的路徑，收信的人知道去哪裡讀原因。收信的人不登入這台主機時，`|| echo` 換成 `|| { echo "…"; tail -n 20 /var/log/demo/job.log; }`，把 log 的最後幾行一起寄出（這次沒有實跑）。
- **`HB=…`**：crontab 裡的環境變數設定，`$HB` 在 sh 執行那一行時展開。

用在自己的工作上時，要換的是時間欄位（這次的 `* * * * *` 是實驗用的每分鐘執行一次，換成這個工作自己的排程，時間欄位的寫法在 [cron](/devops/infra/knowledge-cards/cron/) 卡）、腳本的路徑、log 的路徑（`>>` 與 `echo` 兩處寫同一個，否則信裡指的 log 不是實際寫入的那一份；下面 `install -d` 建的是它所在的目錄）、`echo` 訊息裡的工作名稱、`HB` 的網址（心跳服務替這個工作產生的 ping 網址；同一份 crontab 有幾個工作時，每個工作各用一個變數名稱，例如 `HB_BACKUP=`、`HB_CLEAN=`，幾行共用同一個 `HB` 時，其中一個工作成功就替其他工作送出訊號），另外在 `HB=` 那一行之上加一行 `MAILTO=<收通知的信箱>`：上面這份 crontab 沒有設 `MAILTO`，信投遞到 `demo` 的本機信箱（〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉）。執行時間可能超過排程間隔的工作，cron 照樣啟動下一次，兩次同時寫同一份 log，log 最後兩行未必屬於同一次執行；這種工作另外要防止重疊執行（這類寫法本篇沒有實跑）。

裝好 crontab 之後，等這一行第一次執行，確認心跳服務收到訊號：心跳服務在收到第一個訊號之前不通知（healthchecks 的檢查在收到第一個 ping 之前停在 New 狀態，原始碼 `hc/api/models.py` 的 `get_status`），所以這一行從來沒有執行過時（crontab 沒裝上，或 `/etc/cron.d` 的檔不符合條件而被 cron 略過，查法在 cron 環境那一篇的〈系統層的工作一次都沒有執行時的查法：journal 的 cron 與 CRON 識別字、run-parts --test 與 anacron 的紀錄〉），心跳服務也不會通知。設了外部信箱的 `MAILTO` 時，另外照〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉末段的 `cron-mail-test` 那一行驗一次外部信箱收得到：腳本一直成功時，沒有任何一封信會讓人發現信送不出主機。

這次三種情形的結果（log 的時間是 UTC，`2026-12-08T16:14:01Z` 是台北時間 12 月 9 日 00:14）：

| 情形                   | log 新增的行                                                                                                 | 信                                                      | 心跳服務收到的請求      |
| ---------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------- | ----------------------- |
| 腳本成功               | `demo-job OK: 2026-12-08T16:14:01Z`，以及 `ok`（`curl` 印出的回應內容）                                      | 沒有                                                    | `GET /ping/job`，回 200 |
| 腳本失敗（放了旗標檔） | `demo-job FAIL: flag file present`                                                                           | 一封，內文是 `demo-job FAIL: see /var/log/demo/job.log` | 沒有                    |
| 腳本成功、心跳端點停掉 | `demo-job OK: …`，以及 `curl: (7) Failed to connect to nas port 8080 after 0 ms: Couldn't connect to server` | 一封，內文是 `demo-job FAIL: see /var/log/demo/job.log` | 沒有                    |

心跳端點停掉時 cron 寄出的信，主旨與內文都跟腳本失敗時相同，從 log 分得出來：最後一行是 `curl` 的錯誤、前一行是腳本的 `OK` 時，腳本本身成功，要查的是這台主機到心跳服務的網路或網址。

這個寫法依賴腳本用結束狀態回報失敗。腳本印出錯誤訊息而以 0 結束時，對這一行來說就是成功：cron 不寄信，`curl` 照樣送出心跳。bash 預設在指令失敗之後繼續執行，腳本以最後一個指令的結束狀態結束，中間的失敗被蓋掉。`demo-job.sh` 開頭寫了 `set -euo pipefail`，bash 改掉這個預設：

- **`-e`**：沒有被處理的指令以非 0 結束時，bash 結束整支腳本、以非 0 結束。
- **`-u`**：用到沒設定的變數時，bash 算成失敗。
- **`-o pipefail`**：管線裡任何一段失敗時，bash 把整條管線算成失敗。

`-e` 在下列位置不起作用，這些位置上的指令失敗時，bash 照樣往下執行（bash 的 `set -e` 規則）：

- `if`、`while`、`until` 的條件，`&&` 與 `||` 串的前段，以及 `!` 之後的指令。
- 在上面這些位置呼叫的函式：函式本體裡的 `-e` 整個不起作用，例如腳本最後寫 `main || exit 1` 時，`main` 裡的失敗不會中止。
- 寫在另一個指令的參數裡的 `$(…)`，例如 `demo-job.sh` 最後一行 `echo` 的參數裡的 `$(date …)`。

`$(…)` 單獨寫成一行賦值（`d=$(date -u +%FT%TZ)`）時，這一行的結束狀態就是 `$(…)` 裡那個指令的，`-e` 在這個位置起作用，所以把 `$(…)` 從參數移到自己的一行，它失敗時腳本就結束。賦值前面帶 `local`、`export` 或 `declare` 時，這一行的結束狀態是那個內建指令的 0，`-e` 不起作用；在函式裡要先寫 `local d`，再另起一行寫 `d=$(…)`（這幾種位置的行為在 bash 直接執行確認過，不是在 cron 底下）。

log 目錄不存在時，括號裡的腳本不會執行。這次另外放了一行 crontab，log 的路徑設在不存在的 `/var/log/missing`：

```text
* * * * * ( /usr/local/bin/demo-job.sh ) >>/var/log/missing/job.log 2>&1 || echo "demo-job2 FAIL: see /var/log/missing/job.log"
```

sh 在執行括號之前要先開好 log，開不了就不執行括號裡的指令，括號這一組以非 0 結束，`||` 之後的 `echo` 因此執行，信裡是兩行：

```text
/bin/sh: 1: cannot create /var/log/missing/job.log: Directory nonexistent
demo-job2 FAIL: see /var/log/missing/job.log
```

信的第二行寫的 log 路徑不存在，原因在第一行 sh 的 `cannot create`。所以 log 的目錄在裝 crontab 之前以 root 建好，擁有者設成 crontab 的擁有者：

```bash
# 以 root 執行；-o 與 -g 的 demo 換成 crontab 的擁有者與他的群組，
# /var/log/demo 換成 crontab 那一行 log 檔所在的目錄
install -d -o demo -g demo -m 750 /var/log/demo
```

工作以 crontab 擁有者的身分執行，所以目錄的擁有者設成他，他才寫得進 log；不帶 `-o` 時，root 建的目錄屬於 root。不帶 `-m` 時，`install -d` 建出的目錄權限是 `755`（install(1)），其他使用者也讀得到 log。`750` 讓擁有者寫入、同群組的使用者讀取，其他使用者讀不到 log：log 裡是腳本印出的全部內容，可能含路徑、主機名稱與錯誤訊息。

## 排程本身停掉時的心跳：curl 的 -f、-m 10 與 -sS

cron 本身停掉、crontab 被清掉、主機關機時，工作不執行：沒有輸出，沒有 `|| echo` 印的那一行，log 也不再增加。主機上留下的只有事件本身的系統紀錄（systemd 記下 cron 停止；`crontab -r` 記下一行 `DELETE`，這一行的寫法取自 cron 的原始碼；這次沒有讀這兩種紀錄），這些紀錄不會讓任何人收到信或通知，而這個工作的執行紀錄從 cron 停掉那一刻起不再出現。搬遷或維護主機時會出現這種情形：搬到新主機或重建映像時 crontab 沒有跟著搬，或維護時停掉的 cron 沒有再啟動；排程停掉之後，備份不再產生，要等到有人需要那份資料時才發現。這次以 `systemctl stop cron` 讓 cron 停了 80 秒，這段期間 `journalctl -t CRON` 沒有新的 `CMD` 紀錄，log 的行數不變，信箱是空的，`nas` 上的心跳服務也沒有收到請求。

主機整台停掉時，只有主機以外的一方發現得了；cron 停掉或 crontab 被清掉時，主機上一個不經過 cron 的檢查（systemd timer 或監控代理讀每次成功時更新的檔案的修改時間，寫法在 [PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/) 的〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉）也發現得了，但它跟主機一起停，所以三種都涵蓋的是主機以外的心跳：使用者在心跳服務上替每個工作設一個週期，工作每次成功時送一個 HTTP 請求當訊號，心跳服務在週期加寬限（grace period：週期到了之後，再等多久仍沒收到訊號才通知）之內沒收到就通知。這種做法是 [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/)；心跳服務要放在這台主機以外，主機整台停掉時它才不會一起停。

心跳服務只靠「沒收到訊號」判斷時，通知在週期加寬限之後才發出，比 cron 寄出 `FAIL` 的信晚，所以兩者並用：信在腳本失敗的當下寄出、信裡寫著 log 的位置，心跳服務通知的是工作沒有成功執行這件事本身。心跳服務提供 `/fail` 時，失敗的當下也能由它通知，這時信的作用是一條不經過心跳服務、不依賴這台主機到心跳服務的網路的備援通道。

送心跳的 `curl` 帶了 `-f`、`-m 10`、`-sS` 三個選項，帶與不帶時，`curl` 在對應的那一種失敗下的結束狀態或印出的內容不同（curl(1)）：

- **`-f`（`--fail`）**：`curl` 預設在伺服器回 404、500 這類錯誤時仍以 0 結束，並印出伺服器回的錯誤頁。curl(1) 的 `--fail` 說明寫到，伺服器這時回的 HTML 文件多半也寫了失敗的原因；從這段說明推論，預設印出錯誤頁服務的是要讀到原因的人。帶 `-f` 時，`curl` 不印錯誤頁、以 22 結束。這次把心跳網址打錯成 `/ping/wrong`：不帶 `-f` 時印出 404 的 HTML、以 0 結束，`||` 之後的 `echo` 不執行、不寄信，心跳服務也收不到正確網址的訊號；帶 `-f` 時印 `curl: (22) The requested URL returned error: 404`、以 22 結束，cron 寄出 `FAIL` 的信。
- **`-m 10`（`--max-time`）**：整個請求最多花 10 秒。10 秒是這次取的值，取值時看心跳服務平常的回應時間，取幾秒到幾十秒，要遠小於排程的間隔，卡住的那一次才不會拖到下一次執行；改大，網路慢時工作多等一會兒才結束；改小，心跳服務回應慢的那一次會被當成失敗而寄出 `FAIL`。curl(1) 寫這個選項用來避免批次工作因為網路慢或斷線而卡上幾個小時，沒有寫不帶它時的預設值與那個預設服務的情境；從機制推論，不限時間時任何長度的傳輸都能完成，對應的是傳輸時間無法預估的下載。這次在 `nas` 上用 `nc -lk 8081` 開一個接受連線、不回應的埠：帶 `-m 10` 時 `curl` 印 `curl: (28) Operation timed out after 10006 milliseconds with 0 bytes received`、以 28 結束；不帶 `-m` 時，為了讓實驗結束，在外面另外包了 `timeout 30`，30 秒到的時候 `curl` 還在等。心跳服務接受了連線而沒有回應時，cron 依不帶 `-m` 的那一行 crontab 啟動的工作就一直不結束，cron 也收不到 `FAIL` 那一行而不寄信；cron 不會因為上一次還沒結束就不啟動下一次，卡住的程序每個週期多一支（從機制推論：curl(1) 沒有寫整個傳輸的預設時限，這次 30 秒內 `curl` 沒有結束）。
- **`-sS`（`--silent --show-error`）**：`curl` 預設在操作期間印出進度表（傳輸量、速度與剩餘時間），只在回應內容輸出到終端機（沒有用 `-o` 或轉向存成檔案）時關掉它（curl(1) 的〈PROGRESS METER〉）；從這段說明推論，預設服務的是在終端機前看著傳輸、把內容存成檔案的人。這次不帶 `-s`、把標準輸出轉向時，`curl` 在標準錯誤印出 `% Total % Received …` 那幾行，在 crontab 的寫法裡它們每次都寫進 log。`-s` 同時關掉進度表與錯誤訊息：只帶 `-s` 連到沒開的埠時什麼都不印、以 7 結束，log 裡沒有原因；加上 `-S` 之後印出 `curl: (7) Failed to connect to nas port 9 after 0 ms: Couldn't connect to server`。

## 各種失敗的通知來源與 log 留下的原因：cron 的信、心跳服務與 log

照〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉寫好的那一行 crontab，在下列情形下，主機上留下的紀錄各不相同；右欄是最先讓人知道這種情形的一方，以及它發現得到的前提。

| 情形                                          | 這一行的結果                                                            | 讓人知道的一方                                                                                                                                                                                                   |
| --------------------------------------------- | ----------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 腳本以非 0 結束                               | log 有腳本的錯誤訊息；印出一行 `FAIL`；沒有送心跳                       | cron 寄出的信，在失敗的當下；信寄不出主機時，心跳服務因為這次沒有收到訊號，在週期加寬限之後通知                                                                                                                  |
| 腳本成功，心跳服務連不上或回錯誤              | log 最後一行是 `curl` 的錯誤、前一行是腳本的 `OK`；印出一行 `FAIL`      | cron 寄出的信；心跳服務本身還在運作、只是這台主機連不到它或它回了錯誤時，它也因為沒收到成功的訊號而通知                                                                                                          |
| log 目錄不存在（寫不進去也一樣，從機制推論）  | 腳本沒有執行；信裡是 sh 的 `cannot create` 與 `FAIL`                    | cron 寄出的信；心跳服務也因為沒收到訊號而通知                                                                                                                                                                    |
| cron 停掉、crontab 被清掉、主機關機           | 沒有這個工作的紀錄：journal 沒有新的 `CMD`、log 沒有新增的行、沒有信    | 心跳服務（這個檢查收過第一個訊號之後）；cron 停掉與 crontab 被清掉，主機上不經過 cron 的檢查也發現得了                                                                                                           |
| 主機寄不出信（沒有 MTA，或 exim4 只投遞本機） | 沒有 MTA 時輸出被丟掉、journal 留一行；只投遞本機時信或退信留在本機信箱 | 腳本失敗時由心跳服務通知（失敗時沒送心跳）；腳本一直成功時沒有任何一方發現寄信壞了，照〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉的方法驗證過才知道；換主機或改了寄信設定時，之前驗證的結果不再成立 |
| 工作卡住不結束（卡在鎖、網路或掛載上）        | 沒有信（cron 在工作結束之後才寄）、沒有心跳；每個週期多一支程序         | 沒有用 `timeout` 包住腳本時只有心跳服務，在週期加寬限之後；crontab 那一行寫成 `timeout <時限> <腳本>` 時，時限一到腳本以 124 結束，`\|\| echo` 寄出 `FAIL`（從機制推論）                                         |
| 腳本印了錯誤訊息卻以 0 結束                   | 不寄信、送出心跳                                                        | 沒有任何一方：cron 收不到輸出而不寄信，`curl` 照樣送出心跳                                                                                                                                                       |

從這張表讀得出信與心跳各自涵蓋的範圍。心跳涵蓋括號裡的指令串沒有以 0 結束、或整行沒有執行的每一種情形，前提有三個：心跳服務在主機以外；這個檢查收過第一個訊號；週期設成排程的間隔、寬限比工作最長的執行時間長，而週期加寬限短於兩個排程間隔。寬限太短，正常執行之間就會誤報；週期加寬限長於兩個間隔，下一次執行成功送出的心跳在通知之前到達，只失敗一次的那一次不會通知（從機制推論）。工作最長的執行時間不短於排程間隔（每 5 分鐘跑、偶爾跑 7 分鐘），或排程間隔短於心跳服務允許的最小寬限時，「寬限長於最長執行時間」與「週期加寬限短於兩個間隔」湊不齊，寬限照最長執行時間設，要讓只失敗一次也當下通知時，`||` 之後改向心跳服務的 `/fail` 送請求。信在腳本失敗的當下寄出，信裡寫著 log 的位置，前提是主機送得出信。腳本印了錯誤訊息卻以 0 結束的情形，信與心跳都涵蓋不到：cron 收不到輸出而不寄信，`curl` 照樣送出心跳，心跳服務收到之後判成成功。例如備份腳本的最後一行是印出完成訊息的 `echo`，某一天中間的備份指令失敗，腳本照樣以 0 結束，心跳服務顯示這個工作正常，備份停了要等到需要還原時才發現。所以腳本要以結束狀態回報失敗，`set -euo pipefail` 與 `-e` 不起作用的位置在〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉。

## 延伸閱讀：systemd timer 的告警、心跳服務的設法、cron 交給工作的環境與用到只在失敗時寄一行寫法的排程腳本

- 排程改用 systemd timer 時，systemd 依 `OnFailure=` 把非 0 的結束轉成通知，不經過信，輸出進 journal：寫法在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第一層：systemd 原生 `OnFailure` 鉤子（不裝額外服務）〉。同一篇的〈第三層：整台機器死掉怎麼辦（監控自己的盲點）〉寫的是另一種心跳：一個獨立的 timer 每 5 分鐘送一次，心跳服務收到的訊號代表主機還在，不代表這個工作成功。心跳要代表工作成功，送出的動作得放在只有工作以 0 結束才會執行的位置，在 systemd 底下是同一個 service 裡工作之後的那一步，不另開 timer（從機制推論，沒有實跑）。
- 心跳服務的挑選條件、ping 網址、週期與寬限，以及腳本失敗時主動通知心跳服務的 `/fail`：[第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/) 的〈心跳監看服務的挑選條件〉與〈healthchecks 的 ping 網址、週期、寬限與 /fail〉；那一篇的週期與寬限以 Alertmanager 的重送間隔為例，用在 cron 工作上時，週期換成排程的間隔，寬限照工作的執行時間設；排程不是固定間隔（例如只在平日執行）時，檢查改用 cron 表示式描述預期的時間（同一篇〈心跳監看服務的挑選條件〉）。
- 手動執行正常、放進 cron 才失敗時，cron 交給工作的環境變數、工作目錄、`/bin/sh` 與終端機跟手動執行差在哪裡，讀出與重現這個環境的方法，以及 `PATH` 的改法與 crontab 的 `%`；放進 `/etc/cron.d` 或 `/etc/cron.daily` 的工作一次都沒有執行時的查法也在同一篇：[cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/)。
- 把只在失敗時寄一行、成功才送心跳的寫法用在 SQLite 的每日備份與每週還原檢查，包括裝在 `/usr/local/bin` 的 Litestream 在 cron 底下找不到，以及備份、從 `.backup` 副本還原的檢查與從 Litestream replica 還原的檢查各給一個心跳網址：[SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/) 的〈cron 的 PATH、失敗的信與心跳〉。
- 把同一個寫法用在 PostgreSQL 的 base backup 與每週的還原演練、升級預演，以及以每次成功時更新的檔案 `last-ok` 的修改時間，在主機本機檢查排程有沒有停：[PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/) 的〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉。
