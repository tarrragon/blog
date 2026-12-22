---
title: "3.9 佇列堆積與死信的最低可見性配置（以 RabbitMQ 為例）：要讀的數字、等待時間門檻的推算、死信的告警、告警的收件人、讀不到數字時的告警，以及 cron 腳本、管理介面與 Prometheus 的選擇條件"
slug: "queue-lag-and-dlq-visibility"
date: 2026-12-22
description: "以 RabbitMQ 為例，交代消費端停掉、卡住、變慢、從未啟動與訊息進死信佇列各自反映在哪個數字，從業務能接受的延遲推出告警門檻，分開死信的新增、大量新增與留置，列出每種監看做法的最低配置與適用條件，並對照各成本面向與 Kafka 的差別"
weight: 9
draft: true
tags: ["backend", "message-queue", "rabbitmq", "consumer-lag", "dead-letter-queue", "alerting", "cost"]
---

這篇整理一個用訊息佇列的小型服務，最少要監看哪些數字、設哪些告警，維運的人才會在使用者來問之前知道佇列停住或有訊息處理失敗。內容依序是：佇列的狀態平常為什麼沒有人看；消費端停掉、卡住、變慢、從未啟動，以及訊息進死信佇列，各自反映在哪個數字；RabbitMQ 的哪個端點讀得到每個佇列的數字；告警門檻怎麼從業務能接受的延遲推出來；工作佇列的兩條告警規則，以及哪些佇列正常運作時也會讓規則成立；死信佇列的告警為什麼要分成新增、大量新增與留置；告警送給誰；讀不到佇列的數字時告警會變成什麼樣子；用 cron 腳本檢查的寫法與它看不到的失效；管理介面、cron 腳本與 Prometheus 各自的最低配置與適用條件；最後逐面向列出降低與帶進的成本，並對照 Kafka 的差別。

數字與輸出來自 RabbitMQ 4.4.2（單一節點）、Prometheus 3.17.0 與 Alertmanager 0.35.1 的容器實跑，告警規則也只適用單一節點的 broker（訊息代理程式，收下訊息、存進佇列再交給消費端的伺服器）。重試與死信的佇列拓樸在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/)；死信修好之後怎麼重播在 [3.8 Queue Consumer Retry 與 Replay Handoff](/backend/03-message-queue/queue-consumer-retry-replay-handoff/)；Prometheus 與 Alertmanager 的安裝、規則檔的位置與重新載入在 [單機 Compose 的最小監控堆疊](/backend/04-observability/vendors/prometheus/single-host-compose-stack/)。

## 佇列狀態的可見性成本：查一次的時間與異常被發現之前的時間

佇列把工作從使用者的請求裡移出來，工作失敗時請求照樣成功。以下單之後寄確認信為例：訂單服務把訊息送進 `email` 佇列就回應成功，寄信的消費端停掉之後，下單的錯誤率與回應時間都不變，信卻一封也沒有寄出。監看請求的儀表板與告警因此不會反映這種失效，最早發現的人是等不到信的使用者。

[可見性成本](/devops/cost-dimensions/cost-dimensions-framework/)是需要知道系統狀態的人，從想知道到知道之間花的時間。放在佇列上，它是登入主機、下 `rabbitmqctl list_queues`、判斷哪個數字不正常的時間，以分鐘計。這項成本的後果是異常發現得晚：查一次越費時，去查的人越少，而沒有人想到要查的期間可以是好幾天。圖形介面把狀態整理成一個畫面，縮短的是查一次的時間；告警在數字越過門檻時主動通知，讓異常在沒有人想到要查的時候也被發現。佇列停住時，從請求那一端看不出異常，沒有人會因此去查，所以最低配置以告警為主，圖形介面留給收到告警的人排查用。

## 佇列的數字與失效的對應：消費端數、筆數、確認速率與死信筆數

工作佇列是平常有消費端持續取走訊息的佇列。有兩種佇列平常沒有消費端，不算在內：死信佇列，收沒有被正常處理完而移出工作佇列的訊息；以及重試用的延遲佇列，訊息在裡面放到期限，再由 broker 轉回工作佇列。

一個工作佇列有四個數字用來判斷它是否正常：連著的消費端數；佇列裡的筆數，本篇算的是等待投遞的加上已投遞而未確認的（[Queue Depth](/backend/knowledge-cards/queue-depth/)）；消費端每秒確認（[ack](/backend/knowledge-cards/ack-nack/)）幾筆；以及對應的死信佇列的筆數。每個數字只會隨其中幾種失效改變。下表是實跑的結果：每個佇列有一個消費端，每秒進 5 筆，正常運作 40 秒之後各製造一種失效，再觀察 75 秒。

| 製造的失效                              | 消費端數 | 佇列筆數                   | 確認速率       | 死信佇列的筆數 |
| --------------------------------------- | -------- | -------------------------- | -------------- | -------------- |
| 消費端程式停掉                          | 變成 0   | 持續增加                   | 降到 0         | 0              |
| 消費端卡住：連線還在，收了訊息不確認    | 維持 1   | 持續增加                   | 降到 0         | 0              |
| 消費端變慢：每秒只處理 2 筆             | 維持 1   | 持續增加                   | 降到每秒 2 筆  | 0              |
| 消費端從來沒有啟動                      | 0        | 持續增加                   | 沒有這個數字   | 0              |
| 每 60 筆有 1 筆處理失敗，被送進死信佇列 | 維持 1   | 維持在 0 到 1 筆           | 跟進入速率相近 | 持續增加       |
| 一次湧入 300 筆，消費端正常（對照組）   | 維持 1   | 升到 160 以上，40 秒內清空 | 暫時升高       | 0              |

