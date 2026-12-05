---
title: "量測 app、服務與函式庫之間的共同修改：逐對計數、以需求編號計數、跨 repo 計數與跨單位搬移的 git 指令"
date: 2026-12-05
slug: "co-change-measurement"
description: "要量自己的 repo 裡哪幾對 app、服務或函式庫常為了同一個需求一起改、單位已經分在不同 repo 時怎麼量，或要判斷單位之間的邊界穩定了沒有時讀：以 commit 逐對計數、以需求編號逐對計數、跨 repo 以共用編號計數、按月份數跨單位搬移的 git 與 awk 指令，每條指令的引數、輸出的讀法與跟基準的比較、在本站 repo 與示範 repo 上的實跑輸出，以及計數的偏差"
weight: 1
tags: ["design-principles", "monorepo", "git", "hands-on"]
---

2026-12-05 在一台 macOS 15.3.1 的 Mac 上做的量測，工具是 git 2.39.5（Apple Git-154）與 macOS 內建的 awk（version 20200816）。逐對計數與跨單位搬移跑在本站的 blog repo 上（commit `b69d1323`），以需求編號計數與跨 repo 計數跑在當場建立的示範 repo 上，因為 blog repo 的 commit 標題沒有需求編號。

這篇是量測一對單位（app、服務、函式庫）多常為了同一個需求一起改的操作：決定單位的目錄與統計期間、以 commit 為單位逐對計數，並分開讀「改到 A 的 commit 裡也改到 B 的比例」與反方向的比例、拿它們跟兩邊互不相關時的基準比較；commit 標題帶需求編號時改以需求為單位計數並排除橫切的改動；單位已經分在不同 repo 時以共用的需求編號跨 repo 計數；按月份數出檔案在單位之間搬移的次數；以及這幾種計數的偏差。拿這些數字比較幾個單位放在同一個 repo 與分開放各換到什麼、付什麼，寫在〔[Git repo 的邊界：monorepo 與 multirepo 的依賴接法、兩種放法的維護成本、meta-repo，以及建置期依賴與執行期介面放在一起各換到什麼](/software-design/design-principles/repository-boundary-monorepo-multirepo/)〕；以檔案為單位、數每個檔案被幾個不同需求修改的熱點（hotspot）量測，寫在〔[從修改紀錄畫模組邊界：修改競爭、熱點的量測與分類、職責歸類、拆分時維持行為的做法、拆分時機與拆完的驗證](/software-design/design-principles/module-boundary-from-change-history/)〕。

## 量測之前：單位的目錄與統計期間

每一條指令都要先決定哪些目錄各算一個單位，以及統計多長的期間。

**單位的目錄**寫成一串以空白分隔的路徑，從 repo 根目錄寫起，下文的指令以 awk 的 `roots` 變數接收。每個單位對應到一個目錄，而且目錄之間不互相包含：awk 把每個檔案歸給路徑開頭相符的第一個目錄，兩個目錄互相包含（`apps` 與 `apps/admin`）時，歸屬會受列出的順序影響。不在任何單位底下的檔案（文件、CI 設定、根目錄的 workspace 設定與 lock 檔、`apps/README.md` 這類放在分組目錄裡的雜檔）不算任何單位。另一種做法是用路徑的前幾層當單位（例如前兩層），寫起來短，但單位直接放在根目錄底下（`app/`、`server/`）與放在分組目錄底下（`apps/admin/`）的佈局混在同一個 repo 時，層數設哪一個都有一部分單位歸錯，分組目錄裡的雜檔也會被當成一個單位，所以這篇用逐一列出目錄的做法。兩個單位之間有一份共用的內容（API 規格、資料格式的 schema、測試資料）時，把那份內容所在的目錄也列成一個單位，才看得出兩邊的共同修改是不是集中在那份內容上。單位以建置目標定義、對應不到一個目錄時（同一個目錄裡的幾個 Bazel 目標），這幾條指令量不了，要改用建置工具的依賴資訊。

