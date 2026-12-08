---
title: "cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、交給工作的環境與心跳"
date: 2026-12-09
draft: true
weight: 7
description: "用 cron 排程跑備份、還原演練或清理腳本，要在腳本失敗時收到一封只有一行的信、在 cron 或主機整個停掉時也收到通知，或排程底下才出現 command not found、信沒有寄到而要找出原因時回來讀"
tags: ["linux", "cron", "monitoring", "alerting", "debugging"]
---

**事件說明**：2026-12-09 在 macOS 的 OrbStack 上，以兩台 Debian 12（12.15，arm64）虛擬機實測：一台跑 cron（Debian 套件 cron 3.0pl1-162，另外裝了 curl 7.88.1 與 exim4 4.96），一台用 `python3 -m http.server` 代表心跳服務。

這篇整理一支腳本裝進 cron 之後，腳本的失敗與排程本身的停擺怎麼讓人知道。內容依序是：

- cron 寄信的條件與收件者：寄不寄信取決於工作有沒有輸出，跟 exit status（指令結束時交給呼叫它的程式的數字，0 代表成功）無關；`MAILTO` 的三種寫法各把信寄到哪裡。
- 主機寄不出信時信的去向：主機沒有負責投遞郵件的程式（MTA）時 cron 把輸出丟掉，Debian 的 exim4 預設只投遞到本機信箱，`MAILTO` 寫外部地址時信被退回本機。
- cron 交給工作的環境：`PATH` 只有 `/usr/bin:/bin`、`%` 被換成換行，手動以 sudo 或登入 shell 執行時看不到這兩項差別的原因，以及在手動執行時重現 cron 環境的寫法。
- 只在失敗時寄一行的 crontab 寫法：括號、`>>log 2>&1` 與 `|| echo` 各自的作用，以及 log 目錄不存在時的結果。
- 排程本身停掉時的心跳：cron 停掉時主機上沒有任何紀錄，由主機以外的心跳服務（工作每次成功時送來一個訊號，約定的時間內沒收到就通知的服務）發現；送心跳的 `curl -fsS -m 10` 裡 `-f`、`-m 10`、`-sS` 各自處理的失敗。
- 腳本失敗、心跳送不出去、log 目錄不存在、cron 或主機停掉、主機寄不出信、腳本印了錯誤卻以 0 結束，這幾種情形各由信、心跳與 log 的哪一個發現。

改用 systemd timer 時以 `OnFailure=` 接告警的寫法，以及把通知送出主機的管道（msmtp 寄信、ntfy 推播），在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/)；心跳服務的挑選、週期與寬限的設法在 [第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/)；crontab 的時間欄位與盤點主機上的排程在 [cron](/devops/infra/knowledge-cards/cron/) 卡。本篇的輸出取自 Debian 的 cron 3.0pl1；RHEL 系用的 cronie 是另一個分支，它交給工作的 `PATH` 用〈cron 交給工作的環境：PATH、SHELL 與百分號〉寫的方法在自己的主機上讀一次。

## cron 寄信的條件與收件者：工作的輸出、exit status 與 MAILTO

cron 在每個工作結束時，把工作寫到標準輸出與標準錯誤（stdout、stderr）的內容收集起來，有內容就交給主機的 MTA 寄出（cron(8)：「any output is mailed to the owner of the crontab」）。cron 依工作有沒有輸出決定寄不寄信；exit status（0 代表成功，其他值代表失敗）不在條件裡。這次在主機裝好 exim4（〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉）之後，在 `demo` 這個使用者的 crontab 放了三行，讓 cron 執行一次：

```text
* * * * * echo E2-out-exit0
* * * * * false
* * * * * sh -c 'echo E2-out-exit3; exit 3'
```

| crontab 的那一行                    | exit status | 輸出 | 結果                                                                |
| ----------------------------------- | ----------- | ---- | ------------------------------------------------------------------- |
| `echo E2-out-exit0`                 | 0           | 一行 | 寄出一封，內文是 `E2-out-exit0`                                     |
| `false`                             | 1           | 無   | 沒有信                                                              |
| `sh -c 'echo E2-out-exit3; exit 3'` | 3           | 一行 | 寄出一封，內文只有 `E2-out-exit3`，信的內文與標頭都沒有 exit status |