確認速率涵蓋得比較廣，停掉與卡住都會讓它降到 0；消費端數只在程式停掉時變成 0，卡住時不變。佇列筆數在停掉、卡住、變慢與正常的尖峰裡都會上升，只看某一刻的筆數分不出來。死信那一列的工作佇列完全正常，四個數字裡只有死信佇列的筆數會改變。

這幾種失效在正式環境各有不同的起因：

- **停掉**：部署失敗，或程式因為記憶體不足被系統終止。
- **從未啟動**：新功能只部署了送訊息的服務，漏掉消費端；或 broker 重新啟動之後消費端沒有連回來。
- **變慢**：進入的訊息增加而消費端數沒有跟著加；或消費端呼叫的下游變慢，例如寄信業者限流，使每一筆的處理時間變長。
- **卡住**：消費端停在一個沒有設逾時的外部呼叫。呼叫寄信業者時沒有設逾時，平常每次都很快回應，看不出差別；某一次業者接受了連線而沒有回應，消費端就一直等。程式沒有結束，所以「程式結束時自動重啟」的設定不會動作，消費端數也仍然是 1。重啟消費端之後，未確認的訊息會重新投遞，已經寄出而來不及確認的那一封可能再寄一次。

工作佇列設了訊息期限或長度上限時，表裡的對應會改變：消費端停掉之後，訊息到期或被擠出就移進死信佇列，工作佇列的筆數不會持續增加，死信卻會。這種佇列的死信增加，要跟消費端是否停住一起判斷。

確認速率另外有兩種讀不到的情形：

- **從來沒有投遞過訊息的佇列沒有這個數字**：RabbitMQ 的確認次數是放在記憶體裡的計數器，佇列第一次投遞訊息時才建立，broker 重新啟動就清空。
- **自動確認與被拒絕的訊息不計入**：消費端以自動確認（訂閱時設 `auto_ack`）收訊息時，broker 送出就算完成，確認次數一直是 0，增加的是投遞次數。實跑時自動確認的消費端收完 20 筆，確認次數是 0，投遞次數是 20。被消費端拒絕的訊息（`nack` 或 `reject`）兩者都不計入。以 AMQP 1.0 或 MQTT 連線的消費端，確認不會記進逐佇列的數字（依 4.4.2 的原始碼，沒有實跑），下文以確認次數寫的規則不適用這種佇列。

## 從 RabbitMQ 讀到每個佇列的數字：預設端點、逐佇列端點與最前面那一筆的發送時間

這一節與後面的告警規則以 Prometheus 示範；佇列少、能接受的延遲又長時，一支 cron 腳本就夠，條件在〈最低配置的成員與選擇條件：管理介面、cron 腳本與 Prometheus〉。RabbitMQ 以 `rabbitmq_prometheus` 外掛提供指標，連接埠是 15692；官方容器映像檔已經啟用它，其他安裝方式以 `rabbitmq-plugins enable rabbitmq_prometheus` 啟用。外掛的端點輸出的範圍不同：