**統計期間**以 `git log --since` 指定，接受 `"3 months ago"`、`"2026-09-01"` 這類寫法。期間要涵蓋好幾輪需求，數字才反映單位之間的關係；期間只涵蓋一兩個需求時，數字由那幾個需求的 commit 剛好改到哪些單位決定。期間裡有單位搬過目錄時，搬移之前的 commit 記在舊路徑底下，同一個單位會被拆成新舊兩個路徑計數，算出來的比例會偏；要把期間的起點放在最後一次搬移之後，或把舊路徑也列進單位的目錄、讀輸出時把兩列合併。這次 blog repo 的四個單位裡，`content/software-design` 在 2026-11-03 才由兩個系列搬進來建立，`content/devops` 在 2026-10-27 收進五個系列，所以期間取 `--since="2026-11-04 00:00"`，從最後一次搬移的隔天零時起算；這個起點是依搬移的日期定的，沒有比較其他期間。日期後面要寫出時刻：只寫日期時，git 把執行指令當下的時刻補進去，同一條指令晚上跑會漏掉那一天傍晚之前的 commit，凌晨跑又算進去。這次在 2026-12-05 晚上用只寫日期的版本跑出 231 個 commit，隔天凌晨重跑多出 2026-11-04 18:38 的一個 commit，變成 232 個。搬移的日期用〈按月份數跨單位搬移的檔案〉那一條指令查得到。

## 以 commit 逐對計數

在 repo 根目錄、主幹分支（main branch）上用 bash 或 zsh 執行下面的指令（`sort -t$'\t'` 的 `$'\t'` 寫法是這兩種 shell 的語法）。這次把 blog repo `content/` 底下的四個資料夾當成四個單位：

```bash
git -c core.quotePath=false log --no-merges --since="2026-11-04 00:00" \
    --name-only --format='tformat:@@' -- content \
  | awk -v roots="content/backend content/devops content/software-design content/report" '
      BEGIN { nr = split(roots, root, " ") }
      function flush(   i, j) {
        for (i = 1; i <= n; i++) { touched[u[i]]++
          for (j = 1; j <= n; j++) if (u[i] < u[j]) pair[u[i] " " u[j]]++ }
        n = 0; split("", seen)
      }
      /^@@/ { flush(); next }
      {
        for (r = 1; r <= nr; r++) if (index($0, root[r] "/") == 1) {
          if (!(root[r] in seen)) { seen[root[r]] = 1; u[++n] = root[r] }
          break }
      }
      END {
        flush()
        for (key in pair) { split(key, ab, " ")
          printf "%s\t%s\t%d\t%d\t%d\n", ab[1], ab[2], pair[key], touched[ab[1]], touched[ab[2]] }
      }' | sort -t$'\t' -k3,3nr
```

讀者在自己的 repo 上要改 `--since` 的期間、最後的路徑 `-- content`（只統計這個目錄底下的檔案，整個 repo 都要統計時拿掉 `-- content`）與 `roots` 的單位目錄。其餘的寫法各有理由：git 加上 `-c core.quotePath=false` 時照原樣輸出非 ASCII 的檔名，沒加時中文路徑會被加上引號並轉成八進位跳脫（`"apps/admin/\344\270\255...`），跟單位的目錄比對不上；`--no-merges` 讓 git 略過 merge commit，merge 帶進來的改動已經由分支上的 commit 各自計入；`--name-only` 讓 git 只列出每個 commit 改到的檔案路徑；`--format='tformat:@@'` 讓 git 在每個 commit 的檔案清單前面印一行 `@@`，awk 靠這一行切開每個 commit，格式字串裡沒有 `%` 時要寫 `tformat:` 前綴，否則 git 把 `@@` 當成內建格式的名字，回報 `fatal: invalid --pretty format: @@`。在 repo 根目錄執行，git 印出的路徑才跟單位的目錄從同一層寫起；在主幹分支上執行，是因為指令沒有指定 revision，統計的是目前所在分支的歷史，在功能分支上執行會算進還沒合併的 commit。