照這個條件，失敗而沒有任何輸出的工作不寄信，成功而印了一行 `OK` 的工作每次都寄信。成功與失敗都寄信時，收件的人要打開每一封讀內文才分得出成敗，失敗的那一封夾在每天的成功信之間。讓寄信改依 exit status 判斷的寫法在〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉。

每封信的主旨是 `Cron <使用者@主機> <crontab 那一行的指令>`，標頭的 `X-Cron-Env` 列出 cron 交給這個工作的環境變數，這次是 `SHELL=/bin/sh`、`HOME=/home/demo`、`PATH=/usr/bin:/bin` 與 `LOGNAME=demo`；工作在 cron 底下找不到指令時，讀這幾行就知道它拿到的 `PATH`。

`MAILTO` 是寫在 crontab 裡的環境變數，控制信寄給誰（crontab(5)）：

- **不設**：寄給 crontab 的擁有者，信投遞到這台主機上那個使用者的本機信箱（Debian 是 `/var/mail/<使用者>`）。crontab(5) 沒有說明這個預設值服務的情境；從機制推論，它的效果是登入這台主機的人讀得到自己的工作印出的內容，對應的是使用者會登入同一台主機讀信的環境。
- **`MAILTO=""`**：不寄信。
- **使用者名稱或信箱地址**：寄給它。

收通知的人不登入這台主機時，`MAILTO` 要設成他收得到的信箱，主機也要能把信送出去（〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉）。crontab 裡的環境變數設定只作用在寫在它後面的那幾行：這次在同一份 crontab 依序寫了 `MAILTO=""`、`MAILTO=someone@example.com`、`MAILTO=demo`，各自下面那一行的信分別是沒有寄、寄往外部地址、寄到 `demo`。所以要套用到整份 crontab 的設定寫在最上面。

## 主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機

cron 把信交給主機上的 MTA（mail transfer agent：收下郵件、投遞到本機信箱或轉送到別台主機的程式），由 MTA 投遞。Debian 的 cron 套件把 MTA 列在 `Recommends: default-mta | mail-transport-agent`（`apt-cache show cron`），apt 預設會一起安裝 Recommends，所以照一般方式裝 cron 會帶進 exim4；以 `--no-install-recommends` 安裝、或映像本身沒有 MTA 時，主機上沒有 MTA。這次先以 `apt-get install --no-install-recommends cron` 安裝，主機上沒有任何 MTA 套件，也沒有 `/usr/sbin/sendmail`。這時工作有輸出的話，cron 在 journal 記下一行，把輸出丟掉：

```text
CRON[2440]: (CRON) info (No MTA installed, discarding output)
```

沒有輸出的 `false` 連這一行都沒有。這一行與每個工作的 `(demo) CMD (…)` 紀錄要用 `journalctl -t CRON` 讀：cron 替每個工作分出的子程序名稱改成大寫的 `CRON`（cron(8)），這次 `journalctl -u cron` 只列出 cron 本身啟動與 PAM 開關 session 的那幾行。

裝了 exim4 之後，Debian 預設的設定類型是 `local delivery only; not on a network`（`/etc/exim4/update-exim4.conf.conf` 的 `dc_eximconfig_configtype='local'`），選項名稱本身就是它服務的情境：不接網路的主機只在本機投遞。這個設定下，寄給本機使用者的信投遞到 `/var/mail/<使用者>`；`MAILTO` 寫外部地址時，exim4 不轉送，`/var/log/exim4/mainlog` 記下：

```text
** someone@example.com R=nonlocal: Mailing to remote domains not supported
```

退信（主旨 `Mail delivery failed: returning message to sender`）投遞到 crontab 擁有者的本機信箱，外部的信箱什麼都沒收到。mainlog 每一行時間之後的符號標出那封信的處理結果：`<=` 是收下、`=>` 是投遞出去、`**` 是投遞失敗並退信（Exim 規格書的〈Log files〉一章）。把信送出主機，要把 exim4 改成經由轉送用的外部郵件伺服器（smarthost）寄出，或換成 msmtp 這類只負責轉送的程式；msmtp 與信以外的推播管道列在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第二層：推去哪裡（關鍵是能離開這台機器）〉，這兩種設定這次都沒有實跑。設好之後，讓 cron 執行一行有輸出的指令（例如 `* * * * * echo cron-mail-test`），外部信箱收到這封、mainlog 出現 `=>` 與那個外部地址，才代表信送得出主機；驗完把那一行從 crontab 拿掉。

