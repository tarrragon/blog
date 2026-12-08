---
title: "Kubernetes 的 manifest 交給 AI 寫時要自己讀懂的部分：資源限制、probe、權限與儲存"
date: 2026-12-08
draft: true
description: "AI 產出的 Kubernetes manifest 裡，在開發叢集上 apply 成功、Pod 進入 Running、測試也通過，要等正式資料量、尖峰負載、資料庫停機、滾動更新、應用程式被入侵或節點維護時才出錯的寫法：記憶體上限取自範例值、CPU 上限偏低而 liveness 用預設逾時、liveness 檢查資料庫、沒有 readiness probe、把 cluster-admin 綁給 namespace 的 default ServiceAccount、多個副本共用 ReadWriteOnce 的 PVC 與沿用 Delete 回收政策的 PV；各自在 kind 三節點叢集實跑的輸出、出事時排查要懂的概念、在既有叢集找出同類寫法的 kubectl 查詢，以及可以不讀懂就用的產出與這些檢查降低和帶進的成本"
weight: 12
tags: ["backend", "deployment", "kubernetes", "cost", "ai-assisted-ops"]
---

這篇整理 Kubernetes 的 manifest 由 AI 產出之後，負責上線的工程師要自己讀懂、不能只看 `kubectl apply` 成功與 Pod 進入 `Running` 的寫法：容器的記憶體上限（memory limit）在正式資料量下讓容器被終止，CPU 上限（CPU limit）在尖峰負載下拉長 probe 的回應時間；liveness probe 檢查資料庫時，資料庫停機會讓所有副本一起被重啟，沒有 readiness probe 時，滾動更新期間新的 Pod 在開始監聽之前就收到請求；Pod 沒有指定 ServiceAccount、而所在 namespace 的 `default` 帳號被綁上 `cluster-admin` 時，Pod 裡的程式讀得到整個叢集的 Secret；多個副本共用一個 ReadWriteOnce 的 PersistentVolumeClaim（PVC）時，副本被排到同一個節點，PersistentVolume（PV）沿用 `Delete` 回收政策時，刪掉 PVC 也刪掉資料。每一類寫出它在什麼條件下出錯、出事時排查要懂的概念，以及在既有叢集上一次找出同類寫法的 `kubectl` 查詢；最後寫哪些產出可以不讀懂就用，以及這些檢查降低與帶進的成本。文中的輸出都在 macOS 上用 kind 0.33 建的三節點叢集（Kubernetes 1.37.0）實跑。

Deployment、Service、Pod 這幾個物件各負責什麼，在 [Kubernetes 的元件與請求路徑：控制平面、節點、Pod、Deployment、Service 與 Ingress](/backend/05-deployment-platform/vendors/kubernetes/components-and-request-path/)。各類寫法的設定取捨另有專篇，本篇寫到時連過去：記憶體與 CPU 上限怎麼從量測推出來在 [容器化資源設計](/devops/operations/05-capacity-planning/container-resource-design/)，startup、readiness、liveness 與 drain 各自在服務生命週期的哪一段起作用在 [5.6 Platform Lifecycle Contract](/backend/05-deployment-platform/platform-lifecycle-contract/)，readiness 該檢查到多深在 [5.2 Kubernetes 部署策略](/backend/05-deployment-platform/kubernetes-deployment/) 的〈Readiness probe 的深度選擇〉，Pod 終止時 SIGTERM、preStop 與寬限期的時序在 [Kubernetes Graceful Shutdown：termination 序列跟你以為的不一樣](/backend/05-deployment-platform/vendors/kubernetes/graceful-shutdown/)，容器以 root 或特權模式執行時的准入限制在 Pod Security Admission（Pod 安全准入）卡。NetworkPolicy、Secret 的保管與 image 的來源是另外幾類要讀懂的設定，本篇只寫上面四類。

## 開發叢集上看不出錯的寫法：AI 產出裡要自己讀懂的範圍

AI 縮短的是知識成本裡「知道要寫什麼」的那一段：工程師描述部署需求，AI 產出 Deployment、Service、PVC 與 RBAC 的 manifest 初稿。這一段與 AI 帶進的成本，寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈AI：降低「知道要寫什麼」的知識成本〉。需求描述沒寫出最大的一筆請求要多少記憶體、尖峰時同時有幾個請求、資料庫停機時服務該怎麼反應、程式要對 API server 做哪些動作、資料放在哪個節點時，AI 只能照公開範例裡常見的寫法補上這些設定；補上的值符不符合這個服務的條件，要懂 Kubernetes 的人讀過才判斷得了。

一份 manifest 要不要自己讀懂，判斷的依據是它的錯誤在開發叢集上看不看得出來。image 名稱打錯時 Pod 停在 `ImagePullBackOff`，Service 的 `targetPort` 跟容器監聽的埠不同時第一個測試請求就失敗，這類錯誤在 apply 之後馬上看得到。下表的寫法在開發叢集上 apply 成功、Pod 進入 `Running`、測試也通過，要等某個條件成立才出錯：

| 寫法                                                                 | 出錯的條件                                                   | 出事時看到的現象                                        |
| -------------------------------------------------------------------- | ------------------------------------------------------------ | ------------------------------------------------------- |
| 記憶體上限用範例常見的值                                             | 正式資料量下，單一請求要的記憶體超過上限                     | 容器被 `OOMKilled` 後重啟，處理中的請求斷線             |
| CPU 上限偏低，liveness 用預設的 1 秒逾時                             | 尖峰負載下 CPU 被節流（throttling），probe 排在請求後面      | 容器在負載最高時因 liveness 失敗被重啟                  |
| liveness 檢查資料庫連線                                              | 資料庫停機或還在啟動                                         | 所有副本同時被重啟，不需要資料庫的請求也失敗            |
| 沒有 readiness probe                                                 | 滾動更新（rolling update）時有流量，容器啟動後要先初始化幾秒 | `kubectl rollout status` 回報成功之後，請求連續失敗數秒 |
| 沒有指定 ServiceAccount，`cluster-admin` 綁給 namespace 的 `default` | 應用程式被入侵；同一個 namespace 的其他 Pod                  | 從 Pod 裡讀得到全叢集的 Secret                          |
| 多個副本共用一個 ReadWriteOnce 的 PVC                                | 多節點叢集；維護 PV 所在的節點                               | 副本都被排到同一個節點，drain 那個節點時服務全停        |
| 動態建立的 PV 沿用 StorageClass 的 `reclaimPolicy: Delete`           | 刪掉 PVC 或整個 namespace 重建環境                           | PV 與上面的資料一起刪除                                 |