這次的輸出：

```text
content/backend	content/devops	22	66	25
content/backend	content/report	9	66	59
content/backend	content/software-design	9	66	10
content/devops	content/report	9	25	59
content/devops	content/software-design	8	25	10
content/report	content/software-design	6	59	10
```

每一行是一對單位，五欄依序是單位 A、單位 B、同時改到兩者的 commit 數、改到 A 的 commit 數、改到 B 的 commit 數。輸出依第三欄排序，但第三欄的次數本身不代表關係的強弱：一個被大多數 commit 改到的單位，跟任何單位一起出現的次數都多。讀法是拿實際一起出現的次數，跟兩者互不相關時預期一起出現的次數比較。

- **兩個方向的比例**：第三欄除以第四欄，是改到 A 的 commit 裡也改到 B 的比例；第三欄除以第五欄是反方向。
- **基準**：另一邊在全部 commit 裡被改到的比例。一個方向的比例除以它的基準，跟另一個方向的比例除以它的基準，算出來是同一個數（都等於第三欄 × 總數 ÷ 第四欄 ÷ 第五欄），所以兩個方向跟基準比較的結論一定相同，等於下面「判讀」裡實際次數跟預期次數的比值。這段期間 `git log --no-merges --since="2026-11-04 00:00" --format=tformat:x -- content | wc -l` 列出 232 個 commit，改到 `content/devops` 的有 25 個，基準約 11%；改到 `content/backend` 的有 66 個，基準約 28%。
- **判讀**：方向的比例高於基準，代表兩者一起被改到的次數多於互不相關時的預期。`content/backend` 與 `content/devops`：改到 devops 的 25 個 commit 裡有 22 個也改到 backend（約 88%，基準 28%），改到 backend 的 66 個裡有 22 個也改到 devops（約 33%，基準 11%），兩個方向都明顯高於基準。換成次數的寫法，兩者互不相關時預期一起出現 66 × 25 ÷ 232 ≈ 7 次，實際是 22 次。`content/backend` 與 `content/report`：互不相關時預期約 66 × 59 ÷ 232 ≈ 17 次，實際只有 9 次，低於基準；這一對的次數並列第二，卻沒有比偶然更常一起改。

兩個方向的比例不對稱（88% 對 33%），來自兩個單位被改到的次數不同（25 對 66）：改到 devops 的 commit 比較少，其中大多數也改到 backend；改到 backend 的 commit 比較多，大多數沒碰 devops。這個不對稱描述的是改到其中一邊時另一邊也被改到的頻率，不證明哪一邊帶動另一邊。

這 22 次裡有一大部分是橫切的改動：逐個查看這 22 個 commit 改了哪些單位、幾個檔，有 8 個一次改到三或四個單位、每個改了 79 到 1143 個檔，是全站的改寫；只改到 backend 與 devops 這兩個單位的有 12 個。逐對計數不分這兩種，所以這一對「明顯高於基準」的讀數含著〈共同修改計數的偏差〉裡橫切改動那一項的偏差，讀者在自己的 repo 上要先排除這類 commit 再下判讀：commit 標題有需求編號時照〈以需求編號逐對計數〉用 `skip` 排除，沒有編號時至少把一次改到全部單位的 commit 挑出來看。剩下的共同修改是哪一種成因，要讀那幾個 commit 才分得出來；在程式碼的 repo 裡，常見的有提供方改介面、使用方跟著改，或使用方要做新功能、提供方跟著加介面。列出同時改到兩個目錄的 commit，要把兩個目錄各自的 `git log --no-merges --since=... --format=%h -- <目錄>` 輸出排序之後用 `comm -12` 取交集（給 `git log` 兩個路徑時列出的是聯集；這個取交集的寫法這次沒有實跑）。輸出裡沒有出現的那一對，共同修改數是 0；一個單位從沒跟其他單位一起被改過時，它不會出現在任何一行，要知道它被改過幾次，另外跑 `git log --no-merges --since=... --format=tformat:x -- <目錄> | wc -l`。

