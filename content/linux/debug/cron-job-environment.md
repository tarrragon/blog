---
title: "cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號"
date: 2026-12-10
draft: true
weight: 8
description: "用 cron 排程跑腳本，手動執行正常、放進 cron 才出現 command not found、找不到相對路徑的檔案、bash 的語法沒有照預期執行、會問問題的程式失敗，或 date 的格式被截斷，要找出 cron 交給工作的環境跟手動執行差在哪裡時回來讀"
tags: ["linux", "cron", "shell", "debugging"]
---

**事件說明**：2026-12-09 與 2026-12-10 在 macOS 的 OrbStack 上，以 Debian 12（bookworm，arm64）虛擬機實測 cron 交給工作的環境，兩次都是 Debian 套件 cron 3.0pl1-162，crontab 的擁有者是使用者 `demo`。12-09 那一台另外裝了 exim4，從 cron 寄出的信讀環境變數，並比對同一個使用者以 sudo（1.9.13p3）與登入 shell 執行時的 `PATH`；12-10 那一台讓每個工作把輸出寫進家目錄的檔案，量工作目錄、終端機，以及在腳本開頭設 `PATH` 與只在 crontab 那一行寫絕對路徑的結果。

這篇整理同一支腳本手動執行正常、放進 cron 之後結果不同的原因：cron 交給工作的環境由哪幾種來源組成，每一項跟登入 shell 與 sudo 的差別，以及讀出與重現這個環境的方法。內容依序是：

- cron 交給工作的環境變數：cron 自己設定 `SHELL`、`HOME`、`LOGNAME` 與 `PATH`，Debian 的 cron 另外經由 PAM 讀進 `/etc/environment` 這類檔案的變數，crontab 裡也可以設定變數；`/etc/environment` 裡的 `PATH` 進不了工作的環境。
- 工作目錄、`/bin/sh` 與終端機：cron 執行工作之前切到家目錄、用 `/bin/sh`（Debian 上是 dash）執行 crontab 那一行、工作沒有終端機，各自讓哪一種手動執行時正常的寫法在 cron 底下失敗。
- cron 給的 `PATH`：只有 `/usr/bin:/bin`，比同一個使用者以 sudo 或登入 shell 執行時短，裝在 `/usr/local/bin` 的程式因此在 cron 底下 `not found`。
- 讀出與重現 cron 給的環境：在 crontab 放一行把 `env` 的輸出寫進檔案、讀 cron 寄出的信的 `X-Cron-Env`，以及在手動執行時用 `env -i` 重現。
- 工作要用 `/usr/local/bin` 的程式時的 `PATH` 改法：在 crontab 最上面設 `PATH`、在腳本開頭設 `PATH`、寫絕對路徑，各自管到哪些呼叫，以及依什麼條件選。
- crontab 指令行裡的 `%`：cron 把它換成換行，`date +%F` 這類格式字串因此被截斷；手動執行重現不出這個截斷。

cron 寄信的條件、主機寄不出信時信的去向、只在失敗時寄一行的 crontab 寫法與排程停掉時的心跳，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)（下文稱 cron 失敗通知那一篇）；crontab 的時間欄位與盤點主機上的排程在 [cron](/devops/infra/knowledge-cards/cron/) 卡。本篇的輸出與 `/etc/pam.d/cron`、`/etc/sudoers`、`/etc/profile` 這些路徑取自 Debian 12 的 cron 3.0pl1；RHEL 系用的 cronie 是另一個分支，這次沒有在 cronie 的主機上對照，cronie 交給工作的 `PATH` 以〈讀出與重現 cron 給的環境：env 寫進檔案、信的 X-Cron-Env 與 env -i〉的方法讀出來。

## cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的

cron 用 `/bin/sh` 執行 crontab 每一行的指令部分，交給它的環境變數來自 cron 自己的設定、經由 PAM 讀進的檔案與 crontab 裡的變數設定：