下面各節逐列展開，各節用的是同一份訂單服務的 manifest。

這幾類寫法沒讀懂就上線，留下的是 Comprehension Debt（理解債）：平常運作時看不出差別，出事時排查的人要在服務重啟、部署中斷、Secret 外流或資料被刪的當下補學 cgroup、probe、RBAC 與 PV 的概念，導入時省下的理解時間在出事時以排查時間付回來。記憶體與 CPU 上限在流量尖峰時被碰到，資料庫故障時 kubelet 依 liveness 的結果把應用程式也一起重啟，PV 的回收政策在有人重建環境時刪掉資料，表裡這幾類的條件都在服務最忙或最脆弱的時候成立。所以讀懂的時間在導入時付最划算，那時服務還沒有正式流量；下面每一類都附了一條 `kubectl` 查詢，在既有的叢集上跑一次就列出全部同類寫法。

## 一段訂單服務的部署需求與照它寫成的 manifest

本篇的例子是一個小型訂單服務的 API，部署需求如下：

> 把訂單 API 部署到 Kubernetes，跑兩個副本。API 連叢集外的 PostgreSQL；要有健康檢查，資料庫連不上時要看得出來。顧客上傳的收據要保存下來。功能開關放在 ConfigMap，改了不必重啟服務。

下面的 manifest 照這段描述寫成。需求沒寫出的約束，在這份 manifest 裡各是一種能跑的寫法：資源上限用範例常見的 `256Mi` 與 `500m`；健康檢查寫成 liveness probe，probe 送往的 `/healthz` 會檢查資料庫連線；收據存在一個 ReadWriteOnce 的 PVC，兩個副本都掛載它；沒有寫 readiness probe，也沒有指定 ServiceAccount。Service 與 ConfigMap 兩段沒有列出：

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: receipts
  namespace: shop
spec:
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 1Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: shop-api
  namespace: shop
spec:
  replicas: 2
  selector:
    matchLabels:
      app: shop-api
  template:
    metadata:
      labels:
        app: shop-api
    spec:
      containers:
      - name: api
        image: shop-api:1.0
        ports:
        - containerPort: 8080
        env:
        - name: DB_HOST
          value: db.infra.svc.cluster.local
        - name: STARTUP_DELAY        # 示範程式用來模擬啟動時的初始化
          value: "8"
        resources:
          requests:
            cpu: 100m
            memory: 128Mi
          limits:
            cpu: 500m
            memory: 256Mi
        livenessProbe:
          httpGet:
            path: /healthz
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 10
        volumeMounts:
        - name: receipts
          mountPath: /data/receipts
      volumes:
      - name: receipts
        persistentVolumeClaim:
          claimName: receipts
```

實驗用的叢集是 kind 建的三節點叢集：一個控制平面節點與 `ailab-worker`、`ailab-worker2` 兩個工作節點。叢集外的 PostgreSQL 用 `infra` namespace 裡的一個 PostgreSQL Deployment 代替，資料庫停機用 `kubectl scale --replicas=0` 模擬。訂單 API 是一支用 Python 寫的示範程式，一次只處理一個請求，跟只開一個同步 worker 的 gunicorn、或只有一個事件迴圈的 Node.js 一樣：一段 CPU 計算進行時，後到的請求排隊等它結束。程式啟動後先花 `STARTUP_DELAY` 秒初始化才開始監聽；`/healthz` 對資料庫的 5432 埠建一條 TCP 連線，連不上時回 503；`/orders/export` 把指定筆數的訂單讀進記憶體再輸出；`/report` 做一段固定份量的 CPU 計算。測試請求都從 `infra` namespace 裡一個叫 `client` 的 Pod 送出。

在開發叢集上 apply 之後，兩個 Pod 都進入 `Running`，首頁、上傳收據、列出收據、匯出 1 萬筆訂單與一次報表計算的請求都成功：

```console
$ kubectl -n shop get pods,pvc -o wide        # 節錄 Pod 的部分，最後兩欄省略
NAME                            READY   STATUS    RESTARTS     AGE   IP           NODE
pod/shop-api-69969bf99b-skcjf   1/1     Running   1 (6s ago)   70s   10.244.2.3   ailab-worker2
pod/shop-api-69969bf99b-v78gw   1/1     Running   1 (6s ago)   70s   10.244.2.4   ailab-worker2
$ kubectl -n infra exec client -- sh -c '
B=http://shop-api.shop.svc.cluster.local
wget -qO- $B/; wget -qO- --post-data= $B/receipts/r-001.txt; wget -qO- $B/receipts; wget -qO- "$B/orders/export?rows=10000"; wget -qO- "$B/report?n=200000"'
hello from shop-api-69969bf99b-skcjf
saved r-001.txt on shop-api-69969bf99b-v78gw
r-001.txt
exported 10000 rows on shop-api-69969bf99b-skcjf
report 0.097s on shop-api-69969bf99b-skcjf
```

`kubectl get pods,pvc -o wide` 的輸出裡已經有兩處後面幾節要談的現象：`NODE` 欄的兩個副本都在 `ailab-worker2`，`RESTARTS` 欄的兩個副本都被重啟過一次。兩處都不影響這次的任何一個測試請求。

## 資源限制：記憶體上限的值從哪裡來，以及 CPU 上限拉長的回應時間

Kubernetes 透過 Linux 的 cgroup（控制群組）執行容器的資源上限：容器用的記憶體超過 `limits.memory` 時，核心的 OOM（out of memory）killer 可能終止容器裡的程序；容器用到 `limits.cpu` 時，核心以節流限制它能用的 CPU 時間（Kubernetes 文件〈Resource Management for Pods and Containers〉）。開發叢集上的用量碰不到這兩種上限：開發資料量小，單一請求要的記憶體遠低於上限；測試一次送一個請求，CPU 也用不滿。

### 記憶體上限：正式資料量下的單一請求

manifest 裡的 `256Mi` 取自範例常見的值，沒有經過量測。匯出 30 萬筆訂單時請求成功；匯出 120 萬筆時，用戶端在收到回應之前連線就被關閉，容器被終止後重啟：

```console
$ kubectl -n infra exec client -- wget -qO- "http://shop-api.shop.svc.cluster.local/orders/export?rows=300000"
exported 300000 rows on shop-api-69969bf99b-skcjf
$ kubectl -n infra exec client -- python -c '
import urllib.request
try:
    print(urllib.request.urlopen("http://shop-api.shop.svc.cluster.local/orders/export?rows=1200000", timeout=60).read().decode())
