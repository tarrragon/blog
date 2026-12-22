---
title: "Debian 大版本升級與換機器寫成腳本：主機盤點、在副本上預演升級、在新主機上重建服務，以及用預期差異檔驗證"
date: 2026-12-22
description: "單台 Debian 主機一兩年才做一次大版本升級或換機器，要把步驟寫成腳本、在副本或新主機上先跑一次，讓壞掉的服務、失效的核心參數與漏帶的檔案在動到正式主機之前就印成 FAIL 時回來讀"
weight: 3
tags: ["operations", "maintenance", "linux", "debian", "upgrade", "migration", "hands-on", "cost"]
draft: true
---

> **事件說明**：2026-12-22 在 macOS 的 OrbStack 2.2.5 上，以 arm64 的 Debian 12（bookworm）與 Debian 13（trixie，13.8）虛擬機實測。操作是把一台跑小服務的 Debian 12 主機在副本上升級到 13，以及把同一個服務搬到一台新的 Debian 13 主機。OrbStack 的虛擬機共用 OrbStack 的核心，所以這次的重開機沒有換核心，也沒有經過 GRUB。

這篇把單台主機一兩年才做一次的兩件工作，作業系統大版本升級與換機器，各寫成腳本，並在動到正式主機之前先跑一次。內容依序是：

- 這兩件工作的成本為什麼適合用腳本降低，以及腳本本身怎麼過期。
- 實驗用的主機與示範服務，以及換成自己的主機時要改的檔案。
- 盤點腳本把套件、設定檔、服務、排程、帳號、接聽的 port 與核心參數寫成文字檔；比對腳本列出兩份盤點的差異，並用預期差異檔濾掉已經確認過的。
- 升級腳本：升級前的檢查、換套件來源、下載、分兩段升級與這台主機自己的補救步驟；在副本上預演時印出的 `FAIL` 與各自的成因。
- 換機器的腳本：在舊主機打包、在新主機重建、服務帳號的 UID 在新主機被佔用時的處理、切換的順序，以及切回舊主機。
- 原地升級與換機器各自適合的條件。
- 每週比對盤點，找出沒有寫進腳本的手動修改。
- 這組腳本降低與帶進的成本，以及這次沒有驗到的範圍。

安全更新與重開機的安排在 [長期上線主機的維護項目：會累積的資料、定期讀的 log、對外入口的盤點、安全更新、會到期的設定與檢查間隔的推算](/devops/operations/09-host-lifecycle/long-running-host-maintenance/)，支援期限（EOL）的評估與目標發行版的選擇在 [OS 與基礎軟體更換](/devops/infra/upgrade/os-base-software-upgrade/)。資料庫自己的大版本升級在 [PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/)，本篇的示範服務只用一個 SQLite 檔。

## 大版本升級與換機器的重複與遺忘成本

大版本升級與換機器的成本集中在重新查回步驟。Debian 大約兩年出一個大版本；負責的人再做一次時，要重新查出套件來源怎麼改、哪些設定檔被手動改過、哪個服務依賴系統的 Python 版本。這些資訊分散在主機的 `/etc`、當時的終端機紀錄與人的記憶裡。寫成腳本之後，腳本是上次步驟的紀錄，盤點的輸出是主機現況的紀錄。

腳本本身也會過期，而且過期時不一定報錯。這次的盤點腳本第一版用 `cat /etc/sysctl.conf` 讀核心參數，在 Debian 12 上正常；升級到 13 之後這個檔案不存在，`cat` 失敗，`set -e` 讓腳本中途結束，沒有印出任何一行。螢幕上看起來像是沒有差異，實際上比對沒有執行。所以本篇的腳本都守同一個約定：成功印一行 `OK`，失敗印一行 `FAIL` 並以非 0 結束，兩者都沒有印代表腳本自己壞了。

不常執行的腳本，過期要到下一次執行才被發現，而下一次執行就是正式升級的那一天。預演把這一次執行提前到副本或新主機上，失敗時正式主機還沒有任何改動。

## 實驗的主機、示範服務與要換成自己的檔案

三台虛擬機各代表一種角色：`upg-old` 是正在提供服務的 Debian 12 主機，`upg-rehearse` 是它的副本，`upg-new` 是空的 Debian 13 主機。

```bash
orbctl create -a arm64 -u ops debian:bookworm upg-old
orbctl create -a arm64 -u ops debian:trixie upg-new
# upg-old 裝好示範服務之後才複製
orbctl clone upg-old upg-rehearse && orbctl start upg-rehearse
```

`-a arm64` 是 CPU 架構，照主機的架構填；`-u ops` 是虛擬機裡的使用者名稱，沒有比較其他值。`orbctl clone` 對應到雲端主機上的做法，是替開機磁碟建快照，再用快照開一台新的主機（這次沒有實跑）。快照開出來的主機可能沿用原本的主機名稱，要先改名，因為升級腳本靠主機名稱確認自己在哪一台上執行。

副本帶著正式主機的全部排程、金鑰與連線設定，開機之後會照樣執行：cron 會寄信、背景工作會呼叫外部服務、備份腳本會寫進同一個備份位置。有這類工作的主機，副本要放在連不到那些外部服務的網路裡（套件庫仍要連得到），或在開機之後先停掉那幾個 unit 與 cron。這次的示範服務沒有對外的動作，所以沒有隔離。

示範服務是一支只有 `/health` 的 Python 程式，依賴 venv 裡的 `bottle`，資料放在 SQLite，由 systemd 啟動，前面接 nginx。主機上另外放了幾種手動修改：nginx 的主設定檔被改過、核心參數寫在 `/etc/sysctl.conf`、一個不是從 Debian 套件庫安裝的套件 `acme-agent`，以及一個被 hold（標記成不升級）的套件 `jq`。下面是在 `upg-old` 上以 root 執行的建置腳本：

