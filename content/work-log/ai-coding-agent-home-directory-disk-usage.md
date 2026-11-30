---
title: "AI coding agent 在家目錄的磁碟用量排查：Claude Code、Codex、Antigravity CLI 的紀錄組成與清理設定"
slug: "ai-coding-agent-home-directory-disk-usage"
date: 2026-11-30
description: "~/.claude、~/.codex 或 ~/.gemini 佔用的磁碟空間變大，要分辨佔空間的是對話紀錄、subagent 紀錄、日誌還是快取，再決定改保留設定、手動清理或不處理時回來讀"
tags: ["claude-code", "codex", "antigravity", "磁碟空間", "llm", "排查"]
---

這篇來自 2026-11-30 在一台 macOS 15.3.1 開發機上的一次磁碟用量查詢。查詢當天機器上裝的版本是 Claude Code 2.1.332、Codex CLI 0.132.0 與 Antigravity CLI 1.5.20（指令名稱是 `agy`）。操作順序是查 `~/.claude` 的大小、清掉超過 5 天沒有活動的 Claude Code session 紀錄、量 `~/.codex` 與 `~/.gemini`，以及分析留下的紀錄檔。

這篇整理 AI coding agent（在終端機裡讀寫專案檔案、執行指令的模型工具）在家目錄留下的資料：`~/.claude` 各資料夾的大小與 Claude Code 對話紀錄的組成、紀錄檔裡佔空間的紀錄種類與重複寫入、依時間清理時要保留的檔案與保留天數的設定、`~/.codex` 的組成、`~/.gemini` 裡 Antigravity CLI 資料的組成與清理子指令，以及依佔最多的項目判斷清理能換到什麼、失去什麼。文中的大小都是這台機器當天量到的值，隨使用量、工具版本與派 [Subagent](/llm/knowledge-cards/subagent/)（主 agent 派出去、另外留一份對話紀錄的子 agent）的次數而變。`du` 與腳本的單位是以 1,024 為底的 MiB 與 GiB。

## 家目錄裡的資料夾大小

AI coding agent 的本機資料集中在家目錄下以工具或廠商命名的隱藏資料夾，各資料夾的大小用 `du` 取得：

```bash
du -sh ~/.claude ~/.codex ~/.gemini
du -h -d 1 ~/.claude | sort -hr | head
```

第一行的 `-s` 讓每個路徑只印一行總和，`-h` 讓大小帶 K、M、G 單位，三個路徑換成自己機器上存在的資料夾。第二行的 `-d 1` 印出 `~/.claude` 自己的總和與下一層各資料夾的大小，`sort -hr` 依帶單位的大小由大到小排，`head` 只留前 10 行，所以第一行是總和。要往下一層看時，把指令裡的 `~/.claude` 換成輸出第二行的路徑，也就是最大的子資料夾。

這台機器的 `~/.claude` 在清理之前是 3.8 GiB。`~/.codex` 與 `~/.gemini` 在清理 Claude Code 紀錄之後才量，分別是 105 MiB 與 42 MiB，這次沒有清它們。`~/.claude` 清理之前的分布如下：

| 路徑            | 清理前大小 | 內容                                             |
| --------------- | ---------- | ------------------------------------------------ |
| `projects/`     | 3.5 GiB    | 依工作目錄分資料夾的對話紀錄與 memory            |
| `file-history/` | 156 MiB    | Claude Code 編輯檔案之前留下的快照，回復檔案時用 |
| `plugins/`      | 63 MiB     | plugin marketplace 的副本與快取                  |
| 其餘            | 約 15 MiB  | skill、指令歷史、狀態列腳本、shell 快照等        |

`projects/` 佔整個 `~/.claude` 九成以上，所以這個資料夾的大小主要由對話紀錄決定。

## Claude Code 對話紀錄的組成

`projects/` 底下每個工作目錄有一個資料夾，裡面的紀錄依存放位置分開：

| 位置                      | 內容                              | 清理前大小 | 佔比    |
| ------------------------- | --------------------------------- | ---------- | ------- |
| `<session>/subagents/`    | 這個 session 派出的 subagent 紀錄 | 2,354 MiB  | 65%     |
| `<session>.jsonl`         | 主對話紀錄                        | 1,175 MiB  | 33%     |
| `<session>/tool-results/` | 另存成檔案的大型工具輸出          | 80 MiB     | 2%      |
| `memory/`                 | 跨 session 保留的記憶             | 約 1 MiB   | 不到 1% |

`<session>` 是 Claude Code 替每次對話產生的識別碼。