## cron 交給工作的環境：PATH、SHELL 與百分號

cron 用 `/bin/sh` 執行 crontab 每一行的指令部分，交給它的環境只有幾個變數：`SHELL` 是 `/bin/sh`，`HOME` 與 `LOGNAME` 取自 `/etc/passwd` 裡 crontab 擁有者的那一行（crontab(5)）。`PATH` 的值 crontab(5) 與 cron(8) 都沒有寫，這次從信的 `X-Cron-Env` 與一行 `* * * * * env | sort` 隨信寄出的輸出讀到是 `/usr/bin:/bin`。同一個使用者用其他方式執行時，`PATH` 都比這長：

| 執行方式                                  | 這次讀到的 `PATH`                                                                            | 這個值的來源                    |
| ----------------------------------------- | -------------------------------------------------------------------------------------------- | ------------------------------- |
| cron                                      | `/usr/bin:/bin`                                                                              | cron 自己設定，文件沒有寫       |
| `sudo -u demo bash -c 'echo $PATH'`       | `/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`                               | `/etc/sudoers` 的 `secure_path` |
| `su - demo -c 'echo $PATH'`（登入 shell） | 含 `/usr/local/bin:/usr/bin:/bin:/usr/local/games:/usr/games`（OrbStack 另外加了自己的路徑） | `/etc/profile`                  |

裝在 `/usr/local/bin` 的程式（自己下載的 release 執行檔、手動安裝的腳本）因此手動執行時找得到，放進 cron 就找不到。這次放了一支 `/usr/local/bin/hello-local`，crontab 寫 `* * * * * hello-local`，cron 寄出的信是：

```text
/bin/sh: 1: hello-local: not found
```

手動以 sudo 或登入 shell 驗證時，`PATH` 已經含 `/usr/local/bin`，看不到這個差別。要在手動執行時重現 cron 的環境，用 `env -i` 清掉全部環境變數，只放 cron 給的那幾個：

```bash
# 以 root 執行；demo 與 /home/demo 換成 crontab 的擁有者與他的家目錄，
# 最後引號裡的 hello-local 換成 crontab 那一行的指令部分
sudo -u demo env -i HOME=/home/demo LOGNAME=demo PATH=/usr/bin:/bin SHELL=/bin/sh /bin/sh -c 'hello-local'
```

這一條印出同一個 `not found`，exit status 是 127（sh 找不到指令時的值）。換一台主機或另一種 cron 時，`PATH` 的值用 `* * * * * env | sort` 讓 cron 印出來、隨信寄來，或讀任何一封 cron 寄出的信的 `X-Cron-Env`；讀完把那一行從 crontab 拿掉。

`PATH` 控制 shell 依哪些目錄、照什麼順序找指令名稱。cron 的預設值 `/usr/bin:/bin` 服務的情境，crontab(5)、cron(8) 與 `/usr/share/doc/cron/README.Debian` 都沒有說明；從機制推論，它涵蓋套件裝在 `/usr/bin` 與 `/bin` 的一般指令，不含 `/usr/sbin` 的管理指令與 `/usr/local/bin`，對應的是只呼叫這兩個目錄裡的指令的工作。工作要用到 `/usr/local/bin` 的程式時，有兩種改法：

- **在 crontab 最上面設定 `PATH`**：這次加上 `PATH=/usr/local/bin:/usr/bin:/bin` 之後，同一行 `hello-local` 印出 `hello-local ran`。腳本裡呼叫的程式也繼承這個 `PATH`。
- **crontab 那一行與腳本裡都寫絕對路徑**：不依賴 `PATH`。腳本裡呼叫的程式同樣繼承 cron 的 `PATH`，所以只把 crontab 那一行改成絕對路徑時，腳本裡用到的 `/usr/local/bin` 程式仍然找不到，`not found` 出現在腳本的輸出裡。