- **`/metrics`**：預設把所有佇列加總成一個數字。文件寫明這個預設服務的是大型部署，加總之後輸出的大小不隨佇列數增加，代價是不能依個別佇列告警（[Monitoring with Prometheus and Grafana](https://www.rabbitmq.com/docs/prometheus)）。實跑時 `/metrics` 的輸出裡沒有任何一行帶佇列名稱：只接這個端點的話，看得到總共積了 40 筆，看不到積在哪一個佇列。
- **`/metrics/per-object`**：輸出每一個佇列、連線與 channel（一條連線裡的邏輯通道）的全部指標，量隨它們的數目增加。
- **`/metrics/detailed`**：也是逐佇列輸出，但只輸出 `family` 參數指定的那幾組指標，broker 少算也少傳；沒有指定時不輸出佇列的數字。

用 Prometheus 監看時接 `/metrics/detailed`，要三組指標：`queue_coarse_metrics` 是筆數，`queue_consumer_count` 是消費端數，`queue_delivery_metrics` 含確認次數與投遞次數。讀取設定如下，`rabbitmq:15692` 換成 Prometheus 連得到的 broker 位址；兩者不在同一個容器網路時，broker 的容器要發佈 15692：

```yaml
scrape_configs:
  - job_name: rabbitmq-queues
    scrape_interval: 30s
    metrics_path: /metrics/detailed
    params:
      family: [queue_coarse_metrics, queue_consumer_count, queue_delivery_metrics]
    static_configs:
      - targets: ["rabbitmq:15692"]
```

`scrape_interval` 是兩次讀取之間的間隔，不寫時用 Prometheus 的全域設定，預設 1 分鐘。設定文件只列出這個預設值，沒有說明它服務的情境；從機制推論，間隔越長，取樣數與 broker 的負擔越少，適合晚幾分鐘知道也可以的對象。這裡用 30 秒，是 RabbitMQ 監控文件對正式環境建議的間隔（[Monitoring](https://www.rabbitmq.com/docs/monitoring)），後面 5 分鐘的時間窗裡因此約有 10 次讀取。接上之後在 Prometheus 查 `rabbitmq_detailed_queue_messages`，每個佇列列出一筆就是讀到了。

這份設定有兩個適用邊界。broker 是叢集時，每個節點只輸出自己那一份指標，只填一個位址會漏掉其他節點上的佇列，而且沒有任何錯誤訊息，所以要列出每一個節點；規則也要改寫，改法在〈工作佇列的告警規則：沒有進展與等待太久〉。佇列有成千上萬個時，逐佇列輸出的負擔跟著增加，RabbitMQ 4.3 起可以在 `params` 加 `queue` 參數，只取名稱符合正規表示式的佇列。這個參數只收一個值，要取好幾個佇列時寫成 `queue: ["^(email|billing)([.]|$)"]`；不加 `^` 與 `$` 時，名稱裡任何一段符合就算。

佇列最前面那一筆已經等了多久，RabbitMQ 只在部分條件下讀得到。`family` 加上 `queue_metrics` 之後有 `rabbitmq_detailed_queue_head_message_timestamp`，值是那一筆的發送時間，等待時間是現在的時間減去它。實跑時只有 classic queue（不複寫的佇列類型）、而且發送訊息的程式寫了 `timestamp` 屬性的訊息才有值；quorum queue（把訊息複寫到多個節點的佇列類型）沒有這個指標。兩個條件都成立時，用它當等待時間比估算準確；其餘的佇列要從筆數與確認速率估算，本篇的規則用的是估算。

## 等待時間門檻的推算：從能接受的延遲扣掉通知與處理的時間

工作佇列的門檻以等待時間寫，因為業務能接受的是延遲，而同樣的筆數在不同的處理速度下代表不同的延遲：1,200 筆在每秒處理 2 筆時要等 10 分鐘，每秒處理 200 筆時要等 6 秒。等待時間以筆數除以每秒確認的筆數估算，得到的是剛進佇列的那一筆，照目前的速度還要等多久。[4.0.3 以監控鏈盤點 Kubernetes 上的電商 checkout](/backend/04-observability/monitoring-inventory-k8s-checkout/) 的〈checkout 現有的監控與各層的判讀〉也以等待時間取代筆數，並寫出一個服務裡三個佇列各自的業務預期。

門檻從能接受的延遲往回扣兩段時間：

- **通知時間**：條件要持續多久才通知，也就是規則裡的 `for`。
- **處理時間**：從送出通知到消費端恢復，含收到通知的人開始動手之前的時間；沒有人值班的時段要照實算進去。

假設確認信晚 30 分鐘以內使用者不會來問，`for` 是 5 分鐘，處理時間是 15 分鐘，門檻就是 30 − 5 − 15 = 10 分鐘，也就是 600 秒。減法成立的理由是：越過門檻時，剛進佇列的那一筆照目前的速度還要等 10 分鐘；接下來的 5 + 15 分鐘裡，就算一筆都沒有處理，它也只多等 20 分鐘，合計 30 分鐘。這個推算的前提是恢復之後，消費端每秒確認的筆數不低於每秒進入的筆數，也不低於越過門檻時的速度；低於的話積壓繼續增加，那一次處置不算恢復。

消費端停掉時不靠這個門檻通知，要另外核對。確認速率取的是最近一段時間（下稱**時間窗**）的平均，原本持續有確認的佇列，要等時間窗裡的確認都過去，速率才會降到 0，再持續 `for` 的長度才通知。時間窗與 `for` 各 5 分鐘時，從停掉到通知約 10 分鐘，加上處理時間 15 分鐘是 25 分鐘，在能接受的 30 分鐘以內。閒置一段時間的佇列，時間窗裡本來就沒有確認，訊息進來之後約 5 分鐘就通知。

能接受的延遲不長於這幾段時間的和時，算出來的門檻是 0 或負數，或停掉的通知加處理超過能接受的延遲，兩種都代表等人收到告警再處理已經來不及。例如使用者停在畫面上等的登入驗證碼，能接受的延遲只有一兩分鐘。能改的量有三個：縮短時間窗與 `for`、讓消費端停掉之後自動重啟以縮短處理時間，或跟業務談一個較長的延遲。時間窗與 `for` 縮短的代價是消費端部署重啟時較容易誤報，而時間窗有下限：它至少要涵蓋四次讀取，30 秒讀一次時是 2 分鐘（RabbitMQ 監控文件的〈Frequency of Monitoring〉）。時間窗跟讀取間隔一樣長時，窗裡只有一次讀取，算不出速率，正常的佇列也會被判成沒有進展，真正變慢的佇列則不會通知（以 `promtool` 驗證過）；要更短就先縮短 `scrape_interval`。時間窗與 `for` 都用 2 分鐘時，停掉約 4 分鐘後通知。

推算要用的數字可以從現有的地方取得：每秒進入與確認的筆數在管理介面的佇列頁；處理時間取上一次處理同類事件的紀錄，沒有紀錄時演練一次重啟來量。

## 工作佇列的告警規則：沒有進展與等待太久

工作佇列要兩條規則，因為消費端停住時算不出有意義的等待時間，變慢時又仍然有進展。

```yaml
groups:
  - name: queues
    rules:
      - alert: QueueNoProgress
        expr: |
          rabbitmq_detailed_queue_messages{queue!~"(.+[.])?(dlq|retry)"} > 0
            unless on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_acked_total[5m]) > 0
            unless on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_delivered_total[5m]) > 0
        for: 5m
        labels: {severity: critical}
        annotations: {summary: "{{ $labels.queue }} 有 {{ $value }} 筆訊息，最近沒有任何進展"}
      - alert: QueueWaitTooLong
        expr: |
          rabbitmq_detailed_queue_messages{queue="email"}
            / on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_acked_total[5m]) > 600
        for: 5m
        labels: {severity: critical}
        annotations: {summary: "{{ $labels.queue }} 估計要等 {{ $value }} 秒"}
```

規則裡共用的幾個設定：

- **`[5m]`** 是計算速率的時間窗，PromQL 要求一定要寫，下限與縮短的代價在〈等待時間門檻的推算：從能接受的延遲扣掉通知與處理的時間〉。
- **`for`** 不寫時條件一成立就通知，適合成立一次就算數的條件，例如後面的 `DeadLetterAdded`；筆數與速率會短暫越過門檻再回來，所以這裡寫 5 分鐘，讓幾秒的尖峰與消費端的短暫重啟過去。
- **`on (vhost, queue)`** 指定兩邊以這兩個標籤配對；vhost 是 RabbitMQ 裡把佇列與權限分開的命名空間。
- **`severity`** 是附在告警上的標籤，值的意思在〈告警的收件人：依誰能處置分成值班與消費端的負責團隊〉。
- **`summary`** 是通知的內文，沒有寫時，只讀這個欄位的通知範本看不出是哪個佇列。

`QueueNoProgress` 是「佇列裡有訊息，而最近 5 分鐘沒有任何確認，也沒有任何自動確認的投遞」。`unless` 的作用是從前面有訊息的佇列裡，去掉後面速率大於 0 的那些，所以次數沒有增加與完全沒有這個數字的佇列都會留下來。它涵蓋停掉、卡住與從未啟動，也涵蓋處理失敗的訊息被放回佇列、反覆取出又失敗的情形；這一種重啟消費端沒有用，成因與處置在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/) 的〈Case 1：requeue 回隊首、毒訊息卡死整條隊列〉。只以確認次數寫的話，自動確認的佇列在積壓時會一直觸發，所以多接了投遞次數那一段；手動確認的佇列在這個指標上一直是 0，不受影響。規則沒有用到消費端數，收集它是為了在收到通知之後分辨停掉（變成 0）與卡住（不變）。

正規表示式排除的是平常沒有消費端的佇列，也就是死信佇列與重試用的延遲佇列；不排除的話，裡面只要有訊息就會觸發。`(.+[.])?(dlq|retry)` 比對名稱是 `dlq`、`retry`，或以 `.dlq`、`.retry` 結尾的佇列，自己的命名不同時要跟著改。其他工作佇列都由這一條涵蓋，新增的工作佇列不必另外加規則。

`QueueWaitTooLong` 涵蓋的是變慢：消費端還在處理，但處理得比進入慢。`queue="email"` 是這條規則監看的佇列，600 是推算出來的秒數。一條規則只有一個門檻，涵蓋範圍因此有兩種寫法：

- **逐佇列各寫一條**：每個佇列的時限都已經談定時用。沒有寫到的佇列變慢時不會通知。
- **一條預設門檻加上個別覆寫**：佇列會持續新增時用。預設那一條把 `queue="email"` 換成 `QueueNoProgress` 的排除寫法，另外寫了門檻的佇列也加進排除，否則兩條都會通知。

這一條的分母是確認次數，監看自動確認的佇列時要換成 `rabbitmq_detailed_queue_messages_delivered_total`；投遞次數只代表訊息送出，不代表處理完成。消費端停掉時分母是 0，PromQL 算出無限大，兩條規則都會通知；從未啟動時分母沒有數值，這一條不會成立，所以它不能取代 `QueueNoProgress`。

broker 是叢集時，同一個佇列的次數可能分在兩個節點上，`QueueWaitTooLong` 會因為配對到兩份而計算失敗、不會通知。改法是在 `rate` 與後面用到的 `delta` 外層各加一層 `sum by (vhost, queue)`，筆數那一邊也一樣；這個改法只用 `promtool` 驗過，沒有在叢集上實跑。

兩條規則在實跑裡以縮短的設定（讀取間隔 5 秒、時間窗 30 秒、`for` 10 秒、門檻 30 秒）觀察，觸發的結果是：

| 製造的失效      | `QueueNoProgress` | `QueueWaitTooLong` |
| --------------- | ----------------- | ------------------ |
| 停掉            | 觸發              | 觸發               |
| 卡住            | 觸發              | 觸發               |
| 變慢            | 沒有觸發          | 觸發               |
| 從來沒有啟動    | 觸發              | 沒有觸發           |
| 一次湧入 300 筆 | 沒有觸發          | 沒有觸發           |

5 分鐘時間窗的版本沒有在 broker 上等實際時間，改以 `promtool test rules` 餵入停掉、從未啟動、變慢、湧入、自動確認與手動確認並存的資料，觸發的結果符合上面的說明。

## 正常運作時也會讓 `QueueNoProgress` 成立的佇列：單筆處理很久與每日批次

有兩種工作佇列的確認本來就相隔很久，正常運作時也會被判成沒有進展。

**一筆要處理很久的佇列**，例如每支 20 分鐘的影片轉檔。處理期間那一筆已投遞而未確認，算在筆數裡，而確認速率是 0，跟停住時的數字相同；分得開兩者的只有經過的時間，超過最長一筆的處理時間仍沒有確認，才是停住。所以把這個佇列加進 `QueueNoProgress` 的排除，另外寫一條只選它、`for` 比最長一筆還長的規則。只加長時間窗擋不掉閒置之後的第一筆，因為那時時間窗裡本來就沒有任何確認（以 `promtool` 驗證過）。

等待時間也要換一種估算，因為兩次確認之間的速率是 0：筆數乘上單筆處理時間，除以消費端數。推門檻時多扣一筆自己的處理時間。下面的 1200 是單筆處理 20 分鐘的秒數，3600 是門檻：

```yaml
      - alert: SlowJobNoProgress
        expr: |
          rabbitmq_detailed_queue_messages{queue="transcode"} > 0
            unless on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_acked_total[5m]) > 0
        for: 25m
        labels: {severity: critical}
      - alert: SlowJobWaitTooLong
        expr: |
          rabbitmq_detailed_queue_messages{queue="transcode"} * 1200
            / on (vhost, queue) rabbitmq_detailed_queue_consumers > 3600
        for: 5m
        labels: {severity: critical}
```

這種佇列用 quorum queue 時，還會碰到 broker 對未確認訊息的期限：從 4.3 起預設 30 分鐘，超過之後 broker 取消那個消費端或關閉它的 channel，把訊息放回佇列。這個預設服務的是處理時間遠短於 30 分鐘的佇列，讓卡住的消費端手上的訊息回得到佇列。單筆可能超過 30 分鐘時，只替這一個佇列以 policy 的 `consumer-timeout`（單位是毫秒）調高；改全域的 `consumer_timeout` 的話，其他佇列裡卡住的消費端也要等到新的期限才會被取消。

**每天只跑一次的批次佇列**，訊息在兩次執行之間留著是正常的，佇列的數字分不出這一次有沒有跑。分得出來的是批次工作完成時送出的心跳，做法見 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)。所以這種佇列也加進 `QueueNoProgress` 的排除。

