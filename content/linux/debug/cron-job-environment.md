---
title: "cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號"
date: 2026-12-10
weight: 8
description: "用 cron 排程跑腳本，手動執行正常、放進 cron 才出現 command not found、執行到另一個版本的程式、找不到相對路徑的檔案、腳本要用的變數沒有值、bash 的語法沒有照預期執行、會問問題的程式失敗、date 的格式被截斷，或放進 /etc/cron.d、/etc/cron.daily 的工作一次都沒有執行，要找出 cron 交給工作的環境跟手動執行差在哪裡，或系統層的排程檔為什麼被略過時回來讀"
tags: ["linux", "cron", "shell", "debugging"]
---

**事件說明**：2026-12-09 與 2026-12-10 在 macOS 的 OrbStack 上，各新建一台 Debian 12（bookworm，arm64）虛擬機實測 cron 交給工作的環境，下文兩台都稱實測機。兩台的 cron 都是 Debian 套件 cron 3.0pl1-162，crontab 的擁有者都是使用者 `demo`，`/usr/local/bin` 裡都放了一支只印出一行 `hello-local ran` 的 `hello-local`；兩台的差別只在讀結果的方式。12-09 那一台上另外裝了 exim4，從 cron 寄出的信讀工作的輸出與環境變數，並比對同一個使用者以 sudo（1.9.13p3）與登入 shell 執行時的 `PATH`；12-10 那一台上讓每個工作把輸出寫進家目錄的檔案，量工作目錄、終端機，以及在腳本開頭設 `PATH` 與只在 crontab 那一行寫絕對路徑的結果。

這篇整理同一支腳本手動執行正常、放進 cron 之後結果不同的原因：cron 交給工作的環境由哪幾種來源組成，每一項跟登入 shell 與 sudo 的差別，讀出與重現這個環境的方法，以及系統層的排程檔被略過、工作一次都沒有執行的條件。內容依序是：

- cron 交給工作的環境變數：cron 自己設定 `SHELL`、`HOME`、`LOGNAME` 與 `PATH`，Debian 的 cron 另外經由 PAM 讀進 `/etc/environment` 這類檔案的變數，crontab 裡也可以設定變數；`/etc/environment` 裡的 `PATH` 與登入時讀的啟動檔設定的變數，工作都拿不到。
- 工作目錄、`/bin/sh` 與終端機：cron 執行工作之前切到家目錄、用 `/bin/sh`（Debian 上是 dash）執行 crontab 那一行、工作沒有終端機，各自讓哪一種手動執行時正常的寫法在 cron 底下失敗。
- cron 給的 `PATH`：只有 `/usr/bin:/bin`，比同一個使用者以 sudo 或登入 shell 執行時短，裝在 `/usr/local/bin` 的程式因此在 cron 底下 `not found`。
- 系統層的排程位置：`/etc/crontab`、`/etc/cron.d` 與 `/etc/cron.daily` 這類目錄各自的格式、cron 與 run-parts 各檢查檔案的哪些條件、工作拿到哪一個 `PATH`，以及裝了 anacron 的主機上改由 anacron 執行的是哪幾個目錄的腳本。
- 系統層的工作一次都沒有執行時的查法：從 journal 分出檔案被 cron 略過、cron 沒有啟動工作（帳號過期、時間還沒到、主機當時關機）與指令本身失敗，用 `run-parts --test` 看腳本是否會被略過，以及裝了 anacron 時改讀哪一種紀錄。
- 讀出與重現 cron 給的環境：在 crontab 放一行把 `env` 的輸出寫進檔案、讀 cron 寄出的信的 `X-Cron-Env`，以及在手動執行時用 `env -i` 重現。
- 工作要用 `/usr/local/bin` 的程式時的 `PATH` 改法：在 crontab 最上面設 `PATH`、在腳本開頭設 `PATH`、寫絕對路徑，各自管到哪些呼叫，以及依什麼條件選。
- crontab 指令行裡的 `%`：cron 把它換成換行，`date +%F` 這類格式字串因此被截斷；手動執行重現不出這個截斷。

cron 寄信的條件、主機寄不出信時信的去向、只在失敗時寄一行的 crontab 寫法與排程停掉時的心跳，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)（下文稱 cron 失敗通知那一篇）；crontab 的時間欄位與盤點主機上的排程在 [cron](/devops/infra/knowledge-cards/cron/) 卡。排程改用 systemd timer 時，工作拿到的環境由 unit 檔決定，本篇寫的差別大多不適用；cron 與 timer 各自適合的條件，在 [systemd timer](/linux/dotfile/knowledge-cards/systemd-timer/) 卡的〈判斷條件與後果〉。本篇的輸出與 `/etc/pam.d/cron`、`/etc/sudoers`、`/etc/profile` 這些路徑取自 Debian 12 的 cron 3.0pl1；RHEL 系用的 cronie 是另一個分支，這次沒有在 cronie 的主機上對照，在 cronie 的主機上，用〈讀出與重現 cron 給的環境：env 寫進檔案、信的 X-Cron-Env 與 env -i〉的方法讀出它交給工作的 `PATH`。

## cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的

cron 用 `/bin/sh` 執行 crontab 每一行的指令部分，交給它的環境變數來自 cron 自己的設定、經由 PAM 讀進的檔案與 crontab 裡的變數設定。cron 這支 daemon 啟動時拿到的環境（容器的 `docker run -e`、systemd unit 的 `Environment=`）與登入時讀的 [Shell Startup Files（shell 啟動檔）](/linux/dotfile/knowledge-cards/shell-startup-files/) 設定的變數，都不在其中（Debian cron 原始碼 `user.c` 替每份 crontab 從空的環境開始組；這次沒有實跑）：

