@AGENTS.md

---

# Claude Code 專屬的操作

Claude Code 依上方的 `@` 匯入，在 session 啟動時載入 AGENTS.md（規則的入口）的全文。分冊不用 `@` 匯入，否則每個 session 一啟動就載入全部分冊的全文；要讀哪一份照 `AGENTS.md`〈怎麼讀分冊〉。本檔只寫任何 session 都可能碰到的 Claude Code 操作，其餘的完整規則在 `docs/rules/claude-code.md`。共用的規則不寫在這裡，要改就改 AGENTS.md 或對應的分冊。

## 回覆語言的設定

回覆語言的規則在 `AGENTS.md`〈回覆語言〉。使用者層級的 `~/.claude/settings.json`（`"language": "繁體中文"`）已經把同一條指示注入系統提示；注入之後總結仍然會漂成英文，所以那一條的「送出前確認」照樣要做。

## Skill 的叫用

Claude Code 依 `.claude/skills/<name>/SKILL.md` frontmatter 的 `description` 比對當前任務，自動觸發 skill；系統提示裡會列出每個 skill 的 description。使用者在對話中打 `/<skill-name>` 手動叫用；agent 自己要叫用時用 Skill tool，不在回覆裡打斜線指令。

寫作類 skill 不等自動觸發、由 agent 主動叫用的規則，寫在 `AGENTS.md`〈寫作類 skill 的叫用〉。

## Memory 與規則檔的分工

寫 memory 之前，照 `docs/rules/claude-code.md`〈Memory 只記 repo 與文章以外的事〉判斷這筆內容寫在哪裡。agent 要照做的做法，包括使用者對寫法或工作方式的回饋，即使系統提示把它列為 memory 的一種，也寫進 repo，不寫進 memory。

## 規則分冊的讀取檢查

`.claude/hooks/rule_read_guard.py` 在寫入 repo 內的檔案、`bin/commit-files`、`bin/push-main`、`bin/review-queue` 與 `ssh` 之前查這個 agent 的 transcript，對應的分冊有還沒讀的就拒絕這次工具呼叫，拒絕理由列出要讀的檔案。用 Read 整份讀完（不帶 offset 與 limit）之後，照分冊檢查這次的內容或動作，不合規的先改再重送；subagent 要自己讀，context 被壓縮之後要重讀。

## 提交前對照編輯紀錄

`bin/commit-files` 提交前自己跑 `bin/session-edits-check --staged`，拿 transcript 重播的結果比對要提交的內容，確認 diff 都是這個 session 的編輯。工具只重播 Edit 與 Write，所以要提交的檔案的內容用 Edit 或 Write 改；用其他方式改的檔案，工具會印 `[ASK-USER]`。所以提交前不手動跑 `./bin/mdtools fmt -fix`（pre-commit 會自己跑），要看格式問題時只跑 `-check`。`bin/commit-files` 印出 `[ASK-USER]` 或 `session-edits-check exit` 時，照 `docs/rules/claude-code.md`〈提交前對照編輯紀錄〉處置；其餘的失敗照 `docs/rules/commit-push.md`〈提交〉。

## sandbox 開著時的推送

這一節只管 `bin/push-main`。本 repo 的 `.claude/settings.local.json` 已經把 `bin/push-main *` 列進 sandbox 的 `excludedCommands`，整個呼叫只有 `bin/push-main` 這一條指令時，它在 sandbox 外執行，推送不會因為憑證失敗；前面接 `cd`、後面接輸出轉向時，Claude Code 把整個呼叫留在 sandbox 裡，例外不成立。所以呼叫 `bin/push-main` 時單獨執行，不接其他指令。下面的處置是例外沒有生效時（例如在別台機器、設定被改掉、呼叫不是單獨一條）的備用。

sandbox 開著時（使用者用 `/sandbox` 或 settings 的 `sandbox.enabled` 開啟），Bash 工具的指令預設在 sandbox 裡執行（macOS 上是 Seatbelt）。本 repo 的 remote 是 HTTPS 網址，git 經由 macOS 鑰匙圈的 credential helper（`osxkeychain`）取 GitHub 的憑證，sandbox 裡的指令讀不到，git 改向終端機要帳號，而 Bash 工具沒有終端機，所以推送失敗；sandbox 內外的其他差別見 `content/work-log/claude-code-sandbox-tmpdir.md`。

- **在 main 上**：`bin/push-main` 在 sandbox 裡照常跑。sandbox 開著、而它的輸出含 `fatal: could not read Username for 'https://github.com'`（前綴是 `git push 失敗：` 或 `git fetch 失敗：` 都算）時，用同一條 `bin/push-main --mine <hash...>` 再呼叫一次 Bash 工具，這一次的工具參數帶 `dangerouslyDisableSandbox: true`；出 sandbox 的只有這一次呼叫。
- **不在 main 上**（在分支或 worktree 裡）：`bin/push-main` 推送之前要 fast-forward main 所在的工作樹，sandbox 裡寫不進那裡的可能性高，失敗時 main 的工作樹可能留下寫到一半的檔案。所以第一次呼叫就帶 `dangerouslyDisableSandbox: true`。sandbox 裡已經跑過一次而失敗、main 的工作樹因此多出改動時，不還原那些改動（`AGENTS.md`〈沒有使用者明說就不做的動作〉），出 sandbox 重跑一次，並把 `git -C <main 的工作樹> status --short` 寫進最後一則總結。

推送用的 GitHub 憑證屬於這次的任務（`AGENTS.md`〈推送〉已經授權推送），所以這裡照出 sandbox 重跑處理，不照系統提示「任務沒用到的憑證被擋時告訴使用者」那一支。出 sandbox 的那一次仍印出同一行，或被權限確認拒絕時，照 `docs/rules/commit-push.md`〈推送〉「修不了」那一支，把要重跑的整條指令寫進最後一則總結。`bin/push-main` 的輸出不含這一行時（其他的失敗、`[ASK-USER]`、`[FOLLOW-UP]`），這一節不適用，照 `docs/rules/commit-push.md`〈推送〉處置。為了省掉這一次重跑而改 remote 網址、`credential.helper` 或 sandbox 的設定，會改到每個 session 的環境，agent 不自己改；要不要把 `bin/push-main` 加進 sandbox 的 `excludedCommands`，在總結提一句，由使用者決定。在 main 的工作樹裡，`bin/commit-files` 在 sandbox 裡照常提交，不必出 sandbox。