```bash
#!/usr/bin/env bash
# seed-old.sh：在舊主機放一個小服務與常見的手動修改（只供實驗）
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq nginx python3-venv curl cron rsync sqlite3 iproute2 procps openssh-server jq >/dev/null
useradd --system --uid 990 --home /srv/notes --shell /usr/sbin/nologin notes
mkdir -p /srv/notes/data
cat > /srv/notes/app.py <<'PY'
import sqlite3
from bottle import route, run
DB = "/srv/notes/data/notes.db"
@route("/health")
def health():
    n = sqlite3.connect(DB).execute("select count(*) from notes").fetchone()[0]
    return f"ok notes={n}\n"
run(host="127.0.0.1", port=8081, quiet=True)
PY
sqlite3 /srv/notes/data/notes.db "create table notes(id integer primary key, body text); insert into notes(body) values('a'),('b'),('c');"
python3 -m venv /srv/notes/venv
/srv/notes/venv/bin/pip -q install bottle==0.13.4
/srv/notes/venv/bin/pip freeze > /srv/notes/requirements.txt
chown -R notes:notes /srv/notes
cat > /etc/systemd/system/notes.service <<'U'
[Unit]
Description=notes demo app
After=network.target
[Service]
User=notes
ExecStart=/srv/notes/venv/bin/python /srv/notes/app.py
Restart=on-failure
RestartSec=1
[Install]
WantedBy=multi-user.target
U
cat > /etc/nginx/sites-available/notes <<'N'
server {
    listen 80 default_server;
    location / { proxy_pass http://127.0.0.1:8081; }
}
N
ln -s /etc/nginx/sites-available/notes /etc/nginx/sites-enabled/notes
rm /etc/nginx/sites-enabled/default
sed -i 's/worker_connections 768/worker_connections 2048/' /etc/nginx/nginx.conf
echo 'net.core.somaxconn = 8192' >> /etc/sysctl.conf
sysctl -p /etc/sysctl.conf
echo '15 3 * * * notes sqlite3 /srv/notes/data/notes.db "pragma integrity_check" >/dev/null' > /etc/cron.d/notes-check
mkdir -p /root/deb/DEBIAN /root/deb/usr/local/bin
printf 'Package: acme-agent\nVersion: 1.0\nArchitecture: all\nMaintainer: lab <lab@example.com>\nDescription: vendor package outside Debian\n' > /root/deb/DEBIAN/control
printf '#!/bin/sh\necho acme\n' > /root/deb/usr/local/bin/acme-agent; chmod 755 /root/deb/usr/local/bin/acme-agent
dpkg-deb -b /root/deb /root/acme-agent_1.0_all.deb >/dev/null; dpkg -i /root/acme-agent_1.0_all.deb >/dev/null
apt-mark hold jq
systemctl daemon-reload; systemctl enable --now -q notes.service cron; systemctl reload nginx
sleep 2; curl -fsS http://127.0.0.1/health
```

其他腳本放在同一個目錄，每台主機都有一份。要換成自己主機內容的檔案如下，其餘的腳本只需要在發行版的代號改變時修改：

| 檔案                 | 內容                                                                 |
| -------------------- | -------------------------------------------------------------------- |
| `smoke.sh`           | 服務是否正常的檢查，本篇查 `/health` 回傳的筆數大於 0                |
| `post-upgrade.sh`    | 套件換完之後這台主機要補的步驟，由預演印出的失敗逐項加進來           |
| `expect-upgrade.txt` | 原地升級的預期差異，每行一個正規表示式                               |
| `expect-replace.txt` | 換機器的預期差異                                                     |
| `packages.list`      | 新主機要裝的套件，每行一個                                           |
| `carry.list`         | 要從舊主機帶走的檔案，路徑相對於 `/`                                 |
| `export-host.sh`     | 打包時處理資料的那幾行：停哪個服務、怎麼取得一致的資料副本、怎麼計數 |
| `build-host.sh`      | 建立服務帳號、還原資料與啟動服務的那幾行                             |

## 盤點腳本：把主機的現況寫成可以比對的文字檔

`host-inventory.sh` 把主機的現況寫成一組排序過的文字檔，升級前後、新舊主機各跑一次，兩份輸出就能逐行比對。

```bash
#!/usr/bin/env bash
# host-inventory.sh <輸出目錄>：把一台 Debian 主機的現況寫成一組排序過的文字檔（以 root 執行，只讀系統）
set -Eeuo pipefail
trap 'echo "inventory FAIL: 第 $LINENO 行的指令以非 0 結束"; exit 1' ERR
export LC_ALL=C
OUT=${1:?用法：host-inventory.sh <輸出目錄>}
[ "$(id -u)" -eq 0 ] || { echo "inventory FAIL: 要以 root 執行"; exit 1; }
mkdir -p "$OUT"

. /etc/os-release
echo "$VERSION_CODENAME" > "$OUT/release.txt"
apt-mark showmanual | sort > "$OUT/packages-manual.txt"
apt-mark showhold | sort > "$OUT/packages-hold.txt"
apt list '?narrow(?installed, ?not(?origin(Debian)))' 2>/dev/null \
  | sed -n 's|/.*||p' | sort > "$OUT/packages-not-debian.txt"

# 套件附帶的設定檔（conffile）裡，內容跟套件原版不同或已經刪掉的；第三欄有 obsolete、remove-on-upgrade 標記的略過
dpkg-query -W -f='${Conffiles}\n' | awk 'NF==2 {print $2"  "$1}' \
  | { md5sum -c --quiet 2>/dev/null || true; } | sed 's/: FAILED.*//' | sort > "$OUT/etc-modified.txt"
# /etc 底下不屬於任何套件的檔案（自己放的，或安裝時產生的）
find /etc -xdev \( -type f -o -type l \) | sort > "$OUT/.etc-all"
cat /var/lib/dpkg/info/*.list | sort -u > "$OUT/.owned"
comm -23 "$OUT/.etc-all" "$OUT/.owned" \
  | grep -Ev '^/etc/(alternatives|ssl/certs|rc[0-9S]\.d|systemd/system/[^/]+\.(wants|requires))/' > "$OUT/etc-unowned.txt"

systemctl list-unit-files --state=enabled --no-legend --plain | awk '{print $1}' | sort > "$OUT/units-enabled.txt"
systemctl list-units --state=failed --no-legend --plain | awk '{print $1}' | sort > "$OUT/units-failed.txt"
{ ls /etc/cron.d; find /var/spool/cron/crontabs -type f -printf 'crontab:%f\n' 2>/dev/null; } | sort > "$OUT/cron.txt"
getent passwd | awk -F: '{print $1":"$3":"$4}' | sort > "$OUT/users.txt"
ss -H -ltnp | awk '{split($6,p,"\""); print $4" "p[2]}' | sort -u > "$OUT/listen.txt"
# 設定檔裡寫的核心參數，以及核心現在的值
# （Debian 13 沒有 /etc/sysctl.conf，讀不到的檔案略過）
{ cat /etc/sysctl.conf /etc/sysctl.d/*.conf 2>/dev/null || true; } \
  | sed -n 's/^ *\([a-z][a-z0-9_.\/-]*\) *=.*/\1/p' | sort -u \
  | while read -r k; do echo "$k=$(sysctl -n "$k" 2>/dev/null | tr '\t' ' ')"; done > "$OUT/sysctl-live.txt"
rm -f "$OUT/.etc-all" "$OUT/.owned"
echo "inventory OK: $(ls "$OUT" | wc -l) files in $OUT"
```

