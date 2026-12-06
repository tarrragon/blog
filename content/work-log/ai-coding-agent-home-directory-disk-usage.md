---
title: "AI coding agent 在家目錄的磁碟用量排查：Claude Code、Codex、Antigravity CLI 的資料組成與清理的結果和代價"
slug: "ai-coding-agent-home-directory-disk-usage"
date: 2026-11-30
description: "~/.claude、~/.codex 或 ~/.gemini 佔用的磁碟空間變大，要分辨佔空間的是對話紀錄、subagent 紀錄、plugin 副本還是日誌，再決定調整 Claude Code 的保留天數、手動清理或不處理時回來讀"
tags: ["claude-code", "codex", "antigravity", "coding-agent", "disk-space", "macos", "llm", "troubleshooting"]
---

這篇來自 2026-11-30 在一台 macOS 15.3.1 開發機上的一次磁碟用量查詢。查詢當天機器上裝的版本是 Claude Code 2.1.332、Codex CLI 0.132.0 與 Antigravity CLI 1.5.20（指令名稱是 `agy`）。操作順序是查 `~/.claude` 的大小、清掉超過 5 天沒有活動的 Claude Code session 紀錄、量 `~/.codex` 與 `~/.gemini`，以及分析清理後保留下來的紀錄檔。

這篇整理 AI coding agent（在終端機裡讀寫專案檔案、執行指令的模型工具）在家目錄留下的資料：`~/.claude` 各資料夾的大小與 Claude Code 對話紀錄的組成、紀錄檔裡佔空間的紀錄種類與重複寫入、Claude Code 紀錄的清理單位、列清單的腳本與保留天數設定、`~/.codex` 的組成、重複寫入、紀錄保留與日誌、`~/.gemini` 裡 Antigravity CLI 資料的組成、清理子指令與依版本而變的保留行為，以及依佔最多的項目判斷清理能換到什麼、失去什麼。文中的大小都是這台機器量到的值，隨使用量、工具版本與派子 agent（[Subagent](/llm/knowledge-cards/subagent/)，由主 agent 派出、另外留一份對話紀錄）的次數而變。指令在 macOS 上執行過（正文標明沒有實跑的除外），Linux 沒有實跑。`du` 與腳本的單位是以 1,024 為底的 MiB 與 GiB。

## 家目錄裡的資料夾大小

這幾個工具的對話紀錄與設定主要在家目錄下的 `~/.claude`、`~/.codex` 與 `~/.gemini`，各資料夾的大小用 `du` 取得，往下一層展開用 `find`：

```bash
du -sh ~/.claude ~/.codex ~/.gemini
find ~/.claude -mindepth 1 -maxdepth 1 -exec du -sh {} + | sort -hr | head
```

`du` 加上 `-s` 時每個路徑只印一行總和，`-h` 讓大小帶 K、M、G 單位；三個路徑換成自己機器上存在的資料夾。第二條指令的 `find` 列出指定資料夾下一層的每個項目（檔案與資料夾都算，`-mindepth 1 -maxdepth 1` 限定只有這一層），一起交給 `du -sh` 算大小，再由 `sort -hr` 依帶單位的大小由大到小排，`head` 只留前 10 行。要往下一層看時，把指令裡的 `~/.claude` 換成輸出裡排最前面的資料夾。只用 `du -d 1` 的寫法列不出單一檔案，大型的 `.jsonl` 紀錄與 SQLite 資料庫會看不到。

這台機器的 `~/.claude` 在清理之前是 3.8 GiB。`~/.codex` 與 `~/.gemini` 在清理 Claude Code 紀錄之後才量，分別是 105 MiB 與 42 MiB，這次沒有清它們。`~/.claude` 清理之前的分布如下：

| 路徑            | 清理前大小 | 內容                                                                                         |
| --------------- | ---------- | -------------------------------------------------------------------------------------------- |
| `projects/`     | 3.5 GiB    | 依工作目錄分資料夾的對話紀錄與 memory                                                        |
| `file-history/` | 156 MiB    | Claude Code 編輯檔案之前留下的快照，回復檔案時用                                             |
| `plugins/`      | 63 MiB     | plugin marketplace 的副本、已安裝的 plugin 與快取                                            |
| 其餘            | 約 15 MiB  | skill、指令歷史、狀態列腳本、[shell 快照](/work-log/claude-code-bash-tool-shell-snapshot/)等 |

