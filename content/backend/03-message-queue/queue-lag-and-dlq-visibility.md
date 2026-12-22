---
title: "3.9 佇列堆積與死信的最低可見性配置：要讀的數字、等待時間門檻的推算、死信的告警、告警的收件人，以及 cron 腳本、管理介面與 Prometheus 的選擇條件"
slug: "queue-lag-and-dlq-visibility"
date: 2026-12-22
description: "以 RabbitMQ 為例，交代消費端停掉、變慢、卡住與訊息進死信佇列各自反映在哪個數字，從業務能接受的延遲推出告警門檻，分開死信的新增與留置，比較幾種監看做法的適用條件，並列出加上告警與監控之後降低與帶進的成本"
weight: 9
draft: true
tags: ["backend", "message-queue", "rabbitmq", "consumer-lag", "dead-letter-queue", "alerting", "cost"]
---

這篇整理一個用訊息佇列的小型服務，最少要監看哪些數字、設哪些告警，維運的人才會在使用者來問之前知道佇列停住或有訊息處理失敗。內容依序是：佇列的狀態平常為什麼沒有人看；消費端停掉、變慢、卡住、從未啟動，以及訊息進死信佇列，各自反映在哪個數字；RabbitMQ 的哪個端點讀得到每個佇列的數字；工作佇列的告警門檻怎麼從業務能接受的延遲推出來；死信佇列的告警為什麼要分成新增與留置；告警送給誰；cron 腳本、管理介面與 Prometheus 各自適合什麼條件；讀不到佇列的數字時告警會變成什麼樣子；最後逐面向列出這些做法降低與帶進的成本，並對照 Kafka 的差別。

數字與輸出來自 RabbitMQ 4.4.2（單一節點）、Prometheus 3.17.0 與 Alertmanager 0.35.1 的容器實跑，告警規則也只適用單一節點的 broker（訊息代理程式，收下訊息、存進佇列再交給消費端的伺服器）。重試與死信的佇列拓樸在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/)；死信修好之後怎麼重播在 [3.8 Queue Consumer Retry 與 Replay Handoff](/backend/03-message-queue/queue-consumer-retry-replay-handoff/)；Prometheus 與 Alertmanager 的安裝在 [單機 Compose 的最小監控堆疊](/backend/04-observability/vendors/prometheus/single-host-compose-stack/)。

## 佇列狀態的可見性成本：查一次的時間與異常被發現之前的時間

佇列把工作從使用者的請求裡移出來，工作失敗時請求照樣成功。以下單之後寄確認信為例：訂單服務把訊息送進 `email` 佇列就回應成功，寄信的消費端停掉之後，下單的錯誤率與回應時間都不變，信卻一封也沒有寄出。監看請求的儀表板與告警因此不會反映這種失效，最早發現的人是等不到信的使用者。

[可見性成本](/devops/cost-dimensions/cost-dimensions-framework/)是需要知道系統狀態的人，從想知道到知道之間花的時間。放在佇列上，它是登入主機、下 `rabbitmqctl list_queues`、判斷哪個數字不正常的時間，以分鐘計。這項成本的後果是異常發現得晚：查一次越費時，去查的人越少，而沒有人想到要查的期間可以是好幾天。圖形介面把狀態整理成一個畫面，縮短的是查一次的時間；告警在數字越過門檻時主動通知，讓異常在沒有人想到要查的時候也被發現。佇列停住時，請求那一端沒有任何異常提醒人去查，所以最低配置以告警為主，圖形介面留給收到告警的人排查用。

## 佇列的數字與失效的對應：消費端數、筆數、確認速率與死信筆數

工作佇列是平常有消費端持續取走訊息的佇列。有兩種佇列平常沒有消費端，不算在內：死信佇列，收處理失敗而被移出工作佇列的訊息；以及重試用的延遲佇列，訊息在裡面放到期限，再由 broker 轉回工作佇列。

一個工作佇列有四個數字用來判斷它是否正常：連著的消費端數、佇列裡的筆數（等待投遞的加上已投遞而未確認的）、消費端每秒確認（[ack](/backend/knowledge-cards/ack-nack/)）幾筆，以及對應的死信佇列的筆數。每個數字只會隨其中幾種失效改變。下表是實跑的結果：每個佇列有一個消費端，每秒進 5 筆，正常運作 40 秒之後各製造一種失效，再觀察 75 秒。