except Exception as e:
    print(type(e).__name__, e)'
RemoteDisconnected Remote end closed connection without response
$ kubectl -n shop describe pod shop-api-69969bf99b-skcjf    # 節錄 Containers 段
    State:          Running
      Started:      Tue, 08 Dec 2026 08:53:47 +0000
    Last State:     Terminated
      Reason:       OOMKilled
      Exit Code:    137
      Started:      Tue, 08 Dec 2026 08:53:00 +0000
      Finished:     Tue, 08 Dec 2026 08:53:47 +0000
    Ready:          True
    Restart Count:  2
```

`Last State` 是容器上一次結束時的狀態：`OOMKilled` 與退出碼 137 代表程序被核心以 SIGKILL 終止（137 是 128 加上 SIGKILL 的編號 9，見 [OOM Killer and Exit Code 137（OOM killer 與退出碼 137）](/linux/dotfile/knowledge-cards/oom-exit-code-137/) 卡）。`Restart Count` 是這個容器被重啟的總次數，包括其他原因的重啟。排查時要懂的是這個服務最大的一筆請求在正式資料量下要多少記憶體。把上限暫時調到 `1Gi`、重新部署之後匯出 120 萬筆，再讀容器的 `memory.peak`，得到的是容器啟動以來用過的最高記憶體：

```console
$ kubectl -n shop exec shop-api-8ddc7846c-rz5wg -- cat /sys/fs/cgroup/memory.peak
355733504
```

`shop-api-8ddc7846c-rz5wg` 是重新部署之後的 Pod 名稱，在自己的叢集上換成 `kubectl get pods` 列出的名稱。355733504 bytes 是 339 MiB，比原本的 `256Mi` 多出三成；這個值是 cgroup v2 的檔案，cgroup v1 的節點上沒有 `memory.peak`。調高上限只讓 120 萬筆這一次通過；訂單繼續增加時，匯出要的記憶體跟著筆數長，改成分批讀取、邊讀邊輸出之後，記憶體用量才跟筆數脫鉤。上限的值怎麼從量到的 baseline 推出來，在〈容器化資源設計〉的〈Memory 限制：從 baseline 推，不從猜〉。

### CPU 上限：尖峰負載下排在請求後面的 probe

CPU 上限讓每個請求的處理時間變長，容器本身不會因此被終止。同一段 100 萬次 SHA-256 的計算，在沒有 CPU 上限的 `client` Pod 裡花 0.286 秒，在 `limits.cpu: 500m` 的容器裡花 0.495 秒。容器的 `/sys/fs/cgroup/cpu.max` 是 `50000 100000`，代表每 100 毫秒的週期裡最多用 50 毫秒的 CPU 時間；`cpu.stat` 的 `nr_throttled` 記錄有幾個週期在用完這份配額之後被暫停，跑完兩段計算之後是 `nr_periods` 23 個週期裡的 16 個。

處理時間變長之後，受影響的是 liveness probe。probe 的三個欄位沒寫時用預設值：`timeoutSeconds` 1 秒、`periodSeconds` 10 秒、`failureThreshold` 3 次（Kubernetes 文件〈Liveness, Readiness, and Startup Probes〉）。kubelet 每 10 秒對 `/healthz` 送一次 probe，1 秒內沒收到回應就算失敗，連續 3 次失敗時終止並重啟容器。示範程式一次處理一個請求，probe 要排在處理中與排隊中的請求後面；服務能同時處理的請求數越多，probe 排隊的時間越短，所以示範程式是排隊時間最長的情形。

用 6 個並行的用戶端連續送 `/report`（每次 100 萬次計算）90 秒，兩種設定的結果：

| 設定                               | 成功的請求 | 失敗的請求 | 回應時間 p50／p95 | liveness 逾時的次數 | 容器重啟        |
| ---------------------------------- | ---------- | ---------- | ----------------- | ------------------- | --------------- |
| `limits.cpu: 500m`                 | 286        | 27         | 1.86 秒／3.40 秒  | 10                  | 兩個副本各 1 次 |
| 拿掉 `limits.cpu`，`requests` 不變 | 597        | 0          | 0.85 秒／1.65 秒  | 5                   | 0               |

逾時的那幾次，`kubectl get events` 印出的訊息是 `Liveness probe failed: Get "http://10.244.2.3:8080/healthz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`。沒有 CPU 上限時也有 5 次逾時：p95 是 1.65 秒，排隊的 probe 偶爾也超過 1 秒，但沒有連續 3 次，kubelet 沒有重啟容器。加上 CPU 上限之後，每個請求的處理時間拉長，probe 連續逾時，容器在負載最高的時候被重啟；重啟之後 8 秒的初始化期間，這個副本照樣收到請求而還沒開始監聽，用戶端收到 25 次 `Connection refused`（沒有 readiness probe 的影響在〈沒有 readiness probe：滾動更新回報成功之後的空檔〉）。Kubernetes 文件在 liveness probe 的說明裡列了同一串後果：liveness 設錯時，容器在高負載下被重啟、用戶端的請求失敗、其餘的 Pod 負擔增加（〈Liveness, Readiness, and Startup Probes〉）。

排查時要懂的是兩個量的關係：尖峰時一個 probe 從送出到收到回應要多久，以及 liveness 給它的逾時。probe 的回應時間跟 CPU 上限、服務同時處理的請求數與請求的份量都有關，要在負載下量；逾時寫在 manifest 的 `timeoutSeconds`。要不要設 CPU 上限、設多少，在〈容器化資源設計〉的〈CPU 限制：hard limit 還是相對權重〉。`requests` 是另一組值：排程器依它把 Pod 放到有空間的節點，節點記憶體吃緊時，kubelet 先驅逐用量超過 `requests` 的 Pod（〈Node-pressure Eviction〉），沒寫 `requests` 的容器用了任何記憶體就落在這一群。

找出叢集裡每個容器的上限與 probe：

