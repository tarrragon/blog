---
title: "PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade"
date: 2026-12-08
description: "PostgreSQL 的還原與大版本升級久久才做一次，要把兩者寫成定期執行的腳本，讓備份是否還原得到指定時間、升級是否在相容性檢查停下，在出事或升級當天之前就看得到結果時回來讀"
tags: ["backend", "database", "postgresql", "hands-on", "pitr", "backup", "upgrade", "pg_upgrade", "cost"]
---

這篇把 PostgreSQL 久久才做一次的兩件維運工作，從 base backup 加 WAL archive 還原到指定的時間點，以及大版本升級，各寫成一支腳本，排程在平時執行。內容依序是：

- 這兩件工作的成本為什麼適合用腳本降低。
- 腳本執行之前，正式叢集要先開好並確認生效的 WAL 歸檔、要定期產生的 base backup、演練專用的目錄、環境變數檔與 macOS 的實驗環境。
- 還原演練腳本 `restore-drill.sh`：在隔離的目錄裡把最新的 base backup 還原到腳本剛在正式資料庫寫下的標記列（marker），用 marker 驗證還原停在正確的時間點；它印出的各種 `FAIL` 原因；輸出的 `duration` 怎麼換算成還原時間的下限；每週的 `OK` 保證的範圍，以及出事時的還原要改它的哪幾段。
- WAL archive 缺了一段時還原演練印出的結果。
- 升級預演腳本 `upgrade-rehearsal.sh`：在還原副本（從備份還原出來、只供演練用的一份叢集，不是 streaming replication 的 standby）上跑 `pg_upgrade` 的相容性檢查、實際升級與統計資訊重建，量出升級與重建統計資訊各花的時間；它印出的各種 `FAIL` 原因。
- 相容性檢查不通過時升級預演印出的結果。
- 用 cron 每週串接還原演練與升級預演，失敗時寄信，排程停掉時由演練主機以外的心跳服務通知。
- 還原演練與升級預演降低了哪些成本面向、又帶進了哪些成本。

實跑的環境是 macOS 上 Homebrew 的 PostgreSQL 16（當成正式叢集）與 17（升級目標），WAL archive 由 `archive_command` 複製到本機目錄。`restore-drill.sh` 與 `upgrade-rehearsal.sh` 適用於自架的叢集：託管的 PostgreSQL 服務由服務商產生 base backup 與保存 WAL，archive 目錄與 `pg_basebackup` 不在使用者手上。base backup 與 WAL archive 改由 pgBackRest 或 WAL-G 管理時，`restore-drill.sh` 裡「等 WAL 檔出現在 archive」與「取最新的 base backup」這兩段要換成那個工具的查詢與還原指令，本篇沒有實跑這種組合。PITR 的原理與 `archive_command` 的設定在 [PostgreSQL PITR + WAL archiving：從 base backup 到 point-in-time recovery 的完整鏈](/backend/01-database/vendors/postgresql/pitr-wal-archiving/)，一次還原演練要記下的證據（evidence）與業務資料的驗證在 [PostgreSQL PITR Restore Drill](/backend/01-database/vendors/postgresql/hands-on/pitr-restore-drill/)，升級前的盤點（upgrade audit）與 `pg_upgrade --link` 的流程在 [PostgreSQL major version upgrade（14 → 17）：upgrade audit、升級方法與故障演練](/backend/01-database/vendors/postgresql/major-version-upgrade/)。

## 還原與大版本升級的重複與遺忘成本