- **cron 自己設定的**：`SHELL` 是 `/bin/sh`，`HOME` 與 `LOGNAME` 取自 `/etc/passwd` 裡 crontab 擁有者的那一行（crontab(5)），`PATH` 是 `/usr/bin:/bin`（crontab(5) 與 cron(8) 都沒有寫這個值，這次從 cron 給的環境讀出來）。
- **經由 PAM 讀進的**：Debian 的 cron 經由 PAM（Linux 處理登入與 session 開關的模組框架，見 [Linux-PAM（Pluggable Authentication Modules）](/linux/dotfile/knowledge-cards/linux-pam/) 卡）讀進 `/etc/environment` 與 `/etc/default/locale` 設定的變數（設定寫在 `/etc/pam.d/cron` 裡 `pam_env` 的那兩行），這次讀到的 `LANG=en_US.UTF-8` 就是這一種。`SHELL`、`HOME`、`PATH`、`LOGNAME` 這四個變數的值由 cron 決定：crontab 設定了就用 crontab 的值，沒有設定就用 cron 自己的值。PAM 讀進的值裡也有這四個變數時，cron 用它決定的值蓋掉，所以 `/etc/environment` 裡寫了 `PATH` 時，工作拿到的仍是 `/usr/bin:/bin`。這四個以外的變數，PAM 讀進了、crontab 也設定了時，cron 用 crontab 的值（Debian cron 原始碼 `entry.c` 的 `load_entry` 與 `do_command.c` 的 `build_env`；這次沒有在 `/etc/environment` 設 `PATH` 實跑）。
- **crontab 裡設定的**：crontab 裡寫成 `名稱=值` 的一行設定一個變數，作用在寫在它後面的每一行，直到同一個變數再設定一次為止。值照字面交給工作，cron 不展開裡面的 `$PATH`、`$HOME` 與 `~`，寫成 `PATH=/usr/local/bin:$PATH` 時工作拿到的就是這串字，連 `/usr/bin` 裡的指令都找不到，所以值要寫完整的路徑（Debian cron 原始碼 `env.c` 的 `load_env`；這次沒有實跑）（[cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/) 的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉以三個 `MAILTO` 實測）。用這種一行設定，`HOME` 與 `SHELL` 改得了，`LOGNAME` 改不了（crontab(5)）；`PATH` 也改得了，實測在〈工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑〉。

在實測機的 crontab（`crontab -e` 編輯）放一行 `* * * * * env | sort > cron-env.txt`，cron 執行這一行時，`env` 把它拿到的環境變數寫進那個檔：

```text
HOME=/home/demo
LANG=en_US.UTF-8
LOGNAME=demo
PATH=/usr/bin:/bin
PWD=/home/demo
SHELL=/bin/sh
```

登入 shell 讀的 `/etc/profile` 與家目錄的 `~/.profile` 這些啟動檔設定的變數，不在這份清單裡：cron 以 `/bin/sh -c` 執行指令，不帶登入的旗標，sh 這時不讀啟動檔（清單裡沒有 `/etc/profile` 設定的值；不讀的機制從 sh 的行為推論），清單裡的 `PATH` 是 cron 給的 `/usr/bin:/bin`，不是 `/etc/profile` 設定的那一串（〈cron 給的 PATH：/usr/bin:/bin 與 sudo、登入 shell 的差別〉）。所以在啟動檔裡設定的變數（`PATH` 的追加、程式要用的金鑰或密碼變數）在 cron 底下沒有值。要把這類變數交給工作，有三個位置：在 crontab 那一行用 `. <變數檔> &&` 讓 sh 先把檔裡的變數讀進環境再執行；在 crontab 裡用 `名稱=值` 設定；在腳本開頭用 `. <變數檔>` 讀進來，跟〈工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑〉設 `PATH` 的位置一樣，同一支腳本被 cron、手動或其他排程方式呼叫時都拿得到。用 `.` 讀的變數檔，每一行要寫成 `export 名稱=值`，沒有 `export` 的變數只是 sh 自己的變數，腳本拿不到（Docker 與 Laravel 這類 `.env` 檔通常沒有 `export`，可以用 `set -a; . <變數檔>; set +a` 讀）；檔名寫成含 `/` 的路徑，dash 的 `.` 遇到不含 `/` 的檔名會去 `PATH` 裡找（從 dash 的行為推論，這次沒有在 cron 底下實跑）。crontab 那一行用 `.` 的實例在 [SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/) 的〈cron 的 PATH、失敗的信與心跳〉，變數是密碼時兩種寫法各讓密碼出現在哪裡，在 [ElastiCache → 自管 Redis / Valkey：脫離 managed 的遷移路徑](/backend/02-cache-redis/vendors/aws-elasticache/migrate-to-self-managed/) 的〈Backup 重建〉。清單裡的 `PWD` 是 sh 依目前的目錄設定的。

## 工作目錄、/bin/sh 與終端機：手動執行正常、cron 底下結果不同的寫法

cron 執行工作時，除了環境變數，工作目錄、執行 crontab 那一行的 shell 與終端機也跟手動執行不同。