## 死信佇列的告警：新增、大量新增與留置

死信佇列（[Dead-Letter Queue](/backend/knowledge-cards/dead-letter-queue/)）正常時是空的，出現一筆就代表有訊息沒有被正常處理完：被消費端拒絕、在工作佇列裡放到期限，或工作佇列達到長度上限而被擠出，訊息的 `x-death` 標頭記著是哪一種。例如收件地址格式錯誤，或訂單服務改了訊息欄位而寄信的消費端還沒有更新，那封確認信在有人修好並重播之前不會寄出。所以告警條件寫成大於 0，不必像工作佇列那樣推算門檻。它有三種狀態要分開通知：

- **新增**：有新的死信進來，代表現在有訊息處理不完。
- **大量新增**：短時間內大部分訊息都變成死信，例如新版本無法解析訊息、下游整個停掉。訊息很快離開工作佇列，兩條工作佇列的規則都不會觸發，功能卻已經全部失效。
- **留置**：佇列一直不是空的，代表處理死信的流程停了。

下面的規則跟 `QueueNoProgress` 放在同一個 `rules:` 底下，`annotations` 的寫法相同，這裡省略：

```yaml
      - alert: DeadLetterAdded
        expr: delta(rabbitmq_detailed_queue_messages{queue=~"(.+[.])?dlq"}[10m]) > 0
        labels: {severity: warning}
      - alert: DeadLetterSurge
        expr: delta(rabbitmq_detailed_queue_messages{queue=~"(.+[.])?dlq"}[10m]) > 60
        labels: {severity: critical}
      - alert: DeadLetterNotEmpty
        expr: rabbitmq_detailed_queue_messages{queue=~"(.+[.])?dlq"} > 0
        for: 1d
        labels: {severity: warning}
```