| 製造的失效                              | 消費端數 | 佇列筆數                   | 確認速率       | 死信佇列的筆數 |
| --------------------------------------- | -------- | -------------------------- | -------------- | -------------- |
| 消費端程式停掉                          | 變成 0   | 持續增加                   | 降到 0         | 0              |
| 消費端卡住：連線還在，收了訊息不確認    | 維持 1   | 持續增加                   | 降到 0         | 0              |
| 消費端變慢：每秒只處理 2 筆             | 維持 1   | 持續增加                   | 降到每秒 2 筆  | 0              |
| 消費端從來沒有啟動                      | 0        | 持續增加                   | 沒有這個數字   | 0              |
| 每 60 筆有 1 筆處理失敗，被送進死信佇列 | 維持 1   | 維持在 0 到 1 筆           | 跟進入速率相近 | 持續增加       |
| 一次湧入 300 筆，消費端正常（對照組）   | 維持 1   | 升到 160 以上，40 秒內清空 | 暫時升高       | 0              |

程式停掉時消費端數變成 0，卡住時消費端數不變：卡在一個沒有逾時的外部呼叫時，連線還在，消費端數仍然是 1。quorum queue（把訊息複寫到多個節點的佇列類型）從 4.3 起對未確認的訊息有期限，預設 30 分鐘，超過之後 broker 取消那個消費端或關閉它的 channel、把訊息放回佇列，消費端數要到那時才可能改變。確認速率涵蓋得比較廣，停掉與卡住都會讓它降到 0。佇列筆數在停掉、卡住、變慢與正常的尖峰裡都會上升，只看某一刻的筆數分不出來。死信那一列的工作佇列完全正常，四個數字裡只有死信佇列的筆數會改變。

確認速率有兩個例外：

- **從來沒有投遞過訊息的佇列沒有這個數字**：RabbitMQ 的確認次數是放在記憶體裡的計數器，佇列第一次投遞訊息時才建立。消費端從未啟動、或 broker 重新啟動之後消費端沒有連回來，都屬於這一種。告警規則要另外處理「沒有這個數字」，寫法在〈工作佇列的告警門檻：從能接受的延遲推到等待時間〉。
- **只有手動確認會計入**：消費端以自動確認（訂閱時設 `auto_ack`）收訊息時，broker 送出就算完成，確認次數一直是 0；被消費端拒絕的訊息（`nack` 或 `reject`）也不計入。實跑時自動確認的消費端收完 20 筆，確認次數是 0，投遞次數 `rabbitmq_detailed_queue_messages_delivered_total` 是 20。用自動確認的佇列，下文規則裡的確認次數要換成這個投遞次數，它代表的只是訊息送出，不代表處理完成。以 AMQP 1.0 或 MQTT 連線的消費端，確認也不會記進逐佇列的數字（依 4.4.2 的原始碼，沒有實跑）。

## 從 RabbitMQ 讀到每個佇列的數字：預設端點、逐佇列端點與訊息的時間

RabbitMQ 以 `rabbitmq_prometheus` 外掛提供指標，連接埠是 15692；官方容器映像檔已經啟用它，其他安裝方式以 `rabbitmq-plugins enable rabbitmq_prometheus` 啟用。外掛的端點輸出的範圍不同：