crontab 指令部分裡的 `%` 有另一個意思：沒有用反斜線跳脫的 `%` 換成換行，第一個 `%` 之後的內容當成指令的標準輸入（crontab(5)）。這次 `* * * * * echo a%b` 在 journal 記成 `CMD (echo a)`，信的內文是 `a`；寫成 `echo c\%d` 時記成 `CMD (echo c%d)`，內文是 `c%d`。`date +%F` 這類格式字串寫在 crontab 那一行時要寫成 `\%`；寫在腳本檔裡時 cron 不處理腳本的內容，照原樣寫。

## 只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`

用這個寫法，寄信的條件從「有沒有輸出」換成 exit status：括號裡整串指令的輸出全部寫進 log，cron 收不到輸出就不寄信；括號裡的指令串以非 0 結束時，`||` 之後的 `echo` 印出一行，cron 收到這一行而寄信。這次的 crontab：

```text
HB=http://nas:8080/ping/job
* * * * * ( /usr/local/bin/demo-job.sh && curl -fsS -m 10 "$HB" ) >>/var/log/demo/job.log 2>&1 || echo "demo-job FAIL: see /var/log/demo/job.log"
```

`demo-job.sh` 代表任何一支排程腳本：旗標檔 `/tmp/demo-job-fail` 存在時印一行 `FAIL` 並以 1 結束，否則印一行 `OK`。

```bash
#!/usr/bin/env bash
# demo-job.sh：旗標檔存在時印 FAIL 並以 1 結束，否則印 OK
set -euo pipefail
if [ -e /tmp/demo-job-fail ]; then echo "demo-job FAIL: flag file present"; exit 1; fi
echo "demo-job OK: $(date -u +%FT%TZ)"
```

那一行 crontab 的各部分：

- **括號**：括號裡的指令在一個子 shell 裡執行，後面的轉向套用到括號裡的每一個指令，所以 `curl` 的錯誤訊息也寫進 log。
- **`>>/var/log/demo/job.log 2>&1`**：`>>` 把標準輸出附加到 log 的結尾，每一次執行的紀錄都留著；`2>&1` 把標準錯誤導到同一個檔。log 因此一直變長，長期執行要另外輪替。
- **`&&`**：腳本以 0 結束才執行 `curl`，心跳只在成功時送出（〈排程本身停掉時的心跳：curl 的 -f、-m 10 與 -sS〉）。
- **`|| echo …`**：括號裡的指令串以非 0 結束時執行，印出的那一行是 cron 收到的唯一輸出，信的內文就是它；這一行寫出 log 的路徑，收信的人知道去哪裡讀原因。
- **`HB=…`**：crontab 裡的環境變數設定，`$HB` 在 sh 執行那一行時展開。

用在自己的工作上時，要換的是腳本的路徑、log 的路徑（`>>` 與 `echo` 兩處寫同一個）、`HB` 的網址（心跳服務給這個工作的 ping 網址），以及〈cron 寄信的條件與收件者：工作的輸出、exit status 與 MAILTO〉的 `MAILTO`。這次三種情形的結果：

| 情形                   | log 新增的行                                                                                                 | 信                                                      | NAS 收到的心跳          |
| ---------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------- | ----------------------- |
| 腳本成功               | `demo-job OK: 2026-12-08T16:14:01Z`，以及 `ok`（`curl` 印出的回應內容）                                      | 沒有                                                    | `GET /ping/job`，回 200 |
| 腳本失敗（放了旗標檔） | `demo-job FAIL: flag file present`                                                                           | 一封，內文是 `demo-job FAIL: see /var/log/demo/job.log` | 沒有                    |
| 腳本成功、心跳端點停掉 | `demo-job OK: …`，以及 `curl: (7) Failed to connect to nas port 8080 after 0 ms: Couldn't connect to server` | 一封，內文同上                                          | 沒有                    |

心跳端點停掉時的信跟腳本失敗時的一模一樣，從 log 分得出來：最後一行是 `curl` 的錯誤、前一行是腳本的 `OK` 時，腳本本身成功，要查的是這台主機到心跳服務的網路或網址。