`projects/` 佔整個 `~/.claude` 九成以上，所以 `~/.claude` 的大小主要由對話紀錄決定。

同一批工具另有資料放在這三個資料夾之外，只看它們會漏掉一部分用量。查詢隔天在這台機器量到的位置如下，這次沒有清它們：

| 路徑                                    | 大小    | 內容                                               |
| --------------------------------------- | ------- | -------------------------------------------------- |
| `~/.local/share/claude/`                | 1.7 GiB | Claude Code 的執行檔版本（`versions/` 佔 1.4 GiB） |
| `/private/tmp/claude-<使用者編號>/`     | 0.7 GiB | Claude Code 各 session 的暫存目錄                  |
| `~/Library/Application Support/Claude/` | 2.2 GiB | Claude 桌面 App 的資料                             |
| `~/.local/bin/agy`                      | 219 MiB | Antigravity CLI 的執行檔                           |

## Claude Code 對話紀錄的組成

`projects/` 底下每個工作目錄有一個資料夾，裡面的紀錄依存放位置分開。表裡的 `<session>` 是 Claude Code 替每次對話產生的識別碼：

| 位置                      | 內容                                                                        | 清理前大小 | 佔比    |
| ------------------------- | --------------------------------------------------------------------------- | ---------- | ------- |
| `<session>/subagents/`    | 這個 session 派出的 subagent 紀錄                                           | 2,354 MiB  | 65%     |
| `<session>.jsonl`         | 主對話紀錄                                                                  | 1,175 MiB  | 33%     |
| `<session>/tool-results/` | 另存成檔案的大型工具輸出                                                    | 80 MiB     | 2%      |
| `memory/`                 | 跨 session 保留的記憶（[Agent Memory](/llm/knowledge-cards/agent-memory/)） | 約 1 MiB   | 不到 1% |

各 session 佔的容量差距很大。`projects/` 裡最大的一個專案資料夾在清理前佔 3.1 GiB。全部專案合計 95 個 session，其中最大的 10 個合計約 2.5 GiB，有 9 個屬於那個專案。最大的一個 session 是 538 MiB：主對話紀錄 184 MiB，以這個 session 的識別碼命名的資料夾 354 MiB（裡面有 184 份 subagent 紀錄，另有工具輸出）。最大的 6 個 session 合計約 1.9 GiB，超過 `projects/` 的一半，它們各有 131 到 203 份 subagent 紀錄，所以大量派 subagent 的少數 session 佔了多數空間。

清理前最舊的對話紀錄日期是 2026-11-03。這台機器沒有設定保留天數，預設是 30 天（設定的說明在〈Claude Code 紀錄的清理與保留天數〉），因此 3.5 GiB 大致是一個月內累積的量。

## Claude Code 紀錄檔裡佔空間的紀錄種類與重複寫入

紀錄檔是 JSON Lines：每一行是一筆 JSON 紀錄，`type` 欄位標出那一筆紀錄的種類。下面的比例只算清理之後留下的 `.jsonl` 紀錄檔，共 1,456 MiB（工具輸出另存的檔案與 memory 不在內），全部屬於最近 5 天有活動的 session，更早的紀錄比例可能不同。

分析用的腳本逐行讀 `~/.claude/projects` 底下的 `.jsonl`，依 `type` 加總位元組數，另外找出夠長、整段是 base64 字元的字串（圖片與 PDF 讀進對話時的編碼），分別加總全部與去掉重複之後的大小。`MIN_CHARS` 是字串長度的門檻，用來排除短識別碼，這次取 4,000，沒有比較其他值；`signature` 欄位存的是模型思考內容的簽章、同樣是 base64 字元，所以排除。腳本只印統計值，不印對話內容。存成 `transcript_usage.py` 之後用 `python3 transcript_usage.py` 執行。腳本不讀環境變數 `CLAUDE_CONFIG_DIR`（Claude Code 用它指定設定目錄的位置）；設了它、或要掃別的位置時，改 `root` 那一行，例如 `root = pathlib.Path("/要掃的資料夾")`。