`(.+[.])?dlq` 要換成自己的死信佇列命名。規則沒有觸發有兩種成因：沒有死信，或正規表示式比對不到佇列，後一種不會報錯。直接在 Prometheus 查 `rabbitmq_detailed_queue_messages{queue=~"(.+[.])?dlq"}` 分得開：列出佇列而值是 0 是前一種，沒有任何結果是後一種。

`DeadLetterAdded` 比較 10 分鐘前後的筆數，增加時觸發，停止增加之後約 10 分鐘自動解除。10 分鐘是取捨：拉長時，相隔較久的兩批死信併成同一次告警，解除也較晚；縮短時，漏掉一兩次讀取就算不出差值。它比較的是前後的差，處理的人正在清空死信、同時又有新的進來時，筆數是減少的，這一條不會觸發，清空期間的新增只有正在處理的人看得到。

`DeadLetterSurge` 的門檻取同一段時間平常進入筆數的一個比例，比例依業務能接受多少筆失敗決定。平常每秒進 2 筆，10 分鐘是 1,200 筆，假設業務能接受其中 5% 晚處理，門檻就是 60 筆。

`DeadLetterNotEmpty` 補的是解除之後的狀態：`DeadLetterAdded` 解除只代表沒有新的死信，先前的仍然留在佇列裡。反過來，只設一條「有死信就通知」也不夠：一筆沒有人決定要不要丟棄的舊訊息留在佇列裡，告警就一直處在觸發狀態，之後再進來的死信不會產生新的通知。

`for: 1d` 是假設團隊每個工作天都會把死信處理完，依團隊的約定調整。它從佇列不是空的那一刻算 24 小時，週五下午進來的死信，告警在週六送出。中途清空過，或規則計算時正好讀不到數字（broker 停著或讀取失敗），這 24 小時就重新算起。

訊息完全沒有進到死信佇列的情形（轉送訊息的交換器（exchange）與死信佇列之間沒有設定綁定（binding）），這幾條都不會觸發，成因與預防在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/) 的〈Case 4：DLX 沒綁好、死信靜默消失〉。

## 告警的收件人：依誰能處置分成值班與消費端的負責團隊

告警送給能處置它的人，急迫程度看延遲會不會繼續累積。消費端停住或變慢時，積壓每分鐘都在增加，值班的人能重啟、擴充或回退版本，所以 `QueueNoProgress` 與 `QueueWaitTooLong` 標成 `severity: critical`，立刻通知值班。擴充有一個條件：變慢的起因是進入的訊息增加時，擴充有效；起因是下游變慢時，更多消費端只會加重下游的負載（[Consumer Lag](/backend/knowledge-cards/consumer-lag/)）。

