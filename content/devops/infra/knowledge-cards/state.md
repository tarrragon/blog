---
title: "State（IaC 狀態檔）"
date: 2026-06-26
description: "IaC 工具用來記錄每個納管資源在雲端真實樣貌的快照，是比對差異與排定操作順序的依據"
weight: 2
tags: ["infra", "knowledge-cards", "state", "terraform"]
aliases: ["/infra/knowledge-cards/state/"]
---

State 是 [IaC](/devops/infra/knowledge-cards/iac/) 工具用來記錄「上一次 apply 之後，每個資源在雲端長什麼樣」的快照。它的作用是讓工具能算出「程式碼描述的目標」與「雲端上的現況」之間的最小差異。State 記著每個資源在程式碼裡的名稱對應到雲端上的哪一個 ID，`plan` 靠這份對應逐一讀回納管資源的現況。沒有 state，工具不知道程式碼裡的資源是雲端上的哪一個，也無法分辨「這個資源是我建的、該由我管」還是「別人手動建的、不歸我管」。

State 裡通常含有資源的真實 ID、相依關係，以及部分敏感屬性（例如資料庫的初始密碼、private key 的輸出值）。這帶來兩條硬邊界：state 不能進 git（含敏感值，推進版控等於把密碼寫進每個 clone 的歷史）、state 不能只放本地（本地 state 的失敗模式是記憶綁在一台筆電上，多人並行 apply 會互相覆蓋）。

## 跟其他概念的關係

State 是 [IaC](/devops/infra/knowledge-cards/iac/) 的記憶機制。[模組一：最小可行 IaC](/devops/infra/01-minimal-iac/iac-tool-state-backend/) 的核心主題就是怎麼把 state 管好——remote backend、加密、鎖機制。State 管不好，後續所有 IaC 操作都建立在不可靠的記憶上。

## 可觀察訊號

State 出問題的訊號包括：`terraform plan` 顯示大量非預期的變更（state 與現實不一致）、兩個人同時 apply 後環境出現矛盾狀態、State 裡有而雲端上已經不存在的資源。雲端上有而 State 裡沒有的，多半是沒有納管的資源（見 [Unmanaged Resource（未納管資源）](/devops/infra/knowledge-cards/unmanaged-resource/) 卡），不代表 State 出問題；例外是 `apply` 中途失敗，資源已經建好而沒有寫進 State。兩份清單怎麼比對，在 [雲端主控台上的手動修改：plan 與 apply 的結果，security group 的內嵌規則、獨立規則與獨占清單，plan 不列時的查法，以及緊急修改的撤回與寫回](/devops/infra/07-infra-as-pr/console-changes-in-plan-and-apply/) 的〈定期檢查 plan 不列的改動〉。

## 判斷條件與後果

state 的設定裡事後最難改的是分割策略：資源分進不同的 state 之後，要移動就得在兩份 state 之間逐個資源遷移。其餘幾項各自對應一種 state 出事的情形：

- 存放位置：放在自管的 S3 + DynamoDB 時，bucket、鎖表與權限由自己維運，換到的是完整的控制權；放在 Terraform Cloud 時這些維運由託管方負責，代價是 state 存在別人的服務上
- 加密：state 含資料庫初始密碼這類敏感值，沒有落地加密（S3 SSE）時，拿得到 bucket 讀取權的人就讀得到這些值
- 版本保留：bucket 沒開 versioning 時，state 被寫壞就只剩寫壞的那一份，沒有上一個正確版本可以回捲
- 鎖機制：沒有鎖時，兩個人同時 apply，後寫入的那一份 state 蓋掉前一份，state 記錄的資源跟雲端的實際狀態對不上
- 分割策略：一個大 state 時，資源之間互相引用最方便，代價是每一次 apply 的影響範圍都是整個環境；拆成多個小 state 時，一次 apply 只動得到那一份裡的資源，代價是跨 state 的引用要經過 remote state 或輸出值

## 鄰卡

- [IaC](/devops/infra/knowledge-cards/iac/) — state 是 IaC 工具的核心依賴
- [Drift](/devops/infra/knowledge-cards/drift/) — state 與現實的落差
- [Configuration Management（組態管理）](/devops/infra/knowledge-cards/configuration-management/) — 由 Terraform 的輸出產生 Ansible 的 inventory 時，那份檔案的內容記在 state 裡
- [多台主機維護清單的實作紀錄：在容器上安裝 ansible-core 與 Terraform、由 Terraform 產生 inventory、用 Ansible 的範本部署每台的清單、以 sudo 與 systemd-run 執行檢查腳本，以及清理](/devops/operations/09-host-lifecycle/hands-on/multi-host-manifest-walkthrough/) — 本機 state 放在掛進容器的工作目錄、清理時先 `terraform destroy` 再刪控制端的實際操作
