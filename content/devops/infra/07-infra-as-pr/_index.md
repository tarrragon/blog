---
title: "模組七：infra 走 PR 流程與自動化護欄"
date: 2026-06-26
description: "infra 變更走 PR → plan → review diff → 合併 → apply，配 fmt / validate / tflint / checkov / tfsec 與 Atlantis 自動化，讓基礎設施可審查、可回溯、可交接；以及主控台與 IaC 的分工、主控台上的手動修改怎麼查、怎麼撤回或寫回"
weight: 8
tags: ["infra", "ci-cd", "review", "tflint", "checkov"]
aliases: ["/infra/07-infra-as-pr/"]
---

infra 變更要走跟 application code 一樣的流程：開分支、提 PR、跑檢查、review diff、合併、發布。這條原則把基礎設施變更從「某個人在自己終端機 apply」轉成「團隊可審查的紀錄」，是 IaC 真正兌現價值的地方，也是解開「只有我懂 infra」這個單點依賴的關鍵。基礎設施跟程式碼一樣會出錯、會需要回溯、會交接給別人，所以它需要同一套保護機制。

## infra 變更走 code 流程

infra 變更的標準路徑是 PR → plan → review diff → 合併 → apply。這個順序的核心責任是把「執行前先看清楚要改什麼」變成強制步驟，而不是 apply 之後才從事故裡發現改錯了。每個環節各自承擔一段審查責任，少掉任一段，infra 就退回到不可審查的狀態。

`terraform plan` 是這條鏈裡最關鍵的一環。它把當前 state、雲端實際資源、與目標設定三方比對，產出一份「會新增 / 修改 / 刪除哪些資源」的 diff。這份 diff 是 review 的對象：reviewer 直接看 plan 算出來的實際變更，而非讀 HCL 自行想像結果。一個容易被低估的判讀訊號是 plan 裡的 `destroy` 與 `replace`（顯示為 `-/+`）— 改一個看似無害的欄位（例如某些雲資源的 `name`、或資料庫的 `identifier`）可能觸發整個資源重建，對有狀態的服務代表資料遺失或停機。Review 階段抓到這個 `-/+`，比 apply 到一半才發現便宜太多。

把 plan 結果貼回 PR 是讓 review 真正生效的做法。流程上，PR 觸發 CI 跑 plan，plan 輸出回貼成 PR comment，reviewer 連同程式碼 diff 一起看；approve 後才允許合併，合併才觸發 apply。這裡有個取捨：plan 與 apply 之間若隔了很久，雲端實際狀態可能已經漂移（有人手動改了、或別的 PR 先 apply 了），導致 apply 時的 plan 跟 review 時看到的不一致。多數團隊在 apply 階段會重跑一次 plan 並要求它與 review 時一致，代價是流程多一道、但換到「review 看到的就是實際執行的」這個保證。

風險邊界落在 apply 失敗的回退上。infra apply 不像程式碼部署可以直接 rollback 到上一版 image — 中途失敗時部分資源已經建立、state 可能處於半完成狀態。所以 PR 流程的價值不只在事前審查，也在事後可追溯：每次變更都對應一個 commit 與一個 PR，要回溯時知道是哪次改的、為什麼改、誰 review 的。

## fmt 與 validate：最便宜的第一道檢查

`fmt` 與 `validate` 是進到任何安全掃描之前的基礎檢查，責任是擋掉格式不一致與語法 / 型別錯誤這類不需要動腦判斷的問題。它們跑得快、沒有誤判空間，適合放在 CI 最前面當作快速 fail 的關卡。

`terraform fmt -check` 驗證程式碼是否符合標準排版。它本身不影響基礎設施行為，價值在於消除 diff 噪音：當每個人的編輯器縮排習慣不同，PR diff 會混入大量純排版變動，把真正的邏輯變更淹沒，reviewer 更容易看漏。統一格式後，diff 裡剩下的就是語意變更。`validate` 則檢查設定在語法與內部一致性上是否成立 — reference 到不存在的變數、型別不匹配、必填參數缺漏，這些在 validate 階段就會報錯，不必等到 plan 連線雲端才發現。

判讀上，fmt 與 validate 失敗代表的是「這份 code 還沒準備好被認真 review」，屬於作者自己該先修掉的問題，不該佔用 reviewer 注意力。把它們設成 CI 必過的 gate，作者在本地就會先跑、先修，PR 送出時已經是乾淨的。