- **`/metrics`**：預設把所有佇列加總成一個數字。文件寫明這個預設服務的是大型部署，加總之後輸出的大小不隨佇列數增加，代價是不能依個別佇列告警（[Monitoring with Prometheus and Grafana](https://www.rabbitmq.com/docs/prometheus)）。實跑時 `/metrics` 的輸出裡沒有任何一行帶佇列名稱：只接這個端點的話，看得到總共積了 40 筆，看不到積在哪一個佇列。
- **`/metrics/per-object`**：輸出每一個佇列、連線與 channel 的全部指標，量隨它們的數目增加。
- **`/metrics/detailed`**：也是逐佇列輸出，但只給 `family` 參數指定的那幾組指標；沒有指定時不輸出佇列的數字。

最低配置接 `/metrics/detailed`，要三組指標：`queue_coarse_metrics` 是筆數，`queue_consumer_count` 是消費端數，`queue_delivery_metrics` 含確認次數與投遞次數。Prometheus 的讀取設定如下，`rabbitmq:15692` 換成 broker 的位址：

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

`scrape_interval` 決定多久讀一次，不寫時用 Prometheus 的全域設定，預設 1 分鐘；30 秒是 RabbitMQ 監控文件對正式環境建議的間隔（[Monitoring](https://www.rabbitmq.com/docs/monitoring)）。broker 是叢集時，每個節點只輸出自己那一份指標，只填一個位址會漏掉其他節點上的佇列，而且沒有任何錯誤訊息；同一個佇列的消費端分別連到兩個節點時，下文用除法的那條規則會因為確認次數有兩份而計算失敗、不會通知。叢集的規則要先以 `sum by (vhost, queue)` 合併各節點的數字，這次沒有在叢集上實跑。

佇列有成千上萬個時，逐佇列輸出的負擔跟著增加，RabbitMQ 4.3 起可以在 `params` 加 `queue` 參數，以正規表示式只取要監看的佇列（名稱裡任何一段符合就算，`email` 也會取到 `email.dlq`）。LoyaltyLion 有數千個佇列，做法是定期執行 `rabbitmqctl` 的腳本、經 statsd 送到 Datadog（[LoyaltyLion 的案例](/backend/03-message-queue/cases/rabbitmq-loyaltylion-monitoring-thousands/)）。

最直接的等待時間是佇列最前面那一筆已經等了多久，而 RabbitMQ 只在部分條件下提供它。`queue_metrics` 這一組裡有 `rabbitmq_detailed_queue_head_message_timestamp`，值是那一筆的發送時間，等待時間是現在的時間減去它。實跑時只有 classic queue（不複寫的佇列類型）、而且發送訊息的程式寫了 `timestamp` 屬性的訊息才有值；沒有寫的是 `NaN`，quorum queue 則沒有這個指標。用 quorum queue 時，等待時間要從筆數與確認速率估算。

## 工作佇列的告警門檻：從能接受的延遲推到等待時間

工作佇列的門檻以等待時間寫，因為業務能接受的是延遲，而同樣的筆數在不同的處理速度下代表不同的延遲：1,200 筆在每秒處理 2 筆時要等 10 分鐘，每秒處理 200 筆時要等 6 秒。[4.0.3 以監控鏈盤點 Kubernetes 上的電商 checkout](/backend/04-observability/monitoring-inventory-k8s-checkout/) 的〈checkout 現有的監控與各層的判讀〉從盤點的角度得出同一個結論。等待時間以筆數除以每秒確認的筆數估算，得到的是照目前的速度清空佇列要多久，不等於最前面那一筆實際等了多久。

門檻從能接受的延遲往回扣兩段時間：告警條件要持續多久才通知，也就是規則裡的 `for`；以及從送出通知到消費端恢復要多久，這一段含收到通知的人開始動手之前的時間，沒有人值班的時段要照實算進去。假設確認信晚 30 分鐘以內使用者不會來問，`for` 是 5 分鐘，從通知到重啟或擴充完成要 15 分鐘，門檻就是 30 − 5 − 15 = 10 分鐘，也就是 600 秒。

用減法推算成立，是因為佇列裡每一筆訊息的等待，每過 1 分鐘最多增加 1 分鐘：越過門檻時佇列裡的訊息最多已經等了 10 分鐘，再過 5 + 15 分鐘，最多等到 30 分鐘。這個推算的前提是恢復之後，消費端每秒確認的筆數不低於每秒進入的筆數；低於的話積壓繼續增加，那一次處置不算恢復。

能接受的延遲不長於 `for` 與處理時間的和時，算出來的門檻是 0 或負數，代表等人收到告警再處理已經來不及。這時能改的是三個量：縮短 `for`、讓消費端停掉之後自動重啟以縮短處理時間，或跟業務談一個較長的延遲。

```yaml
groups:
  - name: queues
    rules:
      - alert: QueueNoProgress
        expr: |
          rabbitmq_detailed_queue_messages{queue!~"(.+[.])?(dlq|retry)"} > 0
            unless on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_acked_total[5m]) > 0
        for: 5m
        labels: {severity: critical}
      - alert: QueueWaitTooLong
        expr: |
          rabbitmq_detailed_queue_messages{queue="email"}
            / on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_acked_total[5m]) > 600
        for: 5m
        labels: {severity: critical}
```

`for` 是條件要連續成立多久才通知，不寫時條件一成立就通知；這裡寫 5 分鐘，是為了讓幾秒的尖峰與消費端的短暫重啟過去。`severity` 是附在告警上的標籤，由 Alertmanager 的路由依它選收件人，值的意思在〈告警的收件人：依誰能處置分成值班與消費端的負責團隊〉。

`QueueNoProgress` 是「佇列裡有訊息，而最近 5 分鐘沒有任何確認」。`unless` 的作用是從左邊有訊息的佇列裡，去掉右邊確認速率大於 0 的那些，所以確認次數沒有增加與完全沒有這個數字的佇列都會留下來。它涵蓋消費端停掉、卡住與從未啟動，也涵蓋處理失敗的訊息被放回佇列、反覆取出又失敗的情形，這一種重啟消費端沒有用，成因與處置在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/) 的〈Case 1：requeue 回隊首、毒訊息卡死整條隊列〉。

正規表示式排除的是平常沒有消費端的佇列，也就是死信佇列與重試用的延遲佇列；不排除的話，裡面只要有訊息就會觸發。`(.+[.])?(dlq|retry)` 比對名稱是 `dlq`、`retry`，或以 `.dlq`、`.retry` 結尾的佇列，自己的命名不同時要跟著改。其他工作佇列都由這一條涵蓋，新增的工作佇列不必另外加規則。

`QueueWaitTooLong` 涵蓋的是消費端還在處理、但跟不上的情形。`queue="email"` 換成要監看的佇列，600 換成照上面算出的秒數，每個延遲要求不同的佇列各寫一條；沒有寫到的佇列變慢時不會通知，要全部涵蓋，就另寫一條用 `QueueNoProgress` 的排除寫法、門檻取各佇列都能接受的值。消費端停掉時除數是 0，PromQL 算出無限大，兩條都會通知；消費端從未啟動時除法的右邊沒有數值，這一條不會成立，所以它不能取代 `QueueNoProgress`。

兩條規則在實跑裡以縮短的時間窗（讀取間隔 5 秒、速率取 30 秒、持續 10 秒、門檻 30 秒）觀察，另外加一條筆數超過 100 筆的規則對照，每個佇列得到的結果是：

| 製造的失效      | `QueueNoProgress` | `QueueWaitTooLong` | 筆數超過 100 筆 |
| --------------- | ----------------- | ------------------ | --------------- |
| 停掉            | 觸發              | 觸發               | 觸發            |
| 卡住            | 觸發              | 觸發               | 觸發            |
| 變慢            | 沒有觸發          | 觸發               | 觸發            |
| 從來沒有啟動    | 觸發              | 沒有觸發           | 觸發            |
| 一次湧入 300 筆 | 沒有觸發          | 沒有觸發           | 沒有觸發        |

筆數固定門檻在這次實跑裡得到預期的結果，因為每個佇列的進入速率相同，100 筆在每個佇列代表的延遲相近。佇列的流量不同時，同一個筆數代表的延遲就不同：每秒處理 200 筆的佇列，平常就有 100 筆在佇列裡也只代表 0.5 秒，告警會一直成立；一小時只進幾筆的佇列，則要停住十幾個小時以上才積到 100 筆。5 分鐘時間窗的版本以 `promtool test rules` 餵入停掉、從未啟動與等待 750 秒的資料，也得到預期的結果；卡住、變慢與湧入只用縮短的時間窗觀察過。

時間窗與 `for` 越長，誤報越少，通知也越晚。原本持續有確認的佇列，`QueueNoProgress` 要等速率的時間窗清空，再持續 `for` 的長度，所以從消費端停掉到通知約 10 分鐘；加上處理的 15 分鐘是 25 分鐘，在能接受的 30 分鐘以內。能接受的延遲比這個和短時，兩個時間要一起縮短，代價是消費端部署重啟時較容易誤報。

有兩種工作佇列在正常運作時就會讓 `QueueNoProgress` 成立，要另外處理：

- **一筆要處理很久的佇列**（例如每支 20 分鐘的影片轉檔）：處理期間那一筆已投遞而未確認，算在筆數裡，而確認速率是 0。把它加進排除的正規表示式，另寫一條相同的規則，`for` 設得比最長的一筆還長。只加長速率的時間窗擋不掉閒置之後的第一筆，因為那時時間窗裡本來就沒有任何確認（以 `promtool` 驗證過）。`QueueWaitTooLong` 不適合這種佇列，兩次確認之間的速率是 0；等待時間改用筆數乘上單筆處理時間、除以消費端數估算，推門檻時再扣掉一筆自己的處理時間。用 quorum queue 而單筆超過 30 分鐘時，還要調高 broker 對未確認訊息的期限（預設 30 分鐘），否則處理到一半的訊息會被放回佇列。
- **每天只跑一次的批次佇列**：訊息在兩次執行之間留著是正常的。同樣從規則排除，改成監看批次工作有沒有完成，做法是完成時送一次心跳，見 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)。