還原與大版本升級的成本裡，腳本降得下來的是隔了很久再做一次時，重新查回步驟所花的時間；資料出錯時的停機時間與資料能否回復，寫在〈還原演練與升級預演降低與帶進的成本〉那張表的故障面與責任一列。PostgreSQL 每年發布一個大版本，每個大版本支援五年，所以一套資料庫的大版本升級是以年計的事；還原只在資料被誤刪、資料遷移（migration）寫壞資料或主機損毀時才做，也就是出事、時間最少的時候。間隔長，每一次的成本就高：步驟沒有寫成檔案時，上一次的做法留在當時做的人的記憶或聊天紀錄裡，PostgreSQL 的設定方式在兩次之間也可能改過（12 版起拿掉 `recovery.conf`，改成 `recovery.signal` 檔加上一般的設定參數）。[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈重複與遺忘成本：每次重做與重新查回步驟〉把這一類成本稱為重複與遺忘成本，〈腳本：降低重複與遺忘成本〉寫的降低手段是腳本：寫腳本的人把步驟從記憶寫進檔案，下一次做的人讀腳本就知道上一次怎麼做。

腳本本身也會失效，而不常執行的腳本，失效要等到下一次執行才被發現；還原腳本平時沒有跑，它的下一次執行就是出事要還原的那一次。所以還原演練與升級預演都排程在平時執行：還原演練每週把正式叢集的 base backup 與 WAL archive 還原成隔離目錄裡的還原副本；升級預演在這份還原副本上做一次完整的升級。`restore-drill.sh` 與 `upgrade-rehearsal.sh` 每次執行各印一行 `OK` 或 `FAIL`，備份是否還原得到指定時間、升級是否在相容性檢查停下，在出事或升級當天之前就看得到結果。

## 還原演練與升級預演執行之前：WAL 歸檔、定期的 base backup 與演練專用的目錄

`restore-drill.sh` 與 `upgrade-rehearsal.sh` 讀的是正式叢集平時已經在產生的備份，自己不產生備份。正式叢集要先開著 WAL 歸檔，歸檔設定如下（`/srv` 是 Debian 主機的範例路徑，這次實跑的對應設定在後面 macOS 實驗環境的起手步驟；完整的機制與正式環境的注意事項在 [PostgreSQL PITR + WAL archiving：從 base backup 到 point-in-time recovery 的完整鏈](/backend/01-database/vendors/postgresql/pitr-wal-archiving/)）：

```conf
wal_level = replica
archive_mode = on
archive_command = 'test ! -f /srv/pg-wal-archive/%f && cp %p /srv/pg-wal-archive/%f'
```

| 設定              | 控制什麼                                                        | 預設值與它服務的情境                                                                                                                                                              | 這次的值與理由                                                                                                                                           |
| ----------------- | --------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `wal_level`       | WAL 記錄多少資訊                                                | `replica`（10 版起），足以做 base backup 與歸檔                                                                                                                                   | 維持 `replica`；改成 `minimal` 的叢集不能歸檔                                                                                                            |
| `archive_mode`    | 寫滿的 WAL 檔要不要交給 `archive_command`                       | `off`：寫滿的 WAL 檔用完之後回收或重複使用，不另外保存，服務的是不做 PITR、不讓 WAL 另外佔磁碟的叢集（從機制推論；PostgreSQL 文件的 `archive_mode` 條目沒有說明預設值服務的情境） | `on`：還原到指定時間點要用到 base backup 之後的每一個 WAL 檔                                                                                             |
| `archive_command` | 每個寫滿的 WAL 檔怎麼送到 archive，`%p` 是來源路徑、`%f` 是檔名 | 空字串，`archive_mode = on` 時寫滿的 WAL 檔一直留在 `pg_wal`、不被回收；文件沒有說明這個預設值服務的情境（查過 PostgreSQL 文件 Write Ahead Log 設定的 `archive_command` 條目）    | `test ! -f` 先確認 archive 裡沒有同名的檔才複製，不覆蓋已經歸檔的 WAL；`/srv/pg-wal-archive` 換成自己的 archive 目錄，這次實跑用的是實驗目錄底下的 `wal` |

`wal_level`、`archive_mode`、`archive_command` 這三項設定寫進正式叢集的設定檔：Debian 系的套件放在 `/etc/postgresql/16/main/`（可以另寫一個檔放進同目錄的 `conf.d/`，主設定檔預設會讀它），從原始碼或 Homebrew 的 `initdb` 建的叢集放在資料目錄的 `postgresql.conf`。Debian 的佈局裡資料目錄沒有 `postgresql.conf` 與 `pg_hba.conf`，`pg_basebackup` 也就不會帶到，還原演練怎麼補寫在還原演練腳本說明的〈設定檔放在資料目錄以外時補上的檔〉那一項。`archive_mode` 只在 server 啟動時讀，reload 不會讓歸檔開始，所以改完要重啟正式叢集（Debian 系是 `systemctl restart postgresql@16-main`，這一步會中斷連線，排在維護時段；Debian 的路徑與指令沒有實跑）。重啟之後在正式資料庫確認歸檔生效（這次在 macOS 的實驗叢集實跑過）：

```sql
SHOW archive_mode;  -- 要是 on
SELECT archived_count, failed_count, last_archived_wal FROM pg_stat_archiver;
```

`archived_count` 隨時間增加、`failed_count` 不動，代表 WAL 檔有送進 archive。`archive_mode` 是 `off` 時，archiver 程序沒有啟動，兩個計數都不動，archive 目錄也沒有新檔。

這裡的範例把 archive、base backup 與演練都放在正式叢集那台主機上，腳本用本機路徑讀 archive、用 Unix socket 連正式資料庫。主機損毀也是要還原的情形之一，這時跟主機在同一顆磁碟上的 archive 與備份一起壞掉，演練每週印的 `OK` 對這種情形沒有保證；PITR + WAL archiving 那一篇把 archive 推到主機以外的儲存（S3、GCS、NFS）。archive 與備份放在主機以外、或演練改在另一台主機跑時，腳本要改三處：等 WAL 檔出現在 archive 的檢查換成查那個儲存，還原副本從 archive 取回 WAL 的設定（`restore_command`）換成取回指令，連正式資料庫改用 TCP 加認證；演練主機也要裝正式叢集用到的 extension 套件（這幾種組合沒有實跑）。

`archive_command` 寫入的 archive 目錄、base backup 排程寫入的 `BACKUP_ROOT`、還原演練使用的 `DRILL_ROOT` 要先建好，擁有者是執行 PostgreSQL 的作業系統使用者（Debian 系是 `postgres`），權限 `700`：archive 目錄寫不進去時，`archive_command` 一直失敗重試，WAL 檔堆在正式叢集的 `pg_wal`，磁碟滿了正式叢集可能停下。Debian 系主機上以 root 執行（沒有實跑；`/srv` 底下的路徑是範例，換成自己的位置）：

```bash
install -d -o postgres -g postgres -m 700 /srv/pg-wal-archive /srv/pg-backups /srv/pg-drill
install -o postgres -g postgres -m 640 /dev/null /var/log/pg-drill.log
```

另一個排程定期用 `pg_basebackup` 產生 base backup，寫進 `BACKUP_ROOT` 底下以 UTC 時間命名的目錄。下面兩條的差別只在 `-c`：

```bash
# 正式叢集的排程：checkpoint 用預設的 spread
pg_basebackup -D "$BACKUP_ROOT/base-$(date -u +%Y%m%dT%H%M%SZ)" -Fp -X stream
# 這次實跑：-c fast
pg_basebackup -D "$BACKUP_ROOT/base-$(date -u +%Y%m%dT%H%M%SZ)" -Fp -X stream -c fast
```

還原演練依目錄名排序，取最後一個當最新的 base backup，所以目錄名要照字母順序排得出時間先後，UTC 的 `YYYYMMDDTHHMMSSZ` 符合這個條件。`pg_basebackup` 帶 `-Fp`（預設也是 `p`）時寫出跟資料目錄同樣結構的檔案，還原時複製整個目錄就能啟動；改成 `-Ft` 的 tar 格式並加 `-z` 壓縮可以省空間（`-Ft` 本身不壓縮），還原演練就要先解開 tar，這種組合沒有實跑。帶 `-X stream`（預設值）時，`pg_basebackup` 把備份期間產生的 WAL 一併存進備份，備份本身就能還原到一致的狀態。

`-c` 控制備份開始時的那次檢查點（`CHECKPOINT`：PostgreSQL 把記憶體裡改過的資料頁寫回資料檔）。`-c` 是預設的 `spread` 時，PostgreSQL 把這次檢查點的寫入分散在一段時間裡，減少對正式叢集 I/O 的衝擊（依 PostgreSQL 文件 WAL Configuration 一章對 `checkpoint_completion_target` 分散寫入的說明），代價是備份要等一段時間才開始複製；`-c fast` 時檢查點全速寫完。夜間排程的備份晚幾分鐘開始複製也沒有人在等，用預設值；這次實跑用 `fast`，免得每次等檢查點。

正式叢集上的備份排程是〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉那個 crontab 區塊裡 `0 1 * * *` 開頭的那一行，逐段說明也在那裡。那一行讓備份先寫進 `partial-` 開頭的目錄，完成之後才改名成 `base-`，還原演練遇到正在寫的備份時不會選到它。

失敗的備份會留下 `partial-` 開頭的目錄，還原演練不讀它，清理要另外做；舊備份的清理也不在這篇的範圍，`BACKUP_ROOT` 的磁碟用量要另外照保留期限清。備份排程停掉而舊的 `base-*` 還在時，還原演練會拿最新那一份舊備份照樣還原，所以 `restore-drill.sh` 檢查最新備份的修改時間，超過 `BACKUP_MAX_AGE`（預設 26 小時，每天一份加兩小時的寬限）就印 `FAIL ... stale-base-backup:`（這次把備份的修改時間改到 30 小時前實跑過）。

備份的間隔決定還原時要重放多少 WAL：間隔拉長，備份佔的磁碟少，還原演練與真正的還原都要重放更多 WAL、花更久，`RECOVERY_TIMEOUT` 要照還原演練腳本說明〈等 recovery 結束〉的訂法跟著重訂。這裡每天 01:00 做一份，備份在 03:30 之前寫完時，週日的還原演練用的就是當天的備份，要重放的 WAL 只有兩個多小時的量；演練排在備份之後幾小時，對還原時間的量測有什麼影響，寫在〈還原演練腳本：在隔離的目錄裡還原到剛寫下的 marker〉實跑輸出之後 `duration` 的說明。

正式資料庫裡另外要有 PITR Restore Drill 那一篇用的 `restore_markers` 資料表，還原演練把 marker 寫進這張表。這張表建在 `PGDATABASE` 指的那個資料庫（下面 env 檔的 `appdb`）：`restore-drill.sh` 在正式資料庫的這張表寫 marker，再到還原副本裡同名的資料庫查它，`upgrade-rehearsal.sh` 到升級後的新叢集裡同名的資料庫查它：

```sql
CREATE TABLE IF NOT EXISTS restore_markers (
  id bigserial PRIMARY KEY,
  marker text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
```

`restore-drill.sh` 與 `upgrade-rehearsal.sh` 從環境變數讀路徑與連線。下面這份檔案是 Debian 系主機的寫法，路徑與名稱換成自己主機上的位置，這份檔案本身沒有實跑。它由 root 建立，權限設成 `640`、群組設成 `postgres`，排程讀得到，其他使用者讀不到心跳服務（排程停掉時負責通知的外部服務，見〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉）的網址。env 檔的內容如下：

```bash
# /etc/pg-drill.env
export PGHOST=/var/run/postgresql PGPORT=5432 PGUSER=postgres PGDATABASE=appdb
export PG_BIN=/usr/lib/postgresql/16/bin OLD_BIN=/usr/lib/postgresql/16/bin NEW_BIN=/usr/lib/postgresql/17/bin
export BACKUP_ROOT=/srv/pg-backups WAL_ARCHIVE=/srv/pg-wal-archive DRILL_ROOT=/srv/pg-drill
export DRILL_HEARTBEAT_URL='https://hc-ping.com/<心跳服務給的 check uuid>'
```

- `PGHOST`、`PGPORT`、`PGUSER`、`PGDATABASE`：連到正式資料庫。`PGUSER` 要能寫入 `restore_markers`、能執行 `pg_switch_wal()`。升級預演不連正式資料庫，只拿 `PGUSER` 這個名字當正式叢集 `initdb` 時建立的 superuser 名稱，`pg_upgrade` 用這個使用者連還原副本與新叢集；還原演練與升級預演讀同一份 env 檔，所以一起排程時 `PGUSER` 就是那個 superuser，還原演練也用它連正式資料庫。要讓還原演練用權限較小的角色連正式資料庫時，可以另建一個角色，給它 `restore_markers` 的寫入權限與 `GRANT EXECUTE ON FUNCTION pg_switch_wal()`（`pg_switch_wal()` 預設只有 superuser 能執行；依 PostgreSQL 文件 System Administration Functions，沒有實跑），升級預演的 `PGUSER` 則在 cron 那一行另外設成 superuser 的名字（寫法在〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉）。
- `PG_BIN`：還原用的執行檔，大版本要跟正式叢集相同，資料目錄只能由同一個大版本的 PostgreSQL 啟動。`OLD_BIN` 與 `NEW_BIN` 是升級預演用的舊版與新版執行檔；還沒有計畫升級、主機上沒有新版執行檔時，只排還原演練。Debian 系的新版執行檔來自 PostgreSQL 官方的 apt 套件庫（apt.postgresql.org）的 `postgresql-17` 套件；裝這個套件時 Debian 的 `postgresql-common` 預設會另建一個 17 版的叢集並啟動它，預演只用它的執行檔，那個叢集可以停掉（依 postgresql-common 的說明，沒有實跑）。
- `BACKUP_ROOT`：產生 base backup 的排程寫入的上層目錄，兩邊要指到同一個位置。`WAL_ARCHIVE`：`archive_command` 複製 WAL 檔的目錄，要跟正式叢集設定裡寫的那一個相同。
- `DRILL_ROOT`：演練專用的目錄。還原演練在每次還原之前刪掉上一次留下的 `$DRILL_ROOT/last`，排程另外在這裡更新 `last-ok`；這兩個名字以外的檔案不放進來。它要放得下一份完整的 base backup，加上還原期間從 archive 取回的 WAL，而且不放在正式叢集的資料目錄與 `pg_wal` 所在的檔案系統：同一個檔案系統時，`cp -R` 寫滿磁碟會讓正式叢集寫不了 WAL，PostgreSQL 文件〈Disk Full Failure〉寫明這時資料庫可能 panic 並停下。還原副本與升級預演的 Unix socket 檔建在 `$DRILL_ROOT/last` 底下，檔名是 `.s.PGSQL.<埠號>`，整條路徑超過作業系統的上限（macOS 是 103 bytes，Linux 是 107 bytes）時還原副本啟動失敗，所以 `DRILL_ROOT` 要設成短的路徑。
- `DRILL_HEARTBEAT_URL`：心跳服務給的 ping 網址。`hc-ping.com` 是 Healthchecks.io 的網址，用別家服務時換成那一家給的整條網址；它的作用寫在〈每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測〉。

在 macOS 上做實驗時，這次的做法是另外用 Homebrew 的 16 版建一個叢集當成正式叢集，下文稱為實驗叢集；17 版只用它的執行檔、不啟動服務。下面是這次實跑的起手步驟，實驗目錄用 `mktemp` 建在 `/tmp` 底下，讓 socket 路徑夠短；`lab_admin` 是這次 `initdb` 時取的 superuser 名稱，`port = 5433` 避開本機可能已經在用的 5432，`-E UTF8 --locale=en_US.UTF-8` 是這次取的 encoding 與 locale，這幾個值都沒有比較其他值：

```bash
brew install postgresql@16 postgresql@17
LAB=$(mktemp -d /tmp/pglab.XXXX)
/opt/homebrew/opt/postgresql@16/bin/initdb -D "$LAB/prod" -U lab_admin -E UTF8 --locale=en_US.UTF-8
mkdir -p "$LAB/wal" "$LAB/bk" "$LAB/dr"
cat >>"$LAB/prod/postgresql.conf" <<CONF
listen_addresses = ''
unix_socket_directories = '$LAB'
port = 5433
archive_mode = on
archive_command = 'test ! -f $LAB/wal/%f && cp %p $LAB/wal/%f'
CONF
/opt/homebrew/opt/postgresql@16/bin/pg_ctl -D "$LAB/prod" -l "$LAB/prod.log" -w start
/opt/homebrew/opt/postgresql@16/bin/createdb -h "$LAB" -p 5433 -U lab_admin appdb
export PGHOST="$LAB" PGPORT=5433 PGUSER=lab_admin PGDATABASE=appdb
export PG_BIN=/opt/homebrew/opt/postgresql@16/bin OLD_BIN=/opt/homebrew/opt/postgresql@16/bin NEW_BIN=/opt/homebrew/opt/postgresql@17/bin
export BACKUP_ROOT="$LAB/bk" WAL_ARCHIVE="$LAB/wal" DRILL_ROOT="$LAB/dr"
```

接著照上面的順序建 `restore_markers`、用 `-c fast` 那一條做第一份 base backup，就能手動跑 `restore-drill.sh` 與 `upgrade-rehearsal.sh`。不論哪一種環境，第一份 base backup 要在確認歸檔生效之後才做：歸檔開始之前做的備份，之後的 WAL 不在 archive 裡，還原演練選到它時印 `FAIL ... start:`。

## 還原演練腳本：在隔離的目錄裡還原到剛寫下的 marker

`restore-drill.sh` 在正式資料庫寫下 marker，把最新的 base backup 複製到 `$DRILL_ROOT/last`，用 WAL archive 重放到兩筆 marker 之間的目標時間（target time），再查 marker 在不在：

```bash
#!/usr/bin/env bash
# restore-drill.sh：把最新的 base backup 加上 WAL archive 還原到這次演練寫下的 marker，
# 在隔離的目錄裡驗證 marker 在、marker 之後的寫入不在，印一行 OK 或 FAIL。
# 正式資料庫的連線由 PGHOST、PGPORT、PGUSER、PGDATABASE 指定。
set -euo pipefail

PG_BIN="${PG_BIN:?跟正式資料庫同一個大版本的執行檔目錄}"
BACKUP_ROOT="${BACKUP_ROOT:?base backup 的上層目錄}"
WAL_ARCHIVE="${WAL_ARCHIVE:?archive_command 寫入的目錄}"
DRILL_ROOT="${DRILL_ROOT:?演練專用的目錄}"
DRILL_PORT="${DRILL_PORT:-5499}"
ARCHIVE_WAIT="${ARCHIVE_WAIT:-300}"
RECOVERY_TIMEOUT="${RECOVERY_TIMEOUT:-3600}"
BACKUP_MAX_AGE="${BACKUP_MAX_AGE:-26}"

started=$(date +%s)
marker="drill-$(date -u +%Y%m%dT%H%M%SZ)"
work="$DRILL_ROOT/last"
fail() { echo "FAIL $marker $1"; exit 1; }
trap 'echo "FAIL $marker line:$LINENO"' ERR
# 任何一步失敗而結束時，還原副本還在跑的話把它關掉
trap '"$PG_BIN/pg_ctl" -D "$work/data" status >/dev/null 2>&1 && "$PG_BIN/pg_ctl" -D "$work/data" -m fast -s stop' EXIT

# 在正式資料庫寫兩筆 marker：target 取第一筆 commit 之後的時間，第二筆在 target 之後
target=$("$PG_BIN/psql" -XAtq -v ON_ERROR_STOP=1 \
  -c "INSERT INTO restore_markers(marker) VALUES ('$marker')" \
  -c "SELECT clock_timestamp()" \
  -c "INSERT INTO restore_markers(marker) VALUES ('$marker-after')")

# 關掉目前的 WAL 檔，等它出現在 archive：還原要用到它
seg=$("$PG_BIN/psql" -XAtq -c "SELECT pg_walfile_name(pg_switch_wal())")
for _ in $(seq 1 "$ARCHIVE_WAIT"); do [ -f "$WAL_ARCHIVE/$seg" ] && break; sleep 1; done
[ -f "$WAL_ARCHIVE/$seg" ] || fail "wal-not-archived:$seg"
wal_wait=$(( $(date +%s) - started ))

# 上一次演練留下的還原副本換成這一次的
latest=$(ls -1d "$BACKUP_ROOT"/base-* 2>/dev/null | sort | tail -n 1) || true
[ -n "$latest" ] || fail "no-base-backup:$BACKUP_ROOT"
# 最新的 base backup 超過 BACKUP_MAX_AGE 小時，代表產生備份的排程停了
fresh=$(find "$latest" -maxdepth 0 -mmin -$(( BACKUP_MAX_AGE * 60 )))
[ -n "$fresh" ] || fail "stale-base-backup:$(basename "$latest")"
rm -rf -- "${work:?}"
mkdir -p "$work"
cp -R "$latest" "$work/data"
chmod 700 "$work/data"
# 設定檔放在資料目錄以外時（Debian 系的套件）：還原副本不能低於正式叢集的幾個參數從 pg_control 讀
if [ ! -f "$work/data/postgresql.conf" ]; then
  LC_ALL=C "$PG_BIN/pg_controldata" "$work/data" | awk -F': *' '
    /^max_connections setting/      { print "max_connections = " $2 }
    /^max_worker_processes setting/ { print "max_worker_processes = " $2 }
    /^max_wal_senders setting/      { print "max_wal_senders = " $2 }
    /^max_prepared_xacts setting/   { print "max_prepared_transactions = " $2 }
    /^max_locks_per_xact setting/   { print "max_locks_per_transaction = " $2 }' >"$work/data/postgresql.conf"
fi
[ -f "$work/data/pg_hba.conf" ] || echo "local all all trust" >"$work/data/pg_hba.conf"
[ -f "$work/data/pg_ident.conf" ] || : >"$work/data/pg_ident.conf"
cat >>"$work/data/postgresql.auto.conf" <<CONF
listen_addresses = ''
unix_socket_directories = '$work'
unix_socket_permissions = 0700
port = $DRILL_PORT
archive_mode = off
max_logical_replication_workers = 0
shared_buffers = '128MB'
huge_pages = 'try'
lc_messages = 'C'
restore_command = 'cp $WAL_ARCHIVE/%f %p'
recovery_target_time = '$target'
recovery_target_action = 'promote'
CONF
touch "$work/data/recovery.signal"

"$PG_BIN/pg_ctl" -D "$work/data" -l "$work/restore.log" -w -t "$RECOVERY_TIMEOUT" -s start || fail "start:$work/restore.log"
in_recovery() { "$PG_BIN/psql" -h "$work" -p "$DRILL_PORT" -XAtq -c 'SELECT pg_is_in_recovery()' 2>/dev/null; }
for _ in $(seq 1 "$RECOVERY_TIMEOUT"); do
  [ "$(in_recovery)" = f ] && break
  "$PG_BIN/pg_ctl" -D "$work/data" status >/dev/null || fail "start:$work/restore.log"
  sleep 1
done
[ "$(in_recovery)" = f ] || fail "recovery-timeout:$work/restore.log"

got=$("$PG_BIN/psql" -h "$work" -p "$DRILL_PORT" -XAtq -c \
  "SELECT count(*) FILTER (WHERE marker = '$marker'), count(*) FILTER (WHERE marker = '$marker-after') FROM restore_markers")
"$PG_BIN/pg_ctl" -D "$work/data" -m fast -s stop
[ "$got" = "1|0" ] || fail "validation:$got"

echo "OK $marker backup=$(basename "$latest") target=$target wal_wait=${wal_wait}s duration=$(( $(date +%s) - started ))s"
```

腳本裡每一段的作用，以及那一段出錯時看到什麼：

1. **兩筆 marker 夾住 target time**：`psql` 把每個 `-c` 的 SQL 各自當成一個 transaction 執行、依序 commit。`psql` 帶 `-X` 時不讀使用者的 `.psqlrc`，帶 `-A -t` 時只印值、不印欄名與框線，帶 `-q` 時不印 `INSERT` 的回應，所以 `target` 只拿到 `SELECT` 印出的那一個時間，後面驗證用的 `[ "$got" = "1|0" ]` 也靠 `-A -t` 的格式才比對得上；帶 `-v ON_ERROR_STOP=1` 時，任何一個 `-c` 失敗 `psql` 就以非零結束。腳本取 `$marker` 那一筆 commit 之後的 `clock_timestamp()` 當 target，`$marker-after` 那一筆在 target 之後才 commit。還原停在 target time 時，target 之前的 `$marker` 在、target 之後的 `$marker-after` 不在，驗證的期待值是 `1|0`；只寫 target 之前那一筆的話，重放越過 target 才停下的還原也會通過驗證。

   `$marker-after` 另外保證 target 之後至少有一筆 commit。PostgreSQL 重放到 commit 時間晚於 target 的第一筆 commit 記錄時，才判定已經到了 target 而停下；正式資料庫寫入頻繁時，這一筆多半是別的 transaction，正式資料庫在 target 之後沒有其他寫入時，這一筆就是 `$marker-after`。target 之後一筆 commit 都沒有的話，PostgreSQL 把 archive 裡的 WAL 讀完也找不到這樣一筆，還原以「recovery ended before configured recovery target was reached」結束。target 不取 marker 的 `created_at` 的原因（`recovery_target_time` 比對的是 commit 時間）寫在 [PostgreSQL PITR Restore Drill](/backend/01-database/vendors/postgresql/hands-on/pitr-restore-drill/) 的〈Prepare Recovery Point〉。
2. **關掉目前的 WAL 檔，等它歸檔**：marker 的 WAL 記錄寫在目前還沒寫滿的 WAL 檔裡，而 PostgreSQL 的 archiver 只把寫滿的 WAL 檔交給 `archive_command`，所以腳本用 `pg_switch_wal()` 關掉這個檔，`pg_walfile_name()` 取出它的檔名，再等它出現在 archive。沒等到就還原的話，重放會在 marker 之前用完 archive 裡的 WAL。等待的上限 `ARCHIVE_WAIT`（預設 300 秒）是這次取的值：本機目錄的複製在一秒內完成，歸檔本來就積壓、或 `archive_command` 複製到掛載的網路磁碟比較慢時要拉長。腳本用 `[ -f "$WAL_ARCHIVE/$seg" ]` 檢查，所以 `WAL_ARCHIVE` 要是演練主機看得到、檔名照 `%f` 原樣保存的目錄；archive 放在物件儲存或壓縮過檔名時，這一段要換掉（開場寫到的 pgBackRest、WAL-G 那一句）。從寫 marker 到等到這個檔的秒數印在輸出的 `wal_wait`。等不到時印 `FAIL ... wal-not-archived:<檔名>`，成因的分法寫在下面的原因字串表。
3. **複製最新的 base backup**：`rm -rf` 刪掉上一次的還原副本，`cp -R` 複製這一次的 base backup。腳本用 `chmod 700` 把資料目錄的權限設成只有擁有者能讀寫，因為權限比 `0750` 寬時 PostgreSQL 拒絕啟動，而 `cp` 複製出來的目錄權限取決於來源目錄的權限與執行者的 umask，腳本不依賴這兩者。找不到任何 `base-*` 目錄時印 `FAIL ... no-base-backup:`，最新的那一份比 `BACKUP_MAX_AGE` 舊時印 `FAIL ... stale-base-backup:`，兩者代表的狀態在下面的原因字串表。
4. **設定檔放在資料目錄以外時補上的檔**：Debian 系的套件把設定檔放在資料目錄以外，base backup 裡沒有 `postgresql.conf`、`pg_hba.conf` 與 `pg_ident.conf`，PostgreSQL 找不到前兩個檔時拒絕啟動，所以腳本在缺檔時補上。補上的 `postgresql.conf` 只有五行：archive recovery 要求還原副本的 `max_connections`、`max_worker_processes`、`max_wal_senders`、`max_prepared_transactions`、`max_locks_per_transaction` 不低於正式叢集，低於時還原副本以「insufficient parameter settings」結束；base backup 裡的 `pg_control` 記著正式叢集的這五個值，腳本用 `pg_controldata` 讀出來寫進去，`LC_ALL=C` 讓 `pg_controldata` 印英文欄名，`awk` 才比對得到。其餘設定是預設值加上腳本附加到 `postgresql.auto.conf` 的設定。這次把實驗叢集的 `max_connections` 設成 150 實跑：空的 `postgresql.conf` 啟動時，log 的 DETAIL 是 `max_connections = 100 is a lower setting than on the primary server, where its value was 150.`（那一次的還原副本沒有 `lc_messages = 'C'`，log 依系統語系印成中文，這裡寫的是英文原文），還原副本停下；用 `pg_controldata` 補的版本印 `OK`。`pg_hba.conf` 只有一行，讓經由 Unix socket 的連線不驗證密碼（`trust`），能連到 socket 的人由附加設定裡的 `unix_socket_permissions = 0700` 限定為執行演練的作業系統使用者。腳本不複製 `/etc/postgresql/` 底下的設定檔，因為 Debian 的 `postgresql.conf` 裡的 `data_directory` 指向正式叢集的資料目錄。正式叢集靠 `shared_preload_libraries` 載入 extension 時，補上的 `postgresql.conf` 沒有這一行，處置寫在〈附加到還原副本 `postgresql.auto.conf` 的設定〉表下的 `shared_preload_libraries` 那一段。這個補檔的分支在這次的 macOS 環境刪掉 base backup 裡的設定檔實跑過，Debian 主機本身沒有實跑。
5. **附加到還原副本 `postgresql.auto.conf` 的設定**：設定檔放在資料目錄裡的佈局（Homebrew 與從原始碼編譯的預設），base backup 帶著正式叢集的設定檔，還原副本照原樣啟動的話，會跟正式叢集聽同一個位置、把 WAL 歸檔到同一個 archive。PostgreSQL 先讀 `postgresql.conf`、再讀 `postgresql.auto.conf`，後讀的設定會蓋過前面的同名設定，所以腳本把下表的設定附加在檔尾：

   | 設定                              | 控制什麼                                                    | 預設值與它服務的情境                                                                                                                                                                          | 這次的值與理由                                                                                                                                                             |
   | --------------------------------- | ----------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
   | `listen_addresses`                | 在哪些網路介面上接受 TCP 連線                               | `localhost`：只接受本機的 TCP 連線，服務的是應用程式與資料庫在同一台主機、不必對外開放的安裝（從機制推論；PostgreSQL 文件 Connections and Authentication 一章的條目沒有說明預設值服務的情境） | 空字串：不開任何 TCP 埠，只能經由演練目錄裡的 Unix socket 連進來，設定了正式資料庫位址的應用程式連不到還原副本                                                             |
   | `unix_socket_directories`         | Unix socket 檔放在哪個目錄                                  | 編譯時決定（Homebrew 是 `/tmp`，Debian 系的套件是 `/var/run/postgresql`），讓本機的用戶端不指定位置也找得到（從機制推論，同一章）                                                             | `$DRILL_ROOT/last`：要連還原副本的人必須明確指定這個目錄                                                                                                                   |
   | `unix_socket_permissions`         | Unix socket 檔的權限                                        | `0777`：任何本機使用者都連得到 socket，再由 `pg_hba.conf` 決定准不准，服務的是本機有多個作業系統使用者要連資料庫的安裝（從機制推論，同一章）                                                  | `0700`：只有執行演練的作業系統使用者連得到還原副本；還原副本裡是正式資料庫的資料，腳本補的 `pg_hba.conf` 又不驗證密碼，連線的人由這一項限定                                |
   | `port`                            | 連線埠，也決定 socket 檔的名字                              | `5432`：用戶端不指定埠就連得到（從機制推論，同一章）                                                                                                                                          | `DRILL_PORT`（預設 5499）：跟正式叢集在同一台主機上時不衝突                                                                                                                |
   | `archive_mode`                    | 寫滿的 WAL 檔要不要交給 `archive_command`                   | `off`；設定檔在資料目錄裡的佈局，還原副本從 base backup 繼承了正式叢集的 `on`                                                                                                                 | `off`：還原副本的時間線不寫進正式的 archive，理由寫在表下                                                                                                                  |
   | `max_logical_replication_workers` | logical replication 的 subscriber 最多啟動幾個 apply worker | `4`：讓 subscriber 啟動 apply worker 套用 publisher 的變更（從機制推論）                                                                                                                      | `0`：正式叢集是 subscriber 時，還原副本 promote 之後不啟動 apply worker，不會拿正式叢集的 subscription 去連 publisher、用到同一個 replication slot（從機制推論，沒有實跑） |
   | `shared_buffers`、`huge_pages`    | 共用記憶體的大小、要不要用 huge page                        | `128MB`、`try`（文件沒有說明這兩個預設值服務的情境，查過 Resource Consumption 一章）；設定檔在資料目錄裡的佈局，還原副本繼承正式叢集的值                                                      | `128MB`、`try`：跟正式叢集在同一台主機時，不讓還原副本再佔一份正式叢集大小的記憶體，huge page 只預留了一份時也啟動得了                                                     |
   | `lc_messages`                     | log 與錯誤訊息的語言                                        | 取 `initdb` 時的語系，或設定檔沒寫時取執行環境的語系                                                                                                                                          | `C`：log 一律是英文，原因字串表裡引的訊息比對得到                                                                                                                          |
   | `restore_command`                 | recovery 時怎麼從 archive 取回一個 WAL 檔                   | 空字串；有 `recovery.signal` 的還原（archive recovery）一定要設定它，空字串只適用於不從 archive 取 WAL 的啟動                                                                                 | 從 `WAL_ARCHIVE` 複製；archive 在遠端時換成對應的取回指令，這種組合沒有實跑                                                                                                |
   | `recovery_target_time`            | 重放到哪個時間點為止                                        | 沒有設定：重放到 archive 裡最後一筆 WAL，服務的是還原到最新狀態的情形（從機制推論）                                                                                                           | marker 夾住的 target time                                                                                                                                                  |
   | `recovery_target_action`          | 重放到 target 之後做什麼                                    | `pause`：停在 recovery 狀態等人執行 `pg_wal_replay_resume()`，PostgreSQL 文件寫明這個設定的用途是讓人先查詢資料、確認這個時間點是不是要的還原點                                               | `promote`：結束 recovery、開始接受寫入；腳本沒有人在旁邊確認，停在 `pause` 時它等不到 recovery 結束，升級預演也要一個能正常關機的叢集                                      |

   還原副本 promote 之後，PostgreSQL 替它開一條新的時間線（timeline）；`archive_mode` 留著 `on` 的話，還原副本會把新時間線的 history 檔與 WAL 歸檔進正式的 archive。之後真正要還原時，`recovery_target_timeline` 的預設值 `latest` 讓 PostgreSQL 選 archive 裡最新的時間線，也就是還原副本開的那一條。用演練之後才做的 base backup 還原時，演練的時間線在這份備份之前就分岔，PostgreSQL 拒絕啟動。用演練之前的 base backup 還原時，PostgreSQL 重放的是演練時間線上的 WAL，而那條時間線只有演練那幾秒的 WAL：指定了演練之後的 target 時，重放到時間線結尾也到不了 target，以 `recovery ended before configured recovery target was reached` 拒絕啟動；沒有指定 target、還原到最新時，還原出來的資料庫沒有演練之後正式叢集的寫入。這幾種結果都是從機制推論的（依 PostgreSQL 文件 Continuous Archiving 一章的時間線說明），沒有實跑。

   上表的設定擋的是連進還原副本的連線與送進 archive 的 WAL；還原副本 promote 之後自己往外做的事要另外擋。logical replication 的 apply worker 由 `max_logical_replication_workers = 0` 擋下。`shared_preload_libraries` 在三個地方要處置，處置相同：設定檔在資料目錄裡的佈局，還原副本繼承正式叢集的值；設定檔在資料目錄以外的佈局，補上的 `postgresql.conf` 沒有這一行；升級預演的新叢集是只有預設設定的 `initdb`，也沒有這一行。正式叢集靠它預先載入的 extension 是還原與升級要用到的（還原副本與新叢集少了它，用到它的資料表讀不出來，或預演在檢查階段失敗），所以三處都要有這一行：附加設定的 heredoc 加 `shared_preload_libraries = '<值>'`，新叢集在 `initdb` 之後把同一行寫進它的 `postgresql.conf`。`<值>` 取正式叢集的值，再拿掉 `pg_cron` 這類會在叢集開始接受寫入之後自己執行排程工作的 extension：還原副本 promote 之後，以及升級預演為了 `vacuumdb` 啟動新叢集之後，排程的工作（例如經由 `dblink` 寫外部系統）都會跑一次。`pg_cron` 的排程表本身是一般的資料表，拿掉 extension 不影響驗證。以上都是從機制推論的（`pg_cron` 的 launcher 在 recovery 結束之後才啟動，依 pg_cron 原始碼 `src/pg_cron.c`），沒有實跑。

   `recovery.signal` 這個空檔讓 PostgreSQL 以「還原到 target」的模式啟動；沒有它時，上面幾個 recovery 設定不會生效，還原副本會以 base backup 結束時的狀態啟動。
6. **等 recovery 結束**：`pg_ctl -w` 在還原副本開始接受連線時就返回，而還原副本在重放到一致狀態（consistent recovery state：資料檔已經重放到 base backup 結束的位置，可以安全地讀）之後就接受唯讀連線，這時還沒重放到 target。所以腳本另外輪詢 `pg_is_in_recovery()`，等它變成 `f`。這一段的時間隨 base backup 之後累積的 WAL 量增加，是輸出裡 `duration` 的主要部分。還原副本在 `pg_ctl` 返回之前或輪詢途中停掉時，印 `FAIL ... start:<restore.log 的路徑>`，原因寫在那份 log 裡；WAL archive 缺一段時是哪一種停法，寫在〈還原演練在 WAL archive 缺一段時印出的結果〉。`RECOVERY_TIMEOUT`（預設 3600 秒，這次取的值）用在兩段：`pg_ctl -w -t` 最多等這麼久讓還原副本開始接受連線，之後的輪詢再最多跑這麼多次（每次一秒加上查詢的時間），所以最長的等待是它的兩倍多。`pg_ctl` 先等完時（還原副本到達一致狀態之前就用完等待時間），`pg_ctl` 以非零結束而還原副本仍在背景重放，腳本印的也是 `start:`（依 PostgreSQL 文件 pg_ctl 的 `-t` 說明，沒有實跑）；輪詢到上限還在 recovery 時印 `FAIL ... recovery-timeout:<restore.log 的路徑>`。上限要大於近幾週 `duration` 的最大值，再留給資料量成長的空間；設得太小，正常的演練也會印 `recovery-timeout`，設得太大，重放卡住時要等更久才收到通知。沒有這一項時，逾時的腳本會在還沒重放完的還原副本上查 marker，得到的 `0|0` 跟重放停錯位置分不開。
7. **驗證與輸出**：腳本先把還原副本關掉，再判斷驗證結果。驗證結果不是 `1|0` 時印 `FAIL ... validation:<值>`。用 `fail` 印出原因的步驟以外失敗時（例如連不上正式資料庫），ERR 的 `trap` 印 `FAIL ... line:<行號>`。腳本因為任何一種失敗結束時，EXIT 的 `trap` 檢查還原副本還在不在跑，在跑就用 `pg_ctl -m fast`（中斷現有連線、正常關機）把它關掉：留著的還原副本會佔住 `DRILL_PORT`，下一次演練的 `rm -rf` 也會刪到執行中的資料目錄。

`restore-drill.sh` 的 `FAIL` 之後的原因字串與它代表的狀態：

| 原因字串                      | 代表的狀態                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `wal-not-archived:<檔名>`     | 剛寫滿的 WAL 檔沒有在 `ARCHIVE_WAIT` 秒內出現在 archive，在正式叢集依序查得出成因：`SHOW archive_mode` 印出 `off` 時，歸檔沒有生效（改了設定而沒有重啟）；`pg_stat_archiver` 的 `last_archived_wal` 已經是這個檔名或更後面的檔時，歸檔正常，是 `WAL_ARCHIVE` 跟 `archive_command` 寫入的位置或檔名對不上；`last_archived_wal` 還在前面、`pg_wal/archive_status/` 底下堆著 `.ready` 檔時，歸檔慢或積壓；`failed_count` 在增加，是 `archive_command` 正在失敗重試，[PostgreSQL PITR + WAL archiving：從 base backup 到 point-in-time recovery 的完整鏈](/backend/01-database/vendors/postgresql/pitr-wal-archiving/) 的〈WAL archive 積壓、primary disk 壓力〉寫這一種；`failed_count` 沒有增加、檔案卻沒有進 archive，是 `archive_command` 回報成功而沒有寫入，同一篇的〈archive_command 靜默失敗〉寫這一種 |
| `no-base-backup:<目錄>`       | `BACKUP_ROOT` 底下沒有任何 `base-*` 目錄，從來沒有產生過備份，或兩邊的 `BACKUP_ROOT` 不一致                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `stale-base-backup:<目錄名>`  | 最新的 `base-*` 比 `BACKUP_MAX_AGE` 舊，產生 base backup 的排程停了                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `start:<log 路徑>`            | 還原副本啟動失敗，或在重放途中停掉；log 裡是 `recovery ended before configured recovery target was reached` 時，archive 在 base backup 之後缺了一段；是 `insufficient parameter settings` 時，還原副本的參數低於正式叢集；`/var/log/pg-drill.log` 在 `FAIL` 上方是 `server did not start in time` 時，`pg_ctl` 等到了 `RECOVERY_TIMEOUT` 而還原副本還在背景重放，處置跟 `recovery-timeout` 相同                                                                                                                                                                                                                                                                                                                                                                                                            |
| `recovery-timeout:<log 路徑>` | 到了 `RECOVERY_TIMEOUT` 還原副本還在 recovery：要重放的 WAL 比上限能處理的多；log 裡有 `insufficient parameter settings` 與 `recovery has paused` 時，是正式叢集在這份 base backup 之後調高了上面那五個參數，還原副本重放到那裡就暫停（依 PostgreSQL 文件 Hot Standby 一章，沒有實跑）                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `validation:0\|0`             | 重放停在 `$marker` 之前，或 `recovery.signal` 沒有生效、還原副本以 base backup 結束時的狀態啟動                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `validation:1\|1`             | recovery 有進行而重放過了 target，`recovery_target_time` 沒有生效                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `line:<行號>`                 | 上面幾種以外的步驟失敗，例如連不上正式資料庫；stderr 有那個指令自己的錯誤訊息                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |

`restore.log` 在 `$DRILL_ROOT/last` 底下，下一次還原演練開始時連同還原副本一起被刪，所以 `FAIL` 之後要在下一次排程之前讀完或另存；`/var/log/pg-drill.log` 不在那裡，不會被刪。

這次實跑的輸出：

```text
OK drill-20261208T085542Z backup=base-20261208T085541Z target=2026-12-08 16:55:42.880052+08 wal_wait=1s duration=3s
```

`backup` 是這次用的 base backup，`target` 是 marker 夾住的時間，`wal_wait` 是從寫 marker 到 WAL 檔出現在 archive 的秒數，`duration` 是從寫 marker 到驗證完成的秒數。`target` 的時區取正式資料庫連線的 `TimeZone` 設定（實跑的叢集是 UTC+8，所以帶 `+08`）；值本身帶著時差，換算不會有歧義，要跟 PITR Restore Drill 那一篇一樣記成 UTC 時，在取 `target` 的那一個 `psql`（`target=$(…)` 那一行）前面加 `PGTZ=UTC`。這一次的秒數來自幾百筆資料的實驗叢集；正式資料庫的 `duration` 隨 base backup 的大小與它之後累積的 WAL 量增加。

[PostgreSQL PITR Restore Drill](/backend/01-database/vendors/postgresql/hands-on/pitr-restore-drill/) 的〈RPO / RTO Evidence〉把 Restore duration 定義成從開始還原算到 validation query 通過，業務資料的檢查包含在 validation query 裡，smoke test 另記一列。`duration` 多了 `wal_wait` 那一段，少了業務資料的檢查，所以拿每週的值當 Restore duration 的實測時，用 `duration` 減掉 `wal_wait`，再加上業務資料檢查的時間。這樣算出來的是下限：演練排在備份之後兩個多小時，重放的是一天裡最少的 WAL 量，而且 base backup 在本機磁碟；事故發生在下一份備份之前時要重放接近一整天的 WAL，備份放在遠端時還要加上下載的時間。要量到最壞的情形，把演練排在下一份備份之前（例如 00:30），`RECOVERY_TIMEOUT` 照那時的 `duration` 重新訂。

還原副本的 `restore.log` 裡看得到重放停在哪裡（行首的時間戳記省略）：

```text
LOG:  starting point-in-time recovery to 2026-12-08 16:55:42.880052+08
LOG:  restored log file "000000010000000000000002" from archive
LOG:  restored log file "000000010000000000000003" from archive
LOG:  recovery stopping before commit of transaction 735, time 2026-12-08 16:55:42.880217+08
LOG:  selected new timeline ID: 2
```

`recovery stopping before commit of transaction 735` 那一行的 transaction 是 target 之後的 `$marker-after`：實驗叢集在 target 之後沒有其他寫入，所以 commit 時間晚於 target 的第一筆就是它，重放停在它之前。

每週的 `OK` 只代表還原演練驗到的那一段。還原演練每次只取最新的一份 base backup，重放這份備份開始之後到演練當下的 WAL，所以 `OK` 保證的是這一段的 archive 沒有缺口、這份備份還原得起來。更早的備份與它們之後的 WAL 沒有被重放過：週二的 archive 缺了一段、而週日的新備份在缺口之後時，週日照樣印 `OK`，要還原到週二之前的時間點卻會失敗。保留期內每一份備份與它之後的 archive 都要驗時，要另外輪流選用較舊的備份還原；13 版起的 `pg_verifybackup` 只檢查備份本身與備份期間的 WAL，驗不到備份之後的 archive 有沒有缺口（依 PostgreSQL 文件 pg_verifybackup 一頁，沒有實跑）。

出事時的還原跟還原演練另有幾處不同：要停在事故發生之前的時間點，選結束時間早於事故的那一份 base backup（不一定是最新的一份），用 `recovery_target_action = 'pause'` 停下來先查資料，不在正式資料庫寫 marker，資料目錄放哪裡與應用程式怎麼改連線也要另外決定。`restore-drill.sh` 裡〈複製最新的 base backup〉的複製與權限、〈附加到還原副本 `postgresql.auto.conf` 的設定〉表裡 `recovery_target_time` 與 `recovery_target_action` 以外的各列、〈等 recovery 結束〉可以沿用；要改的是選哪一份備份、〈兩筆 marker 夾住 target time〉的 target 取法與 `recovery_target_action` 的 `promote`。照字面在事故當下跑它，還原出來的是已經寫壞之後的狀態。

## 還原演練在 WAL archive 缺一段時印出的結果

WAL archive 缺了 base backup 之後的任何一段時，重放到缺口就停下，到不了 target，還原演練印 `FAIL`。這次在實驗叢集的 archive 上重現這個情形：base backup 的 `backup_label` 寫著它從 `000000010000000000000002` 開始，所以把 archive 裡緊接在後的 `000000010000000000000003` 移到別的目錄，再跑一次 `restore-drill.sh`（`pg_ctl` 依系統語系印出訊息，下面是英文語系的版本）：

```text
pg_ctl: could not start server
Examine the log output.
FAIL drill-20261208T085552Z start:/…/last/restore.log
```

`restore.log` 裡寫的是：

```text
LOG:  consistent recovery state reached at 0/2000100
FATAL:  recovery ended before configured recovery target was reached
```

還原副本重放完 base backup 自己帶的 WAL、到了一致的狀態，接著要從 archive 取 `000000010000000000000003` 時取不到，到不了 target，PostgreSQL 拒絕以這個狀態啟動。真正的還原也停在缺口，這份 base backup 只還原得到缺口之前，缺口之後的寫入都不在。缺口之後的時間點，要等 `archive_command` 恢復正常、而且有一份在恢復之後完成的 base backup，才還原得到；從缺口開始到那份新的 base backup 之間的任何時間點，用這一套備份都還原不回來。這次缺的那一段緊接在一致狀態之後，還原副本還沒開始接受連線就停下，所以由 `pg_ctl` 印出 `could not start server`；缺口離一致狀態遠時，`pg_ctl` 先返回成功，還原副本在輪詢途中停下，印出的原因字串同樣是 `start:`（從 `pg_ctl -w` 在還原副本接受連線時就返回推論，這種缺口沒有實跑）。

這個實驗讓 archive 實際缺了一段，只在實驗叢集上做。做完把檔案移回 archive，下一次還原演練就恢復 `OK`（這次移回之後實跑過）；沒有移回的話，從這份 base backup 開始的每一次還原演練與真正的還原都到不了缺口之後。

## 升級預演腳本：在還原副本上跑 pg_upgrade 與統計資訊重建

`upgrade-rehearsal.sh` 拿還原演練留下的還原副本當舊叢集，建一個新版本的空叢集，跑 `pg_upgrade` 的相容性檢查與實際升級，再重建統計資訊：

```bash
#!/usr/bin/env bash
# upgrade-rehearsal.sh：在 restore-drill.sh 留下的還原副本上跑一次大版本升級，
# 印一行 OK 或 FAIL，OK 帶 pg_upgrade 與重建統計資訊各花的時間。
# PGUSER 是舊叢集 initdb 時的 superuser；PGDATABASE 是要驗證的資料庫。
set -euo pipefail

OLD_BIN="${OLD_BIN:?舊版本的執行檔目錄}"
NEW_BIN="${NEW_BIN:?新版本的執行檔目錄}"
DRILL_ROOT="${DRILL_ROOT:?跟 restore-drill.sh 同一個目錄}"
PGUSER="${PGUSER:?舊叢集 initdb 時建立的 superuser}"
OLD_PORT="${DRILL_PORT:-5499}"
NEW_PORT=$((OLD_PORT - 1))

run="$DRILL_ROOT/last"
old="$run/data"
new="$run/new"
fail() { echo "FAIL upgrade $1"; exit 1; }
trap 'echo "FAIL upgrade line:$LINENO"' ERR
# 任何一步失敗而結束時，還在跑的舊叢集（還原副本）與新叢集都關掉
trap '"$OLD_BIN/pg_ctl" -D "$old" status >/dev/null 2>&1 && "$OLD_BIN/pg_ctl" -D "$old" -m fast -s stop
  "$NEW_BIN/pg_ctl" -D "$new" status >/dev/null 2>&1 && "$NEW_BIN/pg_ctl" -D "$new" -m fast -s stop' EXIT
[ -f "$old/PG_VERSION" ] && [ ! -e "$new" ] || fail "no-fresh-copy:$run"

# 新叢集用舊叢集的 encoding 與 locale 建立，從還原副本讀（新版本是 15 以下時 pg_upgrade 要求兩邊相同）
"$OLD_BIN/pg_ctl" -D "$old" -l "$run/old.log" -w -s start
read -r enc collate ctype < <("$OLD_BIN/psql" -h "$run" -p "$OLD_PORT" -d template1 -XAtq -F ' ' -c \
  "SELECT pg_encoding_to_char(encoding), datcollate, datctype FROM pg_database WHERE datname = 'template0'")
"$OLD_BIN/pg_ctl" -D "$old" -m fast -s stop
"$NEW_BIN/initdb" -D "$new" -U "$PGUSER" --encoding="$enc" --lc-collate="$collate" --lc-ctype="$ctype" >"$run/initdb.log" 2>&1

cd "$run" # pg_upgrade 要求目前的目錄可寫，delete_old_cluster.sh 寫在這裡
upgrade=("$NEW_BIN/pg_upgrade" -b "$OLD_BIN" -B "$NEW_BIN" -d "$old" -D "$new" -U "$PGUSER" -p "$OLD_PORT" -P "$NEW_PORT" --socketdir="$run")
"${upgrade[@]}" --check >"$run/check.log" || fail "check:$run/check.log"
t0=$(date +%s)
"${upgrade[@]}" --link >"$run/upgrade.log" || fail "upgrade:$run/upgrade.log"
t1=$(date +%s)

"$NEW_BIN/pg_ctl" -D "$new" -l "$run/new.log" -w -s \
  -o "-c listen_addresses='' -c unix_socket_directories='$run' -c port=$NEW_PORT" start
"$NEW_BIN/vacuumdb" -h "$run" -p "$NEW_PORT" --all --analyze-in-stages >"$run/analyze.log" 2>&1
t2=$(date +%s)
got=$("$NEW_BIN/psql" -h "$run" -p "$NEW_PORT" -XAtq -c "SELECT count(*) > 0 FROM restore_markers")
"$NEW_BIN/pg_ctl" -D "$new" -m fast -s stop
[ "$got" = t ] || fail "validation:$got"

echo "OK upgrade $(cat "$old/PG_VERSION")->$(cat "$new/PG_VERSION") pg_upgrade=$((t1 - t0))s analyze=$((t2 - t1))s"
```

升級預演在還原副本上升級，原因是還原副本的系統目錄（catalog）、資料型別與 extension 跟正式叢集在 target time 時相同，`pg_upgrade` 在舊叢集這一側檢查的就是正式叢集升級時會被檢查的內容，而正式叢集完全不受影響。新叢集這一側跟正式升級不完全相同：腳本的新叢集是只有預設設定的 `initdb`，正式升級時新叢集設好的 `shared_preload_libraries` 不在裡面，處置在還原演練腳本說明〈附加到還原副本 `postgresql.auto.conf` 的設定〉表下的 `shared_preload_libraries` 那一段。Debian 系的正式升級多半用 `pg_upgradecluster`，它另外搬移設定檔，而且預設的方法是 pg_dump 加還原（`-m dump`），不跑 `pg_upgrade`；正式升級要帶 `-m link` 或 `-m upgrade`，預演量到的 `pg_upgrade=` 秒數才對得上（依 Debian 的 pg_upgradecluster(1)，沒有實跑）。另一種做法是對還在運作的正式叢集直接跑 `pg_upgrade --check`（`pg_upgrade` 允許舊叢集執行中時只做檢查，依 PostgreSQL 文件 pg_upgrade 一頁，這種做法沒有實跑）：不需要還原副本與它的磁碟，維運的人拿到的只有相容性檢查的結果，量不到升級與重建統計資訊的時間，而這兩段時間是估算升級停機時間的材料。

每一段的作用與出錯時看到什麼：

1. **確認還原副本是新的**：`pg_upgrade` 帶 `--link` 時讓新叢集與舊叢集共用資料檔，並在連結資料檔時把舊叢集的 `global/pg_control` 改名為 `pg_control.old`，升級跑完之後舊版本就啟動不了這份還原副本；新叢集啟動過之後，把檔名改回來也不安全，因為兩邊共用的資料檔已經被新版本寫過。所以每一次升級預演要接在一次新的還原演練之後；`$DRILL_ROOT/last/new` 已經存在（這份還原副本已經用來做過一次升級預演）時印 `FAIL upgrade no-fresh-copy:<目錄>`。
2. **新叢集用舊叢集的 encoding 與 locale 建立**：`pg_upgrade` 16 版起會把舊叢集的 encoding 與 locale 設到新叢集（PostgreSQL 16 的 release note），升級目標是 16 以上時這一步可以省；15 以下的 `pg_upgrade` 要求兩邊相同，不同時在檢查階段停下。腳本保留這一步，讓 `NEW_BIN` 指向哪個版本都適用：把還原副本短暫啟動一次，用 `psql -F ' '`（欄位以空白分隔）從 `template0` 讀出這三個值，再用它們跑新版本的 `initdb`。`-U "$PGUSER"` 讓新叢集的初始 superuser 跟舊叢集同名，`pg_upgrade` 用同一個使用者連兩邊。升級目標是 18 以上時，`initdb` 預設開啟 data checksums，而 `pg_upgrade` 要求新舊叢集的 checksums 設定相同；舊叢集沒有開（`pg_controldata` 的 `Data page checksum version` 是 0）時，`initdb` 要加 `--no-data-checksums`，否則每週都在檢查階段印 `FAIL upgrade check:`（PostgreSQL 18 的 release note，沒有實跑）。
3. **`--check` 之後才 `--link`**：同一組參數先加 `--check`，`pg_upgrade` 只做相容性檢查、不改兩個叢集的資料（它在新叢集的目錄建 `pg_upgrade_output.d` 放 log）；通過之後才執行升級。檢查不通過時印 `FAIL upgrade check:<check.log 的路徑>`。`pg_upgrade` 依 `-p`、`-P` 與 `--socketdir` 讓升級期間啟動的新舊兩個 server 用演練目錄的 socket 與不同的埠，不碰到正式叢集；新叢集的埠取 `DRILL_PORT` 減一，那個埠在主機上已經有人用時，改 `NEW_PORT` 那一行。
4. **升級模式用 `--link`**：`pg_upgrade` 預設的模式是複製資料檔（`--copy`），升級之後舊叢集原封不動，留著回退的路，代價是磁碟要多一份資料、時間隨資料量增加；帶 `--link` 時用硬連結（hard link）取代複製，升級時間主要隨物件（資料表、索引）的數量增加，跟資料量的關係不大，代價是舊叢集不能再啟動。預演的還原副本用完就丟，所以用 `--link`；正式升級打算用 `--copy`，或檔案系統支援時的 `--clone` 時，把腳本裡 `"${upgrade[@]}" --link` 那一行的 `--link` 換成同一個模式，量到的時間才對得上（這兩種模式沒有實跑）。`--link` 與預設的複製模式在停機時間與硬體成本上的差別，在 [PostgreSQL major version upgrade（14 → 17）：upgrade audit、升級方法與故障演練](/backend/01-database/vendors/postgresql/major-version-upgrade/) 的〈Capacity / downtime trade-off〉。正式升級的 `pg_upgrade` 與 `vacuumdb` 帶 `--jobs` 平行處理時，預演也帶同樣的值，理由相同（`--jobs` 沒有實跑）。
5. **重建統計資訊**：升級目標是 17 以下時，`pg_upgrade` 不把查詢規劃器（planner）用的統計資訊帶到新叢集，`upgrade.log` 的結尾寫的是：

   ```text
   Optimizer statistics are not transferred by pg_upgrade.
   Once you start the new server, consider running:
       /opt/homebrew/opt/postgresql@17/bin/vacuumdb -U lab_admin --all --analyze-in-stages
   ```

   沒有統計資訊時，planner 選錯執行計畫，查詢變慢（major version upgrade 那一篇的〈`ANALYZE` 沒跑、production query 性能崩〉）。`vacuumdb` 帶 `--analyze-in-stages` 時分三輪由粗到細產生統計資訊，第一輪結束之後 planner 就有可用的統計資訊。腳本量的是三輪全部跑完的時間。18 版起 `pg_upgrade` 會把統計資訊帶過去（extended statistics 除外），`upgrade.log` 的結尾與建議的指令跟著不同，`vacuumdb` 也多了只補缺少的統計資訊的 `--missing-stats-only`；升級目標是 18 以上時，這一段的指令與 `analyze=` 量到的內容要照那一版的 release note 改（沒有實跑）。
6. **驗證與輸出**：在新叢集上查 `restore_markers` 有資料，確認升級之後資料讀得出來，再關掉新叢集。腳本因為失敗而結束時，EXIT 的 `trap` 關掉還在跑的舊叢集與新叢集：留著的話，它們會佔住 `DRILL_PORT` 與它減一的埠，下一次還原演練的 `rm -rf` 也會刪到執行中的資料目錄。

`upgrade-rehearsal.sh` 的 `FAIL upgrade` 之後的原因字串與它代表的狀態，log 都在 `$DRILL_ROOT/last` 底下，下一次還原演練開始時被刪：

| 原因字串                       | 代表的狀態                                                                                                                                                                           |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `no-fresh-copy:<目錄>`         | `$DRILL_ROOT/last` 沒有還原副本，或這份還原副本已經做過升級預演；前一次還原演練沒有成功，或排程沒有先跑還原演練                                                                      |
| `check:<check.log 的路徑>`     | 相容性檢查不通過，正式升級會停在同一項；`check.log` 寫出是哪一項，例子在〈升級預演在相容性檢查不通過時印出的結果〉                                                                   |
| `upgrade:<upgrade.log 的路徑>` | `--check` 通過而實際升級失敗，原因寫在 `upgrade.log` 與 `new/pg_upgrade_output.d` 底下的 log；這份還原副本的 `pg_control` 可能已經被改名，不能再拿來重試，下一次還原演練會換一份新的 |
| `validation:<值>`              | 升級完成，新叢集卻查不到 `restore_markers` 的資料（`f`），升級之後的資料要人工查                                                                                                     |
| `line:<行號>`                  | 上面幾種以外的步驟失敗；`initdb` 與 `vacuumdb` 的錯誤訊息不在 stderr，在 `initdb.log` 與 `analyze.log`，還原副本與新叢集的啟動錯誤在 `old.log` 與 `new.log`                          |

這次實跑的輸出：

```text
OK upgrade 16->17 pg_upgrade=4s analyze=1s
```

`pg_upgrade` 與 `analyze` 是兩段各自的秒數：`pg_upgrade` 從 `--check` 通過之後算到 `--link` 結束，不含 `--check`，因為正式升級時檢查可以在停機之前做；`analyze` 從新叢集啟動算到 `vacuumdb` 三輪跑完。實驗叢集只有幾張資料表與幾百筆資料，所以兩段都在幾秒內；正式資料庫的 `pg_upgrade` 秒數隨資料表與索引的數量增加，`analyze` 秒數隨資料量增加。升級的停機時間至少包含 `pg_upgrade` 那一段，加上統計資訊重建到查詢效能可以接受為止的時間；major version upgrade 那一篇的〈Capacity / downtime trade-off〉只把第一輪算進停機時間，`analyze` 是三輪的總和，所以它是統計資訊重建時間的上限。估算停機時間的人拿每週的值，讓估算跟著資料量更新。

## 升級預演在相容性檢查不通過時印出的結果

相容性檢查不通過時，`check.log` 寫出哪一項檢查失敗，以及列出問題物件的檔案在哪裡。這次在當成正式叢集的實驗叢集建了一張帶 `regproc` 欄位的資料表，跑一次還原演練之後再跑升級預演；做完之後 `DROP TABLE job_hooks`，下一次預演才恢復 `OK`：

```sql
CREATE TABLE job_hooks (id int, handler regproc);
```

```text
FAIL upgrade check:/…/last/check.log
```

`check.log` 裡失敗的那一段：

```text
Checking data type usage                                      failed check: Checking for reg* data types in user tables

Data type checks failed:
Your installation contains one of the reg* data types in user tables.
These data types reference system OIDs that are not preserved by
pg_upgrade, so this cluster cannot currently be upgraded.  You can
drop the problem columns and restart the upgrade.

A list of the problem columns is in the file:
    /…/last/new/pg_upgrade_output.d/20261208T155409.242/tables_using_reg.txt
```

那個檔案列出問題欄位所在的資料庫、資料表與欄位：

```text
In database: appdb
  public.job_hooks.handler
```

`regproc` 這類型別存的是系統 catalog 的 OID，而 `pg_upgrade` 不保留這些 OID，所以它拒絕升級帶這類欄位的叢集。正式升級會停在同一項檢查；改掉這個欄位（例如改存函式名稱的 `text`）是一次 schema 變更，屬於升級之前的 migration。升級預演每週在還原副本上跑，這類阻擋升級的物件在它被建立之後的下一次預演就出現在 `FAIL` 裡，不必等到升級當天。

`--check` 檢查的是 `pg_upgrade` 自己做得到的項目：資料型別、catalog 的一致性、新版本是否提供舊叢集用到的函式庫（library）。應用程式送出的 SQL 是否還能在新版本執行、設定參數的預設值改了什麼、extension 新版本的行為差異，由人讀版本說明（release note）判斷，屬於升級前的盤點，寫在 major version upgrade 那一篇的〈Upgrade audit〉。

## 每週排程還原演練與升級預演：失敗的通知與排程停掉的偵測

`restore-drill.sh` 與 `upgrade-rehearsal.sh` 先放到排程讀得到的位置、給執行權限，用排程的使用者手動跑一次，兩者都印 `OK` 之後才裝排程（Debian 系主機，以 root 執行；沒有實跑，`/usr/local/bin/` 是這次假設的安裝位置）：

```bash
install -m 755 restore-drill.sh upgrade-rehearsal.sh /usr/local/bin/
install -m 640 -g postgres pg-drill.env /etc/pg-drill.env
sudo -u postgres bash -c '. /etc/pg-drill.env && /usr/local/bin/restore-drill.sh && /usr/local/bin/upgrade-rehearsal.sh'
crontab -u postgres -e
```

`restore-drill.sh` 與 `upgrade-rehearsal.sh` 用同一行 cron 串起來，兩者都印 `OK` 才更新 `$DRILL_ROOT/last-ok` 的修改時間，並向演練主機以外的心跳服務送一次訊號。下面 `MAILTO` 之後的第一個排程是 base backup（產生方式與 `-c` 的選擇在〈還原演練與升級預演執行之前：WAL 歸檔、定期的 base backup 與演練專用的目錄〉），第二個是還原演練與升級預演，兩行裝在同一份 `postgres` 的 crontab，共用同一個 `MAILTO` 與同一份 log：

```text
MAILTO=<收失敗通知的信箱>
0 1 * * *  ( . /etc/pg-drill.env && d=$(date -u +\%Y\%m\%dT\%H\%M\%SZ) && "$PG_BIN/pg_basebackup" -D "$BACKUP_ROOT/partial-$d" -Fp -X stream && mv "$BACKUP_ROOT/partial-$d" "$BACKUP_ROOT/base-$d" ) >>/var/log/pg-drill.log 2>&1 || echo "pg-basebackup FAIL: see /var/log/pg-drill.log"
30 3 * * 0  ( . /etc/pg-drill.env && /usr/local/bin/restore-drill.sh && /usr/local/bin/upgrade-rehearsal.sh && touch "$DRILL_ROOT/last-ok" && curl -fsS -m 10 "$DRILL_HEARTBEAT_URL" ) >>/var/log/pg-drill.log 2>&1 || echo "pg-drill FAIL: see /var/log/pg-drill.log"
```

base backup 那一行裡，cron 把 crontab 指令部分的 `%` 換成換行，所以 `date` 的格式寫成 `\%`（Debian 12 上的實測在 [cron 交給工作的環境與手動執行的差別：PATH、SHELL、工作目錄、終端機與 crontab 的百分號](/linux/debug/cron-job-environment/) 的〈crontab 指令行裡的百分號：換成換行與第一個 % 之後的標準輸入〉）；`pg_basebackup` 寫進 `partial-` 開頭的目錄，成功之後 `mv` 改名成 `base-`；失敗時 `||` 之後的 `echo` 印出一行，cron 把它寄給 `MAILTO`。這一行沒有實跑，這次實跑的是直接執行 `-c fast` 那一條 `pg_basebackup`。

還原演練用權限較小的角色連正式資料庫、`PGUSER` 不是 superuser 時，升級預演那一段寫成 `PGUSER=<initdb 時的 superuser 名稱> /usr/local/bin/upgrade-rehearsal.sh`，只替升級預演換掉這個值（沒有實跑）。

`30 3 * * 0` 是每週日 03:30，這是這次假設的離峰時段，換成自己正式叢集的離峰時段：還原演練要在正式資料庫寫兩筆 marker、切換一次 WAL 檔，並從 archive 讀回最新 base backup 之後的全部 WAL。排在備份之後幾小時量到的是還原時間的下限，要量最壞的情形改排在下一份備份之前，取捨寫在〈還原演練腳本：在隔離的目錄裡還原到剛寫下的 marker〉實跑輸出之後 `duration` 的說明。每週一次是這次取的頻率：改成每天，archive 缺段或腳本失效最晚隔一天就被發現，付出的是每天一次的複製與重放 I/O，以及每天佔用 `DRILL_ROOT` 的時間；拉長到每月，I/O 少了，失效到被發現的時間也拉長到一個月。這一行裝在資料目錄擁有者（Debian 系是 `postgres`）的 crontab：`pg_ctl` 與 `initdb` 拒絕以 root 執行，還原副本的 socket 權限 `0700` 也只讓這個使用者連得到。

shell 把括號裡整串指令的輸出都寫進同一份 log；遇到 `&&` 時，前一個指令失敗就不執行下一個，所以還原演練失敗時升級預演不執行，升級預演只拿到還原成功的還原副本。`/var/log/pg-drill.log` 要是這個使用者寫得進去的路徑，換成自己的位置；`DRILL_HEARTBEAT_URL` 跟其他變數一起寫在 `/etc/pg-drill.env`。送心跳的 `curl -fsS -m 10` 裡 `-f`、`-m 10`、`-sS` 各自處理的失敗（網址打錯時伺服器回 404、心跳服務接受連線而不回應、進度表寫進 log）與在 Debian 12 上的實測，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/) 的〈排程本身停掉時的心跳：curl 的 -f、-m 10 與 -sS〉。這一行沒有實跑：這次的環境沒有裝排程，實跑的是括號裡 `curl` 之前的那一串指令，還原演練與升級預演都印 `OK`、`last-ok` 被更新。