```yaml
# .github/workflows/terraform.yml — plan 前的基礎檢查
jobs:
  validate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: hashicorp/setup-terraform@v3
      - run: terraform fmt -check -recursive
      - run: terraform init -backend=false
      - run: terraform validate
```

## tflint / checkov / tfsec：抓壞寫法與安全漏洞

fmt 與 validate 確認 code「語法正確」，但語法正確的設定仍然可能是危險的設定。tflint、checkov、tfsec 這類靜態掃描工具承擔的是「語意正確」這層：在不實際建立資源的前提下，從 HCL 裡比對已知的壞寫法與安全反模式，把問題擋在 plan 之前。它們補的是 reviewer 肉眼容易漏掉的盲區 — 人會看漏一個 `0.0.0.0/0`，規則不會。

這三者的側重不同，組合起來覆蓋面才完整。tflint 偏向 provider 層的正確性與慣例規範：用了已棄用的參數、instance type 在該 region 不存在、命名不符規範。checkov 與 tfsec 偏向安全與合規：掃的是會造成資料外洩或權限過大的設定。兩個最常被它們攔下、也最常釀成真實事故的模式，值得單獨說明。

第一個是 S3 bucket 對外公開。一個漏設 `block_public_access` 或 ACL 寫成 `public-read` 的 bucket，會讓裡面的物件對整個網際網路可讀。這類設定在 HCL 裡只是一兩行，肉眼 review 時很容易因為「看起來像樣板」而放過，但後果是資料外洩。checkov 有專門規則比對 bucket 的 public access 設定，命中就讓 CI fail，逼作者在合併前說明或修正。

第二個是 security group 對全世界開放。一條 ingress 寫成 `cidr_blocks = ["0.0.0.0/0"]` 加上 port 22 或 3306，等於把 SSH 或資料庫埠暴露給全網掃描器。tfsec 與 checkov 都會標記這種「敏感埠 + 全開 CIDR」的組合。這條規則跟模組三：網路地基講的 security group 收斂原則是同一件事的兩端 — 模組三教怎麼把規則寫對，本章用靜態掃描確保寫錯時擋得下來。

```bash
# 三道掃描串在一起，任一 fail 就中斷
tflint --recursive
checkov -d . --quiet --compact
tfsec . --soft-fail=false
```

判讀這些工具的命中時，要區分「真漏洞」與「情境合理的例外」。並非每個 `0.0.0.0/0` 都是錯 — 一個對外的 HTTPS load balancer 在 port 443 開全網是設計本意。所以這些掃描的命中是候選不是判決：多數工具支援用行內註解標記豁免（例如 checkov 的 `#checkov:skip`），代價是豁免要寫理由、要被 review，避免變成無聲略過。把例外顯式化、留下為什麼豁免的紀錄，比關掉整條規則安全。

## Atlantis 與 GitHub Actions：自動化 plan 與 apply

把上述流程自動化，需要一個能監聽 PR 事件、在對的時機跑 plan 與 apply 的執行層。兩種常見做法是直接用 CI 平台（如 GitHub Actions）寫 workflow，或用 Atlantis 這類專為 Terraform PR 流程設計的工具。Atlantis 是一個常駐服務，掛在 git 平台的 webhook 上：PR 開啟時它自動跑 `plan` 並把結果貼回 PR comment，reviewer approve 後在 PR 留言 `atlantis apply`，它才執行 apply 並回報結果。它的價值在於把「誰能 apply、apply 前要不要 approve、plan 結果在哪看」這些規則收斂成一致的、可設定的流程，而不是散落在各 repo 各自的 workflow 腳本裡。

選哪一種是機會成本的取捨。GitHub Actions workflow 的優點是不必額外維運一個服務、跟既有 CI 共用同一套權限與 runner；缺點是 apply 的 gating 邏輯（approve 後才能 apply、apply lock 避免兩個 PR 同時改同一份 state）要自己用 workflow 條件拼出來。Atlantis 的優點是這些 gating 與 state lock 是內建語意、跨多 repo 一致；缺點是它本身是一個要部署、要升級、要保護的常駐服務。團隊 repo 少、流程簡單時 Actions 划算；管理大量 Terraform repo、需要統一 apply 治理時 Atlantis 划算。