- **工作目錄是家目錄**：執行之前，cron 先切到 `HOME` 這個目錄（`do_command.c`），腳本裡的相對路徑因此從家目錄算起。`/etc/passwd` 寫的家目錄不存在時（例如沒有建家目錄的系統帳號），cron 切不過去也不報錯，工作留在 cron 自己的目錄 `/var/spool/cron`（從 `do_command.c` 推論，這次沒有實跑）。實測機的 crontab 那一行呼叫 `/home/demo/app/job-rel.sh`，這支腳本印出目前的目錄，再用相對路徑 `config.ini` 讀放在 `/home/demo/app` 裡的設定檔；在 `/home/demo/app` 裡手動執行時，相對路徑從那個目錄算起，讀得到這個檔，cron 底下印出的是 `pwd=/home/demo` 與 `cat: config.ini: No such file or directory`。腳本要讀自己旁邊的檔案時，路徑寫成絕對路徑，或在腳本開頭用 `cd "$(dirname "$0")" || exit 1` 切到腳本所在的目錄：絕對路徑在腳本搬到別的目錄時要跟著改；切目錄的寫法讓相對路徑不論從哪裡執行都從腳本所在的目錄算起，`|| exit 1` 讓切不過去時腳本以非 0 結束，不在家目錄往下執行；但腳本經由符號連結呼叫時，`$0` 是連結的路徑，切到的是連結所在的目錄，這時要先用 `readlink -f "$0"` 取得腳本本身的路徑（從機制推論，這次沒有在 cron 底下跑切目錄的寫法）。crontab 那一行直接執行的不是 shell 腳本（`php artisan schedule:run` 這類在專案目錄裡跑的程式）、或腳本不能改時，在 crontab 那一行先切目錄：`cd /var/www/app && php artisan schedule:run`；這個目錄只寫在 crontab 裡，手動或其他排程方式執行時不受它保護。
- **`/bin/sh` 是 dash**：crontab 那一行裡只有 bash 才有的語法，在 cron 底下沒有照預期執行。dash 沒有 `[[` 與 `source`，把它們當成指令名稱去找，找不到而印出 `[[: not found` 與 `source: not found`。dash 把 `指令 &>>log` 讀成兩段：放到背景執行的 `指令 &`，以及一個只有轉向（redirection：把指令的輸出接到檔案）、沒有指令的 `>>log`；指令的輸出不進 log，後一段只開啟 log 就以 0 結束，所以接在後面的 `|| echo` 也不執行。所以在 crontab 那一行寫 `>>log 2>&1`。crontab 那一行以路徑直接執行一支有執行權限、而第一行指定了 bash 的腳本時，腳本的內容由 bash 執行，不受影響；寫成 `sh 腳本` 呼叫時，第一行的指定不起作用。crontab 裡設了 `SHELL` 時，cron 改用那個 shell 執行那一行（crontab(5)）：在 crontab 最上面設 `SHELL=/bin/bash`，寫在它後面的每一行都能用 bash 的語法，代價是用 `env -i` 重現時要跟著換 shell，主機沒有 bash（精簡的容器映像）時這些行全部執行不了；crontab 那一行寫 `>>log 2>&1` 這類 sh 也認得的寫法，則不依賴主機上有沒有 bash。`[[ ]]` 與 `&>>` 的行為以 dash 直接執行確認，不是在 cron 底下。
- **沒有終端機**：cron 底下的工作沒有終端機。在實測機的 crontab 放一行 `tty`，`tty` 寫進檔案的是 `not a tty`，結束狀態（exit status：指令結束時交給呼叫它的程式的數字，0 代表成功；其他中文資料常寫作退出碼）是 1。會停下來問問題的程式（ssh 第一次連線時要使用者確認主機金鑰、gpg 問密碼）因此在 cron 底下讀不到回答而以非 0 結束，手動執行時因為接著終端機而看不到這個差別（從機制推論，這次沒有在 cron 底下跑這兩個程式）。

## cron 給的 PATH：/usr/bin:/bin 與 sudo、登入 shell 的差別

[PATH](/linux/dotfile/knowledge-cards/path-env/) 控制 shell 依哪些目錄、照什麼順序找指令名稱。cron 給的 `PATH` 只有 `/usr/bin:/bin`，同一個使用者在實測機上用 sudo 或登入 shell 執行時，`PATH` 都比這長：

| 執行方式                                  | 這次讀到的 `PATH`                                                                                       | 這個值的來源                                  |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------- | --------------------------------------------- |
| cron                                      | `/usr/bin:/bin`                                                                                         | cron 自己設定，crontab(5) 與 cron(8) 都沒有寫 |
| `sudo -u demo bash -c 'echo $PATH'`       | `/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`                                          | `/etc/sudoers` 的 `secure_path`               |
| `su - demo -c 'echo $PATH'`（登入 shell） | 含 `/usr/local/bin:/usr/bin:/bin:/usr/local/games:/usr/games`，另外有 OrbStack 加進來的路徑，表中沒有列 | `/etc/profile`                                |

裝在 `/usr/local/bin` 的程式（自己下載的 release 執行檔、手動安裝的腳本）因此手動執行時找得到，放進 cron 就找不到。實測機的 crontab 裡寫 `* * * * * hello-local` 時，cron 寄出的信是：

```text
/bin/sh: 1: hello-local: not found
```

手動以 sudo 或登入 shell 驗證時，`PATH` 已經含 `/usr/local/bin`，看不到這個差別。`/usr/bin` 裡也有同名的程式時（pyenv 或 `/usr/local` 裝的 `python3`，系統也有一支 `/usr/bin/python3`），cron 底下不會出現 `not found`，執行的是系統那一支，看到的是版本不同或 `ModuleNotFoundError` 這類錯誤（從 `PATH` 的找法推論，這次沒有實跑）。

`/usr/bin:/bin` 是用 `crontab -e` 編的使用者 crontab 的工作拿到的值，root 用 `crontab -e` 編的那一份也一樣，連 `/usr/sbin` 都不在裡面（Debian cron 原始碼 `entry.c`：crontab 沒有設定 `PATH` 時，不論擁有者是誰都補上這個值；這次沒有用 root 的 crontab 實跑）。系統層的 `/etc/crontab`、`/etc/cron.d` 與 `/etc/cron.daily` 這類目錄的工作各自拿到哪一個 `PATH`，跟它們的格式與檔案要符合的條件一起寫在〈系統層的排程位置：/etc/crontab、/etc/cron.d 與 /etc/cron.daily 的格式、檔案要符合的條件與 PATH〉。