```bash
kubectl get deployments,statefulsets,daemonsets -A -o json | jq -r '
  .items[] | select(.metadata.namespace | test("^kube-") | not) | . as $w
  | .spec.template.spec.containers[]
  | [$w.metadata.namespace, "\($w.kind)/\($w.metadata.name)", .name,
     (.resources.limits.memory // "-"), (.resources.limits.cpu // "-"),
     (.livenessProbe.httpGet.path // "-"), (.livenessProbe.timeoutSeconds // "-"),
     (.readinessProbe.httpGet.path // "-")]
  | @tsv'
```

```text
infra	Deployment/db	postgres	-	-	-	-	-
local-path-storage	Deployment/local-path-provisioner	local-path-provisioner	-	-	-	-	-
shop	Deployment/shop-api	api	256Mi	500m	/healthz	1	-
```

每一列是一個容器，`kube-` 開頭的 namespace 排除在外。第四、五欄是記憶體與 CPU 上限，`-` 代表沒寫；第六、七欄是 liveness 的 HTTP 路徑與逾時秒數，第八欄是 readiness 的 HTTP 路徑。probe 是 exec 或 tcpSocket 型時，路徑那一欄印 `-` 而逾時那一欄有值；兩欄都是 `-` 代表沒有 liveness probe。這條查詢只列出設定，判斷還要補上兩件只有應用程式知道的事：這個路徑在程式裡檢查了什麼，以及最大的請求要多少記憶體、尖峰時 probe 排隊多久。

找出上一次因為記憶體上限被終止的容器：

```bash
kubectl get pods -A -o json | jq -r '
  .items[] | . as $p | .status.containerStatuses[]?
  | select(.lastState.terminated.reason == "OOMKilled")
  | [$p.metadata.namespace, $p.metadata.name, .name, .restartCount, .lastState.terminated.finishedAt]
  | @tsv'
```

```text
shop	shop-api-69969bf99b-sjns7	api	1	2026-12-08T09:22:10Z
```

第四欄是重啟次數，第五欄是被終止的時間。`lastState` 只保留容器最近一次結束的原因，同一個容器之後又因為 liveness 或別的原因重啟過，這一列就不再出現，所以這條查詢列出的是下限。

## probe：liveness 檢查的對象，以及 readiness 決定新 Pod 收到流量的時機

liveness 與 readiness 的結果觸發不同的動作。liveness 連續失敗 `failureThreshold` 次時，kubelet 終止容器，照 Pod 的重啟政策重新啟動它；readiness 失敗時，EndpointSlice controller 把這個 Pod 的 IP 從所屬 Service 的 EndpointSlice 移除，Pod 不再收到經由 Service 送來的流量。容器沒有寫某一種 probe 時，kubelet 把那一種的結果一律當成成功（〈Liveness, Readiness, and Startup Probes〉）。所以重啟能修好的故障（程序停止回應、死結）適合用 liveness 偵測，這個 Pod 暫時接不了請求的情形（還在初始化）適合用 readiness 偵測。

### liveness 檢查資料庫：資料庫停機時所有副本一起重啟

manifest 的 liveness probe 送往 `/healthz`，而 `/healthz` 檢查資料庫連線，所以 kubelet 判斷容器要不要重啟的依據變成資料庫通不通。兩個副本連的是同一個資料庫，資料庫停機時它們的 probe 在同一段時間失敗；重啟應用程式修不好資料庫，資料庫恢復之前，每次重啟後的容器都會再失敗。

開發叢集上第一次部署時就出現過一次：資料庫的 image 下載花了 1 分 9 秒，這段期間 `/healthz` 回 503，兩個副本各被重啟一次，也就是部署之後 `kubectl get pods,pvc -o wide` 輸出裡 `RESTARTS` 欄的 1。下面把資料庫在 09:00:05 縮到 0 個副本、09:02:36 恢復，`client` 每 0.5 秒對不需要資料庫的 `/` 送一次請求，每 10 秒統計一次成功與失敗的次數（時間是 UTC，節錄資料庫停機期間與恢復之後）：

```text
09:00:46 + 60s ok=20 fail= 0
09:00:56 + 70s ok=16 fail= 4
09:01:06 + 80s ok= 8 fail=12
09:01:16 + 90s ok=19 fail= 0
09:01:26 +100s ok=20 fail= 0
09:01:36 +110s ok=20 fail= 0
09:01:46 +120s ok=20 fail= 0
09:01:56 +130s ok=16 fail= 3
09:02:06 +140s ok= 7 fail=13
09:02:16 +150s ok=20 fail= 0
09:02:26 +160s ok=20 fail= 0
09:02:36 +170s ok=20 fail= 0
09:02:46 +180s ok=19 fail= 0
09:02:56 +190s ok=17 fail= 3
09:03:06 +200s ok= 7 fail=13
09:03:16 +210s ok=20 fail= 0
```

這段時間裡 kubelet 在 09:01:03、09:02:03 與 09:03:04 三次重啟兩個副本，兩個副本的重啟時間相差不到 1 秒；每次重啟之後的 8 秒初始化期間，兩個副本都還沒開始監聽，`/` 的請求連續失敗。重啟的間隔是 60 秒：新的容器啟動後 30 秒內累積到 3 次失敗（第一次在初始化還沒完成時），kubelet 開始終止它，再等 30 秒。多等的 30 秒來自示範程式以 PID 1 執行而沒有處理 SIGTERM，kubelet 等滿寬限期（`terminationGracePeriodSeconds` 預設 30 秒）才送 SIGKILL，SIGTERM、preStop 與寬限期的時序在 [Kubernetes Graceful Shutdown：termination 序列跟你以為的不一樣](/backend/05-deployment-platform/vendors/kubernetes/graceful-shutdown/)。資料庫在 09:02:36 恢復之後，09:03:04 仍有一次重啟：第三次判定失敗的 probe 在 09:02:33，比資料庫恢復早 3 秒，終止的流程已經開始。

### 沒有 readiness probe：滾動更新回報成功之後的空檔

Deployment 的滾動更新先建新的 Pod，等它變成可用（available）之後才移除舊的 Pod。兩個副本、`maxSurge` 與 `maxUnavailable` 用預設的 25% 時，`maxSurge` 無條件進位成 1、`maxUnavailable` 無條件捨去成 0，所以 Deployment 一次多建一個新 Pod，而且可用的副本不少於兩個；`minReadySeconds` 預設 0，新 Pod 一變成 ready 就算可用（Kubernetes 文件〈Deployments〉）。沒有 readiness probe 的容器，kubelet 在它一啟動就判成 ready，所以新 Pod 還在初始化，Deployment 就移除了舊的 Pod。