無論哪種執行層，自動化的 apply 都需要對雲端的寫入權限，而這個權限怎麼來是整條管線的安全根基。這裡正是模組二：身分與存取憑證地基鋪設的 OIDC 兌現的地方 — 管線不該存放長期的 access key，而是在 runner 執行時用 OIDC 向雲端換取短期 token。模組二講的是怎麼建立這個信任關係，本章是它的回報處：因為有了 OIDC，自動 apply 才能在不持有靜態憑證的前提下安全執行，憑證外洩的攻擊面從「一把長期金鑰」縮到「單次執行的短期 token」。

```yaml
# 合併到主幹後，用 OIDC 換短期憑證再 apply（呼應模組二）
jobs:
  apply:
    if: github.ref == 'refs/heads/main'
    runs-on: ubuntu-latest
    permissions:
      id-token: write   # 允許 runner 取得 OIDC token
      contents: read
    steps:
      - uses: actions/checkout@v4
      - uses: aws-actions/configure-aws-credentials@v4
        with:
          role-to-assume: arn:aws:iam::123456789012:role/infra-apply
          aws-region: ap-northeast-1
      - uses: hashicorp/setup-terraform@v3
      - run: terraform init
      - run: terraform apply -auto-approve
```

判讀自動 apply 的邊界時，要留意它不適合所有變更。對會觸發資源重建或刪除的高風險 plan，多數團隊會保留人工 apply 的關卡（Atlantis 的手動 `atlantis apply`、或 workflow 加 environment protection rule 要人按確認），不讓這類變更在合併瞬間無人看管地執行。自動化的目的是消除重複勞動與人為遺漏，不是把判斷也一起省掉。

## 知識留在 code，而不是留在個人腦中

走完整套 PR 流程後，infra 的真正收穫是知識從個人的記憶移到了 repo 裡。每一次「為什麼這個 security group 開這個埠」「為什麼這台機器選這個 instance type」的決策，都以 code + PR 描述 + review 討論的形式留下，新人讀 repo 就能還原當初的判斷，不必去問那個「只有他懂 infra」的人。這是這個模組從第一章開始累積的目的地：基礎設施可被閱讀，等於它可被交接。

可 revert 是這套機制最直接的兌現。當某次變更引發問題，回退手段是 `git revert` 那個 commit 再走一次 PR 流程，讓基礎設施回到變更前的設定 — 跟回退一段壞掉的程式碼是同一個動作。對照「只有我懂 infra」的舊狀態：那時候回退靠的是當事人記得自己改了什麼、手動在 console 改回去，記錯或人不在就無從回退。把變更歷史留在 git，回退就從「依賴某人的記憶」變成「依賴版本紀錄」。

這份 revert 能力的邊界要講清楚，跟本章前面講的 apply 半完成 state 是同一個誠實。revert code 救得回的是「設定」，救不回已經被銷毀的狀態與資料：revert 掉一個刪除 stateful 資源的 commit，只是讓設定回到「該資源存在」，但被刪掉的資料庫內容不會跟著回來；rename 或 replace 類的變更 revert 後，可能再觸發一次資源重建。所以 stateful 變更的真正回退仍然靠備份與快照，這正是模組五 stateful 處理與模組八 secret / state 保護要顧的事。把 git revert 當「設定層回退」就誠實，把它當「資料層回退」就會在事故裡踩空。

這條知識共享的路線會在模組九：怎麼把 infra 推動起來展開到組織層。本章解決的是技術機制 — code 留得住知識；模組九解決的是怎麼讓一個習慣手動操作的團隊真的願意走這套流程、把知識交出來。技術上能審查、能回溯、能交接是前提，但讓團隊實際採用它是另一層問題。

判讀一個團隊是否真的把知識留在 code 的訊號很具體：當主要負責 infra 的人請假，其他人能不能只靠讀 repo 就理解現狀並安全地改一個小設定。如果答案是「得等他回來」，那不論工具鏈多完整，知識還在個人腦中，PR 流程只是形式。這個訊號比任何工具設定都更能反映 infra 的成熟度。

## 章節文章

