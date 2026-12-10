---
title: "Claude Code 開著 sandbox 時，agent 寫不進 .claude/skills 與家目錄的排查：允許寫入的範圍與寫入保護清單、Bash 指令與檔案工具受到的限制不同，以及要頻繁改 skill 時放寬 sandbox 與改用檔案工具的取捨"
date: 2026-12-10
slug: "claude-code-sandbox-protected-write-paths"
description: "Claude Code 開著 sandbox 時，agent 在 repo 裡寫 .claude/skills、.claude/hooks 或設定檔、或在家目錄建資料夾，回報 operation not permitted 時讀：允許寫入的範圍與寫入保護清單在哪裡查，Bash 指令與 Edit、Write 工具各自是否受 sandbox 限制，要頻繁改 skill 時放寬 sandbox 與改用檔案工具的取捨，以及 repo 外的檔案由 agent 在 sandbox 的暫存目錄建好、使用者複製過去的做法"
tags: ["claude-code", "sandbox", "macos", "ai-agent", "skills"]
---

2026-12-10 在一台 macOS 15.3.1 的 Mac 上，Claude Code 2.1.341，用 `/sandbox` 開啟 Bash 指令的 [Sandbox](/llm/knowledge-cards/sandbox/)，權限模式是 auto mode。當時 agent 在這個 blog 的 repo 裡工作，要做兩件事：在使用者的家目錄建一個資料夾，放給其他 AI 服務讀的測試資料；以及改寫 repo 裡 `.claude/skills/` 底下的一份 skill（agent 照著執行的操作說明）。這個 repo 的 skill 會隨工作持續修改，使用者在改之前提出：sandbox 不准寫 `.claude/skills/`，之後要頻繁改 skill，是要改成在 sandbox 外做，還是放寬 sandbox。

這篇整理這兩件事碰到的寫入限制：sandbox 允許寫入的範圍與其中的寫入保護清單，以及讀者在自己的機器上查這兩份清單的位置；Bash 指令與 Edit、Write 工具各自是否受 sandbox 限制；要頻繁改 skill 時，放寬 sandbox 與改用檔案工具兩個做法各自的代價；repo 外的檔案改由 agent 在 sandbox 的暫存目錄建好、使用者自己複製過去的做法；以及依錯誤訊息與寫入方式把被擋的寫入歸到哪一層限制的判斷標準。Write 工具與 sandbox 裡的 Bash 寫進允許寫入的目錄的檔案，在 sandbox 內外是否為同一份、`$TMPDIR` 在 sandbox 內外的差別，寫在〔[Claude Code 開著 sandbox 時，Bash 指令與 Write 寫出的檔案在 sandbox 內外的可見性實驗：允許寫入的目錄裡的檔案、$TMPDIR 在 sandbox 內外的值，以及跨 sandbox 內外傳檔的路徑寫法](/work-log/claude-code-sandbox-tmpdir/)〕。sandbox 裡的指令連本機服務被擋，寫在〔[Claude Code 開著 sandbox 時，agent 使用本機常駐服務的排查：服務由誰啟動與它的生命週期、sandbox 裡的指令連 localhost 被擋的成因，以及 allowLocalBinding 與 allowedDomains 各自管的連線](/work-log/claude-code-sandbox-localhost-service/)〕。

## 允許寫入的範圍與寫入保護清單

Claude Code 在 macOS 上用系統內建的 Seatbelt 實作 sandbox，Bash 工具執行的每一條指令都在 Seatbelt 的存取限制裡跑。寫入的限制由兩份清單組成：

- **允許寫入的範圍**：Claude Code 的 sandbox 文件〈Configure the sandboxed Bash tool〉（`code.claude.com/docs/en/sandboxing`）寫的是目前的工作目錄、每個使用者的暫存目錄（Claude Code 的 sandbox 在這裡給指令一個專用的暫存目錄，下文稱 sandbox 的暫存目錄，就是 sandbox 裡 `$TMPDIR` 指的位置），以及用 `--add-dir` 或設定加進來的目錄。
- **寫入保護清單**：允許寫入的範圍裡，另外禁止 sandbox 裡的指令寫入的路徑。同一份文件的〈Protected paths〉列出完整的清單，其中包括 repo 的 `.claude/settings.json`、`.claude/settings.local.json`、`.claude/skills`、`.claude/hooks`、`.claude/agents`、`.claude/commands`、`.mcp.json`，家目錄的 `.bashrc`、`.zshrc`、`.gitconfig`，以及 `.git` 底下的 `hooks` 與 `config`。

讀者在自己的機器上查這兩份清單的位置是 `/sandbox` 面板的 Config 分頁：〈Protected paths〉寫「To see most of these paths resolved for your machine, run `/sandbox` and open the **Config** tab」。agent 那一側，Claude Code 給 agent 的 Bash 工具說明裡有一份解析好的設定，允許寫入的範圍寫在 `allowOnly`、寫入保護清單寫在 `denyWithinAllow`；這次的 `allowOnly` 是工作目錄（`.`）、`$TMPDIR`、`/tmp/claude`、`/private/tmp/claude` 與幾個 Claude Code 與 npm 的紀錄目錄（其中 `~/.npm/_logs`、`~/.claude/debug` 在家目錄底下）；家目錄本身不在裡面，只有這幾個紀錄目錄在。