這個寫法依賴腳本用 exit status 回報失敗。腳本印出錯誤訊息而以 0 結束時，對這一行來說就是成功：不寄信，照樣送出心跳。`demo-job.sh` 開頭的 `set -euo pipefail` 讓腳本裡沒有被處理的失敗指令結束整支腳本、以非 0 結束。

log 目錄不存在時，括號裡的腳本不會執行。這次另外放了一行把 log 寫進不存在的 `/var/log/missing`：

```text
* * * * * ( /usr/local/bin/demo-job.sh ) >>/var/log/missing/job.log 2>&1 || echo "demo-job2 FAIL: see /var/log/missing/job.log"
```

sh 在執行括號之前要先開好 log，開不了就不執行括號裡的指令，整串以非 0 結束，信裡是兩行：

```text
/bin/sh: 1: cannot create /var/log/missing/job.log: Directory nonexistent
demo-job2 FAIL: see /var/log/missing/job.log
```

第二行裡的 log 路徑不存在，原因在第一行。所以 log 的目錄在裝 crontab 之前以 root 建好，擁有者設成 crontab 的擁有者：

```bash
# 以 root 執行；demo 換成 crontab 的擁有者
install -d -o demo -g demo -m 750 /var/log/demo
```

`750` 讓擁有者寫入、同群組的使用者讀取，其他使用者讀不到 log：log 裡是腳本印出的全部內容，可能含路徑、主機名稱與錯誤訊息。

## 排程本身停掉時的心跳：curl 的 -f、-m 10 與 -sS

cron 本身停掉、crontab 被清掉、主機關機時，工作不執行：沒有輸出，沒有 `|| echo` 印的那一行，log 也不再增加。這次以 `systemctl stop cron` 讓 cron 停了 80 秒，這段期間 `journalctl -t CRON` 沒有新的 `CMD` 紀錄，log 的行數不變，信箱是空的，NAS 也沒有收到心跳。這一類情形發生時主機上沒有任何紀錄，只有主機以外的一方發現得了：心跳服務替每個工作設一個週期，工作每次成功時送一個 HTTP 請求當訊號，心跳服務在週期加寬限（grace period）之內沒收到就通知。這種做法是 [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/)；心跳服務要放在這台主機以外，主機整台停掉時它才不會一起停。

心跳服務的通知在週期加寬限之後才發出，比 cron 寄出 `FAIL` 的信晚，所以兩者並用：信在腳本失敗的當下寄出、帶著 log 的位置，心跳服務通知的是工作沒有成功執行這件事本身。

送心跳的 `curl` 帶的三組旗標，各自決定 `curl` 在一種失敗下的 exit status 或輸出（curl(1)）：

- **`-f`（`--fail`）**：`curl` 預設在伺服器回 404、500 這類錯誤時仍以 0 結束，並印出伺服器回的錯誤頁。curl(1) 的 `--fail` 說明寫到，伺服器這時回的 HTML 文件多半也寫了失敗的原因；從這段說明推論，預設印出錯誤頁服務的是要讀到原因的人。帶 `-f` 時，`curl` 不印錯誤頁、以 22 結束。這次把心跳網址打錯成 `/ping/wrong`：不帶 `-f` 時印出 404 的 HTML、exit 0，`||` 之後的 `echo` 不執行、不寄信，心跳服務也收不到正確網址的訊號；帶 `-f` 時印 `curl: (22) The requested URL returned error: 404`、exit 22，cron 寄出 `FAIL` 的信。
- **`-m 10`（`--max-time`）**：整個請求最多花 10 秒。curl(1) 寫這個選項用來避免批次工作因為網路慢或斷線而卡上幾個小時，沒有寫不帶它時的預設值與那個預設服務的情境；從機制推論，不限時間時任何長度的傳輸都能完成，對應的是傳輸時間無法預估的下載。這次在 NAS 上用 `nc -lk 8081` 開一個接受連線、不回應的埠：帶 `-m 10` 時 `curl` 印 `curl: (28) Operation timed out after 10006 milliseconds with 0 bytes received`、以 28 結束；不帶 `-m` 時，外層 `timeout 30` 到時 `curl` 還在等。心跳服務接受了連線而沒有回應時，不帶 `-m` 的那一行 crontab 執行的工作就一直不結束，也不會寄出 `FAIL`。
- **`-sS`（`--silent --show-error`）**：`curl` 預設在操作期間印出進度表（傳輸量、速度與剩餘時間），只在回應內容要寫到終端機時關掉它（curl(1) 的〈PROGRESS METER〉）；從這段說明推論，預設服務的是在終端機前看著傳輸、把內容存成檔案的人。這次不帶 `-s`、把標準輸出轉向時，標準錯誤印出 `% Total % Received …` 那幾行，在 crontab 的寫法裡它們每次都寫進 log。`-s` 同時關掉進度表與錯誤訊息：只帶 `-s` 連到沒開的埠時什麼都不印、以 7 結束，log 裡沒有原因；加上 `-S` 之後印出 `curl: (7) Failed to connect to nas port 9 after 0 ms: Couldn't connect to server`。