| 文章                                                                                                                                                                                                        | 主題                                                                                                                                                                                                       |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [infra 走 PR 流程與自動化護欄](/devops/infra/07-infra-as-pr/plan-review-apply-guardrails/)                                                                                                                  | PR → plan → review diff → 合併 → apply，配 fmt / validate / tflint / checkov / tfsec 與 Atlantis 自動化，讓基礎設施可審查、可回溯、可交接                                                                  |
| [Terraform CI Pipeline 設定指南](/devops/infra/07-infra-as-pr/terraform-ci-pipeline-setup/)                                                                                                                 | GitHub Actions 完整 workflow（fmt → validate → tflint → plan → PR comment → apply）、OIDC credential、環境保護規則                                                                                         |
| [checkov 與 tfsec 規則配置](/devops/infra/07-infra-as-pr/checkov-tfsec-rule-customization/)                                                                                                                 | 三階段漸進啟用、規則選擇策略、inline vs 集中式豁免管理、自訂規則、false positive 處理                                                                                                                      |
| [雲端主控台與 IaC 的分工：資源現況、變更來源與 repo 差異各自在哪裡看得到，以及設定寫進 IaC 或只留在主控台的條件](/devops/infra/07-infra-as-pr/console-and-iac-visibility/)                                  | 主控台、稽核紀錄、repo 與 plan 各看得到哪些資訊；寫進 IaC 或留在主控台的條件、留下時要補的紀錄與寫入權限；兩邊在各成本面向的作用                                                                           |
| [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) | 主控台上的修改在 plan 與 apply 的結果（用 OpenTofu 與模擬的 AWS API 實測）；多加的 security group 規則在各種宣告方式下的結果，以及讓 plan 列得出它們的獨占清單；plan 不列時的查法；緊急修改撤回或寫回 repo |

## Backlog

| 項目                                                                                                                                                                                                                                                                                                                                                                                                                                                     | 類型   | 前置條件                                                    | 規模 |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | ----------------------------------------------------------- | ---- |
| `terraform-ci-pipeline-setup.md` 補一節「排程執行 plan 偵測 drift」：排程觸發、唯讀角色、exit code 0、1、2 各自的處置與通知；同時確認既有的 `Fail if plan errored` 步驟會不會觸發（`setup-terraform` 的包裝腳本把 2 當成成功，`terraform plan` 後面接了 `tee`，GitHub Actions 預設的 shell 沒有開 `pipefail`）；完成後把 `console-changes-in-plan-and-apply.md`〈定期檢查 plan 不列的改動〉與 `console-readonly-minimal-viable.md`〈drift 偵測〉連過去   | 主章   | 無                                                          | 小   |
| `console-changes-in-plan-and-apply.md` 與 `console-and-iac-visibility.md` 標「沒有實跑」「沒有實測」的項目補驗：實測表裡刪掉獨立規則、改 RDS 主密碼、關掉公開存取封鎖、新建 security group 之後的 `apply`；內嵌規則被刪掉一條、刪掉整個 `ingress` 區塊之後的 `apply`；IAM 獨占清單直接新建；`-refresh-only` 的箭頭方向；獨立規則刪掉之後加回同一條、寫回時改變來源類型；`tags_all` 不同；RDS 等待生效的修改；手動建立的金鑰換掉之後；在 Terraform 上重跑 | 主章   | 磁碟留得出 provider 解開的空間（約 770 MB），沿用 moto 環境 | 小   |
| RDS 的 `identifier` 改名被寫成會觸發重建的例子，而 AWS provider 6.75.0 的原始碼沒有把它標成 `ForceNew`，改名走 `ModifyDBInstance` 就地修改：`knowledge-cards/terraform-plan-apply.md`、`plan-review-apply-guardrails.md`、`partial-iac-drift-triage.md`、`stateful-protection-dependency.md`、`single-to-multi-env-retrofit.md` 與這份目錄頁逐處換成真的會重建的屬性                                                                                     | 跨模組 | 無                                                          | 小   |

## 跨分類引用

- → [CI/CD：驗證與發布 gate、artifact、失敗到修復的流程，以及各部署場域的差異](/devops/ci/)：infra 管線用的就是這套驗證 / 發布 gate，plan / apply 對應 build / deploy 階段
- → [模組二：身分與存取憑證地基](/devops/infra/02-identity-credentials/)：管線用 OIDC 取得 apply 權限，本章是該章 OIDC 設計的回報兌現處
- → [模組三：網路地基](/devops/infra/03-network-foundation/)：security group 收斂原則，本章用 tfsec / checkov 在 CI 攔下寫錯的全開規則
- → [模組九：怎麼把 infra 推動起來](/devops/infra/09-driving-adoption/)：本章把知識留在 code 的技術機制，在該章展開成組織層的採用與知識共享
- → [backend 模組七：資安與資料保護](/backend/07-security-data-protection/)：S3 公開、敏感埠全開這類掃描攔截的反模式，對應的資料保護原則