```python
import collections, json, pathlib, re

root = pathlib.Path.home() / ".claude" / "projects"
MIN_CHARS = 4000
base64_run = re.compile(r"[A-Za-z0-9+/]{%d,}={0,2}" % MIN_CHARS)


def strings(value, key=""):
    if isinstance(value, str):
        yield key, value
    elif isinstance(value, dict):
        for k, v in value.items():
            yield from strings(v, k)
    elif isinstance(value, list):
        for v in value:
            yield from strings(v, key)


files, total = collections.Counter(), collections.Counter()
by_type = collections.defaultdict(collections.Counter)
attachments = collections.defaultdict(collections.Counter)
image_total, image_unique = 0, {}

for path in root.rglob("*.jsonl"):
    group = "subagent" if "subagents" in path.parts else "main"
    files[group] += 1
    with path.open("rb") as handle:
        for line in handle:
            total[group] += len(line)
            try:
                record = json.loads(line)
            except ValueError:
                continue
            kind = record.get("type", "?")
            by_type[group][kind] += len(line)
            if kind == "attachment":
                body = record.get("attachment") or {}
                attachments[group][body.get("type", "?")] += len(
                    json.dumps(body, ensure_ascii=False).encode()
                )
            for key, text in strings(record):
                if key != "signature" and len(text) >= MIN_CHARS and base64_run.fullmatch(text):
                    image_total += len(text)
                    image_unique[hash(text)] = len(text)

MIB = 1024 * 1024
for group in files:
    print(f"{group}: {files[group]} files, {total[group] / MIB:.0f} MiB")
    for kind, size in by_type[group].most_common(6):
        print(f"  {100 * size / total[group]:5.1f}%  {kind}")
    for kind, size in attachments[group].most_common(3):
        print(f"  attachment/{kind}: {size / MIB:.1f} MiB")
everything = sum(total.values())
print(f"all: {everything / MIB:.0f} MiB")
print(f"base64: {image_total / MIB:.0f} MiB ({100 * image_total / max(everything, 1):.0f}%), "
      f"unique {sum(image_unique.values()) / MIB:.0f} MiB")
```

輸出裡 `main`（主對話紀錄）與 `subagent` 兩組各列出檔案數、總大小、佔比最高的 6 個紀錄種類，以及容量前三的 `attachment/<種類>`。最後兩行是全部大小與 base64 字串的大小，`unique` 是去掉重複之後的值；`all: 0 MiB` 代表 `root` 底下沒有讀到紀錄。這台機器佔比前四的紀錄種類如下，其餘併入「其他」：

| 紀錄種類           | 存的內容                       | 主對話（588 MiB） | subagent（868 MiB） |
| ------------------ | ------------------------------ | ----------------- | ------------------- |
| `user`             | 使用者訊息與工具的執行結果     | 49.4%             | 39.0%               |
| `assistant`        | 模型回應                       | 15.5%             | 14.4%               |
| `api-request-blob` | 帶 `hash` 欄位的訊息副本       | 12.4%             | 17.7%               |
| `attachment`       | Claude Code 附加到對話裡的資料 | 11.8%             | 22.2%               |
| 其他               |                                | 10.9%             | 6.7%                |

### 工具輸出在同一個紀錄檔裡的重複寫入

工具的執行結果記在 `user` 紀錄裡，而且同一段內容在一個紀錄檔裡寫了不只一次。依檔案走訪順序取 402 段超過 4,000 字元的工具輸出（每個檔案最多 4 段，不是隨機抽樣），每段取中間一行，在同一個紀錄檔的各欄位裡搜尋：每一段都同時出現在 `user` 紀錄的 `message` 與 `toolUseResult` 兩個欄位，其中 185 段另外出現在 `api-request-blob` 紀錄裡。所以讀進一個大檔案時，那份內容在紀錄檔裡至少寫兩次。

### 圖片與 PDF 的 base64