- **cron 自己設定的**：`SHELL` 是 `/bin/sh`，`HOME` 與 `LOGNAME` 取自 `/etc/passwd` 裡 crontab 擁有者的那一行（crontab(5)），`PATH` 是 `/usr/bin:/bin`（crontab(5) 與 cron(8) 都沒有寫這個值，這次從 cron 給的環境讀出來）。
- **經由 PAM 讀進的**：Debian 的 cron 經由 PAM（Linux 處理登入與 session 開關的模組框架）讀進 `/etc/environment` 與 `/etc/default/locale` 設定的變數（`/etc/pam.d/cron`），這次讀到的 `LANG=en_US.UTF-8` 就是這一種。`SHELL`、`HOME`、`PATH`、`LOGNAME` 這四個變數，crontab 有設定時用 crontab 的值，沒有設定時用 cron 自己的值，PAM 讀進的同名值一律被蓋掉，所以 `/etc/environment` 裡寫了 `PATH` 時，工作拿到的仍是 `/usr/bin:/bin`；其他同名的變數以 crontab 為準（Debian cron 原始碼 `entry.c` 的 `load_entry` 與 `do_command.c` 的 `build_env`）。
- **crontab 裡設定的**：crontab 裡寫成 `名稱=值` 的一行設定一個變數，作用在寫在它後面的每一行，直到同一個變數再設定一次為止（[cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)，也就是開場稱的 cron 失敗通知那一篇，在〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉以三個 `MAILTO` 實測）。`HOME` 與 `SHELL` 可以這樣改，`LOGNAME` 不能改（crontab(5)）；`PATH` 也可以這樣改，實測在〈工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑〉。

在 12-10 那一台的 crontab 放一行 `* * * * * env | sort > cron-env.txt`，cron 執行這一行時，`env` 把它拿到的環境變數寫進那個檔：

```text
HOME=/home/demo
LANG=en_US.UTF-8
LOGNAME=demo
PATH=/usr/bin:/bin
PWD=/home/demo
SHELL=/bin/sh
```

登入 shell 讀的 `/etc/profile` 與家目錄的 `~/.profile` 這些啟動檔設定的變數，不在這份清單裡：cron 以非登入的 `/bin/sh -c` 執行指令，sh 這時不讀啟動檔，清單裡的 `PATH` 是 cron 給的 `/usr/bin:/bin`，不是 `/etc/profile` 設定的那一串（〈cron 給的 PATH：/usr/bin:/bin 與 sudo、登入 shell 的差別〉）。所以在啟動檔裡設定的變數（`PATH` 的追加、程式要用的金鑰或密碼變數）在 cron 底下沒有值。清單裡的 `PWD` 是 sh 依目前的目錄設定的。

## 工作目錄、/bin/sh 與終端機：手動執行正常、cron 底下結果不同的寫法

cron 執行工作時，除了環境變數，工作目錄、執行 crontab 那一行的 shell 與終端機也跟手動執行不同。