各 session 佔的容量差距很大。`projects/` 裡最大的一個專案資料夾在清理前佔 3.1 GiB。全部專案合計 95 個 session，其中最大的 10 個合計約 2.5 GiB，有 9 個屬於那個專案。最大的一個 session 是 538 MiB：主對話 184 MiB，同名資料夾（184 份 subagent 紀錄與工具輸出）共 354 MiB。最大的 6 個 session 各有 131 到 203 份 subagent 紀錄，所以總量的大部分來自少數大量派 subagent 的 session。

清理前最舊的對話紀錄日期是 2026-11-03。這台機器沒有設定保留天數，預設是 30 天（設定的說明在〈依時間清理與保留天數〉），因此 3.5 GiB 大致是一個月內累積的量。

## 紀錄檔裡佔空間的紀錄種類與重複寫入

紀錄檔是 JSON Lines：每一行是一筆 JSON，`type` 欄位標出這一筆的種類。下面的比例取自清理之後留下的 1,456 MiB，全部屬於最近 5 天有活動的 session，更早的紀錄比例可能不同。

分析用的腳本逐行讀 `~/.claude/projects` 底下的 `.jsonl`，依 `type` 加總位元組數，另外找出長度 4,000 字元以上、整段是 base64 字元的字串（圖片與 PDF 讀進對話時的編碼），分別加總全部與去掉重複之後的大小。4,000 字元是用來排除短識別碼的門檻，取這個值時沒有比較其他值；`signature` 欄位存的是模型思考內容的簽章、同樣是 base64 字元，所以排除。腳本只印統計值，不印對話內容。存成 `transcript_usage.py` 之後用 `python3 transcript_usage.py` 執行；要掃別的位置時改 `root` 那一行。