工作目錄是 repo 本身，所以 repo 裡大部分的檔案在 sandbox 裡寫得進去，`.claude/skills` 與 `.claude/hooks` 雖然在 repo 裡，卻在寫入保護清單上。寫這篇時在 sandbox 裡對兩個位置各寫一個空檔，一個回報 `operation not permitted`、一個寫入成功：

```bash
: > .claude/skills/.sandbox-write-probe; echo "exit=$?"
: > docs/.sandbox-write-probe-unused && echo "docs-writable"
```

```text
(eval):1: operation not permitted: .claude/skills/.sandbox-write-probe
exit=1
docs-writable
```

`docs/` 是工作目錄底下一般的資料夾。家目錄不在允許寫入的範圍裡，所以 agent 要建測試資料的資料夾時，`mkdir ~/retrieval-bench` 同樣被擋：

```text
mkdir: /Users/<user>/retrieval-bench: Operation not permitted
```

寫入保護清單的用意寫在〈Protected paths〉：這些檔案決定 agent 之後怎麼工作，sandbox 裡的指令寫得進去的話，agent「could grant itself permissions, or add a hook or MCP server that Claude Code runs outside the sandbox」。hook 是 Claude Code 在工具呼叫前後執行的指令，在 sandbox 外跑；一個被 [Prompt Injection](/llm/knowledge-cards/prompt-injection/) 誘導的 agent 只要下一條寫入 hook 的指令，下一次工具呼叫時那段指令就在 sandbox 外執行。

## Bash 指令與 Edit、Write 工具受到的限制

使用者提出 sandbox 不准 Bash 寫 `.claude/skills/` 之後，agent 改 skill 時沒有用 Bash，改用 Write 工具整份改寫 `.claude/skills/blogsearch-lifecycle/SKILL.md`、用 Edit 工具改同一份檔的句子，兩次都寫入成功，之後在 sandbox 裡跑的 `git status` 也列出這份檔被修改，所以檔案工具寫的是工作目錄裡的同一份檔。原因是 sandbox 管的只有 Bash 工具執行的指令，〈Configure the sandboxed Bash tool〉的開頭寫「The sandbox covers shell commands only. Claude's file tools, MCP servers, and command hooks run outside it」。Edit 與 Write 是 Claude Code 自己的檔案工具，不經過 Seatbelt，受的是另一層限制：Claude Code 的權限規則與權限模式（見 [Tool-Use Permission Model](/llm/knowledge-cards/tool-use-permission-model/) 卡）。權限那一層另有一組自己的受保護路徑（Claude Code 權限模式文件 `code.claude.com/docs/en/permission-modes` 的〈Protected paths〉），跟 sandbox 的寫入保護清單是兩份設定、各管一種寫入：檔案工具寫進權限層的受保護路徑時，default 模式跳出確認，auto mode 由審核模型（classifier）決定放行或拒絕。這次的兩次寫入在 auto mode 下被放行，一次觀察不代表 auto mode 對 `.claude/skills` 一律放行。

所以「sandbox 不准寫 `.claude/skills/`」指的是 Bash 指令的寫入：`cat > SKILL.md <<EOF`、`sed -i`、`cp` 這類從 shell 寫檔的做法都被擋。同一份檔用檔案工具改，寫入與否由權限規則決定。兩種寫入都是工具呼叫、都留在 session 的紀錄裡，差別在紀錄的內容：Edit、Write 的紀錄裡有寫入的內容本身，Bash 的紀錄只有指令，`sed -i` 改成了什麼要另外讀檔才看得到。

## 要頻繁改 skill 時的取捨：放寬 sandbox 或改用檔案工具

寫入保護清單不能逐項拿掉。〈Protected paths〉寫「If you add an `allowWrite` entry or an `Edit` allow rule that covers one of these paths, the protection still applies. To turn the protection off, set `filesystem.disabled`, which also turns off the rest of filesystem isolation.」要頻繁改 skill 時有三種做法，前兩種讓 Bash 指令寫得進 `.claude/skills`，第三種不動 sandbox：

- **關掉檔案系統隔離（`filesystem.disabled`）**：換到的是 shell 的寫法都能用（腳本產生檔案、`sed` 批次替換）；付出的是整個檔案系統的寫入限制，不只 `.claude/skills`，家目錄與 hook、設定檔也一起開放給 sandbox 裡的每一條指令。
- **改 skill 時讓指令在 sandbox 外執行**（關掉 sandbox，或對那幾條指令用 `dangerouslyDisableSandbox`：agent 呼叫 Bash 工具時的參數，設成 true 時這一次呼叫在 sandbox 外執行）：那幾條指令同時失去檔案、憑證與對外網路的限制，而且每一次都要經過權限判斷。
- **保留寫入保護清單，改 skill 一律用 Edit、Write 工具**：換到的是保護不變，每一次寫入都經過權限規則、寫入的內容留在工具呼叫的紀錄裡；付出的是不能用 shell 批次改 skill，要改的每一份檔都經過一次檔案工具。