cron 的預設值 `/usr/bin:/bin` 涵蓋套件裝在 `/usr/bin` 與 `/bin` 的一般指令，不含 `/usr/sbin` 的管理指令與 `/usr/local/bin`；這個預設值服務的情境，crontab(5)、cron(8) 與 `/usr/share/doc/cron/README.Debian` 都沒有說明。工作要用到 `/usr/bin` 與 `/bin` 以外的程式時的改法，在〈工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑〉。

## 系統層的排程位置：/etc/crontab、/etc/cron.d 與 /etc/cron.daily 的格式、檔案要符合的條件與 PATH

系統層的排程位置是使用者用 `crontab -e` 編的 crontab 以外、由 root 管理的 `/etc/crontab`、`/etc/cron.d` 裡的檔，以及 `/etc/cron.hourly`、`/etc/cron.daily`、`/etc/cron.weekly`、`/etc/cron.monthly` 這四個目錄裡的腳本。`/etc/crontab` 與 `/etc/cron.d` 的檔寫的是 crontab 格式的排程，由 cron 直接讀；那四個目錄裡放的是腳本，由 run-parts（依檔名順序逐一執行一個目錄裡的檔案的程式，Debian 上由 debianutils 套件提供）執行。`/etc/crontab` 裡有四行各呼叫 run-parts 執行其中一個目錄，cron 到了時間執行這四行；主機裝了 anacron 時，daily、weekly、monthly 這三個目錄改由 anacron 呼叫 run-parts。cron 與 run-parts 檢查的條件不同，各自略過自己檢查的條件不合的檔，被略過的檔裡的工作一次都不執行。這一節的內容取自 cron(8)、run-parts(8)、Debian 的 `/etc/crontab`，以及 Debian 12 的 cron 與 run-parts 原始碼，這次沒有實跑。

| 位置                                                              | 執行工作的一方                                                 | 檢查而會略過的條件                         | `PATH` 與 `MAILTO` 設在                                        | 工作目錄                   |
| ----------------------------------------------------------------- | -------------------------------------------------------------- | ------------------------------------------ | -------------------------------------------------------------- | -------------------------- |
| `/etc/crontab`                                                    | cron                                                           | 擁有者、寫入權限、格式、結尾的換行、硬連結 | `/etc/crontab`                                                 | 使用者欄位那個帳號的家目錄 |
| `/etc/cron.d` 的檔                                                | cron                                                           | 跟 `/etc/crontab` 相同，加上檔名           | 那個檔自己；沒有設 `PATH` 時是 `/usr/bin:/bin`                 | 使用者欄位那個帳號的家目錄 |
| `/etc/cron.hourly` 的腳本                                         | cron 呼叫 run-parts                                            | 檔名、執行權限                             | `/etc/crontab`                                                 | `/`                        |
| `/etc/cron.daily`、`/etc/cron.weekly`、`/etc/cron.monthly` 的腳本 | 沒有裝 anacron 時是 cron 呼叫 run-parts，裝了時是 anacron 呼叫 | 檔名、執行權限                             | 沒有裝 anacron 時是 `/etc/crontab`，裝了時是 `/etc/anacrontab` | `/`                        |

- **`/etc/crontab`**：
  - 格式：每一個工作行比使用者的 crontab 多一欄，寫在時間欄位之後、指令之前，填執行這個工作的使用者，例如 `0 3 * * * root /usr/local/bin/backup`。檔裡沒有設 `HOME` 時，`HOME` 與工作目錄是這個帳號的家目錄，不是檔案擁有者的；`LOGNAME` 也是這個帳號。
  - 擁有者與寫入權限：擁有者要是 root，群組與其他人不能有寫入權限（`644` 合格，`664` 不合格），不合時 cron 略過整個檔。管理員在這個檔裡可以指定以 root 執行的指令，所以別的帳號寫得進去時，就能以 root 執行指令（從機制推論）。
  - 格式錯誤與結尾的換行：任何一行的格式不對，或最後一行的結尾沒有換行時，cron 略過整個檔，同一個檔的其他工作也不執行，包括呼叫 run-parts 的那四行。從使用者的 crontab 複製一行過來而漏掉使用者欄位時，cron 把指令的第一個字當成使用者名稱：主機上沒有這個帳號時就是格式不對；剛好有同名的帳號時不報錯，cron 以那個帳號執行剩下的部分。
  - 硬連結：檔案的硬連結數大於 1 時，cron 也略過整個檔。
  - `PATH`：Debian 的這份檔最上面設了含 `/usr/local/bin` 的 `PATH`，寫在它裡面的工作拿到這個 `PATH`。
- **`/etc/cron.d` 裡的檔**：
  - 格式、擁有者、寫入權限與結尾的換行：條件跟 `/etc/crontab` 相同，工作行要有使用者欄位，擁有者是 root，群組與其他人沒有寫入權限，最後一行有換行；不合時 cron 略過整個檔。`HOME` 與工作目錄同樣是使用者欄位那個帳號的家目錄。不必有執行權限。檔案是符號連結時，連結與它指到的檔都要屬於 root，指到的檔的擁有者用 `ls -lL` 讀。
  - 檔名：只能由大小寫英文字母、數字、底線與連字號組成，檔名含 `.` 的檔（例如 `backup.cron`）cron 不讀。
  - `PATH`：每個檔各自獨立，不繼承 `/etc/crontab` 設的變數，檔裡沒有設定 `PATH` 時，工作拿到的是 `/usr/bin:/bin`（`entry.c`）；工作要用其他目錄的程式時，`PATH` 設在這個檔自己的最上面。