- **工作目錄是家目錄**：執行之前，cron 先切到 `HOME` 這個目錄（`do_command.c`），腳本裡的相對路徑因此從家目錄算起。12-10 那一台的 crontab 寫 `/home/demo/app/job-rel.sh`，這支腳本印出目前的目錄，再讀同一個目錄裡的 `config.ini`；在 `/home/demo/app` 裡手動執行時，相對路徑從那個目錄算起，讀得到這個檔，cron 底下印出的是 `pwd=/home/demo` 與 `cat: config.ini: No such file or directory`。腳本要讀自己旁邊的檔案時，路徑寫成絕對路徑，或在腳本開頭用 `cd "$(dirname "$0")"` 切到腳本所在的目錄：絕對路徑在腳本搬到別的目錄時要跟著改，切目錄的寫法讓相對路徑不論從哪裡執行都從腳本所在的目錄算起（從機制推論，這次沒有在 cron 底下跑切目錄的寫法）。
- **`/bin/sh` 是 dash**：crontab 那一行裡只有 bash 才有的語法，在 cron 底下沒有照預期執行：`[[ ]]`、`source` 印出 `not found`；dash 把 `&>>log` 拆成背景執行加一個空的轉向（redirection：把指令的輸出接到檔案），不報錯，輸出不進 log，接在後面的 `|| echo` 也不再執行，所以 crontab 那一行寫 `>>log 2>&1`。腳本檔第一行指定了 bash 時，腳本的內容由 bash 執行，不受影響；crontab 裡設了 `SHELL` 時，cron 改用那個 shell 執行那一行（crontab(5)）。`[[ ]]` 與 `&>>` 的行為以 dash 直接執行確認，不是在 cron 底下。
- **沒有終端機**：cron 底下的工作沒有終端機。12-10 那一台的 crontab 放了一行 `tty`，它印出 `not a tty`，結束狀態（exit status：指令結束時交給呼叫它的程式的數字，0 代表成功；其他中文資料常寫作退出碼）是 1。會停下來問問題的程式（ssh 第一次連線時確認主機金鑰、gpg 問密碼）因此在 cron 底下失敗，手動執行時因為接著終端機而看不到這個差別（從機制推論，這次沒有在 cron 底下跑這兩個程式）。

## cron 給的 PATH：/usr/bin:/bin 與 sudo、登入 shell 的差別

`PATH` 控制 shell 依哪些目錄、照什麼順序找指令名稱。cron 給的 `PATH` 只有 `/usr/bin:/bin`，同一個使用者用 sudo 或登入 shell 執行時，`PATH` 都比這長（12-09 那一台）：

| 執行方式                                  | 這次讀到的 `PATH`                                                                            | 這個值的來源                                  |
| ----------------------------------------- | -------------------------------------------------------------------------------------------- | --------------------------------------------- |
| cron                                      | `/usr/bin:/bin`                                                                              | cron 自己設定，crontab(5) 與 cron(8) 都沒有寫 |
| `sudo -u demo bash -c 'echo $PATH'`       | `/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`                               | `/etc/sudoers` 的 `secure_path`               |
| `su - demo -c 'echo $PATH'`（登入 shell） | 含 `/usr/local/bin:/usr/bin:/bin:/usr/local/games:/usr/games`（OrbStack 另外加了自己的路徑） | `/etc/profile`                                |

裝在 `/usr/local/bin` 的程式（自己下載的 release 執行檔、手動安裝的腳本）因此手動執行時找得到，放進 cron 就找不到。在 12-09 那一台放一支 `/usr/local/bin/hello-local`，crontab 裡寫 `* * * * * hello-local`，cron 寄出的信是：

```text
/bin/sh: 1: hello-local: not found
```

手動以 sudo 或登入 shell 驗證時，`PATH` 已經含 `/usr/local/bin`，看不到這個差別。

`/usr/bin:/bin` 是使用者 crontab 的工作拿到的值。放在 `/etc/cron.daily` 這類目錄的腳本由 `/etc/crontab` 裡的那幾行以 run-parts 執行，Debian 的 `/etc/crontab` 最上面設了含 `/usr/local/bin` 的 `PATH`，這些腳本拿到的是那一串（Debian 的 `/etc/crontab`；這次沒有實跑）。`/etc/cron.d` 的檔案與這類目錄跟使用者 crontab 的其他差別，寫在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)（cron 失敗通知那一篇）的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉末段。

cron 的預設值 `/usr/bin:/bin` 涵蓋套件裝在 `/usr/bin` 與 `/bin` 的一般指令，不含 `/usr/sbin` 的管理指令與 `/usr/local/bin`；這個預設值服務的情境，crontab(5)、cron(8) 與 `/usr/share/doc/cron/README.Debian` 都沒有說明。工作要用到這兩個目錄以外的程式時的改法，在〈工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑〉。