這幾個數字是 blog repo 在這段期間的紀錄，換一個 repo、換一段期間都會不同；它們示範的是讀法，不是基準值。

## 以需求編號逐對計數

以 commit 計數有兩個方向的偏差：開發者把一個需求分成好幾個 commit、每個 commit 只改一個單位時，計數偏低；格式化、全域改名、升級共用的第三方套件這類橫切的改動（cross-cutting change）一次改到所有單位，計數偏高，而它們不代表單位之間的介面關係。commit 標題帶需求編號的專案，改以需求為單位計數，兩個偏差都修得掉：同一個編號底下的全部 commit 合成一個需求，橫切的改動列出它們的編號排除。

下面在暫存目錄建一個示範用的 monorepo，四個單位、六個 commit，其中 `PROJ-1` 分兩個 commit 改到核心套件、後台 app 與手機 app，`PROJ-9` 是一次改到所有單位的全域改名，最後一個 commit 沒有編號。下面幾段指令用 bash 執行；`c` 是定義在這段指令裡的小函式，shell 裡已經有同名的 alias 時，先 `unalias c` 或換一個名字：

```bash
cd "$(mktemp -d)"
git init -q mono && cd mono
git config user.email demo@example.invalid && git config user.name demo
mkdir -p apps/admin apps/mobile packages/core services/api
c() { git add -A && git commit -qm "$1"; }
echo 1 > packages/core/model.dart; echo 1 > apps/admin/main.dart; c "PROJ-1 新增欄位：核心模型"
echo 2 > apps/mobile/main.dart;  c "PROJ-1 新增欄位：手機版顯示"
echo 1 > services/api/handler.go; c "PROJ-2 後端新增查詢"
echo 3 > apps/admin/main.dart; echo 2 > services/api/handler.go; c "PROJ-3 後台改用新查詢"
echo 4 > apps/admin/main.dart; echo 4 > apps/mobile/main.dart; echo 4 > packages/core/model.dart; echo 4 > services/api/handler.go; c "PROJ-9 全域改名"
echo 5 > apps/mobile/main.dart; c "修正手機版排版"
```

`git config` 那一行只設定這個示範 repo 的作者名稱與信箱，讓 `git commit` 不因為沒有設定身分而失敗；`c` 把目前的改動全部加進一個 commit。在這個 repo 上，以 commit 逐對計數的指令只要改頭兩行與 `roots`，awk 的其餘部分照〈以 commit 逐對計數〉的區塊：

```bash
git -c core.quotePath=false log --no-merges \
    --name-only --format='tformat:@@' \
  | awk -v roots="apps/admin apps/mobile packages/core services/api" '
      ...（同〈以 commit 逐對計數〉的 awk 程式）...' | sort -t$'\t' -k3,3nr
```

輸出：

```text
apps/admin	packages/core	2	3	2
apps/admin	services/api	2	3	3
apps/admin	apps/mobile	1	3	3
apps/mobile	packages/core	1	3	2
apps/mobile	services/api	1	3	3
packages/core	services/api	1	2	3
```

以需求編號計數的指令從每個 commit 的標題取出編號，同一個編號底下的 commit 合併，`skip` 列出的編號與沒有編號的 commit 不計入：