推算要用的數字可以從現有的地方取得：每秒進入與確認的筆數在管理介面的佇列頁；單筆處理時間在消費端的 log；從通知到恢復的時間取上一次處理同類事件的紀錄，沒有紀錄時演練一次重啟來量。

## 死信佇列的告警：新增與留置分成兩條規則

死信佇列（[Dead-Letter Queue](/backend/knowledge-cards/dead-letter-queue/)）正常時是空的，出現一筆就代表有訊息處理失敗，所以告警條件寫成大於 0，不必像工作佇列那樣推算門檻。它有兩種狀態要分開通知：有新的訊息進來，代表消費端現在有訊息處理失敗；佇列一直不是空的，代表處理死信的流程停了。下面的規則跟 `QueueNoProgress` 放在同一個 `rules:` 底下：

```yaml
      - alert: DeadLetterAdded
        expr: delta(rabbitmq_detailed_queue_messages{queue=~"(.+[.])?dlq"}[10m]) > 0
        labels: {severity: warning}
      - alert: DeadLetterNotEmpty
        expr: rabbitmq_detailed_queue_messages{queue=~"(.+[.])?dlq"} > 0
        for: 1d
        labels: {severity: warning}
```

`(.+[.])?dlq` 要換成自己的死信佇列命名。比對不到任何佇列時，這兩條規則不會觸發，也不會報錯，所以寫完之後在 Prometheus 查一次 `rabbitmq_detailed_queue_messages{queue=~"(.+[.])?dlq"}`，確認列得出要監看的佇列。