- **`/etc/cron.daily` 這類目錄裡的腳本**：
  - 檔名與執行權限：run-parts 只執行有執行權限、檔名只由大小寫英文字母、數字、底線與連字號組成的檔，檔名含 `.` 的腳本（例如 `backup.sh`）不執行。cron(8) 寫明檔名規則的用途是不執行套件管理留下的 `.dpkg-old`、`.dpkg-dist` 這類檔。
  - run-parts 不檢查的擁有者與寫入權限：cron(8) 寫這些檔的擁有者要是 root、群組與其他人沒有寫入權限，而 Debian 12 的 run-parts 不檢查這兩項（`run-parts.c`），不符合的腳本照樣以 root 執行。別的帳號寫得進其中一支腳本時，那個帳號就能以 root 執行指令，所以管理員要自己確認這兩項。
  - `PATH` 與工作目錄：主機沒有裝 anacron 時，腳本拿到 `/etc/crontab` 設的 `PATH`。那四行先 `cd /` 再呼叫 run-parts，所以腳本的工作目錄是 `/`，不是家目錄。

裝了 anacron 的主機上，`cron.daily`、`cron.weekly`、`cron.monthly` 的腳本改由 anacron 執行。anacron 依距離上次執行過了幾天決定要不要執行一個工作，用在不是整天開機的主機上：這三個目錄的工作在關機時錯過了，開機後由 anacron 補跑；`/etc/crontab`、`/etc/cron.d` 與 `cron.hourly` 的工作不由它補跑，錯過就等下一次。

主機上有 `/usr/sbin/anacron` 這個執行檔時就屬於裝了 anacron 的情形。`/etc/crontab` 裡呼叫這三個目錄的那三行，到了時間仍由 cron 執行，但每一行開頭的 `test -x /usr/sbin/anacron` 成立，這一行就此結束，不呼叫 run-parts；`cron.hourly` 那一行沒有這個檢查，照舊由 cron 呼叫 run-parts。anacron 同樣呼叫 run-parts、從 `/` 執行，所以腳本要符合的條件與工作目錄不變；`PATH` 取自 `/etc/anacrontab`（Debian 的預設值同樣含 `/usr/local/bin`），改 `/etc/crontab` 的 `PATH` 影響不到這些腳本（anacron 2.3-36 的 `/etc/anacrontab` 與 `runjob.c`，這次沒有實跑）。

系統層的工作印出的輸出，在沒有設 `MAILTO` 時由 cron 寄給那一行使用者欄位寫的帳號，在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)（cron 失敗通知那一篇）的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉。`/etc/cron.daily` 這類目錄的腳本印出的輸出寄給 root，因為 `/etc/crontab` 裡呼叫 run-parts 的那四行，使用者欄位都是 `root`；裝了 anacron 時，`cron.daily`、`cron.weekly`、`cron.monthly` 的腳本改由 anacron 寄信，`MAILTO` 要設在 `/etc/anacrontab`，`cron.hourly` 的仍設在 `/etc/crontab`。

## 系統層的工作一次都沒有執行時的查法：journal 的 cron 與 CRON 識別字、run-parts --test 與 anacron 的紀錄

系統層的工作沒有執行時，從 journal（[journald（systemd-journald）](/linux/dotfile/knowledge-cards/journald/) 收集的系統紀錄）分得出 cron 沒有啟動這個工作，還是啟動了而指令本身失敗。這一節取自 Debian 12 的 cron、run-parts 與 anacron 原始碼，這次沒有實跑；前提是主機用 systemd 收集紀錄，而且 `/etc/default/cron` 沒有改 cron 的記錄等級（`-L`）。

journal 裡跟排程有關的紀錄分在兩個 syslog 識別字（程式寫紀錄時報上的名稱）底下，所以要一起讀：

- **`CRON`**：cron 每啟動一個工作，記一行 `(<使用者>) CMD (<指令>)`。行裡沒有排程檔的檔名；指令含沒有跳脫的 `%` 時，只記到第一個 `%` 之前（〈crontab 指令行裡的百分號：換成換行與第一個 % 之後的標準輸入〉）。
- **`cron`**：cron 讀檔時遇到的錯誤。行裡的 `*system*` 接著檔名代表 `/etc/cron.d` 裡的檔（`/etc/cron.d/backup` 是 `*system*backup`），只有 `*system*` 代表 `/etc/crontab`。格式與結尾換行的錯誤只記一次，記在檔案改動之後 cron 重新讀那個檔的時候，或 cron 啟動的時候，所以要從最後一次改檔的時間往後找，不是從排程該執行的時間找。`/etc/cron.d` 的檔擁有者或寫入權限不合時，cron 每分鐘再記一次，直到修正為止。

```bash
# -t 依 syslog 識別字篩選
# --since 填這個檔最後一次改動的時間或更早，用 stat <檔案> 的 Modify 那一行讀
# 一般使用者不在 adm 或 systemd-journal 群組時讀不到，要加 sudo
sudo journalctl -t cron -t CRON --since '2026-12-22 09:00'
```

`/etc/crontab` 與 `/etc/cron.d` 的工作，以最後一次改檔之後的紀錄判斷。

**有這個檔的錯誤行時**，cron 略過了整個檔，錯誤行寫出是哪一項條件不合：