失敗的通知與排程停掉的偵測分開做，因為兩者在 log 裡留下的紀錄不同：

- **腳本印 `FAIL`**：括號裡的指令以非零的 exit 結束，`||` 之後的 `echo` 執行。cron 依工作有沒有輸出決定寄不寄信，不看結束狀態（exit status）；括號的輸出已經轉向 log，所以只有失敗時 `echo` 印的那一行會被寄出。這個條件、主機寄不出信時信的去向，以及 log 目錄不存在時括號裡的指令不執行，在 Debian 12 上的實測在 cron 失敗通知那一篇的〈cron 寄信的條件與收件者：工作的輸出、結束狀態與 MAILTO〉〈主機寄不出信時信的去向：沒有 MTA 與 exim4 只投遞本機〉與〈只在失敗時寄一行的寫法：括號、`>>log 2>&1` 與 `|| echo`〉；這一篇的排程本身沒有實跑。`curl` 送不出心跳時同樣以非零結束、寄出這一行：這時 log 裡還原演練與升級預演都印了 `OK`，最後一行是 `curl` 的錯誤訊息，演練本身成功，要查的是演練主機到心跳服務的網路。改用 systemd timer 時，由 `OnFailure=` 把非零的 exit 轉成通知（沒有實跑）；`OnFailure=` 的寫法與推播到手機的做法在 [服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第一層：systemd 原生 `OnFailure` 鉤子（不裝額外服務）〉。
- **排程本身停掉**（crontab 被改掉、主機重灌、cron daemon 沒啟動、主機整台停掉）：腳本沒有執行，就不會印 `FAIL`，log 也不再增加，只有演練主機以外的服務發現得了這種情形。串接的最後一步用 `curl` 向演練主機以外的心跳服務送訊號，心跳服務的週期設 7 天、寬限設 1 天，超過沒收到訊號就通知。這個做法是 [Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/)；[服務掛了怎麼自動知道：從肉眼盯到主動告警](/linux/debug/service-failure-monitoring/) 的〈第三層：整台機器死掉怎麼辦（監控自己的盲點）〉寫的是另一種心跳：一個獨立的 systemd 計時器定時送出，心跳服務收到的訊號代表主機還在，不代表演練成功，所以這裡的心跳接在演練成功之後送；心跳服務的挑選條件與週期、寬限的設法在 [第三方心跳監看與外部探測服務：挑選條件、healthchecks 的 ping 與 /fail、Alertmanager 的接法與演練](/backend/04-observability/vendors/prometheus/external-heartbeat-and-probe-services/) 的〈心跳監看服務的挑選條件〉與〈healthchecks 的 ping 網址、週期、寬限與 /fail〉；這一步沒有實跑。心跳只在還原演練與升級預演都印 `OK` 時送出，所以收到心跳服務的通知時，成因也可能是腳本印了 `FAIL` 而失敗的信沒有寄到（主機寄不出信），先看 `/var/log/pg-drill.log` 的最後幾行，再查排程。演練主機本機上的檢查（例如本機監控代理定期跑的腳本）讀 `last-ok` 的修改時間；監控代理不讀 `/etc/pg-drill.env`，所以路徑寫成字面值，換成 env 檔裡 `DRILL_ROOT` 的值：

  ```bash
  find /srv/pg-drill/last-ok -mmin -11520 2>/dev/null | grep -q .
  ```

  `find` 帶 `-mmin -11520` 時選出修改時間在 11520 分鐘（8 天）以內的檔案，`grep -q .` 在 `find` 沒有選出任何檔案時以 exit 1 結束，`last-ok` 不存在時也一樣。8 天是每週一次的間隔加一天的寬限，排程改成每天時改成 `-2880`（2 天）。用分鐘而不用 `-mtime -8`，是因為 `-mtime` 把時間差換算成天數時，macOS 的 `find` 無條件進位、GNU `find` 捨去，同一個 `-8` 在兩邊差了一天（macOS 端照 `man find` 實跑過，GNU 端依 GNU findutils 的說明，沒有實跑）。這次實跑在 macOS 上把 `last-ok` 的修改時間分別改到 8.6 天前與 7.6 天前，這條指令依序以 exit 1 與 exit 0 結束；檔案不存在時以 exit 1 結束。這條檢查跑在演練主機上，主機整台停掉時它也跟著停，所以它是心跳以外的本機檢查，不取代心跳。

## 還原演練與升級預演降低與帶進的成本

[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的每一個成本面向上，還原演練與升級預演降低或帶進的項目如下：

| 成本面向       | 還原演練與升級預演帶來的變化                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 重複與遺忘成本 | 降低與帶進都有。降低：還原與升級的步驟寫在腳本裡，每週執行一次；PostgreSQL 的設定方式改了（例如 12 版拿掉 `recovery.conf`）、腳本因此失效時，下一次排程執行時腳本就印 `FAIL`，失效在平時就被發現。帶進：腳本自己要維護，PostgreSQL 換大版本時（例如 18 版起 `initdb` 預設開啟 checksums、`pg_upgrade` 改成帶著統計資訊）`restore-drill.sh` 與 `upgrade-rehearsal.sh` 要跟著改；每週的 `FAIL` 讓這項維護在平時就被發現，修腳本的工時仍然存在                                                                                                                                                                                                                                        |
| 可見性成本     | 降低：最新的 base backup 之後的 WAL archive 缺段、最新的 base backup 不能用或備份排程停了、有物件會擋下升級，原本要到還原或升級當天才看得到，現在還原演練與升級預演每週各印一行 `OK` 或 `FAIL`；排程停掉時，心跳服務收不到訊號而通知。marker 的驗證只確認還原停在 target，業務資料的不變量與應用程式的 smoke test 不在腳本裡，仍照 PITR Restore Drill 那一篇做                                                                                                                                                                                                                                                                                                                     |
| 知識成本       | 降低與帶進都有。降低：還原與升級在版本之間的差異（12 版起的 `recovery.signal`、16 版起 `pg_upgrade` 自己設 encoding、18 版起的 checksums 與統計資訊）寫在腳本與這篇的說明裡，讀的人不必自己從各版的 release note 找出來。帶進：讀懂腳本要懂 recovery 的幾個設定（腳本為什麼在還原副本關掉 `archive_mode`、`recovery_target_action` 為什麼改成 `promote`）。應用程式的 SQL 與設定預設值在新版本的差異不在腳本裡，仍在升級前的盤點裡由人讀 release note                                                                                                                                                                                                                              |
| 資源成本       | 帶進：`DRILL_ROOT` 要放一份完整的還原副本（base backup 的大小加上取回的 WAL）；複製 base backup 與重放 WAL 時的磁碟 I/O 與還原副本的記憶體，跟正式叢集在同一台主機時會跟正式叢集競爭同一組磁碟與記憶體，所以排在離峰時段、附加設定把 `shared_buffers` 壓小，或放在另一台主機                                                                                                                                                                                                                                                                                                                                                                                                       |
| 財務成本       | 帶進：演練放在另一台主機時，多一台主機與它的磁碟的費用；放在正式叢集的主機上時沒有新的帳單，代價記在資源成本                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| 等待成本       | 不適用：排程在離峰時段執行，沒有人要等它的結果才能繼續工作，結果在下一次查看 log 或收到通知時讀                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| 協作成本       | 帶進：`restore_markers` 建在應用程式的資料庫裡，應用程式的 migration 工具或 schema 差異檢查會看到這張多出來的表；排程以 superuser 連正式資料庫，每週在應用程式的資料庫寫入。這幾件事要跟負責應用程式 schema 的人與核可資料庫權限的人講好，受稽核的環境要經過變更核可                                                                                                                                                                                                                                                                                                                                                                                                               |
| 故障面與責任   | 降低與帶進都有。降低：還原每週演練過，資料出錯時回復到指定時間點的做法已經驗證過，回復要花的時間可以從每週的 `duration` 估出下限，出事之前就知道最新的備份能否回復、至少要停機多久。帶進：還原演練每次刪掉 `$DRILL_ROOT/last`，`DRILL_ROOT` 指到一個底下已經有 `last` 這個名字的目錄時，那個 `last` 會被刪；`DRILL_ROOT` 跟正式叢集同一個檔案系統時，寫滿磁碟可能讓正式叢集停下；`$DRILL_ROOT/last` 在兩次演練之間一直留著一份完整的正式資料，資料存放位置與保存期間有規範的環境要算進去；還原副本沒有跟正式環境隔開時（沒關 `archive_mode`、聽正式叢集的位址、沒擋往外的 worker），下一次真正的還原會選到演練開的時間線而拒絕啟動或少了演練之後的寫入，應用程式也可能連到還原副本 |

整理起來，還原演練與升級預演降低的是可見性成本，重複與遺忘成本、知識成本與故障面與責任則是降低與帶進都有，帶進的是資源成本、財務成本與協作成本。