零星的死信已經離開工作佇列，不影響後面的訊息，要處理它得讀懂訊息內容與失敗原因，做得到的是寫那個消費端的團隊，所以 `DeadLetterAdded` 與 `DeadLetterNotEmpty` 標成 `warning`，送到那個團隊在上班時間會看的地方。`DeadLetterSurge` 代表整個功能失效，處置多一個回退版本的選項，標成 `critical`。訊息的時效很短的佇列（例如付款通知，隔天才處理就要人工對帳），死信留著也會累積損失，它的 `DeadLetterAdded` 也屬於 `critical`；這時把規則拆成兩條，新的一條只選 `queue="payment.dlq"`，原本的一條加上 `queue!="payment.dlq"`。值班與寫消費端的是同一組人時，兩個標籤分的是立刻處理與上班時間處理。

`severity` 的值本身不會送出通知，送到哪裡由 Alertmanager 的路由決定：路由裡要有比對 `critical` 與 `warning` 的設定，既有的路由已經用別的值時，規則沿用那一組，路由就不必改。沒有對到任何子路由的告警會送到最上層的收件人，不會報錯。

每個佇列登記了負責的團隊，死信的告警才有對象。佇列名稱以團隊或服務開頭（`billing.invoice`）時，Alertmanager 的子路由以 `matchers: ['queue=~"billing[.].*"']` 把告警分給那個團隊；單引號不能省，否則設定載入失敗。這條子路由要排在比對 `critical` 的那一條之後，排在前面的話，`critical` 的告警也會送到團隊，值班收不到。子路由的比對順序與怎麼確認一則告警送到哪裡，見 [Alertmanager 的通知管道](/backend/04-observability/vendors/prometheus/alertmanager-notification-channels/) 的〈路由樹：一則告警送到哪個 receiver〉。送到沒有人固定看的頻道，結果跟沒有告警相同。

## 讀不到佇列數字時的告警：broker 停掉、讀取設定改掉與監控元件停掉

佇列的告警規則靠 broker 提供數字，broker 停掉時規則沒有資料可以計算。Prometheus 讀取失敗之後，這些佇列的數字從查詢結果裡消失，規則不再成立，Alertmanager 就把觸發中的告警當成已解除。實跑時讓幾個佇列的告警處在觸發狀態，再停掉 RabbitMQ，讀取間隔縮短成 5 秒的情形下，不到 10 秒全部的告警都被通知為已解除；正式環境的時間取決於讀取間隔、規則的計算間隔與 Alertmanager 的 `group_interval`（預設 5 分鐘）。

值班的人看到的依收件管道而不同：會送解除通知的管道，在最嚴重的時候送出一連串「已解除」；email 與 Slack 預設不送解除，值班的人只會發現告警不再重複。

因此要加一條監看數字本身是否存在的規則，同樣放在 `rules:` 底下：

```yaml
      - alert: QueueMetricsMissing
        expr: absent(rabbitmq_detailed_queue_messages)
        for: 2m
        labels: {severity: critical}
        annotations: {summary: "讀不到任何佇列的數字，其他佇列告警都不會成立"}
```

`absent` 在查不到任何一筆資料時成立，所以 broker 停掉、讀取設定被刪掉，以及 `family` 的名稱打錯都涵蓋得到。`family` 打錯時讀取本身是成功的，只監看 Prometheus 的讀取結果 `up` 會漏掉它。叢集裡只停一個節點時，其他節點仍有資料，這一條不會成立，要另外監看每個節點的 `up`。`for: 2m` 約是連續 4 次讀不到，讓 broker 在 2 分鐘內重啟完成時不通知；改短的話，計畫中的重啟也會觸發通知。它標成 `critical`，是因為 broker 停掉時所有佇列都停住，而其他規則都沒有資料。

Prometheus 或 Alertmanager 自己停掉時，這一條也送不出來，要由監控以外的服務發現，做法是心跳監看（[Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/)），設定見 [Alertmanager 的通知管道](/backend/04-observability/vendors/prometheus/alertmanager-notification-channels/) 的〈Watchdog：告警鏈本身的心跳〉。

## cron 檢查腳本：筆數上限的推算、執行環境與看不到的失效

不部署 Prometheus 時，可以在 broker 的主機上定時跑一支腳本，有異常才輸出，由 cron 寄信通知：

```bash
#!/bin/sh
# 用法：queue-check.sh <工作佇列的筆數上限> [vhost]
limit="$1"
vhost="${2:-/}"
rows=$(rabbitmqctl -q --no-table-headers list_queues -p "$vhost" name messages consumers) || { echo "FAIL rabbitmqctl 執行失敗"; exit 1; }
[ -n "$rows" ] || { echo "FAIL $vhost 沒有列出任何佇列"; exit 1; }
printf '%s\n' "$rows" | awk -F '\t' -v limit="$limit" '
  # 平常沒有消費端的佇列在這裡跳過
  $1 ~ /(^|\.)retry$/ { next }
  $1 ~ /(^|\.)dlq$/ { if ($2 > 0) { print "FAIL " $1 " 有 " $2 " 筆死信"; bad = 1 }; next }
  $2 > 0 && $3 == 0 { print "FAIL " $1 " 沒有消費端，積了 " $2 " 筆"; bad = 1; next }
  # 個別佇列另給上限時，加在這一行之前
  $2 > limit + 0 { print "FAIL " $1 " 積了 " $2 " 筆，超過 " limit; bad = 1 }
  END { exit bad }'
```

第一個引數是筆數上限，漏給時會當成 0，有訊息的佇列全部被報出來。腳本讀不到速率，所以把等待時間的門檻換算成筆數：門檻的推算相同，只是 `for` 換成 cron 的執行間隔，再乘上平常每秒**進入**的筆數，因為消費端停住時，積壓以進入的速度增加。能接受 30 分鐘、每 5 分鐘跑一次、處理時間 15 分鐘時，門檻是 600 秒，平常每秒進 2 筆，上限是 600 × 2 = 1,200。執行間隔越短，通知越早，異常還在時重複寄出的信也越多。