## 各種失敗由誰發現：信、心跳與 log

照〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉寫好的那一行 crontab，在下列情形下，主機上留下的紀錄各不相同；右欄是最先讓人知道這種情形的一方，以及它發現得到的前提。

| 情形                                          | 這一行的結果                                                            | 發現的一方                                                                                                                                                   |
| --------------------------------------------- | ----------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 腳本以非 0 結束                               | log 有腳本的錯誤訊息；印出一行 `FAIL`；沒有送心跳                       | cron 寄出的信，在失敗的當下；信寄不出主機時，由心跳服務在週期加寬限之後通知                                                                                  |
| 腳本成功，心跳服務連不上或回錯誤              | log 最後一行是 `curl` 的錯誤、前一行是腳本的 `OK`；印出一行 `FAIL`      | cron 寄出的信；心跳服務也因為沒收到訊號而通知                                                                                                                |
| log 目錄不存在或寫不進去                      | 腳本沒有執行；信裡是 sh 的 `cannot create` 與 `FAIL`                    | cron 寄出的信；心跳服務也因為沒收到訊號而通知                                                                                                                |
| cron 停掉、crontab 被清掉、主機關機           | 沒有任何紀錄：沒有 `CMD`、沒有 log、沒有信                              | 只有心跳服務                                                                                                                                                 |
| 主機寄不出信（沒有 MTA，或 exim4 只投遞本機） | 沒有 MTA 時輸出被丟掉、journal 留一行；只投遞本機時信或退信留在本機信箱 | 腳本失敗時由心跳服務通知（失敗時沒送心跳）；腳本一直成功時沒有任何一方發現寄信壞了，要照〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉的方法驗一次 |
| 腳本印了錯誤訊息卻以 0 結束                   | 當成成功：不寄信、送出心跳                                              | 沒有任何一方；腳本要以 exit status 回報失敗                                                                                                                  |

從這張表讀得出信與心跳各自涵蓋的範圍：心跳涵蓋工作沒有成功或沒有執行的每一種情形，前提是心跳服務在主機以外、週期與寬限設得比排程的間隔長；信在腳本失敗的當下寄出，並帶著 log 的位置，前提是主機送得出信。兩者都不涵蓋最後一列：腳本以 0 結束時，信與心跳都把它當成成功。

## 延伸閱讀：systemd timer 的告警、心跳服務的設法與用到這個寫法的排程腳本

- 排程改用 systemd timer 時，非 0 的結束由 `OnFailure=` 轉成通知，不經過信，輸出進 journal：寫法在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第一層：systemd 原生 `OnFailure` 鉤子（不裝額外服務）〉，用 systemd timer 送心跳的寫法在同一篇的〈第三層：整台機器死掉怎麼辦（監控自己的盲點）〉。
- 心跳服務的挑選條件、ping 網址、週期與寬限，以及腳本失敗時主動通知心跳服務的 `/fail`：[第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/)。
- 把這個寫法用在 SQLite 的每日備份與每週還原檢查，包括裝在 `/usr/local/bin` 的 Litestream 在 cron 底下找不到、備份與兩種還原檢查各給一個心跳網址：[SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/)。
- 把這個寫法用在 PostgreSQL 的 base backup 與每週的還原演練、升級預演，以及在主機本機以 `last-ok` 的修改時間檢查排程有沒有停：[PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/)。