`DeadLetterAdded` 比較 10 分鐘前後的筆數，增加時觸發，停止增加之後約 10 分鐘自動解除。解除只代表沒有新的死信，先前的仍然留在佇列裡，所以要有 `DeadLetterNotEmpty` 在佇列連續一天不是空的時候再通知。一天是假設團隊每個工作天都會把死信處理完，依團隊的約定調整；它從 24 小時算，週五下午進來的死信會在週六通知。兩次讀取之間 broker 重啟或讀取失敗時，這 24 小時要重新算起。只寫 `DeadLetterNotEmpty` 而不設 `for` 的話，死信佇列只要還有一筆舊訊息，告警就一直成立，之後再進來的死信不會產生新的通知。

`DeadLetterAdded` 比較的是前後的差，處理的人正在清空死信、同時又有新的進來時，筆數是減少的，這一條不會觸發；清空的期間由處理的人自己留意新增。訊息完全沒有進到死信佇列的情形（轉送訊息的交換器（exchange）與死信佇列之間沒有設定綁定（binding）），這兩條也不會觸發，成因與預防在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/) 的〈Case 4：DLX 沒綁好、死信靜默消失〉。

## 告警的收件人：依誰能處置分成值班與消費端的負責團隊

告警送給能處置它的人，急迫程度看延遲會不會繼續累積。消費端停住或跟不上時，積壓每分鐘都在增加，而重啟、擴充與回退版本是值班的人做得到的處置，所以上面兩條標成 `severity: critical`，立刻通知值班。死信已經離開工作佇列，不影響後面的訊息，要處理它得讀懂訊息內容與失敗原因，做得到的是寫那個消費端的團隊，所以標成 `warning`，送到那個團隊在上班時間會看的地方。

`severity` 的值本身不會送出通知，送到哪裡由 Alertmanager 的路由決定：路由裡要有比對 `critical` 與 `warning` 的設定，既有的路由用別的值時，規則改用既有的那一組。沒有對到任何子路由的告警會送到最上層的收件人，不會報錯。

兩種情形會改變這個分法。訊息的時效很短時（例如付款通知，隔天才處理就要人工對帳），那個佇列的 `DeadLetterAdded` 改成 `critical`。新版本或下游故障讓大部分訊息都處理失敗時，訊息很快離開工作佇列，前面兩條工作佇列的規則不會觸發，整個功能失效卻只剩一則 `warning`；所以另加一條 `critical` 的規則，條件是 10 分鐘內新增的死信超過一個筆數，這個筆數取同一段時間平常進入筆數的一個比例，比例依業務能接受多少筆失敗決定。

每個佇列要登記一個負責的團隊，否則死信的告警沒有對象。佇列名稱以團隊或服務開頭（`billing.invoice`）時，Alertmanager 的子路由用 `matchers: [queue=~"billing[.].*"]` 就能把告警分給那個團隊；子路由的比對順序與怎麼確認一則告警送到哪裡，見 [Alertmanager 的通知管道](/backend/04-observability/vendors/prometheus/alertmanager-notification-channels/) 的〈路由樹：一則告警送到哪個 receiver〉。送到沒有人固定看的頻道，結果跟沒有告警相同。