agent 讀進的圖片與 PDF 以 base64 文字存在紀錄裡，同樣在多個欄位各寫一次。清理後留下的紀錄中，這類字串共 335 MiB（23%），去掉重複之後是 111 MiB。另一支依讀取檔案的副檔名與路徑分類的腳本，只算 `user` 紀錄 `message` 欄位裡讀檔工具（`Read`）的結果：

| 讀取的檔案                                 | 次數     | 大小    | 平均一次   |
| ------------------------------------------ | -------- | ------- | ---------- |
| 圖片與 PDF                                 | 652 次   | 122 MiB | 約 190 KiB |
| 其他檔案（這次是規則檔、skill 檔、文章等） | 4,006 次 | 58 MiB  | 約 15 KiB  |

由平均一次的差距推論，讀取次數相同時，反覆讀截圖確認畫面的工作，紀錄成長得比只讀文字檔的工作快。

### subagent 啟動時寫入的內容

subagent 紀錄裡 `attachment` 這一種紀錄的比例是主對話的將近兩倍。它底下又分成許多類（腳本輸出的 `attachment/<種類>`），佔最多的是系統提示（[System Prompt](/llm/knowledge-cards/system-prompt/)）的快照（`prompt_snapshot`，58 MiB）、skill 清單（`skill_listing`，24 MiB）與指示檔內容（`instructions`，14 MiB，這台機器上是 `CLAUDE.md`、`AGENTS.md` 與 memory 索引）。清理後留下的 670 份 subagent 紀錄幾乎每一份都帶著這些內容，各寫一到兩次，所以份數越多，這些內容佔的容量越大。快照、清單與指示檔合計約 96 MiB，佔 subagent 紀錄的一成多；其餘大部分是工具輸出與模型回應。

subagent 各自重讀同一批檔案佔的量，這次只量了規則檔：最大的專案要求 agent 寫檔之前先讀完規則檔，這類讀取結果在 `message` 與 `toolUseResult` 兩個欄位合計約 24 MiB（不含 `api-request-blob` 裡的副本），佔 868 MiB 不到 3%。要縮小 subagent 紀錄時，重讀規則檔在這個專案只是其中很小的一項。指示檔在每個 session 的載入量與縮減做法在 [規則檔 AGENTS.md 的瘦身紀錄：逼近讀取上限的成因、分冊的按需載入、agent 失敗歸因與修法擴張](/work-log/agents-md-slimming-and-failure-attribution/)。

## Claude Code 紀錄的清理與保留天數

清理以 session 為單位，一個 session 的資料大宗在下列位置，清掉時一起刪：

- `~/.claude/projects/<專案>/<session>.jsonl`
- `~/.claude/projects/<專案>/<session>/`
- `~/.claude/file-history/<session>/`