09:07:55 執行 `kubectl rollout restart` 之後，`kubectl rollout status` 在 09:07:56 就印出 `deployment "shop-api" successfully rolled out`；同一個 10 秒內，`client` 對 `/` 的請求成功 4 次、失敗 16 次，其餘時段沒有失敗。兩個舊 Pod 在 1 秒內都被新 Pod 取代，接下來的 8 秒兩個新 Pod 都還沒開始監聽。

修正版的 manifest 讓兩種 probe 只檢查程序本身：readiness 與 liveness 都送往 `/livez`，這個路徑只要程序在監聽就回 200；檢查資料庫的 `/healthz` 留給監控系統定期呼叫，資料庫連不上時由監控發告警。沒寫 readiness probe 時 kubelet 一律判成成功，適合程序一啟動就能接請求的服務；這是從機制推出的情境，〈Liveness, Readiness, and Startup Probes〉沒有說明這個預設值服務的情境。liveness 的逾時同時從預設的 1 秒放寬到 5 秒；文件同樣沒有說明 1 秒服務的情境，從機制推論，短的逾時讓 kubelet 較快判定程序沒有回應，代價是負載高時的正常延遲也被算成失敗：

```yaml
        readinessProbe:
          httpGet:
            path: /livez
            port: 8080
          periodSeconds: 2
        livenessProbe:
          httpGet:
            path: /livez
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 10
          timeoutSeconds: 5
```

同樣的 `kubectl rollout restart` 在修正版上從 09:10:32 跑到 09:10:52，花了 20 秒，`client` 的請求沒有失敗。資料庫在 09:12:29 縮到 0、09:15:00 恢復，150 秒裡 `/` 的請求全部成功，兩個副本都沒有被重啟；停機期間 `/healthz` 回 `503 db unreachable`，監控系統定期呼叫 `/healthz` 時從這個回應得知資料庫連不上，需求裡的「資料庫連不上時要看得出來」由它滿足。readiness 也不檢查資料庫：資料庫停機時兩個副本的 readiness 會一起失敗，Service 後面沒有任何 Pod，`/` 一樣全部失敗。初始化的時間在正式環境變長、超過 liveness 容許的範圍時，kubelet 在初始化完成之前就重啟容器，這種情形用 Startup Probe 把啟動期與運行期的判斷分開。

這一節的兩種寫法，在〈資源限制：記憶體上限的值從哪裡來，以及 CPU 上限拉長的回應時間〉那條列出上限與 probe 的查詢裡就看得到：`shop-api` 那一列的 liveness 路徑是 `/healthz`、readiness 是 `-`。liveness 的路徑在程式裡檢查了什麼，要讀程式才知道。

## 權限：Pod 用哪個 ServiceAccount 呼叫 API server，以及綁給它的角色

Pod 裡的程式呼叫 API server 時用的身分是 ServiceAccount。Pod 沒有指定時，Kubernetes 指派所在 namespace 的 `default` 給它，並且預設把這個帳號的 token 掛進容器的 `/var/run/secrets/kubernetes.io/serviceaccount/`（Kubernetes 文件〈Service Accounts〉）。帳號能對哪些資源做哪些動作，由綁給它的 Role 或 ClusterRole 決定，組成在 Kubernetes RBAC（角色型存取控制）卡。綁給 `default` 的權限，namespace 裡每一個沒有指定 `serviceAccountName` 的 Pod 都拿得到；`cluster-admin` 能對任何資源做任何動作，用 ClusterRoleBinding 綁定時涵蓋叢集裡的所有 namespace（Kubernetes 文件〈Using RBAC Authorization〉）。

需求裡的「功能開關改了不必重啟」在程式裡可以寫成定期向 API server 讀 `shop-flags` 這個 ConfigMap。示範程式沒有實作這一段，下面在 `shop-api` 的 Pod 裡用一支 Python 腳本，帶著自動掛上的 token 對 API server 送 GET，看這個身分讀得到什麼。剛部署完時兩個請求都被拒絕：

```text
/api/v1/namespaces/shop/configmaps/shop-flags -> 403 configmaps "shop-flags" is forbidden: User "system:serviceaccount:shop:default" cannot get resource "configmaps" in API group "" in the namespace "shop"
/api/v1/namespaces/billing/secrets/payment-gateway-key -> 403 secrets "payment-gateway-key" is forbidden: User "system:serviceaccount:shop:default" cannot get resource "secrets" in API group "" in the namespace "billing"
```

錯誤訊息裡的 `system:serviceaccount:shop:default` 就是 `shop` namespace 的 `default` 帳號。把這段訊息交給 AI 修時，可能拿到的一種修法是把 `cluster-admin` 綁給這個帳號：綁上之後，這個錯誤與之後所有權限不足的錯誤都不再出現，開發叢集上的測試全部通過：

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: shop-api-admin
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: cluster-admin
subjects:
- kind: ServiceAccount
  name: default
  namespace: shop
```

套上之後，同一支腳本讀得到 ConfigMap，也讀得到另一個 namespace `billing` 裡的金流金鑰（`api-key` 的值是 base64 編碼的示範字串），以及整個叢集的 Secret 清單：

```text
/api/v1/namespaces/shop/configmaps/shop-flags -> ConfigMap {"refund-enabled": "true"}
/api/v1/namespaces/billing/secrets/payment-gateway-key -> Secret {"api-key": "c2tfbGl2ZV9sYWJfZHVtbXlfMDAwMQ=="}
/api/v1/secrets -> 2 secrets: billing/payment-gateway-key, kube-system/bootstrap-token-abcdef
```

```console
$ kubectl auth can-i --list --as=system:serviceaccount:shop:default -n shop | head -3
Resources                                       Non-Resource URLs                      Resource Names   Verbs
*.*                                             []                                     []               [*]
                                                [*]                                    []               [*]
```

`*.*` 加上 `[*]` 代表所有 API group 的所有資源、所有動作。在 `shop` namespace 另外起一個沒有指定 ServiceAccount 的 Pod（`nightly-report`），它用的也是 `default`，同樣讀得到 `billing` 的金鑰。出錯的條件是容器裡的程式被別人控制：token 是容器裡的一個檔案，攻擊者利用能讀容器檔案的漏洞（任意檔案讀取、遠端執行程式碼）就拿得到它，拿到之後就能以 `cluster-admin` 的身分操作整個叢集。開發叢集上沒有人攻擊，這個綁定看起來只是讓程式能讀 ConfigMap。

修法依程式要不要呼叫 API server 分兩種。程式要呼叫時，寫 manifest 的人替它建一個自己的 ServiceAccount，綁上只開它要的動作與資源的 Role：

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: read-shop-flags
  namespace: shop
rules:
- apiGroups: [""]
  resources: ["configmaps"]
  resourceNames: ["shop-flags"]
  verbs: ["get"]
```