```bash
git -c core.quotePath=false log --no-merges \
    --name-only --format='tformat:@@%s' \
  | awk -v roots="apps/admin apps/mobile packages/core services/api" \
        -v id='PROJ-[0-9]+' -v skip="PROJ-9" '
      BEGIN { nr = split(roots, root, " "); ns = split(skip, s, " ")
              for (i = 1; i <= ns; i++) skipped[s[i]] = 1 }
      /^@@/ { key = ""; if (match($0, id)) key = substr($0, RSTART, RLENGTH)
              if (key in skipped) key = ""; next }
      key != "" {
        for (r = 1; r <= nr; r++) if (index($0, root[r] "/") == 1) {
          has[key, root[r]] = 1; keys[key] = 1; break }
      }
      END {
        for (k in keys) for (a = 1; a <= nr; a++) if ((k, root[a]) in has) { touched[root[a]]++
          for (b = 1; b <= nr; b++) if (root[a] < root[b] && (k, root[b]) in has) pair[root[a] " " root[b]]++ }
        for (x in pair) { split(x, ab, " ")
          printf "%s\t%s\t%d\t%d\t%d\n", ab[1], ab[2], pair[x], touched[ab[1]], touched[ab[2]] }
        for (k in keys) total++
        printf "total\t%d\n", total > "/dev/stderr"
      }' | sort -t$'\t' -k3,3nr
```

輸出（`total` 那一行印在 stderr）：

```text
total	3
apps/admin	apps/mobile	1	2	1
apps/admin	packages/core	1	2	1
apps/admin	services/api	1	2	2
apps/mobile	packages/core	1	1	1
```

欄位的意思跟以 commit 計數時相同，只是第三到第五欄數的是需求；`total` 是計入的需求總數（排除 `skip` 與沒有編號的 commit 之後），算基準時拿它當分母，不拿 commit 總數。兩份輸出的差別就是兩個偏差：以 commit 計數時，`apps/mobile` 與 `packages/core` 唯一的一次共同修改來自全域改名 `PROJ-9`；以需求計數、排除 `PROJ-9` 之後，這一對仍然有一次共同修改，來自分成兩個 commit 的 `PROJ-1`。`packages/core` 與 `services/api` 只在全域改名時一起被改到，排除之後就不出現。

這條指令要依專案調整的位置：`id` 是需求編號的樣式，`PROJ-[0-9]+` 對應議題追蹤系統常見的「專案代號-流水號」格式，GitHub 的 `#123` 寫成 `#[0-9]+`；`skip` 換成這段期間橫切改動的編號，多個編號以空白分隔；一個標題帶兩個以上的編號時，`match` 只取第一個，其餘的編號不計入；`roots` 與統計期間照〈量測之前〉，要限定期間或目錄時，在 `git log` 後面加上 `--since=...` 與 `-- <目錄>`。這條指令從每個 commit 的標題（`%s`）讀編號；編號寫在 commit 內文的欄位（`Refs: PROJ-12`）時，要改用 `%B` 讀完整訊息，awk 切分 commit 的方式也要跟著改，因為內文的行會跟檔名混在一起，這個改法這次沒有實跑。用 squash merge 的 repo，標題結尾常附上 `(#PR號)`，在 GitHub 上它跟 issue 號共用 `#N` 的編號，取編號之前要先去掉它；子需求歸到根需求、revert 的處理，寫在〈從修改紀錄畫模組邊界〉的[〈用 git 歷史量出熱點〉](/software-design/design-principles/module-boundary-from-change-history/)那一節。

## 單位分在不同 repo 時：以共用的需求編號跨 repo 計數

單位已經分在不同的 repo 時，每個 repo 的 git 歷史只有自己的 commit，要靠需求編號把不同 repo 的改動連起來。這要求編號在各 repo 之間指同一件需求：各 repo 共用同一套議題追蹤系統的代號（`PROJ-123`），或 commit 標題寫明 issue 所在的 repo（`owner/repo#12`）。GitHub、GitLab 的 `#12` 是每個 repo 各自從 1 起算的流水號，A repo 的 `#12` 與 B repo 的 `#12` 是兩件不相干的需求，拿來比對會把號碼碰巧相同的改動算成共同修改。

在示範 repo 的旁邊再建一個 repo，兩個 commit 分別屬於 `PROJ-3` 與 `PROJ-7`：