| 錯誤行裡的文字                                                  | 不合的條件                                                                                                                            |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `WRONG FILE OWNER`、`WRONG SYMLINK OWNER`                       | 檔案或符號連結的擁有者不是 root                                                                                                       |
| `INSECURE MODE (group/other writable)`                          | 群組或其他人有寫入權限                                                                                                                |
| `NUMBER OF HARD LINKS > 1`                                      | 檔案的硬連結數大於 1                                                                                                                  |
| `Missing newline before EOF, this crontab file will be ignored` | 最後一行的結尾沒有換行                                                                                                                |
| `Syntax error, this crontab file will be ignored`               | 有一行的格式不對，原因在前一行：漏掉使用者欄位時多半是 `bad username`，漏掉的那一行是檔案最後一行、而指令只有一個字時是 `bad command` |

下面是照原始碼的格式寫出的示意，第一行是 `/etc/cron.d/backup` 的權限不合，後兩行是同一個檔漏掉使用者欄位：

```text
(*system*backup) INSECURE MODE (group/other writable) (/etc/cron.d/backup)

Error: bad username; while reading /etc/cron.d/backup
(*system*backup) ERROR (Syntax error, this crontab file will be ignored)
```

改了檔案內容，或改正了 `/etc/cron.d` 裡的檔的擁有者與權限之後，cron 在下一分鐘重新讀那個檔。cron 看檔案的修改時間決定要不要重讀，所以有兩種修正它看不出來：只改了 `/etc/crontab` 的擁有者或權限，以及檔案沒有動、只在主機上補建了使用者欄位寫的帳號。這時用 `sudo touch <檔案>` 更新修改時間，或重新啟動 cron。

**沒有錯誤行，也沒有這個工作的 `CMD` 時**，cron 沒有啟動它，成因有下列幾種：

- `/etc/cron.d` 的檔名不合：cron 不讀這個檔，也不記任何一行。
- 使用者欄位的帳號過期，或它的密碼過期：cron 到了時間先經由 PAM 檢查帳號，檢查不過就結束，不記 `CMD`，只在 `CRON` 底下記一行 PAM 的錯誤訊息，行裡沒有檔名。`sudo chage -l <帳號>` 列出帳號與密碼的到期日。過期的是 root 時，以 root 執行的工作全部沒有 `CMD`，重新啟動 cron 沒有作用。
- 排程的時間還沒到，或那個時間主機關機：cron 開機之後不補跑錯過的工作，也不記下它。
- 錯誤行不在讀到的範圍裡：錯誤行記在 `--since` 之前，或那段時間的 journal 已經清掉。`sudo touch <檔案>` 之後等一分鐘再讀，格式或換行仍然不合時，cron 會重新記一次。
- cron 沒有在執行：用 `systemctl status cron` 確認，不從其他工作有沒有 `CMD` 推斷，因為預設的排程最頻繁的是每小時一次。

**有這個工作的 `CMD` 時**，cron 啟動了它，沒有得到結果的原因在指令本身，例如 `PATH` 找不到程式（〈cron 給的 PATH：/usr/bin:/bin 與 sudo、登入 shell 的差別〉）或相對路徑從另一個目錄算起（〈工作目錄、/bin/sh 與終端機：手動執行正常、cron 底下結果不同的寫法〉）。另一個排程檔裡有同一條指令時，這一行 `CMD` 可能來自那個檔，用 `sudo grep -rnF '<指令>' /etc/crontab /etc/cron.d` 找出寫了它的每一個檔。

`/etc/cron.daily` 這類目錄的腳本沒有自己的 `CMD`：`CMD` 記的是 `/etc/crontab` 裡呼叫 run-parts 的那一行的指令，不含腳本的名稱，run-parts 略過檔名或執行權限不合的腳本時也不印任何訊息。所以腳本是否會被略過要用 `run-parts --test` 讀，它列出 run-parts 會執行的檔而不執行它們（run-parts(8)）：

```bash
# /etc/cron.daily 換成腳本所在的目錄
# 要以 root 執行：run-parts 依執行它的帳號判斷執行權限，一般使用者執行時，只有 root 能執行的腳本不會列出
sudo run-parts --test /etc/cron.daily
```

- **沒有列出這支腳本**：檔名或執行權限不合，run-parts 會略過它。
- **列出了這支腳本**：檔名與執行權限合格，擁有者不是 root 的腳本也會列出。接下來要確認的是腳本放進目錄之後，run-parts 有沒有被呼叫過。

run-parts 有沒有被呼叫，讀哪一種紀錄依主機有沒有裝 anacron 而不同：