前兩種開放的範圍都遠大於一個資料夾，這次選了保留保護、改用檔案工具。沒有其他限制時，這個取捨剩下的代價是不能用 shell 批次改 skill，換到的是保護不變與每一次寫入的工具呼叫紀錄。這個 repo 另有一點讓代價更小：提交前另有一道檢查，用 agent 的工具呼叫紀錄重播 Edit 與 Write 的編輯，跟要提交的內容比對；有檔案對不上時，提交工具停下來等使用者確認。所以這個 repo 的檔案原本就要用檔案工具改，用 shell 改寫的檔案在提交時同樣會停下來等確認，保留保護沒有多出額外的限制。需要批次改的情形（例如一次替換幾十份 skill 裡的同一個詞），由 agent 用檔案工具逐份改，或由使用者在 sandbox 外執行腳本。

## repo 外的檔案：agent 在 sandbox 的暫存目錄建好，使用者複製過去

家目錄的情形不同：要建的檔案不在 repo 裡。Edit、Write 工具不受 sandbox 限制，寫到工作目錄以外的位置時由權限規則決定放不放行，這次沒有試。agent 先試著用 `dangerouslyDisableSandbox` 在 sandbox 外重跑 `mkdir`，被 auto mode 的審核模型拒絕。最後的做法是 agent 把整個資料夾（`kit`）建在 Claude Code 替這個 session 準備的暫存工作區（scratchpad，sandbox 的暫存目錄底下的一個子目錄），使用者在自己的終端機執行一次複製：

```bash
cp -R <暫存工作區>/kit ~/retrieval-bench
```

`<暫存工作區>` 是 Claude Code 在系統提示裡給這個 session 的 scratchpad 路徑，每個 session 不同。agent 要把完整的絕對路徑寫給使用者：使用者終端機的目前目錄不是 scratchpad，只寫資料夾名時，shell 會把它解析成目前目錄底下的路徑。暫存工作區在重開機或例行清理時可能被清掉，所以要留下的檔案在當天複製出來。

這樣分工，agent 寫入的位置維持在 repo 與 sandbox 的暫存目錄，家目錄的哪一個位置要放什麼，由使用者在複製時決定。另一個做法是使用者在 sandbox 設定的 `sandbox.filesystem.allowWrite` 只加這一個專用資料夾：換到的是 agent 直接寫、不必每次複製，代價是那個資料夾對之後每一條 sandbox 裡的指令開放。測試資料要反覆產生時，複製的次數越多，加進 `allowWrite` 越划算。

同一類限制也會以別的形態出現：工具把快取寫在家目錄時，sandbox 裡的指令同樣寫不進去。這次 `go build` 的編譯快取預設在 `~/Library/Caches/go-build`，在指令前加 `GOCACHE=$TMPDIR/gocache` 把快取放進 sandbox 的暫存目錄之後，編譯才在 sandbox 裡完成。錯誤訊息裡的路徑在家目錄底下、而指令本身看起來跟家目錄無關時，成因跟 `mkdir ~/…` 相同。

## 判斷標準：寫入被擋下時的限制歸類

- **Bash 指令寫工作目錄以外、也不在 sandbox 的暫存目錄的位置**（家目錄、其他專案）：目標不在允許寫入的範圍裡，屬於 sandbox 的允許範圍。sandbox 設定不變時，Bash 指令寫得進的位置主要是工作目錄與 sandbox 的暫存目錄（完整清單在 `/sandbox` 的 Config 分頁），所以 repo 外的檔案要經使用者複製才到得了目的地；把那個目錄加進允許範圍，代價是之後每一條 sandbox 裡的指令都寫得進去。Edit、Write 工具寫 repo 外的位置由權限規則決定，這次沒有試。
- **目標在工作目錄裡，而 Bash 指令回報 `operation not permitted`**：目標在寫入保護清單上（例如 `.claude/skills`、`.claude/hooks`、`.claude/settings*.json`，完整清單在 `/sandbox` 的 Config 分頁）。這個限制只作用在 Bash 指令；Edit、Write 工具不在 sandbox 裡，寫入與否由權限規則決定。
- **用檔案工具也寫不進去**：限制屬於 Claude Code 的權限規則或權限模式（拒絕的規則、確認時被拒、auto mode 的審核模型拒絕），跟 sandbox 無關。
- **考慮為了 Bash 指令的寫入而放寬 sandbox 時**：寫入保護清單只能隨 `filesystem.disabled` 整個關掉，或讓指令在 sandbox 外執行，兩者開放的範圍都遠大於一個資料夾；寫的是 repo 裡的檔案時，檔案工具這個做法不必放寬 sandbox 的任何一項。