[Claude Code 的目錄說明文件](https://code.claude.com/docs/en/claude-directory)列出的 session 相關位置不只這些（`session-env/`、`uploads/<session>/`、暫存目錄等），下面的清單不含它們。一個 session 的新舊，取清單涵蓋位置裡最晚的檔案修改時間。逐檔依時間刪的話，主對話紀錄因為最近寫過而留下，同名資料夾裡較早寫成的 subagent 紀錄與工具輸出被刪，同一段對話就缺了一部分。

這次保留最近 5 天，沒有比較其他天數。下列資料不論新舊都不列入清理：

- **各專案的 `memory/`**：內容是跨 session 保留的記憶。很久沒改的記憶檔修改時間也是舊的，直接依時間篩 `projects/` 底下的檔案會把它列進去。
- **執行中的 session**：`~/.claude/sessions/` 底下的 JSON 檔記著執行中程序的 `sessionId`。終端機開著而閒置超過保留天數的 session，只看修改時間會被判成舊的。這份登記是否涵蓋非互動執行的 session，沒有驗證。
- **Claude Desktop 或 Cowork 的 session**：目錄說明文件寫明，在 Desktop 或 Cowork 開始、或最近一次在那裡接續的對話紀錄，不論多舊都保留（2.1.248 起；組織用 managed settings 設了 `cleanupPeriodDays` 等例外除外），要限期清除得另設 `desktopSessionCleanupPeriodDays`。腳本把最後一筆 `entrypoint` 是 `claude-desktop` 的 session 另分一組不列出；這台機器上沒有 Cowork 的樣本，它的值沒有驗證。

下面的腳本照這個單位列出清單，只讀不刪。存成 `list_sessions.py`，執行 `python3 list_sessions.py 5`，引數是要保留的天數。有設 `CLAUDE_CONFIG_DIR` 時，腳本改讀那個目錄。

```python
import collections, json, os, pathlib, re, sys, time

days = float(sys.argv[1])
home = pathlib.Path(os.environ.get("CLAUDE_CONFIG_DIR") or pathlib.Path.home() / ".claude")
uuid = re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")

running = set()
for entry in home.glob("sessions/*.json"):
    running.add(json.loads(entry.read_text()).get("sessionId"))

sessions = collections.defaultdict(list)
for path in [*home.glob("projects/*/*"), *home.glob("file-history/*")]:
    name = path.name[:36]
    if uuid.fullmatch(name):
        sessions[name].append(path)


def last_entrypoint(path):
    found = None
    with path.open("rb") as handle:
        for line in handle:
            if b'"entrypoint"' in line:
                try:
                    found = json.loads(line).get("entrypoint", found)
                except ValueError:
                    pass
    return found


MIB = 1024 * 1024
count, size = collections.Counter(), collections.Counter()
for name, paths in sessions.items():
    files = [f for p in paths for f in ([p] if p.is_file() else p.rglob("*")) if f.is_file()]
    if not files:
        continue
    stats = [f.stat() for f in files]
    newest = max(s.st_mtime for s in stats)
    used = sum(s.st_blocks * 512 for s in stats)
    transcripts = [p for p in paths if p.is_file() and ".jsonl" in p.name]
    if name in running:
        group = "running"
    elif any(last_entrypoint(p) == "claude-desktop" for p in transcripts):
        group = "desktop"
    elif newest < time.time() - days * 86400:
        group = "older"
    else:
        group = "recent"
    count[group] += 1
    size[group] += used
    if group == "older":
        print(f"{time.strftime('%Y-%m-%d', time.localtime(newest))}  {used / MIB:7.1f} MiB")
        for p in paths:
            print(f"    {p}")
for group in ("older", "recent", "running", "desktop"):
    print(f"{group}: {count[group]} sessions, {size[group] / MIB:.0f} MiB")
```

輸出先逐一列出超過天數的 session（最晚修改日期、大小與它的路徑），最後四行是超過天數（`older`）、天數內（`recent`）、執行中（`running`）與 Desktop（`desktop`）各有幾個 session、佔多少容量。只有以識別碼開頭命名的項目會列入，所以 `memory/` 不在清單裡。四行都是 0 代表讀到的目錄裡沒有紀錄。清理時刪的是清單列出的路徑。清單只有日期、大小與路徑，使用者刪之前依專案資料夾與日期確認沒有要留的對話；列出清單之後隔了一段時間才刪的話，重跑一次，因為期間可能有舊 session 被接續。

官方另有以專案為單位的指令 `claude purge <專案路徑> --dry-run`（2.1.288 之前叫 `claude project purge`；`--dry-run` 只印出刪除計畫）。它刪掉整個專案的狀態，包括 `memory/`，沒有依天數篩選的選項；這個指令沒有實跑。

這次清理的對象是超過 5 天沒有活動的 73 個 session，共 136 個檔案與資料夾路徑；當時的清理沒有把 Desktop 的 session 另外分出來。清理後 `~/.claude` 從 3.8 GiB 降到 1.6 GiB，`projects/` 剩 1.5 GiB，`file-history/` 剩 73 MiB。使用者之後不能用 `/resume` 接回被清掉的 session，也不能用它們的快照回復檔案。這次清理釋出約 2.2 GiB，而留下的 `projects/` 仍有 1.5 GiB，全部是最近 5 天有活動的 session，所以在這種使用量下，之後的大小主要隨保留期間內的工作量變動。

Claude Code 自動刪除舊紀錄之前保留幾天，由 `cleanupPeriodDays` 控制，寫在 `~/.claude/settings.json`（有設 `CLAUDE_CONFIG_DIR` 時，`~/.claude` 底下的路徑都改在那個目錄下）：

```json
{
  "cleanupPeriodDays": 14
}
```

目錄說明文件寫明預設值是 30 天、最小值是 1，設成 0 會驗證失敗。超過期限時自動刪除的不只主對話紀錄、subagent 紀錄、工具輸出與 `file-history/` 快照，還包括 plan 檔、貼上內容的快取、debug 紀錄等；記憶檔與上面說的 Desktop、Cowork 對話不在內。同一個期限也用來移除 subagent 與背景 session 留下的 git worktree：[worktree 文件](https://code.claude.com/docs/en/worktrees)寫明有未提交、未追蹤或未推送內容的會保留，而被 gitignore 的檔案不算在內，會跟著 worktree 一起消失。自動清理沒有清單也沒有確認步驟，改小之前用同一個天數跑清單腳本，看得到對話紀錄這一部分會少掉什麼。設定檔讀不了或解析失敗、無法確定保留期間時，自動清理會暫停，`/status` 顯示警告。預設 30 天讓一個月內的對話都還能接回（從機制推論，目錄說明文件沒有說明定為 30 天的理由）。把天數改小換到磁碟空間，付出的是上述資料提前消失；範例的 14 是示意值。已經有設定檔時，加入這一個鍵並保留其他鍵。這次沒有改這個設定。

## `~/.codex` 的組成、紀錄保留與日誌

Codex CLI 的資料夾在這台機器上是 105 MiB，組成跟 Claude Code 不同，最大的一項是 plugin 的副本：

| 路徑                          | 大小      | 內容                                                                                   |
| ----------------------------- | --------- | -------------------------------------------------------------------------------------- |
| `.tmp/plugins/`               | 42 MiB    | [openai/plugins](https://github.com/openai/plugins) 的 git clone                       |
| `sessions/`                   | 34 MiB    | 依年、月、日分資料夾的對話紀錄（`rollout-*.jsonl`）                                    |
| `log/codex-tui.log`           | 13 MiB    | 終端介面的純文字日誌                                                                   |
| `logs_2.sqlite` 與它的 WAL 檔 | 約 12 MiB | SQLite 格式的日誌（[Write-Ahead Log](/backend/knowledge-cards/write-ahead-log/) 模式） |

`.tmp/plugins/` 的大小由上游的 plugin 內容決定（工作樹 30 MiB、`.git` 12 MiB），跟對話量無關。

`sessions/` 的紀錄跟 Claude Code 一樣有重複寫入。指令輸出同時記在 `function_call_output` 與 `exec_command_end` 兩種紀錄裡：超過 500 字元、兩邊對得上呼叫識別碼的輸出有 1,530 組，其中 1,422 組在兩邊找得到同一段文字。這兩種紀錄合計佔 `sessions/` 的一半以上。

這台機器的 Codex 對話紀錄日期在 2026-04-21 到 05-21 之間，之後沒有新的對話；查詢當天最早的紀錄已超過七個月，仍然保留著。[Codex 的設定參考](https://learn.chatgpt.com/docs/config-file/config-reference)沒有列出 `sessions/` 的自動清理設定。刪除對話的做法依版本而不同，版本用 `codex --version` 查：

- **0.140.0 起**：[release notes](https://github.com/openai/codex/releases/tag/rust-v0.140.0) 記載加入 `codex delete` 與 `/delete`，永久刪除指定的對話並清掉它的 subagent，刪除前有確認；這個指令沒有實跑。
- **更舊的版本**（這台機器的 0.132.0 在內）：`codex --help` 沒有刪除子指令，手動做法是刪 `rollout-*.jsonl` 檔。挑檔案要看修改時間，因為接續舊對話時 Codex 寫回原本的檔案：這台機器的 8 個紀錄檔有 3 個的修改日期晚於所在的日期資料夾。`find ~/.codex/sessions -name 'rollout-*.jsonl' -mtime +30` 只列出超過 30 天沒有修改的檔案（30 是示意值）。刪掉的對話預期不能再用 `codex resume` 接回；索引資料庫 `state_5.sqlite` 記著各紀錄檔的路徑，手動刪檔後那些列預期仍在（兩點是推論，沒有實跑）。

各月份的紀錄佔多少用 `du -h -d 2 ~/.codex/sessions` 看，`-d 2` 讓輸出列到月份這一層。

`codex-tui.log` 是否繼續寫入也由版本決定。[0.134.0 起](https://github.com/openai/codex/pull/24081)只有明確設定 `log_dir` 時才寫這個純文字日誌；更早的版本預設寫在日誌目錄（`$CODEX_HOME/log`，這台機器上是 `~/.codex/log`）並持續往後附加。這台機器的 0.132.0 屬於更早的版本，13 MiB 是它在使用期間累積的量。

## `~/.gemini` 裡的 Antigravity CLI 資料

`~/.gemini` 在這台機器上的 42 MiB 幾乎全部在 `antigravity-cli/`，也就是 `agy` 的資料夾；機器上沒有安裝 Gemini CLI。裝了其他使用同一個資料夾的工具時，裡面的組成會不同。

| `antigravity-cli/` 底下的路徑 | 大小   | 內容                                               |
| ----------------------------- | ------ | -------------------------------------------------- |
| `conversations/<id>.db`       | 23 MiB | 一個對話一個 SQLite 資料庫，逐步驟存放內容         |
| `brain/<id>/`                 | 14 MiB | 同一個對話的逐字紀錄、媒體檔、工具步驟與工作暫存檔 |
| `log/`                        | 3 MiB  | CLI 的日誌，檔名帶啟動時間                         |

量測時只有一個保存中的對話，而且正在進行，所以表裡的大小在量測期間持續增加。這個對話合計約 37 MiB，其中 `brain/<id>/.system_generated/logs/` 就有 11 MiB，內容包含兩份逐字紀錄（`transcript.jsonl` 與 `transcript_full.jsonl`）、分段存放的紀錄（`chunks/`）與媒體檔。

`agy` 對舊對話的預設保留行為依版本而變，版本用 `agy --version` 查。[antigravity-cli 的 release notes](https://github.com/google-antigravity/antigravity-cli/releases) 記載 1.5.15 起預設保留全部對話，之前的版本在啟動時刪掉最近 500 個以外的舊對話；管理對話的 `list` 與 `clean` 子指令在 1.5.19 加入：

```bash
agy conversations list --limit 0
agy conversations clean --older-than 30d --dry-run
agy conversations clean <id> --dry-run
```

`list` 預設只列最大的 20 個對話，`--limit 0` 列出全部。欄位是識別碼、大小、修改時間、狀態（`active` 是進行中）與標題，最前面是總量；查詢當天回報的總量 23.0 MB 對得上資料庫檔，沒有計入 `brain/`。

`clean` 要至少給一個篩選條件：

- `--older-than`：清掉多久以前的對話（`30d`、`2w`、`24h` 這種寫法；30 天是示意值）。
- `--keep-recent N`：保住最近修改的 N 個。跟其他條件併用時，最近修改的 N 個不會列入刪除對象；單獨給時它自己就是篩選條件，最近 N 個以外的對話全部列為刪除對象（1.5.20 以 `--dry-run` 實測）。
- `--min-size` 或對話識別碼：依大小或指定對話篩選，第三條的 `<id>` 填 `list` 印出的值；這兩種沒有實跑。

`--dry-run` 只列出符合條件的對話，拿掉它才會刪除；依 `--help` 的 `--yes` 說明推論，刪除前會先詢問確認。另一個程序正開著的對話會被略過。這次只執行了預覽，`--older-than 30d` 的結果是沒有符合的對話，實際刪除沒有執行。[官方的對話管理文件](https://antigravity.google/docs/cli/conversations.md)寫明 `clean` 保留給使用者看的產出檔（implementation plan、walkthrough 等）。1.5.20 另有壓縮閒置對話的 `compact` 子指令，原檔留作備份，備份在加 `--delete-backups` 刪掉之前仍佔空間（依 `--help` 推論，沒有實跑）。

清理之後 `brain/<id>/` 可能還在。除了上述刻意保留的產出檔，另有一則[回報](https://github.com/google-antigravity/antigravity-cli/issues/1984)指出 `clean` 刪掉資料庫之後整個留下 `brain/<id>/`，回報的版本是 1.5.19，留言指出 1.5.20 仍可重現。識別碼不在 `list --limit 0` 裡的資料夾是已刪對話留下的，裡面可能有要留的產出檔，刪之前先打開看；各資料夾剩多少用 `du -sh ~/.gemini/antigravity-cli/brain/*` 量。

## 依佔最多的項目判斷清理的結果與代價

磁碟剩餘空間是判斷清理能否消除空間限制（安裝失敗、建置寫不進檔案、系統警告）的依據。需要空間時，先寫下要多少，再比對兩個值：資料所在磁碟區的可用空間（`df -h ~` 的 `Avail` 欄；資料目錄移到別的磁碟區時改填那個路徑），以及實際刪得掉的量（Claude Code 取清單腳本的 `older`，其他工具取各自預覽列出的量；整個資料夾的大小含不會刪的資料，只能當上限）。兩者相加仍低於需要量時，清這些解決不了，而刪除不能復原；家目錄隱藏資料夾以外的佔用從 [macOS 磁碟空間被吃光的診斷流程](/macos/macos_disk_space_diagnosis/)逐層定位，開發工具鏈各項目的刪除判讀寫在[開發機的定期空間清理：專案產物、快取、並存的工具鏈版本、虛擬磁碟與 App 沙箱容器的判讀](/macos/macos_developer_periodic_cleanup/)。`Avail` 的單次讀數也會浮動：這台機器在查詢隔天沒有刪任何資料的情況下，量到 878 MiB 到 5.0 GiB。沒有具體的空間需求時，清理是整理，判斷依據換成刪掉之後失去什麼。

下表的「舊」指超過打算保留的天數，Claude Code 的紀錄比清單腳本 `older` 與 `recent` 兩行的容量：

| 佔最多的項目                       | 清理的結果與代價                                                                                                                                        |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code 紀錄，容量大半是舊的   | 清舊紀錄或縮短保留天數能釋出空間，代價是那些對話不能接回、快照不能回復檔案                                                                              |
| Claude Code 紀錄，容量大半是近期的 | 照原本的保留天數清理，釋出有限；現在要空間時，選項是縮短保留天數或挑容量大的 session 清（代價同上）。紀錄成長來自 subagent 份數與讀進對話的大檔案、圖片 |
| Codex 的 `sessions/`               | 刪除能釋出空間，那些對話不能再接回；做法依版本，見 Codex 那一節                                                                                         |
| Antigravity CLI 的對話             | `clean` 預期釋出資料庫的空間（依說明推論，沒有實際刪除）；`brain/<id>/` 可能留下                                                                        |
| `~/.claude/plugins/`               | 目錄說明文件列為不要刪的路徑，刪掉會失去已安裝的 plugin                                                                                                 |
| `~/.codex/.tmp/plugins/`           | 大小跟對話量無關；刪掉之後是否重新下載沒有實跑，這次保留                                                                                                |
| 日誌                               | 失去排錯時能查的舊紀錄；仍在寫入的日誌清掉後會再長回來                                                                                                  |
| 三個資料夾以外的執行檔、暫存與 App | 這次沒有清，清理的結果沒有驗證                                                                                                                          |

刪日誌之前先停掉寫它的工具：工具還開著檔案時刪掉，空間不會立刻釋出；SQLite 日誌的主檔、`-wal` 與 `-shm` 檔要一起處理，只刪其中一個可能讓資料庫損壞（兩點是作業系統與 SQLite 的一般機制，沒有實跑）。

這些資料夾裡混著性質不同的檔案。對話紀錄的價值隨時間降低；memory、設定與 skill 屬於[開發機的定期空間清理](/macos/macos_developer_periodic_cleanup/)所說的狀態資料，沒有工具會把它們重建回來。整個資料夾刪掉會連它們一起失去。登入憑證放哪裡依工具與平台而異：Codex 在這台機器上是 `~/.codex/auth.json`，Claude Code 在 macOS 上預設存在系統的鑰匙圈（[官方文件](https://code.claude.com/docs/en/authentication)），所以刪掉 `~/.claude` 不等於登出。