```bash
cd ..
git init -q extension && cd extension
git config user.email demo@example.invalid && git config user.name demo
echo 1 > export.js; git add -A && git commit -qm "PROJ-3 匯出加欄位"
echo 2 > export.js; git commit -qam "PROJ-7 匯出改格式"
cd ../mono
```

在 `mono` 裡執行下面的指令，輸出的五欄跟以 commit、以需求編號計數的指令相同，單位換成 repo：

```bash
for repo in ../mono ../extension; do
  git -C "$repo" log --no-merges --format=%s \
    | grep -oE 'PROJ-[0-9]+' | sort -u | sed "s|^|$(basename "$repo") |"
done | awk '
  { has[$2, $1] = 1; ids[$2] = 1; repos[$1] = 1 }
  END {
    for (k in ids) for (a in repos) if ((k, a) in has) { touched[a]++
      for (b in repos) if (a < b && (k, b) in has) pair[a " " b]++ }
    for (x in pair) { split(x, ab, " ")
      printf "%s\t%s\t%d\t%d\t%d\n", ab[1], ab[2], pair[x], touched[ab[1]], touched[ab[2]] }
    for (k in ids) total++
    printf "total\t%d\n", total > "/dev/stderr"
  }' | sort -t$'\t' -k3,3nr
```

輸出（`total` 那一行印在 stderr）：

```text
total	5
extension	mono	1	2	4
```

`mono` 的標題裡有 `PROJ-1`、`PROJ-2`、`PROJ-3`、`PROJ-9` 四個編號，`extension` 有 `PROJ-3`、`PROJ-7` 兩個，兩邊共有的 `PROJ-3` 算一次共同修改；`total` 是兩個 repo 合起來的編號數，算基準時當分母。要依專案調整的位置：`for` 後面的 repo 路徑；`grep -oE` 後面的編號樣式；要限定期間時在 `git log` 加上 `--since`。排除橫切的改動時，在 `sort -u` 之後加一段 `grep -vxF -e PROJ-9 -e ...`：`-x` 讓 grep 整行比對，`-F` 把編號當成字面字串，少了 `-x` 時 `-e PROJ-9` 會連 `PROJ-91`、`PROJ-90` 一起排除（`printf 'PROJ-9\nPROJ-91\nPROJ-19\n' | grep -vxF -e PROJ-9` 輸出 `PROJ-91` 與 `PROJ-19`）。`basename "$repo"` 取路徑的最後一段當 repo 的名字，兩個 repo 的資料夾同名時會被合併成一個，這時改成手寫名字（`sed "s|^|app |"`，這個改法這次沒有實跑）；資料夾名含空白時，awk 以空白切欄會切錯，名字同樣要改成手寫、不含空白的名字。各 repo 沒有共用的編號時，這個量法量不到跨 repo 的共同修改；近似的做法是把同一個作者在一小段時間內於不同 repo 的 commit 歸成同一群，偏差是同一段時間做的不相干改動會被算成共同修改（這個做法這次沒有實跑），或由維護者人工列出最近一段期間跨 repo 的需求，當成估計。

## 按月份數跨單位搬移的檔案

單位之間的邊界還沒穩定時，開發者會在單位之間搬移檔案，量到的共同修改反映的是邊界還沒畫好。下面的指令按月份數出搬移到另一個單位（或從 `-- content` 範圍內、不屬於任何單位的路徑搬進單位）的檔案數，用的是同一組單位目錄。git 先套用 `-- content` 這個路徑範圍再偵測改名，從範圍外搬進來的檔案顯示成新增，不會被列出（在 git 2.39.5 上用一個從 `-- content` 範圍外搬進來的檔案實跑過，它顯示成 `A`）：