用 RoleBinding 把這個 Role 綁給 `shop` namespace 的 `shop-api` 帳號之後，`kubectl auth can-i ... --as=system:serviceaccount:shop:shop-api` 的結果是：讀 `shop-flags` 是 `yes`，讀其他 ConfigMap、列出 ConfigMap 與讀 `billing` 的 Secret 都是 `no`。`resourceNames` 只限制得了針對單一物件的動作：`create` 不能用它限制，`list` 與 `watch` 用它限制時，用戶端的請求要帶 `metadata.name` 的 field selector（〈Using RBAC Authorization〉），所以這個 Role 只開 `get`。

程式不必呼叫 API server 時，寫 manifest 的人可以把 ConfigMap 掛成檔案，讓 Pod 不掛 token。ConfigMap 更新之後，掛成 volume 的檔案最晚在 kubelet 的同步週期加上快取的傳播延遲之後跟著更新，程式重讀檔案就拿到新的值；用 `subPath` 掛載的檔案不會更新（Kubernetes 文件〈ConfigMaps〉）。`automountServiceAccountToken` 沒寫時，Kubernetes 預設把 token 掛進 Pod，要呼叫 API server 的程式不必另外設定就有身分可用，〈Service Accounts〉列的第一個使用情境就是 Pod 要跟 API server 溝通。ServiceAccount 設了 `automountServiceAccountToken: false` 之後，用它的 Pod 不再掛 token；Pod 的 spec 也寫了這個欄位時，以 Pod 的為準（Kubernetes 文件〈Configure Service Accounts for Pods〉）：

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: shop-api
  namespace: shop
automountServiceAccountToken: false
---
# Deployment 的 Pod template 裡
    spec:
      serviceAccountName: shop-api
      containers:
      - name: api
        volumeMounts:
        - name: flags
          mountPath: /etc/shop-flags
          readOnly: true
      volumes:
      - name: flags
        configMap:
          name: shop-flags