## 讀出與重現 cron 給的環境：env 寫進檔案、信的 X-Cron-Env 與 env -i

cron 給的環境要讓 cron 實際執行一次才讀得到，讀的方法是讓工作把 `env` 的輸出寫進檔案，或讀 cron 寄出的信的標頭。

- **`env` 寫進檔案**：在 crontab 加一行 `* * * * * env | sort > cron-env.txt`，下一分鐘 cron 執行這一行時，`env` 把它拿到的環境變數寫進那個檔，讀檔就知道 `PATH`（12-10 那一台的內容在〈cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的〉）。cron 執行前切到家目錄，檔案寫在 crontab 擁有者的家目錄，不會撞到 `/tmp` 裡別的使用者留下的同名檔。這個寫法不經過信，所以主機沒有負責投遞郵件的程式（MTA）時也讀得到。讀完把那一行從 crontab 拿掉。
- **信的 `X-Cron-Env`**：主機寄得出信（至少投遞到本機信箱）時，cron 寄出的每一封信的標頭 `X-Cron-Env` 列出 crontab 裡設的變數與 cron 補上的預設值，經由 PAM 讀進的 `LANG` 這類變數不在其中；裝了 exim4 的 12-09 那一台讀到的是 `SHELL=/bin/sh`、`HOME=/home/demo`、`PATH=/usr/bin:/bin` 與 `LOGNAME=demo`。cron 什麼時候寄信、信寄到哪裡，在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)（cron 失敗通知那一篇）的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉。

要在手動執行時重現 cron 的環境，用 `env -i` 清掉全部環境變數，只放 cron 給的那幾個（crontab 裡另外設了變數時一起放進去），並且跟 cron 一樣先切到家目錄：

```bash
# 以 root 執行；demo 與 /home/demo 換成 crontab 的擁有者與他的家目錄，
# 最後引號裡 && 之後的 hello-local 換成 crontab 那一行的指令部分；
# crontab 設了 SHELL 時，SHELL= 與最後的 /bin/sh 都換成那個 shell
sudo -u demo env -i HOME=/home/demo LOGNAME=demo PATH=/usr/bin:/bin SHELL=/bin/sh /bin/sh -c 'cd "$HOME" && hello-local' </dev/null
```

尾端的 `</dev/null` 讓這條指令跟 cron 底下一樣從標準輸入讀不到任何內容。程式直接開 `/dev/tty` 問問題的情形，這條指令重現不出來：它仍然在執行它的終端機底下，程式照樣問得到，cron 底下則沒有終端機可開（從機制推論）。12-09 那一台上，這條指令印出跟 cron 寄來的信同一個 `not found`，結束狀態是 127（sh 找不到指令時的值）。經由 PAM 讀進的變數不在這條指令裡，工作依賴 `LANG` 這類變數時，照 `cron-env.txt` 讀到的值一起放進去。

## 工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑

工作要用到 cron 給的 `PATH` 以外的程式時，可以在 crontab 最上面設定 `PATH`、在腳本開頭設定 `PATH`，或寫絕對路徑，差別在設定一次能管到哪些呼叫：

- **在 crontab 最上面設定 `PATH`**：12-09 那一台的 crontab 加上 `PATH=/usr/local/bin:/usr/bin:/bin` 之後，同一行 `hello-local` 印出 `hello-local ran`。這個設定作用在寫在它後面的每一行，腳本裡呼叫的程式也繼承這個 `PATH`。

  ```text
  PATH=/usr/local/bin:/usr/bin:/bin
  * * * * * hello-local
  ```