## 最低配置的選擇：管理介面、cron 檢查腳本與 Prometheus

三種做法的差別在是否主動通知，以及能否算出筆數與確認次數變化的速度。

**只開管理介面**：RabbitMQ 的管理外掛列出每個佇列的筆數、消費端數與速率，不必部署別的元件。它沒有告警，只保留短期的資料（4.4.2 的預設，個別佇列最長 1 小時），有人打開時才看得到。單獨使用它的條件是佇列停上一整天也沒有人受影響，例如開發環境。

**cron 檢查腳本**：在 broker 的主機上定時跑一支腳本，有異常才輸出，由 cron 寄信通知。

```bash
#!/bin/sh
# 用法：queue-check.sh <工作佇列的筆數上限> [vhost]
limit="$1"
vhost="${2:-/}"
rows=$(rabbitmqctl -q --no-table-headers list_queues -p "$vhost" name messages consumers) || { echo "FAIL rabbitmqctl 執行失敗"; exit 1; }
[ -n "$rows" ] || { echo "FAIL $vhost 沒有列出任何佇列"; exit 1; }
printf '%s\n' "$rows" | awk -F '\t' -v limit="$limit" '
  $1 ~ /(^|\.)retry$/ { next }
  $1 ~ /(^|\.)dlq$/ { if ($2 > 0) { print "FAIL " $1 " 有 " $2 " 筆死信"; bad = 1 }; next }
  $2 > 0 && $3 == 0 { print "FAIL " $1 " 沒有消費端，積了 " $2 " 筆"; bad = 1; next }
  $2 > limit + 0 { print "FAIL " $1 " 積了 " $2 " 筆，超過 " limit; bad = 1 }
  END { exit bad }'
```

第一個引數是筆數上限。推算的方式跟前面的門檻相同，只是 `for` 換成 cron 的執行間隔：能接受 30 分鐘、每 5 分鐘跑一次、處理要 15 分鐘時，門檻是 10 分鐘，乘上平常每秒進入的 2 筆，上限是 1,200。執行間隔越短，通知越早，異常還在時重複寄出的信也越多。第二個引數是 vhost（RabbitMQ 裡把佇列與權限分開的命名空間），不給時是預設的 `/`；`rabbitmqctl list_queues` 一次只列一個 vhost，用了幾個就要各排一行 cron，漏掉的 vhost 不會有任何輸出。`awk` 裡的 `dlq` 與 `retry` 照自己的佇列命名改。

腳本要以有權限執行 `rabbitmqctl` 的使用者執行，而且使用者的 crontab 預設的 `PATH` 是 `/usr/bin:/bin`，不含 Debian 套件放 `rabbitmqctl` 的 `/usr/sbin`，要在 crontab 裡設定；broker 跑在容器裡時，腳本要在容器裡執行。腳本先檢查 `rabbitmqctl` 是否執行成功、是否列出了佇列，少了這兩項檢查，broker 停掉時腳本沒有輸出，跟一切正常看起來一樣。實跑時讓 `report` 沒有消費端、`email` 的消費端卡住、`email.dlq` 有 2 筆，上限給 100，輸出含這三行：

```text
FAIL report 沒有消費端，積了 7 筆
FAIL email.dlq 有 2 筆死信
FAIL email 積了 300 筆，超過 100
```

上限改成 1000 時，`email` 那一行就不見了：腳本每次只讀到一個時刻的筆數，算不出確認速率，消費端卡住要等積到上限才看得到。異常還在時，每次執行都會再寄一封。每天只跑一次的批次佇列，在兩次執行之間會被報成沒有消費端，要像 `retry` 那樣加一行跳過。有異常時腳本以 1 結束，所以靠輸出寄信、或靠結束狀態判斷的寫法都接得上；確認信能否寄出，以及怎麼偵測排程停掉，在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)。

**Prometheus 加 Alertmanager**：本篇的告警規則由 Prometheus 計算、由 Alertmanager 通知。Prometheus 保留歷史數字，算得出速率，Alertmanager 能依佇列把告警送給不同的人；代價是多兩個要部署與更新的元件。

選擇先看現有的監控，因為它決定要不要多維護一套元件；現有的監控讀不到佇列時，才看佇列本身的條件：