第二個引數是 vhost，不給時是預設的 `/`。`rabbitmqctl list_queues` 一次只列一個 vhost，用了幾個就要各排一行 cron，漏掉的 vhost 不會有任何輸出。`awk` 裡的 `dlq` 與 `retry` 照自己的佇列命名改；每天只跑一次的批次佇列在兩次執行之間會被報成沒有消費端，要像 `retry` 那樣加一行跳過。

執行的環境依 broker 裝在哪裡而不同：

- **直接裝在主機**：以有權限執行 `rabbitmqctl` 的使用者（Debian 套件是 root 或 `rabbitmq`）排程。使用者的 crontab 預設的 `PATH` 是 `/usr/bin:/bin`，不含 Debian 套件放 `rabbitmqctl` 的 `/usr/sbin`，要在 crontab 開頭寫出完整的值，改法在 [cron 交給工作的環境與手動執行的差別](/linux/debug/cron-job-environment/) 的〈工作要用 /usr/local/bin 的程式時的 PATH 改法：crontab 最上面、腳本開頭與絕對路徑〉。
- **跑在容器裡**：官方映像檔沒有 cron，由主機的 cron 以 `docker exec` 執行。腳本以 volume 掛進容器，只寫進容器的檔案在重建之後會消失。

```text
# 直接裝在主機
PATH=/usr/sbin:/usr/bin:/bin
*/5 * * * * /usr/local/bin/queue-check.sh 1200

# 跑在容器裡：<容器名稱> 換成 broker 的容器
*/5 * * * * docker exec <容器名稱> sh /usr/local/bin/queue-check.sh 1200
```

腳本先檢查 `rabbitmqctl` 是否執行成功、是否列出了佇列，少了這兩項檢查，broker 停掉時腳本沒有輸出，跟一切正常看起來一樣。實跑時讓 `report` 沒有消費端、`email` 的消費端卡住、`email.dlq` 有 2 筆，上限給 100，輸出含這三行（腳本在容器裡直接執行，沒有經由 cron）：

```text
FAIL report 沒有消費端，積了 7 筆
FAIL email.dlq 有 2 筆死信
FAIL email 積了 300 筆，超過 100
```

上限改成 1000 時，`email` 那一行就不見了：腳本每次只讀到一個時刻的筆數，算不出確認速率，消費端卡住要等積到上限才看得到。有異常時腳本以 1 結束，所以靠輸出寄信、或靠結束狀態判斷的寫法都接得上。怎麼驗證 cron 的通知信寄得出去，以及怎麼偵測排程停掉，在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)。

## 最低配置的成員與選擇條件：管理介面、cron 腳本與 Prometheus

三種做法的差別在是否主動通知，以及能否算出確認速率。各自的最低配置與看不到的失效如下：

| 做法       | 最低配置的成員                                                                                              | 看不到或晚看到的失效                                                  |
| ---------- | ----------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| 管理介面   | 啟用管理外掛                                                                                                | 沒有告警，有人打開時才看得到；4.4.2 的預設，個別佇列的歷史最長 1 小時 |
| cron 腳本  | 檢查腳本，加上 cron 這個排程本身的心跳                                                                      | 卡住與變慢要等積到筆數上限                                            |
| Prometheus | `QueueNoProgress`、`DeadLetterAdded`、`DeadLetterNotEmpty`、`QueueMetricsMissing`，加上 Alertmanager 的心跳 | 變慢與大量死信，要再加下面兩條                                        |

Prometheus 那一列的四條規則不需要跟業務談定數字就能設。另外兩條各有加入的條件：`QueueWaitTooLong` 在業務談定了某個佇列能接受的延遲之後加；`DeadLetterSurge` 在值班的人不看 `warning`、而大量失敗要立刻知道時加，沒有它的話，整個功能失效只會送出 `warning`。

選擇先看現有的監控，因為既有的監控讀得到佇列時，不必多維護一套元件；讀不到時，才看佇列本身的條件：

- **broker 是雲端的託管服務**：業者的監控已經有逐佇列的筆數、消費端數與死信筆數時，本篇的規則在那裡就成立，自架多出來的只是要維護的元件。沒有確認速率時，看得到的只剩筆數是否持續大於 0，這個條件分不開卡住與一直有新訊息的忙碌佇列，因此會誤報。SQS 直接提供最舊一筆的等待時間（`ApproximateAgeOfOldestMessage`），不必估算；標準佇列裡收過三次以上而沒有刪除的訊息不計入，反覆失敗的訊息要從死信佇列看。上面的腳本要在 broker 的主機上執行，不適用託管服務。
- **已經有 Prometheus 或別的監控系統，而且讀得到逐佇列的筆數與確認次數**：規則加在既有的系統上，要維護的元件數不變；另外加腳本的話，同一個佇列會有兩套門檻要同步。
- **沒有這樣的監控，佇列停上一整天也沒有人受影響**：管理介面就夠，例如開發環境。
- **沒有這樣的監控，佇列只有幾個、流量相近，延遲幾十分鐘沒有人受影響**：cron 腳本足夠，例如確認信與每小時更新的報表，多花的是一支腳本的維護。流量相近的意思是同一個筆數上限換算成各佇列的等待時間，都還在能接受的範圍內；少數佇列不符合時，可以在腳本裡替它們另外給上限。
- **沒有這樣的監控，而下列任一項成立：佇列多到要替許多佇列各給上限、照腳本的執行間隔算出來的門檻是 0 或負數、死信要分給不同團隊**：這時才值得為佇列部署 Prometheus，主機與其他服務的監控也能用同一套。能接受的延遲以分鐘計時，5 分鐘的時間窗與 `for` 也要縮短，下限在〈等待時間門檻的推算：從能接受的延遲扣掉通知與處理的時間〉。