```python
import collections, json, pathlib, re

root = pathlib.Path.home() / ".claude" / "projects"
base64_run = re.compile(r"[A-Za-z0-9+/]{4000,}={0,2}")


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
                if key != "signature" and len(text) >= 4000 and base64_run.fullmatch(text):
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

輸出裡 `main` 與 `subagent` 兩組各列出檔案數、總大小、佔比最高的紀錄種類，以及容量前三的 `attachment/<種類>`。最後兩行是全部大小與 base64 字串的大小，`unique` 是去掉重複之後的值。這台機器的紀錄種類分布如下：

| 紀錄種類           | 主對話（588 MiB） | subagent（868 MiB） |
| ------------------ | ----------------- | ------------------- |
| `user`             | 49.4%             | 39.0%               |
| `assistant`        | 15.5%             | 14.4%               |
| `api-request-blob` | 12.4%             | 17.7%               |
| `attachment`       | 11.8%             | 22.2%               |
| 其他               | 10.9%             | 6.7%                |

### 工具輸出在同一個紀錄檔裡的重複寫入

工具的執行結果記在 `user` 紀錄裡，而且同一段內容在紀錄檔裡寫了不只一次，這一種紀錄因此佔比最高。按檔案走訪順序取 402 段超過 4,000 字元的工具輸出（每個檔案最多 4 段，不是隨機抽樣），每段拿中間一行比對：每一段都同時出現在 `user` 紀錄的 `message` 與 `toolUseResult` 兩個欄位，其中 185 段另外出現在同一個檔案的 `api-request-blob` 紀錄裡（這種紀錄帶有 `hash` 欄位與一則訊息 `message`）。所以讀進一個大檔案時，紀錄檔至少增加那份內容的兩份副本。

### 圖片與 PDF 的 base64

agent 讀進的圖片與 PDF 以 base64 文字存在紀錄裡，而且跟其他工具輸出一樣在多個欄位各存一份。清理後留下的紀錄中，這類字串共 335 MiB（23%），去掉重複之後是 111 MiB。另一支依讀取檔案的副檔名與路徑分類的腳本，只算 `user` 紀錄 `message` 欄位裡讀檔工具（`Read`）的結果：圖片與 PDF 讀了 652 次、122 MiB，其他檔案（這次是規則檔、skill 檔、文章等）讀了 4,006 次、58 MiB。平均一次分別約 190 KiB 與 15 KiB，由此推論，反覆讀截圖確認畫面的工作，紀錄成長得比只讀文字檔的工作快。

### subagent 啟動時寫入的內容

subagent 紀錄裡 `attachment` 紀錄的比例是主對話的將近兩倍。這種紀錄存的是 Claude Code 附加到對話裡的資料，subagent 這一組最大的是系統提示的快照（`prompt_snapshot`，58 MiB）、skill 清單（`skill_listing`，24 MiB）與指令檔內容（`instructions`，14 MiB）。清理後留下的 670 份 subagent 紀錄幾乎每一份都帶著這些內容，各寫一到兩次，所以份數越多，這些內容佔的容量越大。這三項合計約 96 MiB，佔 subagent 紀錄的一成多；其餘大部分是工具輸出與模型回應。

這次量到的主要專案是一個要求 agent 寫檔之前先讀完規則檔的 repo，派出的 subagent 也各自重讀。讀規則檔的輸出在 subagent 紀錄的 `message` 與 `toolUseResult` 兩個欄位合計約 24 MiB，佔 868 MiB 不到 3%。subagent 紀錄的大小主要來自各份裡的工具輸出與模型回應，份數越多累加越多；規則檔的重讀只佔一小部分。

## 依時間清理與保留天數

清理以 session 為單位。一個 session 的新舊，取下列位置裡最晚的檔案修改時間：主對話紀錄、`projects/` 裡的同名資料夾、`file-history/` 裡的同名資料夾。用整個 session 判定，是因為 subagent 紀錄與工具輸出放在以主對話命名的資料夾裡、屬於同一段對話，逐檔依時間刪會留下缺了一部分的對話。

這次以 5 天為界（這次要保留的範圍，沒有比較其他天數），下列檔案不在清理範圍：

- **各專案的 `memory/`**：內容是跨 session 保留的記憶，跟某一次對話的新舊無關。
- **執行中的 session**：`~/.claude/sessions/` 底下的 JSON 檔記著執行中程序的 `sessionId`。清單列出後拿這些值核對，這次沒有命中。

超過 5 天沒有活動而且不在排除範圍的是 73 個 session，對應 136 個檔案與資料夾路徑。清理後 `~/.claude` 從 3.8 GiB 降到 1.6 GiB，`projects/` 剩 1.5 GiB，`file-history/` 剩 73 MiB。使用者之後不能用 `/resume` 接回被清掉的 session，也不能用它們的快照回復檔案。最近 5 天有活動的 session 就佔了 1.5 GiB，所以在這種使用量下，縮短保留天數只讓舊紀錄更早刪掉，資料夾的大小仍然主要隨近期的工作量變動。

Claude Code 自動刪除舊紀錄之前保留幾天，由 `cleanupPeriodDays` 控制，寫在 `~/.claude/settings.json`：

```json
{
  "cleanupPeriodDays": 14
}
```

[Claude Code 的目錄說明文件](https://code.claude.com/docs/en/claude-directory)寫明預設值是 30 天、最小值是 1，設成 0 會驗證失敗；超過期限的主對話紀錄、subagent 紀錄、工具輸出與 `file-history/` 快照會被自動刪除，`memory/` 的記憶檔不在刪除範圍。預設 30 天讓一個月內的對話都還能接回（從機制推論，上述文件沒有說明這個預設值服務的情境）。改小換到的是磁碟空間，付出的是較早的對話與快照提前消失；範例的 14 是示意值。已經有的設定檔只需要加入這一個鍵，其他鍵保留。這次沒有改這個設定，只做了一次手動清理。

## `~/.codex` 的組成

Codex CLI 的資料夾在這台機器上是 105 MiB，組成跟 Claude Code 不同，最大的一項是 plugin 的副本：

| 路徑                          | 大小      | 內容                                                             |
| ----------------------------- | --------- | ---------------------------------------------------------------- |
| `.tmp/plugins/`               | 42 MiB    | [openai/plugins](https://github.com/openai/plugins) 的 git clone |
| `sessions/`                   | 34 MiB    | 依日期分資料夾的對話紀錄（`rollout-*.jsonl`）                    |
| `log/codex-tui.log`           | 13 MiB    | 終端介面的純文字日誌                                             |
| `logs_2.sqlite` 與它的 WAL 檔 | 約 12 MiB | SQLite 格式的日誌                                                |

`.tmp/plugins/` 的大小由上游的 plugin 內容決定（工作樹 30 MiB、`.git` 12 MiB），跟對話量無關。

`sessions/` 的紀錄跟 Claude Code 一樣有重複寫入。指令輸出同時記在 `function_call_output` 與 `exec_command_end` 兩種紀錄裡：超過 500 字元、兩邊對得上呼叫識別碼的 1,530 筆輸出中，有 1,422 筆在兩邊找得到同一段文字。這兩種紀錄合計佔 `sessions/` 的一半以上。

這台機器的 Codex 對話紀錄日期落在 2026-04-21 到 05-21 之間，之後沒有新的對話；到查詢當天，最早的紀錄已超過七個月，仍然保留著。

`codex-tui.log` 是終端介面的純文字日誌，[Codex 的設定參考](https://learn.chatgpt.com/docs/config-file/config-reference)寫明日誌目錄由 `log_dir` 控制，預設是 `$CODEX_HOME/log`（這台機器上是 `~/.codex/log`），明確設定 `log_dir` 時才啟用這個檔案。這台機器的 `config.toml` 沒有設 `log_dir`，檔案仍然存在，最後一段由查詢當天安裝的 0.132.0 寫下（日誌裡有那個版本的對話識別碼），時間停在最後一次對話的 05-21。由此推測設定參考描述的版本比 0.132.0 新。日誌停在舊日期可能只是之後沒有用過工具，所以判斷自己機器上的這個檔案是否仍會增長，要拿它的最後修改時間（`ls -l ~/.codex/log/`）對照最後一次對話的日期：兩者相近代表工具使用時仍在寫入，日誌明顯早於後來的對話代表它已經停止寫入。

## `~/.gemini` 裡的 Antigravity CLI 資料

`~/.gemini` 在這台機器上的 42 MiB 幾乎全部在 `antigravity-cli/`，也就是 `agy` 的資料夾；機器上沒有安裝 Gemini CLI。裝了其他使用同一個資料夾的工具時，裡面的組成會不同。

| `antigravity-cli/` 底下的路徑 | 大小   | 內容                                               |
| ----------------------------- | ------ | -------------------------------------------------- |
| `conversations/<id>.db`       | 23 MiB | 一個對話一個 SQLite 資料庫，逐步驟存放內容         |
| `brain/<id>/`                 | 14 MiB | 同一個對話的逐字紀錄、媒體檔、工具步驟與工作暫存檔 |
| `log/`                        | 3 MiB  | CLI 的日誌，檔名帶啟動時間                         |

量測時只有一個保存中的對話，而且正在進行，所以表裡的大小在量測期間持續增加。這個對話合計約 37 MiB，其中 `brain/<id>/.system_generated/logs/` 就有 11 MiB，內容包含兩份逐字紀錄（`transcript.jsonl` 與 `transcript_full.jsonl`）、分段存放的紀錄（`chunks/`）與媒體檔。

`agy` 內建管理對話的子指令：

```bash
agy conversations list
agy conversations clean --older-than 30d --keep-recent 5 --dry-run
```

`list` 列出保存的對話與各自的大小；這台機器上它回報的總量是 23.0 MB，對得上資料庫檔，沒有計入 `brain/`。第二行是清理的預覽：`--older-than` 填要清掉多久以前的對話（`30d`、`2w`、`24h` 這種寫法），`--keep-recent` 填不論新舊都保留的最近對話數（不給時是 0），兩個值這裡都是示意值；`--dry-run` 只列出符合條件的對話，拿掉它才會刪除。參數說明取自 `agy conversations clean --help`，其中沒有寫不給 `--older-than` 時的行為。這台機器上執行預覽的結果是沒有符合的對話，實際刪除沒有執行。

`agy` 對舊對話的預設保留行為依版本而變。[antigravity-cli 的 release notes](https://github.com/google-antigravity/antigravity-cli/releases) 記載 1.5.15 起預設保留全部對話，之前的版本在啟動時刪掉最近 500 個以外的舊對話；`list` 與 `clean` 在 1.5.19 加入。另有一則[回報](https://github.com/google-antigravity/antigravity-cli/issues/1984)指出 `clean` 刪掉資料庫之後留下 `brain/<id>/`，回報的版本是 1.5.19，留言指出 1.5.20 仍可重現。受影響的版本上，清完之後要再量一次 `brain/` 才知道空間釋出多少。

## 依佔最多的項目判斷清理的結果與代價

磁碟用量的處置取決於最大的那一項是什麼、工具是否會自動刪除它，以及刪掉之後失去什麼。表裡的「舊」指超過打算保留的天數：

| 量到的情形                       | 清理的結果與代價                                                                 |
| -------------------------------- | -------------------------------------------------------------------------------- |
| 對話紀錄佔大部分，而且多是舊的   | 清舊紀錄或縮短保留天數能釋出空間，代價是那些對話不能接回                         |
| 對話紀錄佔大部分，而且多是近期的 | 依時間清理釋出的量有限；成長來自派 subagent 的次數、讀進對話的圖片與大檔案       |
| 最大的一項是 plugin 副本或快取   | 大小跟對話量無關，清對話紀錄不會讓它變小                                         |
| 最大的一項是日誌                 | 停止寫入的日誌清掉後空間不會再被它佔回；工具使用時仍在寫入的日誌清掉後會再長回來 |
| 整個資料夾相對於剩餘磁碟空間很小 | 清理換到的空間小，而刪除不能復原                                                 |

這些資料夾裡混著性質不同的檔案：對話紀錄的價值隨時間降低，memory、設定、skill 與登入憑證的價值跟建立時間無關。整個資料夾刪掉會連 memory、設定、skill 與登入憑證一起失去。刪除之前以 session 為單位列出清單（路徑與該 session 最晚的修改時間），再拿 `~/.claude/sessions/` 記著的 `sessionId` 核對；清單裡混進 `memory/` 或執行中的 session 時，在刪除之前就看得出來。