- **broker 是雲端的託管服務**：業者的監控有逐佇列的筆數、消費端數與死信筆數時，在那裡設同樣意思的規則，不必自架。業者沒有提供確認速率時，卡住的消費端要改用「筆數大於 0 持續一段時間」判斷，一直有新訊息進來的忙碌佇列會因此誤報。SQS 直接提供最舊一筆的等待時間（`ApproximateAgeOfOldestMessage`），不必估算；標準佇列裡收過三次以上而沒有刪除的訊息不計入，反覆失敗的訊息要從死信佇列看。
- **已經有 Prometheus 或別的監控系統，而且讀得到逐佇列的筆數與確認次數**：在那裡加規則，不增加要維護的元件；另外加腳本的話，同一個佇列會有兩套門檻要同步。
- **沒有這樣的監控，佇列只有幾個、流量相近，延遲幾十分鐘沒有人受影響**：cron 腳本足夠，它多花的是一支腳本的維護。流量相近的意思是同一個筆數上限換算成各佇列的等待時間，都還在能接受的範圍內；少數佇列不符合時，可以改腳本替它們另外給上限。
- **沒有這樣的監控，而下列任一項成立：佇列多到要替許多佇列各給上限、延遲幾分鐘就有人受影響、死信要分給不同團隊**：這時才值得為佇列部署 Prometheus，主機與其他服務的監控也能用同一套。延遲以分鐘計時，本篇 5 分鐘的時間窗與 `for` 也要一起縮短，否則停掉約 10 分鐘才通知，達不到部署它的目的。

要向團隊說明值不值得花這個成本時，拿停住的時間換算：每小時進入的筆數乘上佇列停住到被發現的小時數，就是受影響的筆數。沒有告警時，這個時間是等到使用者來問；有告警時，是上面推算的通知時間。兩個筆數的差，跟部署一套監控、談定每個佇列的延遲與收件人的工時比較。

用 Prometheus 時最先加的規則是 `QueueNoProgress`、`DeadLetterAdded` 與 `QueueMetricsMissing`（寫法在〈讀不到佇列數字時的告警：broker 停掉、讀取設定改掉與監控元件停掉〉）：它們不需要替每個佇列設門檻，就涵蓋了停掉、卡住、從未啟動、處理失敗與讀不到數字。`QueueWaitTooLong` 要先知道業務能接受的延遲，留給有明確時限的佇列。

Grafana 的儀表板用在收到告警之後的排查，所以不列入最低配置：把筆數、確認速率與消費端數畫在同一張圖上，看得出是進入變多還是處理變慢，判讀見 [Consumer Lag](/backend/knowledge-cards/consumer-lag/)。沒有儀表板時，管理介面也查得到當下的數字。

## 讀不到佇列數字時的告警：broker 停掉、讀取設定改掉與監控元件停掉

佇列的告警規則靠 broker 提供數字，broker 停掉時規則沒有資料可以計算。Prometheus 讀取失敗之後，這些佇列的數字從查詢結果裡消失，規則不再成立，Alertmanager 就把它們當成已解除。實跑時讓幾個佇列的告警處在觸發狀態，再停掉 RabbitMQ，讀取間隔縮短成 5 秒的情形下，不到 10 秒全部的告警都被通知為已解除；正式環境要多久，由讀取間隔、規則的計算間隔與 Alertmanager 的 `group_interval`（預設 5 分鐘）決定。收件管道會送解除通知時，值班的人在最嚴重的時候收到一連串「已解除」；email 與 Slack 預設不送解除，值班的人只會發現告警不再重複。

因此要加一條監看數字本身是否存在的規則：

```yaml
      - alert: QueueMetricsMissing
        expr: absent(rabbitmq_detailed_queue_messages)
        for: 2m
        labels: {severity: critical}
```

`absent` 在查不到任何一筆資料時成立，所以 broker 停掉、讀取設定被刪掉，以及 `family` 的名稱打錯都涵蓋得到。`family` 打錯時讀取本身是成功的，只監看 Prometheus 的讀取結果 `up` 會漏掉它。`for: 2m` 約是連續 4 次讀不到，讓 broker 在 2 分鐘內重啟完成時不通知；改短則計畫中的重啟也會通知。

Prometheus 或 Alertmanager 自己停掉時，這一條也送不出來，要由監控以外的位置發現，做法是心跳監看（[Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/)），設定見 [Alertmanager 的通知管道](/backend/04-observability/vendors/prometheus/alertmanager-notification-channels/) 的〈Watchdog：告警鏈本身的心跳〉。

## 佇列告警與監控的成本：各面向的降低與帶進