- **在腳本開頭設定 `PATH`**：12-10 那一台的 `/home/demo/app/job-path.sh` 第二行是 `export PATH=/usr/local/bin:/usr/bin:/bin`、第三行呼叫 `hello-local`，crontab 那一行寫這支腳本的絕對路徑，cron 底下印出 `hello-local ran`。腳本不論由 cron、systemd timer 或手動執行，都拿到同一個 `PATH`。
- **寫絕對路徑**：不依賴 `PATH`，但 crontab 那一行與腳本裡的每一個呼叫都要寫。12-10 那一台的 crontab 那一行用絕對路徑呼叫 `/home/demo/app/job-abs.sh`，這支腳本裡照舊用指令名稱呼叫 `hello-local`，cron 底下印出 `/home/demo/app/job-abs.sh: 2: hello-local: not found`：腳本裡呼叫的程式繼承的是 cron 的 `PATH`，`not found` 出現在腳本的輸出裡，訊息開頭是腳本的路徑與行號，不是 crontab 那一行的 `/bin/sh: 1:`。

同一個設定要管到哪些呼叫，是三種改法之間的差別。同一份 crontab 的每一行都用同一批 `/usr/local/bin` 的程式時，設在 crontab 最上面的 `PATH` 一處管全部的行；同一支腳本會被不同的排程方式呼叫時，設在腳本開頭一處就管到所有呼叫方式；同一個指令名稱在 `PATH` 的幾個目錄裡各有一支、而工作要用其中特定的一支時，絕對路徑直接指定那一支，不受 `PATH` 的順序影響。同一支腳本要搬到程式裝在不同位置的主機時，寫死的絕對路徑在新主機上沒有那支程式，sh 印出 `not found`，設 `PATH` 的寫法只要改一行（這幾項從機制推論）。在 `/etc/environment` 寫 `PATH` 不在這三種裡：工作拿到的仍是 `/usr/bin:/bin`（〈cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的〉的 PAM 那一項）。

## crontab 指令行裡的百分號：換成換行與第一個 % 之後的標準輸入

crontab 指令部分裡沒有用反斜線跳脫的 `%`，cron 換成換行，第一個 `%` 之後的內容當成指令的標準輸入（crontab(5)）；shell 裡的 `%` 沒有這個作用。12-09 那一台的 `* * * * * echo a%b` 在 journal（[journald（systemd-journald）](/linux/dotfile/knowledge-cards/journald/) 收集的系統紀錄）記成 `CMD (echo a)`，信的內文是 `a`；寫成 `echo c\%d` 時記成 `CMD (echo c%d)`，內文是 `c%d`。`date +%F` 這類格式字串寫在 crontab 那一行時要寫成 `\%`；寫在腳本檔裡時 cron 不處理腳本的內容，照原樣寫。

這個換行由 cron 在讀 crontab 的指令行時做，互動 shell 與 `sh -c` 都不處理 `%`，所以手動執行與上面的 `env -i` 都重現不出這個截斷，要讓 cron 實際執行一次，用 `journalctl -t CRON` 讀 journal 的 `CMD` 紀錄（`-t` 依 syslog 識別字篩選，cron 替每個工作分出的子程序記在 `CRON` 這個識別字底下）：`CMD` 後面括號裡是 cron 實際交給 sh 的指令，停在第一個 `%` 之前。

## 延伸閱讀：cron 寄信與心跳、crontab 的時間欄位與套用到備份腳本的例子

- cron 什麼時候把工作的輸出寄出、寄給誰、主機寄不出信時信的去向，以及只在失敗時寄一行、成功才送心跳的 crontab 寫法：[cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。
- crontab 的時間欄位（分、時、日、月、星期）與 `*/5` 的寫法，以及接手主機時盤點上面有哪些排程：[cron](/devops/infra/knowledge-cards/cron/) 卡。
- 裝在 `/usr/local/bin` 的 Litestream 在 cron 底下 `command not found`、在 crontab 最上面加 `PATH` 之後印出 `OK` 的實例，以及同一份 crontab 用 `. /etc/ledger-backup.env &&` 把腳本要用的變數讀進環境的寫法：[SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/) 的〈cron 的 PATH、失敗的信與心跳〉。