各個輸出檔記的內容與它在升級或換機時的作用：

| 輸出檔                                  | 內容與作用                                                                                                                                           |
| --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `packages-manual.txt`                   | 手動安裝的套件（`apt-mark showmanual`），不含因依賴而裝的。映像檔預先裝的套件也可能被標成手動安裝，所以它是整理 `packages.list` 的起點，不能直接照用 |
| `packages-hold.txt`                     | 被 hold 的套件，升級時會停在舊版本                                                                                                                   |
| `packages-not-debian.txt`               | 目前的 Debian 套件庫裡沒有的套件：自己下載安裝的，或 Debian 已經不收的舊版本                                                                         |
| `etc-modified.txt`                      | 套件附帶、而內容被改過或刪掉的設定檔。升級時新舊版本會在這些檔案上衝突                                                                               |
| `etc-unowned.txt`                       | `/etc` 底下不屬於任何套件的檔案。換機器時漏帶的設定要從這份清單找                                                                                    |
| `units-enabled.txt`、`units-failed.txt` | 開機時啟動的 unit，以及目前失敗的 unit                                                                                                               |
| `cron.txt`、`users.txt`、`listen.txt`   | cron 的檔案與個人 crontab、帳號的 UID 與 GID、接聽中的 port 與程式                                                                                   |
| `sysctl-live.txt`                       | 設定檔裡提到的核心參數，以及核心現在的值。記現在的值，才看得出設定檔還在、值卻沒有生效                                                               |