Grafana 的儀表板用在收到告警之後的排查，所以不列入最低配置：把筆數、確認速率與消費端數畫在同一張圖上，看得出是進入變多還是處理變慢。沒有儀表板時，管理介面也查得到當下的數字。

## 佇列告警與監控的成本：各面向的降低與帶進

要向團隊說明值不值得花這個成本時，先拿停住的時間換算受影響的筆數。每秒進 2 筆是每小時 7,200 筆：沒有告警、停了 10 小時才有使用者來問，受影響的是 72,000 筆；停掉約 10 分鐘通知、再 15 分鐘恢復，受影響的是 3,000 筆。兩者的差，跟部署一套監控、談定每個佇列的延遲與收件人的工時比較。

各個面向的定義在[技術的成本面向與降低手段](/devops/cost-dimensions/cost-dimensions-framework/)，替佇列加上告警與監控的結果如下：

| 面向           | 降低與帶進的成本                                                                                                                                                                                                 |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 可見性成本     | 降低：停掉、卡住、變慢、從未啟動與死信，從等使用者來問變成系統在設定的時間內通知。帶進：門檻太低時告警會誤報，收件人開始忽略它（[Alert Fatigue](/backend/knowledge-cards/alert-fatigue/)），太高時失效照樣晚發現 |
| 知識成本       | 帶進：維護的人要懂 `/metrics` 與 `/metrics/detailed` 的差別、哪些確認不計入確認次數，以及時間窗、`for` 與單筆處理時間的關係                                                                                      |
| 重複與遺忘成本 | 降低：不必定期登入主機看佇列。帶進：監控元件要更新；新增佇列時要登記負責團隊，有明確時限的還要加一條門檻；流量改變之後，cron 腳本的筆數上限要重算                                                                |
| 等待成本       | 不適用：這些做法改變的是多早知道，不改變人等系統完成工作的時間                                                                                                                                                   |
| 資源成本       | 帶進：Prometheus 與 Alertmanager 常駐。實跑約 2 分鐘、十幾個佇列時各佔 41 MiB 與 21 MiB 記憶體，用量隨指標數與保留時間增加，要在自己的環境用 `docker stats` 量；cron 腳本沒有常駐的用量                          |
| 財務成本       | 帶進：監控元件自架時含在主機的費用裡；使用業者的監控服務時，依指標數或告警數計費                                                                                                                                 |
| 協作成本       | 降低：佇列有登記的負責團隊，出事時不必再找該由誰處理。帶進：各團隊要先談定每個佇列能接受的延遲與死信的處理期限                                                                                                   |
| 故障面與責任   | 帶進：監控元件自己會停，broker 停掉時佇列的告警會誤報為已解除，要另加規則與心跳。降不下來的是死信的處理：告警只送出通知，讀懂訊息、修復與重播仍然由負責的團隊做                                                  |

## Kafka 的對照：lag 的來源與死信的位置

同樣的配置換到 Kafka，要改的是數字的來源，門檻的推法不變。以 consumer group 消費時，Kafka 的 broker 不逐筆記錄確認，consumer lag 是分區（partition）最新的位置減去 consumer group 已提交的位置，所以估算等待時間時，除數換成已提交位置前進的速率；`QueueNoProgress` 對應「lag 大於 0，而已提交的位置沒有前進」。lag 是逐分區的，一個分區卡住時，加總之後的數字可能仍在前進，規則要依分區寫；lag 平均分布與集中在一個分區各代表什麼，在 [Kafka Consumer Group Rebalance 與 Lag 診斷](/backend/03-message-queue/vendors/kafka/consumer-rebalance-lag-diagnosis/) 的〈Lag 均勻分布與集中單一 partition 指向不同根因〉。

死信在 Kafka 是另一個 topic，由消費端的程式寫入，或由 Kafka Connect 依設定寫入。訊息讀過之後仍然留在 topic 裡，直到超過保留期限或大小上限才刪除，因此死信 topic 的訊息數不會因為處理完而歸零：判斷新增用寫入的速率，判斷留置用處理死信的那個 consumer group 的 lag。這一節依 Kafka 的機制推論，沒有實跑。

## 延伸閱讀：堆積的成因、死信的處理、告警的抑制與同一套成本框架的其他篇

- 寄信或推播業者的發送額度用完、訊息因此積回佇列的情形，在 [3.2 durable queue 與重試策略](/backend/03-message-queue/durable-queue/) 的〈下游推送是隱性瓶頸〉。
- 死信修好之後的限速回放與停止條件，在 [3.8 Queue Consumer Retry 與 Replay Handoff](/backend/03-message-queue/queue-consumer-retry-replay-handoff/) 的〈Replay Runbook〉。
- 佇列多到數千個時，以定期腳本取代逐佇列端點、把數字送進既有監控系統的做法，在 [LoyaltyLion 的案例](/backend/03-message-queue/cases/rabbitmq-loyaltylion-monitoring-thousands/)。
- `for` 與時間窗聚合對誤報的影響，在 [4.27 主機過載時的監控告警](/backend/04-observability/host-overload-alerting/) 的〈告警的持續條件：`for`、連續失敗次數與時間窗聚合〉；一個原因引發多則告警時的抑制，在同一篇的〈依原因抑制：主機飽和時壓下各服務變慢〉。
- 圖形介面在資料庫查詢上降低可見性成本的做法與權限代價，在 [1.22 給不寫 SQL 的人看資料](/backend/01-database/bi-tool-permissions-and-database-roles/)。
