---
title: "3.9 佇列堆積與死信的最低可見性配置：要讀的數字、等待時間門檻的推算、死信的告警、告警的收件人，以及 cron 腳本、管理介面與 Prometheus 的選擇條件"
slug: "queue-lag-and-dlq-visibility"
date: 2026-12-22
description: "以 RabbitMQ 為例，交代消費端停掉、變慢、卡住與訊息進死信佇列各自反映在哪個數字，從業務能接受的延遲推出告警門檻，分開死信的新增與留置，並比較幾種監看做法各自降低與帶進的成本"
weight: 9
draft: true
tags: ["backend", "message-queue", "rabbitmq", "consumer-lag", "dead-letter-queue", "alerting", "cost"]
---

這篇整理一個用訊息佇列的小型服務，最少要監看哪些數字、設哪些告警，才會在使用者來問之前知道佇列停住或有訊息處理失敗。內容依序是：佇列的狀態平常為什麼沒有人看；消費端停掉、變慢、卡住、從未啟動，以及訊息進死信佇列，各自反映在哪個數字；RabbitMQ 的哪個端點讀得到每個佇列的數字；工作佇列的告警門檻怎麼從業務能接受的延遲推出來；死信佇列的告警為什麼要分成新增與留置；告警送給誰；cron 腳本、管理介面與 Prometheus 各自適合什麼條件；監控停掉時告警會變成什麼樣子；最後逐面向列出這些做法降低與帶進的成本，並對照 Kafka 的差別。

數字與輸出來自 RabbitMQ 4.4.2（單一節點）、Prometheus 3.17.0 與 Alertmanager 0.35.1 的容器實跑。重試與死信的佇列拓樸在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/)；死信修好之後怎麼重播在 [3.8 Queue Consumer Retry 與 Replay Handoff](/backend/03-message-queue/queue-consumer-retry-replay-handoff/)；Prometheus 與 Alertmanager 的安裝在 [單機 Compose 的最小監控堆疊](/backend/04-observability/vendors/prometheus/single-host-compose-stack/)。

## 佇列狀態的可見性成本：請求照常成功，工作在佇列裡停住

佇列把工作從使用者的請求裡移出來，工作失敗時請求照樣成功。以下單之後寄確認信為例：訂單服務把訊息送進 `email` 佇列就回應成功，寄信的消費端停掉之後，下單的錯誤率與回應時間都不變，信卻一封也沒有寄出。監看請求的儀表板與告警因此看不到這種失效，最早發現的人是等不到信的使用者。

[可見性成本](/devops/cost-dimensions/cost-dimensions-framework/)是需要知道系統狀態的人，從想知道到知道之間花的時間。佇列的這項成本由兩段組成：一段是查一次要花的時間（登入主機、下 `rabbitmqctl list_queues`、判斷哪個數字不正常），另一段是有人想到要去查之前經過的時間。平常沒有人看的佇列，時間多半花在等到有人想到要去查：查一次以分鐘計，沒有人查的期間可以是好幾天。圖形介面把狀態整理成一個畫面，縮短的是查一次的時間；告警在狀態越過條件時主動通知，縮短的是想到要去查之前的時間。最低配置因此以告警為主，圖形介面留給收到告警的人排查用。

## 佇列的數字與失效的對應：消費端數、筆數、確認速率與死信筆數

一個佇列有四個數字用來判斷它是否正常：連著的消費端數、佇列裡的筆數（等待投遞的加上已投遞而未確認的）、消費端每秒確認（[ack](/backend/knowledge-cards/ack-nack/)）幾筆，以及死信佇列的筆數。單一個數字只看得到其中幾種失效。下表是實跑的結果：每個佇列每秒進 5 筆，正常運作 40 秒之後各製造一種失效，再觀察 75 秒。

| 製造的失效                            | 消費端數 | 佇列筆數                   | 確認速率       | 死信筆數 |
| ------------------------------------- | -------- | -------------------------- | -------------- | -------- |
| 消費端程式停掉                        | 變成 0   | 持續增加                   | 降到 0         | 0        |
| 消費端卡住：連線還在，收了訊息不確認  | 維持 1   | 持續增加                   | 降到 0         | 0        |
| 消費端變慢：每秒只處理 2 筆           | 維持 1   | 持續增加                   | 降到每秒 2 筆  | 0        |
| 消費端從來沒有啟動                    | 0        | 持續增加                   | 沒有這個數字   | 0        |
| 每 60 筆有 1 筆處理失敗，被送進死信   | 維持 1   | 維持在 0 到 1 筆           | 跟進入速率相近 | 持續增加 |
| 一次湧入 300 筆，消費端正常（對照組） | 維持 1   | 升到 160 以上，40 秒內清空 | 暫時升高       | 0        |