- **沒有裝 anacron 時的四個目錄（hourly、daily、weekly、monthly），以及裝了 anacron 時的 `cron.hourly`**：呼叫 run-parts 的那一行有 `CMD`，代表 run-parts 被呼叫過。到了時間仍沒有這一行 `CMD` 時，把 `/etc/crontab` 當成上面的排程檔來查，因為呼叫 run-parts 的這四行也是寫在它裡面的工作。
- **裝了 anacron 時的 `cron.daily`、`cron.weekly`、`cron.monthly`**：那一行 `CMD` 照樣出現，但只代表 cron 執行了開頭的 `test -x /usr/sbin/anacron`，不代表 run-parts 被呼叫過。anacron 的紀錄記在 `anacron` 這個識別字底下，用 `sudo journalctl -t anacron` 讀：
  - 有 ``Job `cron.daily' started``：anacron 呼叫 run-parts 執行了 `cron.daily` 這個目錄。
  - 沒有這一行，而有 `Normal exit (0 jobs run)`：anacron 執行過，但每個目錄都還沒到下一次執行的日期。`cron.daily` 一天只執行一次，當天執行之後才放進去的腳本要等到隔天；上一次執行的日期記在 `/var/spool/anacron/cron.daily`。
  - 一行都沒有：anacron 沒有被啟動。用 systemd 的主機由 `anacron.timer` 啟動它，`systemctl status anacron.timer anacron.service` 讀得到 timer 是否啟用；`anacron.service` 設了 `ConditionACPower=true`，筆電用電池時不執行。

run-parts 被呼叫過，而這支腳本仍然沒有結果時，原因有兩種。一種在腳本本身，例如 Debian 12 的 `/etc/cron.daily/logrotate` 在 systemd 執行中時直接結束，實際由 `logrotate.timer` 執行（[logrotate](/linux/dotfile/knowledge-cards/logrotate/) 卡）。另一種是檔名排在前面的腳本還沒結束：run-parts 等一支腳本結束才執行下一支，沒有時限，前面那一支卡住時，後面的都不執行；`ps -ef --forest` 列出 run-parts 底下正在執行的是哪一支。

## 讀出與重現 cron 給的環境：env 寫進檔案、信的 X-Cron-Env 與 env -i

cron 給的環境要讓 cron 實際執行一次才讀得到，讀的方法是讓工作把 `env` 的輸出寫進檔案，或讀 cron 寄出的信的標頭。

- **`env` 寫進檔案**：在 crontab 加一行 `* * * * * env | sort > cron-env.txt`，下一分鐘 cron 執行這一行時，`env` 把它拿到的環境變數寫進那個檔，讀檔就知道 `PATH`（實測機寫出的內容在〈cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的〉）。cron 執行前切到家目錄，檔案寫在 crontab 擁有者的家目錄，不會跟 `/tmp` 裡別的使用者留下的同名檔撞名。這個寫法不經過信，所以主機沒有負責投遞郵件的程式（MTA）時也讀得到。這一行每分鐘執行一次、每次覆寫那個檔，讀完就從 crontab 拿掉。
- **信的 `X-Cron-Env`**：主機寄得出信（至少投遞到本機信箱）時，cron 寄出的每一封信的標頭 `X-Cron-Env` 列出 crontab 裡設的變數與 cron 補上的預設值，經由 PAM 讀進的 `LANG` 這類變數不在其中；在裝了 exim4 的那一台實測機上讀到的是 `SHELL=/bin/sh`、`HOME=/home/demo`、`PATH=/usr/bin:/bin` 與 `LOGNAME=demo`。cron 什麼時候寄信、信寄到哪裡，在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)（cron 失敗通知那一篇）的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉。

要在手動執行時重現 cron 的環境，用 `env -i` 清掉全部環境變數，只放 cron 給的那幾個，並且跟 cron 一樣先切到家目錄：

```bash
# 以 root 執行；等號後面的值換成 cron-env.txt 讀到的值（下面是 Debian 讀到的），
# demo 與 /home/demo 換成 crontab 的擁有者與他的家目錄，
# 最後引號裡 && 之後的 hello-local 換成 crontab 那一行的指令部分；
# crontab 設了 SHELL 時，SHELL= 與最後的 /bin/sh 都換成那個 shell；
# crontab 設了 PATH 時，PATH= 換成那個值，設了其他變數時一起寫進來
sudo -u demo env -i HOME=/home/demo LOGNAME=demo PATH=/usr/bin:/bin SHELL=/bin/sh /bin/sh -c 'cd "$HOME" && hello-local' </dev/null
```

尾端的 `</dev/null` 讓這條指令跟 cron 底下一樣從標準輸入讀不到任何內容。程式直接開 `/dev/tty` 問問題的情形，這條指令重現不出來：這條指令是在終端機裡執行的，程式開 `/dev/tty` 照樣開得到，cron 底下則沒有終端機可開（從機制推論）。實測機上，這條指令印出跟 cron 寄來的信同一個 `not found`，接著用 `echo $?` 讀到的結束狀態是 127（sh 找不到指令時的值）。經由 PAM 讀進的變數不在這條指令裡，工作依賴 `LANG` 這類變數時，把 `cron-env.txt` 裡讀到的值一起寫進這條指令。

## 工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑

工作要用到 cron 給的 `PATH` 以外的程式時，可以在 crontab 最上面設定 `PATH`、在腳本開頭設定 `PATH`，或寫絕對路徑。下面的值換成程式實際所在的目錄，在 crontab 擁有者的登入 shell 用 `command -v <程式名>` 查得到；要用 `/usr/sbin` 的程式時，`PATH` 的值也加上 `/usr/sbin`。crontab 裡的值照字面交給工作，要寫完整的路徑，不寫 `$PATH`、`$HOME`（〈cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的〉的 crontab 那一項）。

- **在 crontab 最上面設定 `PATH`**：在實測機的 crontab 加上 `PATH=/usr/local/bin:/usr/bin:/bin` 之後，`* * * * * hello-local` 這一行印出 `hello-local ran`。這個設定作用在寫在它後面的每一行，腳本裡呼叫的程式也繼承這個 `PATH`。

  ```text
  PATH=/usr/local/bin:/usr/bin:/bin
  * * * * * hello-local
  ```

- **在腳本開頭設定 `PATH`**：實測機的 `/home/demo/app/job-path.sh`（以 `chmod +x` 加上執行權限）的第二行與第三行是下面這兩行，在 crontab 那一行寫這支腳本的絕對路徑，cron 底下印出 `hello-local ran`。這支腳本由 cron、systemd timer 或手動執行時，都拿到腳本裡設的這個 `PATH`（systemd timer 那一種從機制推論，沒有實跑）。

  ```bash
  export PATH=/usr/local/bin:/usr/bin:/bin
  hello-local
  ```

- **寫絕對路徑**：不依賴 `PATH`。只在 crontab 那一行寫絕對路徑時，腳本裡呼叫的程式仍依 cron 的 `PATH` 找，所以腳本裡的每一個呼叫也要寫成絕對路徑（`/usr/local/bin/hello-local`）。實測機的 crontab 那一行用絕對路徑呼叫 `/home/demo/app/job-abs.sh`，這支腳本裡照舊用指令名稱呼叫 `hello-local`，cron 底下印出 `/home/demo/app/job-abs.sh: 2: hello-local: not found`：`not found` 出現在腳本的輸出裡，訊息開頭是腳本的路徑與行號，不是 crontab 那一行的 `/bin/sh: 1:`。

三種改法的差別是一處設定管到哪些呼叫，選哪一種看要管的呼叫有哪些（以下的條件從機制推論，沒有實跑）：

- **同一份 crontab 的每一行都用同一批 `/usr/local/bin` 的程式**：設在 crontab 最上面，一處管到寫在它後面的每一行。只有其中一行需要、其他行依賴 `/usr/bin` 裡同名的程式（例如 `/usr/local/bin/python3` 與系統的 `python3`）時，設在最上面會讓其他行也改用 `/usr/local/bin` 那一支；這時那一行寫絕對路徑。
- **同一支腳本會被不同的排程方式呼叫**：設在腳本開頭，一處管到所有呼叫方式。
- **同一個指令名稱在 `PATH` 的幾個目錄裡各有一支、而工作要用其中特定的一支**：寫絕對路徑，直接指定那一支，不受 `PATH` 的順序影響。
- **被呼叫的程式自己會再用指令名稱呼叫別的程式，而那支程式改不了**（套件的 hook、第三方工具）：絕對路徑只管到 crontab 那一行直接呼叫的那一支，它再呼叫的程式仍依 `PATH` 找，要設 `PATH`。例如 root 的 crontab 寫 `/usr/sbin/logrotate /etc/logrotate.conf`，Debian 12 的 nginx 在 logrotate 設定的 postrotate 裡用名稱呼叫 `invoke-rc.d`，它在 `/usr/sbin`，不在 cron 給的 `PATH` 裡（nginx-common 套件的 logrotate 設定；這次沒有實跑）；只在一行需要時，`PATH` 那一行寫在它正上方，下一行設回 `PATH=/usr/bin:/bin`。

同一支腳本要搬到程式裝在不同位置的主機時，寫死的絕對路徑在新主機上指不到程式，sh 印出 `not found`；在 crontab 或腳本開頭設 `PATH` 的寫法，只要改 `PATH` 那一行。在 `/etc/environment` 寫 `PATH` 不在這三種裡：工作拿到的仍是 `/usr/bin:/bin`（〈cron 交給工作的環境變數：cron 自己設定的、經由 PAM 讀進的與 crontab 裡設定的〉的 PAM 那一項）。

## crontab 指令行裡的百分號：換成換行與第一個 % 之後的標準輸入

crontab 指令部分裡沒有用反斜線跳脫的 `%`，cron 換成換行，第一個 `%` 之後的內容當成指令的標準輸入（crontab(5)）；shell 裡的 `%` 沒有這個作用。在裝了 exim4 的那一台實測機上，crontab 的 `* * * * * echo a%b` 由 cron 在 journal（[journald（systemd-journald）](/linux/dotfile/knowledge-cards/journald/) 收集的系統紀錄）記成 `CMD (echo a)`，`b` 成了 `echo` 的標準輸入，`echo` 不讀標準輸入，信的內文是 `a`；寫成 `echo c\%d` 時，cron 記成 `CMD (echo c%d)`，內文是 `c%d`。`date +%F` 這類格式字串寫在 crontab 那一行時要寫成 `\%`；寫在腳本檔裡時 cron 不處理腳本的內容，照原樣寫。

這個換行由 cron 在讀 crontab 的指令行時做，互動 shell 與 `sh -c` 都不處理 `%`，所以手動執行與〈讀出與重現 cron 給的環境：env 寫進檔案、信的 X-Cron-Env 與 env -i〉那條 `env -i` 指令都重現不出這個截斷，要讓 cron 實際執行一次，用 `journalctl -t CRON` 讀 journal 的 `CMD` 紀錄（`journalctl` 帶 `-t` 時依 syslog 識別字篩選，cron 替每個工作分出的子程序記在 `CRON` 這個識別字底下）：`CMD` 後面括號裡是 cron 實際交給 sh 的指令，停在第一個 `%` 之前。cron 以 root 記下這些紀錄，一般使用者不在 `adm` 或 `systemd-journal` 群組時讀不到，`journalctl` 要加 `sudo`（從機制推論）。

## 延伸閱讀：cron 寄信與心跳、crontab 的時間欄位與套用到備份腳本的例子

- cron 什麼時候把工作的輸出寄出、寄給誰、主機寄不出信時信的去向，以及只在失敗時寄一行、成功才送心跳的 crontab 寫法：[cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。
- crontab 的時間欄位（分、時、日、月、星期）與 `*/5` 的寫法，以及接手主機時盤點上面有哪些排程：[cron](/devops/infra/knowledge-cards/cron/) 卡。
- 裝在 `/usr/local/bin` 的 Litestream 在 cron 底下 `command not found`、在 crontab 最上面加 `PATH` 之後印出 `OK` 的實例，以及同一份 crontab 那一行用 `. /etc/ledger-backup.env &&` 讓 sh 先把腳本要用的變數讀進環境的寫法：[SQLite 的每日備份與每週還原檢查寫成排程腳本：備份的驗證、送到另一台機器與輪替，以及從 Litestream replica 還原](/backend/01-database/vendors/sqlite/hands-on/scheduled-backup-and-restore-check/) 的〈cron 的 PATH、失敗的信與心跳〉。