`packages-not-debian.txt` 依主機上的套件索引判斷，所以要在更新到最新修訂版之後才準。這次剛建好的虛擬機上，它多列了 `libexpat1`：映像檔裡裝的版本，在目前的套件庫裡已經找不到。跑過 `apt-get upgrade` 之後，這一行就消失了。Debian 13 的升級說明也寫了這類查詢不是百分之百準確（[Upgrades from Debian 12](https://www.debian.org/releases/trixie/release-notes/upgrading.en.html)）。

`etc-unowned.txt` 只記檔名，不記內容。自己寫的 unit 檔內容被改掉時，這份盤點看不出來。

## 比對腳本與預期差異檔：把確認過的差異跟新出現的差異分開

`compare-inventory.sh` 逐檔比對兩份盤點，每個差異印一行：`-` 是之前有、之後沒有，`+` 是之後才有。

```bash
#!/usr/bin/env bash
# compare-inventory.sh <之前> <之後> [預期差異檔]：逐項比對兩份盤點
# 預期差異檔每行一個延伸正規表示式，比對「<檔名> <-或+> <內容>」；# 開頭是註解
set -euo pipefail
export LC_ALL=C
A=${1:?}; B=${2:?}; ALLOW=${3:-/dev/null}
for d in "$A" "$B"; do [ -s "$d/release.txt" ] || { echo "compare FAIL: $d 不是一份盤點"; exit 2; }; done
rules=$(mktemp); trap 'rm -f "$rules"' EXIT
grep -Ev '^(#|$)' "$ALLOW" > "$rules" || true
n=0; ok=0
while read -r f; do
  while IFS= read -r line; do
    if [ -s "$rules" ] && grep -Eqf "$rules" <<<"$line"; then ok=$((ok+1)); else echo "$line"; n=$((n+1)); fi
  done < <({ comm -23 "$A/$f" "$B/$f" | sed "s|^|${f%.txt} - |"; comm -13 "$A/$f" "$B/$f" | sed "s|^|${f%.txt} + |"; })
done < <(cd "$A" && ls ./*.txt | sed 's|^\./||')
if [ "$n" -eq 0 ]; then echo "compare OK: $ok expected"; else echo "compare FAIL: $n unexpected, $ok expected"; exit 1; fi
```

升級到下一個大版本時，服務正常的主機也會有幾十行差異，全部印出來的話，讀的人要在裡面找出服務壞掉的那一行。預期差異檔記下已經看過、確認不影響服務的差異，比對腳本只印剩下的，並以非 0 結束。每加一條規則，都要先在預演的輸出裡看過那一行；規則寫得太寬，之後同一類的損壞也會被濾掉。例如 `^packages-manual - lib` 只放行名稱以 `lib` 開頭的套件，不放行整個 `packages-manual`。

`verify-host.sh` 把盤點、比對與服務檢查串成一次執行，`smoke.sh` 是服務檢查：

```bash
#!/usr/bin/env bash
# verify-host.sh <之前的盤點> <工作目錄> <預期差異檔>：重開機（或換機）之後驗證主機
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
BEFORE=${1:?}; WORK=${2:?}; EXPECT=${3:?}
bash "$HERE/host-inventory.sh" "$WORK/after"
rc=0
bash "$HERE/compare-inventory.sh" "$BEFORE" "$WORK/after" "$EXPECT" || rc=1
bash "$HERE/smoke.sh" || rc=1
[ "$rc" -eq 0 ] && echo "verify OK" || { echo "verify FAIL"; exit 1; }
```

```bash
#!/usr/bin/env bash
# smoke.sh：這台主機的服務有沒有在工作；換成自己的服務要檢查的項目
got=$(curl -fsS -m 5 http://127.0.0.1/health 2>&1) || { echo "smoke FAIL: /health: $got"; exit 1; }
case $got in "ok notes="[1-9]*) echo "smoke OK: $got";; *) echo "smoke FAIL: $got"; exit 1;; esac
```

比對與服務檢查各抓到不同的失敗。比對看得到服務檢查沒碰到的項目，例如核心參數退回預設值；服務檢查確認程式回傳得出資料，盤點不涵蓋這一項。

## 升級腳本：副本與正式主機跑同一支

`upgrade-host.sh` 的步驟照 Debian 13 升級說明的順序：更新到 12 的最新修訂版、檢查套件狀態、換套件來源、先做不增刪套件的升級，再做完整升級。副本與正式主機跑同一支腳本，預演的結果才適用於正式主機。

```bash
#!/usr/bin/env bash
# upgrade-host.sh <主機名稱> <工作目錄>：把這台 Debian 12 升到 13。副本與正式主機跑同一支
set -Eeuo pipefail
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
FROM=bookworm; TO=trixie
HOST=${1:?用法：upgrade-host.sh <主機名稱> <工作目錄>}; WORK=${2:?}
HERE=$(cd "$(dirname "$0")" && pwd)
STEP=start; T0=$(date +%s)
fail() { echo "upgrade FAIL [$STEP]: $*"; exit 1; }
trap 'fail "指令以非 0 結束，看 $WORK/upgrade.log"' ERR
[ "$(id -u)" -eq 0 ] || fail "要以 root 執行"
[ "$(hostname)" = "$HOST" ] || fail "這台是 $(hostname)，不是 $HOST"
mkdir -p "$WORK"; : > "$WORK/upgrade.log"
log() { "$@" >> "$WORK/upgrade.log" 2>&1; }
APT=(apt-get -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold)

STEP=preflight
. /etc/os-release
[ "$VERSION_CODENAME" = "$FROM" ] || fail "目前是 $VERSION_CODENAME，這支腳本只處理 $FROM 到 $TO"
log apt-get update
log "${APT[@]}" upgrade                       # 先到 12 的最新修訂版
[ -z "$(dpkg --audit)" ] || fail "dpkg --audit 有未完成的套件"
held=$(apt-mark showhold | xargs)
[ -z "$held" ] || fail "套件被 hold：$held"
foreign=$(apt list '?narrow(?installed, ?not(?origin(Debian)))' 2>/dev/null | sed -n 's|/.*||p' | xargs)
[ "$foreign" = "${EXPECT_FOREIGN:-}" ] || fail "非 Debian 來源的套件：$foreign（確認過的列進 EXPECT_FOREIGN）"
others=$(find /etc/apt/sources.list.d -type f \( -name '*.list' -o -name '*.sources' \) ! -name debian.sources | xargs)
[ -z "$others" ] || fail "還有其他套件來源：$others"
comps=$(grep -rhoE '\b(main|contrib|non-free|non-free-firmware)\b' /etc/apt/sources.list /etc/apt/sources.list.d 2>/dev/null | sort -u | xargs)
[ -n "$comps" ] || fail "讀不到目前套件來源的元件（main、contrib…）"
bash "$HERE/host-inventory.sh" "$WORK/before" >/dev/null

STEP=download
cat > /etc/apt/sources.list.d/debian.sources <<S
Types: deb
URIs: https://deb.debian.org/debian
Suites: $TO $TO-updates
Components: $comps
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg

Types: deb
URIs: https://security.debian.org/debian-security
Suites: $TO-security
Components: $comps
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
S
[ ! -f /etc/apt/sources.list ] || mv /etc/apt/sources.list "/etc/apt/sources.list.$FROM"
log apt-get update
log "${APT[@]}" full-upgrade --download-only
T1=$(date +%s)

STEP=minimal-upgrade; log "${APT[@]}" upgrade --without-new-pkgs
STEP=full-upgrade;    log "${APT[@]}" full-upgrade
STEP=post-upgrade;    [ ! -x "$HERE/post-upgrade.sh" ] || log bash "$HERE/post-upgrade.sh"
STEP=autoremove;      log apt-get -y autoremove
T2=$(date +%s)

STEP=verify
[ "$(. /etc/os-release; echo "$VERSION_CODENAME")" = "$TO" ] || fail "升級後仍不是 $TO"
[ -z "$(dpkg --audit)" ] || fail "dpkg --audit 有未完成的套件"
find /etc -name '*.dpkg-dist' -o -name '*.dpkg-new' -o -name '*.ucf-dist' | sort > "$WORK/conf-to-merge.txt"
echo "upgrade OK: download=$((T1-T0))s install=$((T2-T1))s conf-to-merge=$(wc -l < "$WORK/conf-to-merge.txt")；重開機之後跑 verify-host.sh"
```

各步驟的選擇與換一種做法時的結果：

- **主機名稱當引數**：腳本比對它與 `hostname`，不同就停。副本與正式主機的終端機同時開著時，這一項擋下在錯的主機上執行。這次在副本上填了 `upg-old`，腳本印 `upgrade FAIL [start]: 這台是 upg-rehearse，不是 upg-old`。工作目錄放盤點與 log，這次填 `/root/up`。
- **先更新到 12 的最新修訂版**：升級說明假設系統已經在最新的修訂版。它另外提到 12 的舊版 OpenSSH 在遠端升級中斷時可能連不回去，要先更新到修正過的版本；這一步會一起更新（[Issues to be aware of for trixie](https://www.debian.org/releases/trixie/release-notes/issues.en.html)）。
- **被 hold 的套件與非 Debian 來源的套件都要先由人決定**：被 hold 的套件不會升級，跟它有依賴關係的套件可能因此升不上去。非 Debian 來源的套件要確認供應商支援 13，確認過的名稱列進 `EXPECT_FOREIGN`，例如 `EXPECT_FOREIGN=acme-agent`；有好幾個時以空白分隔，順序照腳本印出的。`sources.list.d` 裡的第三方套件來源同樣會擋下，處理方式是先停用，升級之後再換成供應商給 13 的來源。
- **沿用原本的元件**：`$comps` 從現有的來源讀出 `main`、`contrib` 等。寫死成 `main` 的話，從 `contrib` 裝的套件升級之後沒有來源，不再收到更新。套件庫的網址寫成 Debian 的官方位址，主機原本用鏡像站時要改掉這兩行 `URIs`。
- **下載跟安裝分開**：`--download-only` 把套件先抓到本機，服務在這段時間照常運作；網路中斷也只影響下載，不會停在升級的半途。腳本印的 `install` 秒數是服務可能受影響的時間，不含重開機。
- **`--force-confdef` 與 `--force-confold`**：dpkg 遇到被改過、而新版本也有變動的設定檔時，預設會停下來問要保留哪一版，這個預設適合有人在終端機前操作的升級。腳本執行時沒有人回答，所以指定：有預設處理的照預設，其餘保留目前的檔案，新版本另存成 `.dpkg-dist`。保留舊檔讓服務先照原本的設定啟動，代價是新版的設定沒有套用，所以腳本印出還沒合併的檔案數 `conf-to-merge`。
- **`autoremove`**：移除不再有套件依賴的舊函式庫與 `python3.11`。省略它時，這些套件留在主機上，不再收到安全更新，也會出現在 `packages-not-debian.txt`。

遠端執行時，連線中斷可能讓升級停在半途。升級說明建議在 `tmux` 或 `screen` 裡執行，並先準備好序列主控台。這次是從本機執行，沒有實跑這兩項。

## 在副本上預演升級：印出的 FAIL 與各自的成因

第一次預演在升級前的檢查停了兩次，處理完之後，升級本身成功，服務卻沒有恢復。

升級前的檢查各停在一個需要人決定的項目：

```text
upgrade FAIL [preflight]: 套件被 hold：jq
upgrade FAIL [preflight]: 非 Debian 來源的套件：acme-agent（確認過的列進 EXPECT_FOREIGN）
```

解除 `jq` 的 hold、把 `acme-agent` 列進 `EXPECT_FOREIGN` 之後，升級跑完，印出 `upgrade OK`，`conf-to-merge` 是 1。重開機之後跑 `verify-host.sh`，結果是 `FAIL`。這時的腳本還沒有 `autoremove` 那一步，也沒有 `post-upgrade.sh` 與預期差異檔，差異共 35 行。下面是跟服務有關的幾行，以及服務檢查的結果：

```text
etc-unowned + /etc/nginx/nginx.conf.dpkg-dist
etc-unowned + /etc/sysctl.conf.dpkg-bak
listen - 127.0.0.1:8081 python
sysctl-live - net.core.somaxconn=8192
units-failed + notes.service
compare FAIL: 35 unexpected, 0 expected
smoke FAIL: /health: curl: (22) The requested URL returned error: 502
verify FAIL
```

apt 判定這次升級成功，因為每個套件都裝好了；下面三項都在 apt 檢查的範圍以外：

- **venv 裡的套件讀不到**：`journalctl -u notes` 印的是 `ModuleNotFoundError: No module named 'bottle'`。venv 裡的 `python` 是指向系統 `python3` 的連結，升級之後變成 3.13，而 `bottle` 裝在 venv 的 `lib/python3.11` 底下，3.13 不讀那個目錄。用系統 Python 建的 venv，在系統換 Python 版本時都要重建。
- **核心參數退回預設值**：Debian 13 不再讀 `/etc/sysctl.conf`，升級把改過的那一份改名成 `/etc/sysctl.conf.dpkg-bak`，`net.core.somaxconn` 從 8192 變回 4096。服務檢查看不到這一項，只有比對印得出來。
- **nginx 的設定停在舊版**：`nginx.conf` 保留了自己改過的那一份，13 的版本放在 `.dpkg-dist`。兩份的差異除了自己改的 `worker_connections`，還有 13 拿掉 TLS 1.0 與 1.1。只保留舊檔的話，服務照常運作，而舊的 TLS 版本繼續開著。

處理方式依時機分成兩種。12 與 13 都支援的寫法，在正式主機上先改，升級當天就少一項變動；這次把核心參數搬到 `/etc/sysctl.d/90-local.conf`：

```bash
sed -i '/^net.core.somaxconn/d' /etc/sysctl.conf
echo 'net.core.somaxconn = 8192' > /etc/sysctl.d/90-local.conf
sysctl --system
```

只能在套件換完之後做的，寫進 `post-upgrade.sh`：

```bash
#!/usr/bin/env bash
# post-upgrade.sh：套件換完之後、重開機之前，這台主機自己要補的步驟（由預演的 FAIL 逐項加進來）
set -euo pipefail
# venv 的 site-packages 綁在 python3.11，換成 3.13 之後要重建
python3 -m venv --clear /srv/notes/venv
/srv/notes/venv/bin/pip -q install -r /srv/notes/requirements.txt
chown -R notes:notes /srv/notes/venv
# nginx.conf 改用 13 的版本，再套回這台的修改
if [ -f /etc/nginx/nginx.conf.dpkg-dist ]; then
  mv /etc/nginx/nginx.conf.dpkg-dist /etc/nginx/nginx.conf
fi
sed -i 's/worker_connections 768;/worker_connections 2048;/' /etc/nginx/nginx.conf
nginx -t
```

重建 venv 用的 `requirements.txt` 要在升級前就存在，建置腳本裡用 `pip freeze` 產生。含有 C 擴充的套件重建時，需要對應 Python 3.13 的 wheel 或編譯工具；`bottle` 是純 Python，這次沒有碰到。

預演過的副本已經是 Debian 13，所以刪掉它，從準備過的 `upg-old` 重新複製一台，再跑一次。這次服務恢復了，剩下的差異逐行確認之後寫成 `expect-upgrade.txt`：

```text
# 12 到 13 的預期差異；每一條都是在預演裡看過、確認不影響服務之後才加的
^release [-+]
# upgrade-host.sh 換掉的套件來源
^etc-unowned [-+] /etc/apt/sources\.list
# 升級過程產生的檔案
^etc-unowned \+ /etc/(\.updated|locale\.conf|vconsole\.conf|tmpfiles\.d/tmp\.conf|apparmor\.d/local/usr\.sbin\.dhclient)$
^etc-unowned \+ /etc/systemd/user/sockets\.target\.wants/ssh-agent\.socket$
# 函式庫改名（t64）與留下來的舊函式庫
^packages-manual - lib
^packages-not-debian \+ lib
^units-enabled \+ (exim4|sshd-keygen)\.service$
# 升級前就失敗、升級後恢復的 unit
^units-failed -
```

規則的內容依映像檔與裝的套件而變，要從自己的預演整理。用最終版的腳本從空的虛擬機重跑一次，副本印出：

```text
upgrade OK: download=90s install=93s conf-to-merge=0；重開機之後跑 verify-host.sh
inventory OK: 12 files in /root/up/after
compare OK: 22 expected
smoke OK: ok notes=3
verify OK
```

`download` 與 `install` 的秒數依網路、磁碟與套件數而變，要用自己的副本量。在扮演正式主機的 `upg-old` 上執行升級，重開機之後同樣印出 `verify OK`。升級成功之後再執行一次，腳本停在 `目前是 trixie，這支腳本只處理 bookworm 到 trixie`，不會重做。

## 換機器：在舊主機打包、在新主機重建

換機器的腳本分成兩支：`export-host.sh` 在舊主機上打包，`build-host.sh` 在空的新主機上重建。要帶走的檔案寫在 `carry.list`：

```text
etc/nginx/sites-available/notes
etc/nginx/sites-enabled/notes
etc/sysctl.d/90-local.conf
etc/systemd/system/notes.service
etc/cron.d/notes-check
srv/notes/app.py
srv/notes/requirements.txt
srv/notes/data
```

要裝的套件寫在 `packages.list`：

```text
nginx
python3-venv
curl
cron
rsync
sqlite3
jq
iproute2
procps
openssh-server
```

清單沒有列到的內容不會出現在新主機上。兩支腳本是：

```bash
#!/usr/bin/env bash
# export-host.sh <輸出目錄> [--final]：在舊主機上打包換機要帶走的檔案；--final 先停掉寫入的服務
set -Eeuo pipefail
trap 'echo "export FAIL: 第 $LINENO 行的指令以非 0 結束"; exit 1' ERR
HERE=$(cd "$(dirname "$0")" && pwd); OUT=${1:?}; mkdir -p "$OUT"
while read -r p; do [ -e "/$p" ] || { echo "export FAIL: 沒有 /$p"; exit 1; }; done < "$HERE/carry.list"
bash "$HERE/host-inventory.sh" "$OUT/inventory" >/dev/null
[ "${2:-}" != --final ] || systemctl disable --now -q notes.service
tar -C / --exclude='srv/notes/data/notes.db*' -czf "$OUT/files.tar.gz" -T "$HERE/carry.list"
rm -f "$OUT/notes.db"; sqlite3 /srv/notes/data/notes.db ".backup '$OUT/notes.db'"
sqlite3 "$OUT/notes.db" 'select count(*) from notes' > "$OUT/notes.count"
echo "export OK: files=$(tar -tzf "$OUT/files.tar.gz" | wc -l) notes=$(cat "$OUT/notes.count")"
```

```bash
#!/usr/bin/env bash
# build-host.sh <主機名稱> <export-host.sh 的輸出目錄>：在一台空的 Debian 13 上重建服務，可以重複執行
set -Eeuo pipefail
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
HERE=$(cd "$(dirname "$0")" && pwd); HOST=${1:?}; IN=${2:?}; LOG=/root/build-host.log
STEP=start; fail() { echo "build FAIL [$STEP]: $*"; exit 1; }
trap 'fail "指令以非 0 結束，看 $LOG"' ERR
[ "$(hostname)" = "$HOST" ] || fail "這台是 $(hostname)，不是 $HOST"
exec 3>&1 >"$LOG" 2>&1; fail() { echo "build FAIL [$STEP]: $*" >&3; exit 1; }
STEP=packages; apt-get update; xargs -a "$HERE/packages.list" apt-get install -y
STEP=user;     id notes || useradd --system --home /srv/notes --shell /usr/sbin/nologin notes
STEP=files;    tar -C / --same-owner -xzf "$IN/files.tar.gz"
STEP=data;     install -d -o notes -g notes /srv/notes /srv/notes/data
               systemctl stop notes.service 2>/dev/null || true
               install -o notes -g notes -m 644 "$IN/notes.db" /srv/notes/data/notes.db
STEP=config;   rm -f /etc/nginx/sites-enabled/default; bash "$HERE/post-upgrade.sh"
STEP=start;    sysctl --system; systemctl daemon-reload; systemctl enable --now notes.service cron nginx
               systemctl reload nginx
STEP=count;    got=$(sqlite3 /srv/notes/data/notes.db 'select count(*) from notes')
[ "$got" = "$(cat "$IN/notes.count")" ] || fail "notes 筆數 $got，舊主機是 $(cat "$IN/notes.count")"
echo "build OK: notes=$got uid=$(id -u notes)" >&3
```

各步驟的選擇：

- **不帶 venv**：`carry.list` 只列程式與 `requirements.txt`，venv 由 `post-upgrade.sh` 在新主機重建。直接複製 venv，而新主機上的 Python 版本不同時，會得到跟原地升級同一個 `ModuleNotFoundError`（從原地升級的結果推論，沒有實跑）。
- **資料用 SQLite 的 `.backup` 取得副本**：直接複製寫入中的檔案，可能拿到損壞的副本。改用其他資料庫時，換成那個資料庫的匯出指令。由 Litestream 持續備份的 SQLite，搬遷步驟在 [SQLite 換機搬遷演練：Litestream restore、UID 對齊與停用舊主機的複製](/backend/01-database/vendors/sqlite/hands-on/host-migration-drill/)。
- **輸出目錄的傳送**：兩支腳本用同一個輸出目錄。這次放在兩台虛擬機都讀得到的共用目錄，兩台獨立的主機要另外用 `scp` 或 `rsync` 傳過去（沒有實跑）。設定檔裡有密碼時，輸出目錄也有，傳送與存放都要照密碼的等級處理，換機完成之後刪掉。
- **`build-host.sh` 可以重複執行**：切換之前先跑一次，確認重建走得完，切換當天用最後一次打包的資料再跑一次。

### 服務帳號的 UID 在新主機被佔用

舊主機上 `notes` 的 UID 是 990，而這次的 Debian 13 映像檔裡，990 已經是 `polkitd`。照舊的數字建立帳號會失敗：

```text
useradd: UID 990 is not unique
```

所以 `build-host.sh` 不指定 UID，由新主機分配。檔案的擁有者不會因此錯掉，因為 tar 同時記了使用者名稱與數字，解開時預設依名稱對應，`notes` 的檔案會歸到新主機上 `notes` 的 UID。這個做法的前提是帳號在解開之前就建好，所以腳本先建立帳號，再解開檔案。改用 `--numeric-owner` 時檔案會照數字歸給 990，也就是新主機的 `polkitd`（依 tar 的選項說明推論，沒有實跑）。容器掛載主機目錄時，容器裡的程式認的是數字，這種主機要另外對齊 UID。

### 預演、切換與切回舊主機

預演不影響舊主機：在舊主機打包，在新主機重建，再拿舊主機的盤點當基準比對。這次除了 `acme-agent` 以外的差異都確認過，比對剩下兩行：

```text
packages-manual - acme-agent
packages-not-debian - acme-agent
compare FAIL: 2 unexpected, 84 expected
smoke OK: ok notes=3
verify FAIL
```

服務檢查通過，而舊主機上有一個套件沒有帶過來。這兩行需要人決定：要用就把安裝步驟寫進 `build-host.sh`，不用就把理由寫進預期差異檔。這次選擇不帶，`expect-replace.txt` 的最後一條就是這個決定的紀錄：

```text
# 換到 13 的新主機的預期差異
^release [-+]
^cron - e2scrub_all$
^etc-unowned [-+] /etc/(timezone|\.updated|locale\.conf|vconsole\.conf|apparmor\.d/local/usr\.sbin\.dhclient)$
^etc-unowned \+ /etc/systemd/user/sockets\.target\.wants/ssh-agent\.socket$
# 兩個版本的映像檔預先裝的套件與啟用的 unit 不同
^packages-manual [-+] (lib|gcc-1[24]-base$|(dmsetup|e2fsprogs|gpgv|logsave|usr-is-merged|util-linux-extra|login\.defs|openssl-provider-legacy|polkitd|sqv)$)
^packages-not-debian - libexpat1$
^units-enabled [-+] (e2scrub|remote-|run-lock|systemd-|exim4|sshd-keygen)
^units-failed -
# 系統帳號的 UID 由新主機分配；notes 的 990 在新主機上已經是 polkitd
^users [-+] (Debian-exim|messagebus|polkitd|sshd|systemd-resolve|notes):
# acme-agent 不帶到新主機：新主機改用別的監控
^packages-(manual|not-debian) - acme-agent$
```

切換當天在舊主機執行 `export-host.sh <輸出目錄> --final`。它先盤點，再停掉並停用 `notes.service`，才取得最後一份資料，所以打包之後不會再有寫入留在舊主機上。盤點排在停止服務之前的原因是，先停再盤點時，基準裡少了 `notes.service` 與 8081，新主機上正常的服務反而被印成差異；腳本的前一版就是先停再盤點，印出了兩行誤報。預演之後在舊主機多寫了一筆，切換後的結果是：

```text
export OK: files=8 notes=4
build OK: notes=4 uid=500
inventory OK: 12 files in /root/v/after
compare OK: 86 expected
smoke OK: ok notes=4
verify OK
```

`build-host.sh` 比對新舊主機的筆數，兩邊不同時印 `FAIL`。對外的入口（DNS、CDN 的來源位址、防火牆）在新主機印出 `verify OK` 之後才改，停止服務到入口改好之間就是停機時間。DNS 紀錄的 [TTL](/backend/knowledge-cards/ttl/) 要在切換前先調短，各個入口的漂移與驗證在 [服務暫停與恢復上線](/devops/operations/09-host-lifecycle/suspend-and-resume-service/)。新主機的 SSH 主機金鑰是新產生的，連過舊主機的用戶端會看到金鑰改變的警告，要更新用戶端的 `known_hosts`。

切回舊主機，是在舊主機上重新啟用服務，並把入口改回去：

```bash
systemctl enable --now notes.service
```

這次切回之後，舊主機的 `/health` 正常。新主機上線之後的寫入只在新主機上，舊主機沒有，所以不搬資料就能切回的期間，只到新主機收到第一筆寫入為止。舊主機的服務要停用，不能只停止：只停止的話，舊主機重開機後服務會再啟動，兩台各自寫入。

## 原地升級與換機器各自適合的條件

兩種做法的差別，是失敗時怎麼回到原狀，以及沒有寫下來的手動修改會留下還是消失。

**原地升級**保留主機上的一切：IP、SSH 主機金鑰、資料與沒有紀錄的手動修改都在原處。它適合資料量大到搬移的時間超過可以停機的時間、IP 被寫在別人的允許清單裡，或開不了第二台主機的情形。代價在回復：Debian 13 的升級說明只寫了開不了機時的救援方式，沒有寫怎麼降回 12，所以回復靠升級前的快照，快照之後的寫入會遺失。因此原地升級的前提是業者提供快照，或有一份驗證過的整機備份；兩者都沒有時，升級失敗之後只剩下當場修好與重裝。

**換機器**把服務重建在空的主機上，舊主機在切換之前一直正常運作，切換之後、新主機有寫入之前失敗，把入口改回去就好。它適合開得了第二台主機、資料搬得動，或主機已經用了很久、沒有人確定上面有哪些手動修改的情形，因為 `/etc` 底下漏帶的檔案與漏裝的套件會在比對時印出來。代價是兩台主機並存期間的費用，以及要維護 `packages.list` 與 `carry.list`。Debian 只支援逐版升級，明確不支援跳過大版本；舊主機落後兩個大版本時，原地升級要做兩次，換機器只要做一次。

機型或 CPU 架構也要換的時候，原地升級做不到，只能換機器。團隊的平行建置、應用層的遷移清單與時程，在 [OS 與基礎軟體更換](/devops/infra/upgrade/os-base-software-upgrade/)〈遷移策略：原地升級 vs 平行建置〉。

兩種腳本能重複使用的程度也不同。`upgrade-host.sh` 對一台主機只用一次，下一個大版本要改代號、重讀那一版的升級說明，並重新整理預期差異檔。`build-host.sh` 可以在平時拿臨時主機定期跑，跑完就刪；它同時驗證主機整台遺失時能不能重建，前提是打包的輸出平時就存在這台主機以外的位置。

## 每週比對盤點：找出沒有寫進腳本的手動修改

兩次大版本升級之間，主機上的手動修改會讓 `carry.list` 與 `packages.list` 逐漸落後。拿一份確認過的盤點當基準，定期比對，就能在修改之後的下一次執行看到它。這次在主機上手動加了一個 cron 檔，改動之前印出：

```text
compare OK: 0 expected
```

改動之後印出：

```text
cron + handmade
etc-unowned + /etc/cron.d/handmade
compare FAIL: 2 unexpected, 0 expected
```

放進 `/etc/cron.d` 的寫法如下，每週一 04:30 執行。`/root/hostops` 是放腳本的目錄，`/root/base` 是基準；這次手動執行過括號裡的兩支腳本，沒有等 cron 觸發：

```text
MAILTO=<收通知的信箱>
30 4 * * 1 root ( bash /root/hostops/host-inventory.sh /root/now && bash /root/hostops/compare-inventory.sh /root/base /root/now ) >>/var/log/host-inventory.log 2>&1 || echo "host inventory FAIL: see /var/log/host-inventory.log"
```

印出 `FAIL` 之後有兩種處理。要保留的修改寫進 `carry.list` 或 `packages.list`，再把 `/root/now` 複製成新的基準；不該存在的就移除。安全更新也可能改變 unit 或 `/etc` 的檔案，這類差異同樣在確認之後更新基準。只在失敗時寄一行的寫法，以及排程本身停掉時的心跳通知，在 [cron 工作的失敗通知與排程停掉的偵測：寄信的條件、寄不出去的信、只在失敗時寄一行的寫法與心跳](/linux/debug/cron-failure-mail-and-heartbeat/)。

這份盤點記的是主機實際的狀態，用來找出沒有預料到的改變；[主機維護清單寫成 TOML](/devops/operations/09-host-lifecycle/host-manifest-in-toml/) 記的是要檢查的項目與允許的範圍，用來確認已知的項目還在範圍內。

## 升級與換機腳本降低與帶進的成本

[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的每一個面向上，這組腳本的作用如下：

| 成本面向       | 降低與帶進的成本                                                                                                                                                                                   |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 重複與遺忘成本 | 降低：步驟、要帶的檔案與確認過的差異都寫在檔案裡，下次從讀檔案開始。帶進：腳本要維護，升級腳本每個大版本要改一次，盤點腳本也可能像讀 `/etc/sysctl.conf` 那樣隨版本失效                             |
| 可見性成本     | 降低：服務沒有啟動、核心參數退回預設值、漏帶的套件各印成一行，在正式主機改動之前就看得到。帶進：預期差異檔寫得太寬時，會濾掉實際的損壞                                                             |
| 知識成本       | 降低：這台主機依賴哪些系統元件，記在 `post-upgrade.sh` 與 `carry.list` 裡。帶進：第一次整理預期差異時，要逐行判斷每個差異的意思；升級說明仍然要由人讀過                                            |
| 等待成本       | 降低：下載跟安裝分開，服務受影響的時間縮短到安裝與重開機。帶進：預演要等一次完整的下載與升級                                                                                                       |
| 資源成本       | 帶進：下載的套件與升級期間的新舊檔案佔用硬碟；每週的盤點跑幾秒                                                                                                                                     |
| 財務成本       | 帶進：副本或新主機在預演與並存期間的費用，以及快照的儲存費用；按小時計費的主機跑完就刪，費用只算那幾個小時                                                                                         |
| 協作成本       | 降低：把主機交接給別人時，清單與腳本就是交接的內容。單人維護時不明顯                                                                                                                               |
| 故障面與責任   | 降低：預演時的失敗發生在副本或新主機上，正式主機還沒有改動。帶進：副本會執行正式主機的排程與背景工作，沒有隔離時會寄出信件或寫進正式的備份；打包的輸出是另一份含密碼與資料的副本，要有人保管與刪除 |

這組腳本主要降低重複與遺忘、可見性兩個面向，帶進的是腳本的維護工時與預演期間的主機費用。主機上只有一個容器、沒有手動改過任何設定時，`carry.list` 只有幾行，換機器的步驟寫成一頁文件就夠重做，盤點與比對要維護的工時可能比省下的多。

## 這次沒有驗到的範圍：換核心後的開機、網路介面改名與 /boot 空間

OrbStack 的虛擬機共用 OrbStack 的核心，跟開機有關的項目都沒有驗到。其中幾項會讓遠端主機升級後連不回來。下面依 Debian 13 的 [Issues to be aware of for trixie](https://www.debian.org/releases/trixie/release-notes/issues.en.html) 列出，要在有自己核心的副本上才驗得到：

- **網路介面名稱可能改變**：介面改名之後，設定檔裡寫的舊名稱對不到，主機開機後沒有網路。
- **`/boot` 的空間**：`/boot` 是獨立分割區時，至少要 768 MB，並有大約 300 MB 可用。
- **arm64 的 UEFI 雲端虛擬機**：完整升級之後、重開機之前，要另外安裝 `grub-cloud-arm64`，步驟在上面那一頁。
- **加密的檔案系統**：重開機之前要確認已經安裝 `systemd-cryptsetup`。

另外，13 預設把 `/tmp` 掛成 tmpfs，最多用到一半的記憶體，重開機之後生效，把大檔案寫進 `/tmp` 的程式會受影響。這次升級後的虛擬機上 `/tmp` 是 tmpfs，沒有測大檔案。

所以正式的遠端主機升級之前，副本要用同一家業者、同一種機型的快照開出來，並實際重開機一次。升級前先確認能從序列主控台登入，主機開機後沒有網路時，要從那裡修。

## 清理

實驗的虛擬機用完之後刪掉，`-f` 略過確認：

```bash
orbctl delete -f upg-old
orbctl delete -f upg-new
orbctl delete -f upg-rehearse
```