```

改用這個寫法的 Pod 裡，`ls /var/run/secrets/kubernetes.io/serviceaccount` 印出 `No such file or directory`，`/etc/shop-flags/refund-enabled` 的內容是 `true`。

找出綁給 `default` 帳號的權限、綁了 `cluster-admin` 的 ServiceAccount，以及掛著 token 的 Pod：

```bash
kubectl get clusterrolebindings,rolebindings -A -o json | jq -r '
  .items[] | . as $b | .subjects[]?
  | select(.kind == "ServiceAccount")
  | select(.name == "default" or $b.roleRef.name == "cluster-admin")
  | [$b.kind, ($b.metadata.namespace // "(cluster)"), $b.metadata.name, $b.roleRef.name, "\(.namespace)/\(.name)"]
  | @tsv'
kubectl get pods -A -o json | jq -r '
  .items[]
  | select(.metadata.namespace | test("^kube-") | not)
  | select(any(.spec.volumes[]?; .projected.sources[]?.serviceAccountToken))
  | [.metadata.namespace, .metadata.name, (.spec.serviceAccountName // "default")]
  | @tsv'
```

```text
ClusterRoleBinding	(cluster)	shop-api-admin	cluster-admin	shop/default
infra	client	default
infra	db-58bdff494b-v56xr	default
local-path-storage	local-path-provisioner-75f7fc7dc5-zqc5k	local-path-provisioner-service-account
shop	shop-api-69969bf99b-6xzmj	default
shop	shop-api-69969bf99b-955zb	default
```

第一段每一列是一個 binding：種類、所在的 namespace（ClusterRoleBinding 印 `(cluster)`）、名稱、綁的角色與被綁的帳號。第二段每一列是一個掛著 token 的 Pod 與它用的帳號，列出的是掛了 `serviceAccountToken` 型 projected volume 的 Pod，所以 ServiceAccount 或 Pod 設了 `automountServiceAccountToken: false` 的 Pod 不在清單上。讀清單的人逐一判斷每個 Pod 裡的程式是否呼叫 API server：`local-path-provisioner` 要替 PVC 建立 PV，需要 token；`db` 是 PostgreSQL，不呼叫 API server，這個 token 是可以拿掉的。

## 儲存：ReadWriteOnce 的 PVC 被排到的節點，以及 PV 的回收政策

PVC 是 Pod 對儲存空間的請求，StorageClass 依 PVC 動態建立 PV。kind 預設的 StorageClass `standard` 用 local-path provisioner 建 PV：每個 PV 是某一個節點上的一個目錄，PV 帶著節點親和性（node affinity），用這個 PV 的 Pod 只會被排到那個節點。`volumeBindingMode: WaitForFirstConsumer` 把 PV 的建立延到第一個用它的 Pod 被排程之後，依那個 Pod 的排程條件決定建在哪裡。ReadWriteOnce 代表同一時間只有一個節點能以讀寫模式掛載這個卷，同一個節點上的幾個 Pod 可以一起讀寫（Kubernetes 文件〈Persistent Volumes〉〈Storage Classes〉）。

### 兩個副本共用 ReadWriteOnce 的 PVC：副本都在同一個節點

第一個副本被排到 `ailab-worker2` 之後，PV 在那個節點上建立，第二個副本也只能排到 `ailab-worker2`。兩個副本在同一個節點上，ReadWriteOnce 允許它們一起掛載，上傳與讀取收據都正常：

```console
$ kubectl get pv -o 'custom-columns=NAME:.metadata.name,CLAIM:.spec.claimRef.name,RECLAIM:.spec.persistentVolumeReclaimPolicy,NODE:.spec.nodeAffinity.required.nodeSelectorTerms[0].matchExpressions[0].values[0]'
NAME                                       CLAIM      RECLAIM   NODE
pvc-420b305b-921f-4900-bcc9-e4d617e6f9bc   receipts   Delete    ailab-worker2
```

`NODE` 欄取的是 PV 節點親和性第一個條件的第一個值，local-path 建的 PV 只有這一個值；節點親和性有多個條件或多個值時，完整的內容看 `kubectl get pv <PV 名稱> -o yaml` 的 `nodeAffinity`。

出錯的條件是那個節點要維護。09:38:51 對 `ailab-worker2` 執行 `kubectl drain`，兩個副本被驅逐，Deployment 建的兩個新 Pod 都停在 `Pending`：

```console
$ kubectl drain ailab-worker2 --ignore-daemonsets --delete-emptydir-data
node/ailab-worker2 cordoned
evicting pod shop/shop-api-69969bf99b-955zb
evicting pod shop/shop-api-69969bf99b-6xzmj
pod/shop-api-69969bf99b-955zb evicted
pod/shop-api-69969bf99b-6xzmj evicted
node/ailab-worker2 drained
$ kubectl -n shop get pods --no-headers
shop-api-69969bf99b-gqswc   0/1   Pending   0     47s
shop-api-69969bf99b-hnsnt   0/1   Pending   0     47s
$ kubectl -n shop get events --field-selector reason=FailedScheduling --sort-by=.lastTimestamp -o custom-columns=LAST:.lastTimestamp,POD:.involvedObject.name,MESSAGE:.message    # 節錄 drain 之後的第一則
2026-12-08T09:38:51Z   shop-api-69969bf99b-hnsnt   0/3 nodes are available: 1 node(s) didn't match PersistentVolume's node affinity, 1 node(s) had untolerated taint(s), 1 node(s) were unschedulable. preemption: 0/3 nodes are available: 3 Preemption is not helpful for scheduling.
```

`--ignore-daemonsets` 讓 drain 略過 DaemonSet 管理的 Pod（kind 每個節點上的 `kindnet` 與 `kube-proxy`），沒有這個選項時，節點上有這類 Pod 就不會進行；`--delete-emptydir-data` 讓 drain 在節點上有使用 emptyDir 的 Pod 時照樣進行，emptyDir 的資料跟著刪除（`kubectl drain --help`）。排程器在訊息裡逐一寫出三個節點不能用的原因：`ailab-worker` 不在 PV 的節點親和性裡，控制平面節點有新 Pod 不容忍的 taint，`ailab-worker2` 正在 drain、標成不可排程。`client` 對 `/` 的請求在 drain 之後還成功了 30 秒，從 09:39:21 起全部失敗，直到 09:40:28 執行 `kubectl uncordon ailab-worker2`；兩個新 Pod 在下一秒就被判成 ready，`/` 的請求要到 8 秒的初始化結束之後才恢復成功，因為這份 manifest 沒有 readiness probe。多成功的 30 秒來自舊 Pod：示範程式沒有處理 SIGTERM，舊 Pod 在寬限期內繼續回應；Service 的所有端點都在終止中時，Service proxy 可以把流量送到還在回應的終止中端點（Kubernetes 文件〈EndpointSlices〉）。

單節點的開發叢集上，所有 Pod 本來就在同一個節點，看不出這一點；多節點叢集上，兩個副本看起來是兩份冗餘，而它們跟著 PV 綁在同一個節點上，那個節點維護時兩份一起停止回應。雲端的區塊儲存（block storage）把卷掛到節點上，ReadWriteOnce 的卷同一時間只能掛在一個節點；第二個副本被排到另一個節點時，它掛不上這個卷而起不來。這一種本篇的 kind 叢集量不到，是照〈Persistent Volumes〉的存取模式定義推出的結果。

收據的存放有兩種改法：收據改存物件儲存（Object Storage），API 的 Pod 不保存任何資料，兩個副本可以分散在不同節點，副本數也不受卷的限制；或者只跑一個副本，PVC 改用 `ReadWriteOncePod`（同一時間整個叢集只有一個 Pod 能讀寫），Deployment 從預設的 `RollingUpdate`（新舊 Pod 在更新期間並存，可用的副本維持在設定的數量以上）改用 `strategy: Recreate`，舊 Pod 全部終止之後才建新的（〈Deployments〉），代價是每次部署期間服務停止回應。

### PV 的回收政策：刪掉 PVC 時資料是否保留

動態建立的 PV 繼承 StorageClass 的回收政策（reclaim policy），StorageClass 沒寫時預設是 `Delete`。`Delete` 在 PVC 被刪除時把 PV 物件與底層的儲存一起刪除；`Retain` 在 PVC 被刪除時保留 PV，PV 進入 `Released` 狀態，上面的資料留著，在管理者手動處理之前不能被另一個 PVC 使用（〈Persistent Volumes〉〈Storage Classes〉）。刪掉整個 namespace 再重新 apply 是重建環境的一種做法，這個動作也刪掉 namespace 裡的 PVC。

刪除之前，`ailab-worker2` 上 PV 的目錄裡有三張收據；`kubectl delete namespace shop` 之後，PV 與目錄一起消失，重新 apply 得到的是一個新的空 PV：

```console
$ docker exec ailab-worker2 sh -c 'ls /var/local-path-provisioner/*/'
r-001.txt
r-002.txt
r-003.txt
$ kubectl delete namespace shop
namespace "shop" deleted
$ kubectl get pv
No resources found
$ docker exec ailab-worker2 ls /var/local-path-provisioner/
$ # 重新建立 namespace、apply 同一份 manifest 之後
$ kubectl -n infra exec client -- wget -qO- http://shop-api.shop.svc.cluster.local/receipts
(none)
```

`docker exec ailab-worker2` 進的是 kind 用容器模擬的節點，`/var/local-path-provisioner/` 是 local-path provisioner 放 PV 目錄的位置；雲端的 PV 在雲端的主控台或 CLI 裡查。同一個實驗先用 `kubectl patch pv <PV 名稱> -p '{"spec":{"persistentVolumeReclaimPolicy":"Retain"}}'` 把 PV 改成 `Retain` 再刪 namespace，PV 留在 `Released` 狀態，節點上的收據檔也還在。預設的 `Delete` 讓 PVC 刪除之後不留下要手動清理的卷，適合放能重新產生的資料；這是從機制推出的情境，〈Persistent Volumes〉與〈Storage Classes〉沒有說明這個預設值服務的情境。要讓之後建立的 PV 都保留資料，存資料的 PVC 改用 `reclaimPolicy: Retain` 的 StorageClass：

```yaml
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: standard-retain
provisioner: rancher.io/local-path    # 換成叢集實際使用的 provisioner
reclaimPolicy: Retain
volumeBindingMode: WaitForFirstConsumer
```

找出多個副本共用 ReadWriteOnce PVC 的 Deployment，以及回收政策是 `Delete` 的 PV：

```bash
kubectl get deployments,persistentvolumeclaims -A -o json | jq -r '
  (.items | map(select(.kind == "PersistentVolumeClaim"))
          | map({key: "\(.metadata.namespace)/\(.metadata.name)", value: .spec.accessModes})
          | from_entries) as $modes
  | .items[] | select(.kind == "Deployment" and .spec.replicas > 1) | . as $d
  | .spec.template.spec.volumes[]? | select(.persistentVolumeClaim)
  | "\($d.metadata.namespace)/\(.persistentVolumeClaim.claimName)" as $c
  | select(($modes[$c] // []) | index("ReadWriteOnce"))
  | [$d.metadata.namespace, $d.metadata.name, $d.spec.replicas, $c]
  | @tsv'
kubectl get pv -o json | jq -r '
  .items[] | select(.spec.persistentVolumeReclaimPolicy == "Delete")
  | [.metadata.name, "\(.spec.claimRef.namespace)/\(.spec.claimRef.name)", .spec.storageClassName, .status.phase]
  | @tsv'
```

```text
shop	shop-api	2	shop/receipts
pvc-420b305b-921f-4900-bcc9-e4d617e6f9bc	shop/receipts	standard	Bound
```

第一段每一列是一個 Deployment：namespace、名稱、副本數與它掛載的 ReadWriteOnce PVC。第二段每一列是一個回收政策為 `Delete` 的 PV：名稱、綁定的 PVC、StorageClass 與狀態。第二段列出的 PV 要不要改，看上面放的資料：放快取或能重新產生的資料的 PV，刪除時一起清掉正好省下手動清理；存收據、上傳檔這類只有一份的資料的 PV，改成 `Retain` 或另外備份。

## 可以不讀懂就用的產出：練習叢集、一次性的 Job 與正式叢集上的服務

一份 AI 產出的 manifest 的理解時間值不值得在導入時付，看兩件事：它出錯時影響的範圍，以及錯誤的後果能不能復原（資料被刪、Secret 被讀走都不能）。理解債卡的判斷條件寫了同樣的區分，下面是它套在 Kubernetes 上的樣子：

- **本機練習叢集裡的 manifest**：叢集能整個刪掉重建，出錯的代價是重建一次。這份 manifest 要套到共用的叢集之前，跑一次本篇各節的查詢，因為從那時起，PV 裡的資料與叢集的權限都有別人在用。
- **在自己的 namespace 跑完就刪的一次性 Job 與除錯用的 Pod**：出錯時影響這一次的執行。要確認的是它沒有掛上權限過寬的 ServiceAccount、沒有掛載存正式資料的 PVC，這兩項出錯時影響的範圍超出這一次。
- **正式叢集上的服務、存資料的 PVC 與 RBAC 的綁定**：資源上限與 probe 的錯誤在尖峰與故障時讓服務停止回應，權限與回收政策的錯誤讓 Secret 外流、資料被刪。不讀懂的代價在這一類最高。

## 這些檢查降低與帶進的成本

讀懂這幾類寫法、跑 `kubectl` 查詢，是把用 AI 產出時延後的知識成本在導入時付掉；照綜論的成本面向逐一看，這些檢查在各面向的作用如下：

| 面向           | 這些檢查的作用                                                                                                                                                                                                                    |
| -------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 帶進：工程師要懂 cgroup 怎麼執行記憶體與 CPU 上限、liveness 與 readiness 各自觸發的動作與預設值、ServiceAccount 與 RBAC 的綁定、PV 的節點親和性與回收政策。學這些的時間在導入時付，換掉的是出事時在服務重啟或資料被刪的狀態下補學 |
| 重複與遺忘成本 | 降低：本篇的查詢存成一支腳本，每次部署之後對叢集跑一次，出現新的列時交給人讀，不靠審查的人每次記得要看哪幾處                                                                                                                      |
| 可見性成本     | 降低：上限、probe、綁定與回收政策原本要逐份讀 manifest 才知道；查詢讀的是叢集目前的狀態，用 `kubectl create` 或 `kubectl patch` 直接改過、沒寫進 manifest 的設定也列得出來                                                        |
| 等待成本       | 帶進：加上 readiness probe 之後，本篇的滾動更新從 1 秒變成 20 秒，部署的人要等新 Pod 逐一通過 readiness；換到的是更新期間沒有失敗的請求                                                                                           |
| 資源成本       | 帶進：改成 `Retain` 的 PV 在 PVC 刪除之後繼續佔著磁碟，要有人手動刪除；拿掉 CPU 上限的容器在負載高時用掉節點上空閒的 CPU，同一個節點的其他 Pod 分到的變少                                                                         |
| 財務成本       | 帶進：在依配置容量計費的雲端區塊儲存上，保留下來的卷在被刪除之前持續計費                                                                                                                                                          |
| 協作成本       | 降低：每個工作負載用自己的 ServiceAccount 之後，誰有哪些權限寫在各自的 binding 上；同一個 namespace 裡新加的服務，不會繼承前一個服務為了消掉錯誤而綁給 `default` 的權限                                                           |

## 延伸閱讀：在 apply 時擋下這些寫法、單機叢集量不到的行為與其他成本面向

本篇的查詢列出的是已經進到叢集的寫法。要在 apply 的當下擋下（例如拒絕把 `cluster-admin` 綁給 ServiceAccount 的 binding、拒絕沒有 readiness probe 的 Deployment），用的是准入控制（admission control）：內建的 Pod Security Admission（Pod 安全准入）依 Pod 的安全設定分級拒絕；本篇這幾類條件要用 Kyverno、OPA Gatekeeper 這類政策引擎寫成規則。本篇的實驗都在一台電腦上的 kind 叢集跑，節點實際故障、雲端儲存的掛載這類單機叢集量不到的行為，與單機上量得到的行為的對照，在 [單機練習用的 Kubernetes：kind、k3d 與 minikube 的節點模擬方式、預設元件、主機連線與單機上量得到和量不到的行為](/backend/05-deployment-platform/vendors/kubernetes/local-practice-clusters/) 的〈單機上量得到與量不到的行為〉。成本面向換成重複與遺忘、可見性或資源時，框架套在其他技術上的專篇列在綜論的〈延伸閱讀：框架套在個別技術上的專篇〉。