消費端數看得出程式停掉，看不出卡住：卡在一個沒有逾時的外部呼叫時，連線還在，消費端數仍然是 1。確認速率涵蓋得比較廣，停掉與卡住都會讓它降到 0。佇列筆數在三種失效與正常的尖峰裡都會上升，只看某一刻的筆數分不出來。死信那一列的主佇列完全正常，四個數字裡只有死信筆數看得到它。

確認速率有一個例外：RabbitMQ 的確認次數是計數器，佇列從來沒有發生過確認時，它連一筆數值都沒有。消費端從未啟動、或 broker 重建之後消費端沒有連回來，都屬於這一種。告警規則要另外處理「沒有這個數字」，寫法在〈工作佇列的告警門檻：從能接受的延遲推到等待時間〉。

## 從 RabbitMQ 讀到每個佇列的數字：預設端點、逐佇列端點與訊息的時間

RabbitMQ 以 `rabbitmq_prometheus` 外掛提供指標，連接埠是 15692；官方容器映像檔已經啟用它，其他安裝方式以 `rabbitmq-plugins enable rabbitmq_prometheus` 啟用。外掛的端點有兩個要分清楚：

- **`/metrics`**：預設把所有佇列加總成一個數字。文件寫明這個預設服務的是大型部署，加總之後輸出的大小不隨佇列數增加，代價是不能依個別佇列告警（[Monitoring with Prometheus and Grafana](https://www.rabbitmq.com/docs/prometheus)）。實跑時 `/metrics` 的輸出裡沒有任何一行帶佇列名稱：只接這個端點的話，看得到總共積了 40 筆，看不到積在哪一個佇列。
- **`/metrics/detailed`**：逐佇列輸出，要用 `family` 參數指定要哪幾組指標，沒有指定時不輸出佇列的數字。

最低配置接 `/metrics/detailed`，要三組指標：`queue_coarse_metrics` 是筆數，`queue_consumer_count` 是消費端數，`queue_delivery_metrics` 含確認次數。Prometheus 的讀取設定如下，`rabbitmq:15692` 換成 broker 的位址：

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

`scrape_interval` 決定多久讀一次，30 秒是 RabbitMQ 監控文件對正式環境建議的間隔（[Monitoring](https://www.rabbitmq.com/docs/monitoring)）。佇列有成千上萬個時，逐佇列輸出的負擔跟著增加，可以加 `queue` 參數，以正規表示式只取要監看的佇列；數千個佇列的處理方式見 [LoyaltyLion 的案例](/backend/03-message-queue/cases/rabbitmq-loyaltylion-monitoring-thousands/)。

最直接的等待時間是佇列最前面那一筆已經等了多久，而 RabbitMQ 只在部分條件下提供它。`queue_metrics` 這一組裡有 `rabbitmq_detailed_queue_head_message_timestamp`，實跑時只有 classic queue、而且 producer 發送時寫了 `timestamp` 屬性的訊息才有值；沒有寫的是 `NaN`，quorum queue 則沒有這個指標。用 quorum queue 時，等待時間要從筆數與確認速率估算。

## 工作佇列的告警門檻：從能接受的延遲推到等待時間

工作佇列的門檻以等待時間寫，因為業務能接受的是延遲，而同樣的筆數在不同的處理速度下代表不同的延遲：1,200 筆在每秒處理 2 筆時要等 10 分鐘，每秒處理 200 筆時要等 6 秒。[4.0.3 以監控鏈盤點 Kubernetes 上的電商 checkout](/backend/04-observability/monitoring-inventory-k8s-checkout/) 從盤點的角度得出同一個結論。等待時間的估算是筆數除以每秒確認的筆數。

門檻從能接受的延遲往回扣兩段時間：告警條件要持續多久才通知，以及收到通知的人處理好要多久。假設確認信晚 30 分鐘以內使用者不會來問，告警要持續 5 分鐘才通知，重啟或擴充消費端要 15 分鐘，門檻就是 30 − 5 − 15 = 10 分鐘，也就是 600 秒。

這個算法有一個前提：從越過門檻到處理好的 20 分鐘裡，等待時間還在增加，增加的速度不能太快。每過 1 分鐘，估算的等待時間增加（進入速率 − 確認速率）÷ 確認速率 分鐘。進入速率是確認速率的 2 倍時，每分鐘增加 1 分鐘，20 分鐘後是 10 + 20 = 30 分鐘，剛好用完能接受的延遲；超過 2 倍時就會超過。預期會出現更大的落差時，門檻要再降低，或把處理的時間縮短。

```yaml
groups:
  - name: queues
    rules:
      - alert: QueueNoProgress
        expr: |
          rabbitmq_detailed_queue_messages{queue!~".+[.]dlq"} > 0
            unless on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_acked_total[5m]) > 0
        for: 5m
        labels: {severity: page}
      - alert: QueueWaitTooLong
        expr: |
          rabbitmq_detailed_queue_messages{queue="email"}
            / on (vhost, queue)
          rate(rabbitmq_detailed_queue_messages_acked_total[5m]) > 600
        for: 5m
        labels: {severity: page}
```

`QueueNoProgress` 是「佇列裡有訊息，而最近 5 分鐘沒有任何確認」。`unless` 的作用是從左邊有訊息的佇列裡，去掉右邊確認速率大於 0 的那些，所以確認次數是 0 與完全沒有這個數字的佇列都會留下來。它涵蓋消費端停掉、卡住與從未啟動，套用到全部工作佇列，新增的佇列不必另外加規則。`.dlq` 結尾的佇列要排除，因為死信佇列平常沒有消費端，不排除的話，有死信就會觸發這一條；佇列名稱的結尾不同時，正規表示式跟著改。

`QueueWaitTooLong` 涵蓋的是消費端還在處理、但跟不上的情形。`queue="email"` 換成要監看的佇列，600 換成照上面算出的秒數，每個延遲要求不同的佇列各寫一條。消費端從未啟動時，除法的右邊沒有數值，這一條不會成立，所以它不能取代 `QueueNoProgress`。

兩條規則在實跑裡以縮短的時間窗（讀取間隔 5 秒、速率取 30 秒、持續 10 秒、門檻 30 秒）觀察，每個佇列得到的結果是：

| 製造的失效      | `QueueNoProgress` | `QueueWaitTooLong` | 筆數固定門檻（超過 100 筆） |
| --------------- | ----------------- | ------------------ | --------------------------- |
| 停掉            | 觸發              | 觸發               | 觸發                        |
| 卡住            | 觸發              | 觸發               | 觸發                        |
| 變慢            | 沒有觸發          | 觸發               | 觸發                        |
| 從來沒有啟動    | 觸發              | 沒有觸發           | 觸發                        |
| 一次湧入 300 筆 | 沒有觸發          | 沒有觸發           | 沒有觸發                    |

筆數固定門檻在這次實跑裡沒有漏，因為每個佇列的進入速率相同，100 筆在每個佇列代表的延遲相近。佇列的流量不同時，它在流量大的佇列會因為幾秒的尖峰觸發，在一小時只進幾筆的佇列則要積上很久才到 100 筆。上面 5 分鐘時間窗的版本，以 `promtool test rules` 餵入停掉、從未啟動與等待 750 秒的資料，也得到預期的結果。

時間窗的長度是吵與漏之間的取捨。`QueueNoProgress` 要等速率的時間窗清空，再持續 `for` 的長度，所以從消費端停掉到通知約 10 分鐘。兩個時間縮短，通知得早，代價是消費端部署重啟、或處理一筆要好幾分鐘的工作時會誤報。處理一筆的時間比 5 分鐘長的佇列（例如影片轉檔），時間窗要比最長的一筆還長；每天只跑一次的批次消費端，訊息在兩次執行之間留著是正常的，這種佇列要從規則排除，改成監看批次工作本身有沒有完成。

## 死信佇列的告警：新增與留置分成兩條規則

死信佇列（[Dead-Letter Queue](/backend/knowledge-cards/dead-letter-queue/)）正常時是空的，所以有沒有訊息比有多少重要。它有兩種狀態要分開通知：有新的訊息進來，代表消費端正在失敗；訊息放著沒有人處理，代表處理的流程停了。下面的規則跟 `QueueNoProgress` 放在同一個 `rules:` 底下：

```yaml
      - alert: DeadLetterAdded
        expr: delta(rabbitmq_detailed_queue_messages{queue=~".+[.]dlq"}[10m]) > 0
        labels: {severity: ticket}
      - alert: DeadLetterNotEmpty
        expr: rabbitmq_detailed_queue_messages{queue=~".+[.]dlq"} > 0
        for: 1d
        labels: {severity: ticket}
```

`DeadLetterAdded` 比較 10 分鐘前後的筆數，增加時觸發，停止增加之後約 10 分鐘自動解除。解除只代表沒有新的死信，先前的仍然留在佇列裡，所以要有 `DeadLetterNotEmpty` 在訊息留滿一天時再通知一次。一天是假設團隊在一個工作天內會處理死信，依團隊的約定調整。只寫 `DeadLetterNotEmpty` 而不設 `for` 的話，死信佇列只要還有一筆舊訊息，告警就一直成立，之後再進來的死信不會產生新的通知。

`DeadLetterAdded` 看的是前後的差，處理的人正在清空死信、同時又有新的進來時，筆數是減少的，這一條不會觸發；清空的期間由處理的人自己留意新增。訊息完全沒有進到死信佇列的情形（交換器與死信佇列之間沒有綁定），這兩條也看不到，成因與預防在 [RabbitMQ DLQ 與分層 retry](/backend/03-message-queue/vendors/rabbitmq/dlq-retry-escalation/) 的〈Case 4：DLX 沒綁好、死信靜默消失〉。

## 告警的收件人：依誰能處置分成值班與消費端的負責團隊

告警送給能處置它的人，急迫程度看延遲會不會繼續累積。工作佇列停住或跟不上時，積壓每分鐘都在增加，而處置多半是重啟、擴充或回退版本，值班的人做得到，所以上面兩條標成 `severity: page`，立刻通知值班。死信已經離開主佇列，不影響後面的訊息，要處理它得讀懂訊息內容與失敗原因，做得到的是寫那個消費端的團隊，所以標成 `ticket`，送到那個團隊在上班時間會看的地方。

兩種情形會改變這個分法。訊息的時效很短時（例如付款通知，隔天才處理就要人工對帳），那個佇列的 `DeadLetterAdded` 改成 `page`；死信在短時間內大量增加時，多半是新版本或下游整批失敗，也值得立刻通知，可以另加一條門檻較高的規則。

每個佇列要登記一個負責的團隊，否則死信的告警沒有對象。佇列名稱以團隊或服務開頭（`billing.invoice`）時，Alertmanager 用名稱的開頭就能把告警分給不同的收件人，寫法見 [Alertmanager 的通知管道](/backend/04-observability/vendors/prometheus/alertmanager-notification-channels/) 的〈路由樹：一則告警送到哪個 receiver〉。送到沒有人固定看的頻道，結果跟沒有告警相同。

## 最低配置的選擇：管理介面、cron 檢查腳本與 Prometheus

三種做法的差別在於會不會主動通知，以及看不看得到變化的速度。

**只開管理介面**：RabbitMQ 的管理外掛列出每個佇列的筆數、消費端數與速率，不必部署別的元件。它沒有告警，只保留數小時的資料，有人打開時才看得到。單獨使用它的條件是佇列停上一整天也沒有人受影響，例如開發環境。

**cron 檢查腳本**：在 broker 的主機上定時跑一支腳本，有異常才輸出，由 cron 寄信通知。

```bash
#!/bin/sh
# 用法：queue-check.sh <一般佇列的筆數上限>
limit="$1"
rows=$(rabbitmqctl -q --no-table-headers list_queues name messages consumers) || { echo "FAIL rabbitmqctl 執行失敗"; exit 1; }
[ -n "$rows" ] || { echo "FAIL 沒有列出任何佇列"; exit 1; }
printf '%s\n' "$rows" | awk -v limit="$limit" '
  $1 ~ /\.dlq$/ { if ($2 > 0) print "FAIL " $1 " 有 " $2 " 筆死信"; next }
  $2 > 0 && $3 == 0 { print "FAIL " $1 " 沒有消費端，積了 " $2 " 筆"; next }
  $2 > limit { print "FAIL " $1 " 積了 " $2 " 筆，超過 " limit }'
```

引數是筆數上限，用能接受的等待秒數乘上平常每秒處理的筆數：600 秒乘每秒 2 筆是 1,200。腳本要以有權限執行 `rabbitmqctl` 的使用者執行。腳本先檢查 `rabbitmqctl` 是否執行成功、是否列出了佇列，少了這兩項檢查，broker 停掉時腳本沒有輸出，跟一切正常看起來一樣。實跑時讓 `report` 沒有消費端、`email` 的消費端卡住、`email.dlq` 有 2 筆，上限給 100，輸出含這三行：

```text
FAIL report 沒有消費端，積了 7 筆
FAIL email.dlq 有 2 筆死信
FAIL email 積了 300 筆，超過 100
```

上限改成 1000 時，`email` 那一行就不見了：腳本每次只讀到一個時刻的筆數，算不出確認速率，消費端卡住要等積到上限才看得到。所有佇列共用一個上限，流量差很多的佇列也不適用；異常還在時，每次執行都會再寄一封。信寄不寄得出去、排程停掉時怎麼知道，在 [cron 工作的失敗通知與排程停掉的偵測](/linux/debug/cron-failure-mail-and-heartbeat/)。

**Prometheus 加 Alertmanager**：本篇的告警規則由 Prometheus 計算、由 Alertmanager 通知。Prometheus 保留歷史數字，算得出速率，Alertmanager 能依佇列把告警送給不同的人；代價是多兩個要部署與更新的元件。

選擇的條件依序是有沒有既有的監控、佇列有幾個，以及能接受的延遲：

- **已經有 Prometheus**：加上本篇的讀取設定與告警規則，不需要腳本。
- **沒有 Prometheus，佇列只有幾個、流量相近，延遲幾十分鐘沒有人受影響**：cron 腳本足夠，它多花的只有一支腳本的維護。
- **沒有 Prometheus，而佇列的流量差很多、延遲幾分鐘就有人受影響，或死信要分給不同團隊**：腳本的單一上限與每次重寄會開始吵或漏，這時才值得為佇列部署 Prometheus；主機與其他服務的監控也能用同一套。
- **broker 是雲端的託管服務**：業者的監控通常已經有佇列的指標與告警，直接在那裡設同樣意思的規則，不必自架。SQS 直接提供最舊一筆的等待時間，不必估算。

Grafana 的儀表板不在最低配置裡。它在收到告警之後縮短排查的時間：把筆數、確認速率與消費端數畫在同一張圖上，看得出是進入變多還是處理變慢，判讀見 [Consumer Lag](/backend/knowledge-cards/consumer-lag/)。沒有儀表板時，管理介面也查得到當下的數字。

## 監控停掉時的告警：broker 一停，佇列的告警全部變成已解除

佇列的告警規則靠 broker 提供數字，broker 停掉時規則沒有資料可以計算。實跑時讓幾個佇列的告警處在觸發狀態，再停掉 RabbitMQ，不到 10 秒（這次每 5 秒讀取一次）Alertmanager 就把這些告警全部通知為已解除，因為 Prometheus 讀取失敗之後，這些佇列的數字就從查詢結果裡消失，規則不再成立。值班的人在最嚴重的時候收到一連串「已解除」。

因此要加一條監看讀取本身的規則：

```yaml
      - alert: QueueMetricsMissing
        expr: up{job="rabbitmq-queues"} == 0 or absent(up{job="rabbitmq-queues"})
        for: 2m
        labels: {severity: page}
```

`up` 是 Prometheus 對每個讀取對象記的結果，讀取失敗時是 0；`absent` 涵蓋讀取設定被刪掉或改名的情形。`job` 的值要跟讀取設定的 `job_name` 相同。

Prometheus 或 Alertmanager 自己停掉時，這一條也送不出來，要由監控以外的位置發現，做法是心跳監看（[Dead Man's Switch（心跳監看）](/backend/knowledge-cards/dead-mans-switch/)），設定見 Alertmanager 那一篇的〈Watchdog：告警鏈本身的心跳〉。

## 佇列的告警與監控降低與帶進的成本

對照[技術的成本面向與降低手段](/devops/cost-dimensions/cost-dimensions-framework/)的各個面向，替佇列加上告警與監控的結果如下：

| 面向           | 降低與帶進的成本                                                                                                                                                                                                         |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 可見性成本     | 降低：消費端停掉、卡住、跟不上與死信新增，從等使用者來問變成系統在門檻設定的時間內通知。帶進：門檻太低時告警常常誤報，收件人開始忽略它（[Alert Fatigue](/backend/knowledge-cards/alert-fatigue/)），太高時失效照樣晚發現 |
| 知識成本       | 帶進：維護的人要懂 `/metrics` 與 `/metrics/detailed` 的差別、確認次數不存在的情形，以及時間窗與單筆處理時間的關係                                                                                                        |
| 重複與遺忘成本 | 降低：不必定期登入主機看佇列。帶進：監控元件要更新；新增佇列時要登記負責團隊，延遲要求特別的還要加一條門檻；流量改變之後，cron 腳本的筆數上限要重算                                                                      |
| 等待成本       | 不適用：這些做法改變的是多早知道，不改變人等系統完成工作的時間                                                                                                                                                           |
| 資源成本       | 帶進：Prometheus 與 Alertmanager 常駐。實跑約 2 分鐘、十幾個佇列時各佔 41 MiB 與 21 MiB 記憶體，用量隨指標數與保留時間增加，要在自己的環境用 `docker stats` 量；cron 腳本沒有常駐的用量                                  |
| 財務成本       | 自架時含在主機的費用裡；使用業者的監控服務時，依指標數或告警數計費                                                                                                                                                       |
| 協作成本       | 降低：佇列有登記的負責團隊，出事時不必再找該由誰處理。帶進：各團隊要先談定每個佇列能接受的延遲與死信的處理期限                                                                                                           |
| 故障面與責任   | 帶進：監控元件自己會停，broker 停掉時佇列的告警會誤報為已解除，要另加規則與心跳。降不下來的是死信的處理：告警只送出通知，讀懂訊息、修復與重播仍然由負責的團隊做                                                          |

`QueueNoProgress` 與 `DeadLetterAdded` 不需要替每個佇列設門檻，就涵蓋了停掉、卡住、從未啟動與處理失敗，適合最先加上。`QueueWaitTooLong` 要先知道業務能接受的延遲，留給有明確時限的佇列。

## Kafka 的對照：lag 的來源與死信的位置

同樣的配置換到 Kafka，要改的是數字的來源，門檻的推法不變。Kafka 的 broker 不逐筆記錄確認，[consumer lag](/backend/knowledge-cards/consumer-lag/) 是分區最新的位置減去 consumer group 已提交的位置，所以除以的是已提交位置前進的速率；`QueueNoProgress` 對應「lag 大於 0，而已提交的位置沒有前進」。lag 是逐分區的，一個分區卡住時，加總之後的數字可能仍在前進，規則要依分區寫，分布形狀的判讀在 [Kafka Consumer Group Rebalance 與 Lag 診斷](/backend/03-message-queue/vendors/kafka/consumer-rebalance-lag-diagnosis/)。

死信在 Kafka 是由消費端的程式寫進另一個 topic。訊息讀過之後仍然留在 topic 裡，直到保留期限到了才刪除，因此死信 topic 的訊息數不會因為處理完而歸零：新增看的是寫入的速率，留置看的是處理死信的那個 consumer group 的 lag。這一節依 Kafka 的機制推論，沒有實跑。

## 延伸閱讀：堆積的成因、死信的處理、告警的抑制與同一套成本框架的其他篇

- 寄信或推播業者的發送額度用完、訊息因此積回佇列的情形，在 [3.2 durable queue 與重試策略](/backend/03-message-queue/durable-queue/) 的〈下游推送是隱性瓶頸〉。
- 死信修好之後的限速回放與停止條件，在 [3.8 Queue Consumer Retry 與 Replay Handoff](/backend/03-message-queue/queue-consumer-retry-replay-handoff/) 的〈Replay Runbook〉。
- `for` 與時間窗聚合對誤報的影響，以及一個原因引發多則告警時的抑制，在 [4.27 主機過載時的監控告警](/backend/04-observability/host-overload-alerting/)。
- 圖形介面在另一項技術上降低可見性成本的做法與權限代價，在 [1.22 給不寫 SQL 的人看資料](/backend/01-database/bi-tool-permissions-and-database-roles/)。