```bash
git -c core.quotePath=false log --no-merges --since="6 months ago" -M --diff-filter=R \
    --name-status --format='tformat:@@%ad' --date=format:%Y-%m -- content \
  | awk -F'\t' -v roots="content/backend content/devops content/software-design content/report" '
      BEGIN { nr = split(roots, root, " ") }
      function unit(path,   r) { for (r = 1; r <= nr; r++) if (index(path, root[r] "/") == 1) return root[r]; return "" }
      /^@@/ { month = substr($0, 3); next }
      /^R/ { if (unit($2) != unit($3)) moved[month]++ }
      END { for (m in moved) print m "\t" moved[m] }' | sort
```

git 加上 `-M` 時偵測改名，`--diff-filter=R` 只列出改名，`--name-status` 在改名那一行印出相似度（例如 `R100`）、舊路徑與新路徑，三者以 tab 分隔；`--format='tformat:@@%ad'` 與 `--date=format:%Y-%m` 讓每個 commit 前面印一行帶年月的 `@@`。awk 以 tab 切欄（`-F'\t'`），舊路徑與新路徑歸到不同的單位時記一次，同一個單位裡的改名不算。期間取六個月，比逐對計數的期間長，是為了看得到搬移次數逐月的變化，一兩個月的數字分不出是一次性的整理還是持續的調整；這次沒有比較其他長度。

這次的輸出：

```text
2026-07	42
2026-09	41
2026-10	368
2026-11	36
```

這四個月的數字各自來自一次資料夾重整，不是持續的調整：2026-10 的 368 次全部來自 2026-10-27 那一次，going-live、infra、ci、operations、monitoring 這幾個資料夾從 `content/` 第一層收進 `content/devops/` 底下；2026-11 的 36 次來自 2026-11-03 建立 `content/software-design/`、把 `content/ddd/` 與 `content/design-principles/` 搬進去；2026-09 的 41 次來自 2026-09-29 把 `content/sql/` 搬進 `content/backend/01-database/`；2026-07 的 42 次來自 2026-07-08 把 `content/devops/` 底下的一批文章搬到 `content/operations/`。每一次重整都讓相關單位的邊界在那一刻改變，用跨過重整日期的期間量到的共同修改判斷單位之間的關係會判錯，這也是〈量測之前〉把逐對計數的期間起點放在最後一次搬移之後的原因。拿搬移次數判斷邊界穩定了沒有的依據，寫在〔[Git repo 的邊界](/software-design/design-principles/repository-boundary-monorepo-multirepo/)〕的〈單位之間的邊界還沒穩定時〉。

## 共同修改計數的偏差

這幾種計數有幾個方向的偏差，讀數字時要一起考慮：

- **一個需求分成好幾個 commit**：以 commit 計數時偏低，改以需求編號計數修得掉。
- **橫切的改動**：一次改到所有單位，以 commit 計數時偏高，以需求編號計數時用 `skip` 排除。被排除的橫切改動，在單位分開放時每個 repo 都要各做一次，那是分開放的成本，不是單位之間的介面關係。
- **單位的大小**：被大多數 commit 改到的單位，跟任何單位一起出現的次數都多，所以要拿兩個方向的比例跟基準比較，不看第三欄的次數排序。
- **現在的放法**：放在同一個 repo 時，開發者順手跨單位改的成本低，計數偏高；分開放時，開發者會繞開跨 repo 的修改（複製程式碼、延後修改），計數偏低。從 monorepo 量出來判斷要不要拆時，這個數字是高估的。
- **改名**：`--name-only` 不追蹤改名，期間裡搬過目錄的單位會被拆成新舊兩個路徑計數，照〈量測之前〉的期間那一段處理。
- **merge commit**：`--no-merges` 略過 merge commit。改用 `-m` 時，merge 會對每個 parent 各列一次檔案，同一個改動被重複計入；改用 `--first-parent` 時只走主線，以 merge commit 合併的 repo 會把分支上的改動全部記到 merge commit 上。這兩種替代做法這次沒有實跑，結果是照 git 的說明推論的。