對照[技術的成本面向與降低手段](/devops/cost-dimensions/cost-dimensions-framework/)的各個面向，替佇列加上告警與監控的結果如下：

| 面向           | 降低與帶進的成本                                                                                                                                                                                                       |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 可見性成本     | 降低：消費端停掉、卡住、跟不上與死信新增，從等使用者來問變成系統在門檻設定的時間內通知。帶進：門檻太低時告警會誤報，收件人開始忽略它（[Alert Fatigue](/backend/knowledge-cards/alert-fatigue/)），太高時失效照樣晚發現 |
| 知識成本       | 帶進：維護的人要懂 `/metrics` 與 `/metrics/detailed` 的差別、哪些確認不計入確認次數，以及 `for` 與單筆處理時間的關係                                                                                                   |
| 重複與遺忘成本 | 降低：不必定期登入主機看佇列。帶進：監控元件要更新；新增佇列時要登記負責團隊，有明確時限的還要加一條門檻；流量改變之後，cron 腳本的筆數上限要重算                                                                      |
| 等待成本       | 不適用：這些做法改變的是多早知道，不改變人等系統完成工作的時間                                                                                                                                                         |
| 資源成本       | 帶進：Prometheus 與 Alertmanager 常駐。實跑約 2 分鐘、十幾個佇列時各佔 41 MiB 與 21 MiB 記憶體，用量隨指標數與保留時間增加，要在自己的環境用 `docker stats` 量；cron 腳本沒有常駐的用量                                |
| 財務成本       | 自架時含在主機的費用裡；使用業者的監控服務時，依指標數或告警數計費                                                                                                                                                     |
| 協作成本       | 降低：佇列有登記的負責團隊，出事時不必再找該由誰處理。帶進：各團隊要先談定每個佇列能接受的延遲與死信的處理期限                                                                                                         |
| 故障面與責任   | 帶進：監控元件自己會停，broker 停掉時佇列的告警會誤報為已解除，要另加規則與心跳。降不下來的是死信的處理：告警只送出通知，讀懂訊息、修復與重播仍然由負責的團隊做                                                        |

## Kafka 的對照：lag 的來源與死信的位置

同樣的配置換到 Kafka，要改的是數字的來源，門檻的推法不變。以 consumer group 消費時，Kafka 的 broker 不逐筆記錄確認，[consumer lag](/backend/knowledge-cards/consumer-lag/) 是分區（partition）最新的位置減去 consumer group 已提交的位置，所以估算等待時間時，除數換成已提交位置前進的速率；`QueueNoProgress` 對應「lag 大於 0，而已提交的位置沒有前進」。lag 是逐分區的，一個分區卡住時，加總之後的數字可能仍在前進，規則要依分區寫；lag 平均分布與集中在一個分區各代表什麼，在 [Kafka Consumer Group Rebalance 與 Lag 診斷](/backend/03-message-queue/vendors/kafka/consumer-rebalance-lag-diagnosis/) 的〈Lag 均勻分布與集中單一 partition 指向不同根因〉。

死信在 Kafka 是另一個 topic，由消費端的程式寫入，或由 Kafka Connect 依設定寫入。訊息讀過之後仍然留在 topic 裡，直到超過保留期限或大小上限才刪除，因此死信 topic 的訊息數不會因為處理完而歸零：判斷新增用寫入的速率，判斷留置用處理死信的那個 consumer group 的 lag。這一節依 Kafka 的機制推論，沒有實跑。

## 延伸閱讀：堆積的成因、死信的處理、告警的抑制與同一套成本框架的其他篇

- 寄信或推播業者的發送額度用完、訊息因此積回佇列的情形，在 [3.2 durable queue 與重試策略](/backend/03-message-queue/durable-queue/) 的〈下游推送是隱性瓶頸〉。
- 死信修好之後的限速回放與停止條件，在 [3.8 Queue Consumer Retry 與 Replay Handoff](/backend/03-message-queue/queue-consumer-retry-replay-handoff/) 的〈Replay Runbook〉。
- `for` 與時間窗聚合對誤報的影響，在 [4.27 主機過載時的監控告警](/backend/04-observability/host-overload-alerting/) 的〈告警的持續條件：`for`、連續失敗次數與時間窗聚合〉；一個原因引發多則告警時的抑制，在同一篇的〈依原因抑制：主機飽和時壓下各服務變慢〉。
- 圖形介面在資料庫查詢上降低可見性成本的做法與權限代價，在 [1.22 給不寫 SQL 的人看資料](/backend/01-database/bi-tool-permissions-and-database-roles/)。
