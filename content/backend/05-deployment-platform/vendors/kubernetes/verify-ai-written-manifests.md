---
title: "Kubernetes 的 manifest 交給 AI 寫時要自己讀懂的部分：資源限制、probe、權限與儲存"
date: 2026-12-08
description: "AI 產出的 Kubernetes manifest 裡，在開發叢集上 apply 成功、Pod 進入 Running、測試也通過，要等正式資料量、尖峰負載、資料庫停機、滾動更新、應用程式被入侵、節點維護或刪掉 PVC 重建環境時才出錯的寫法：記憶體上限沒有經過量測、CPU 上限偏低而 liveness 用預設逾時、liveness 檢查資料庫、沒有 readiness probe、把 cluster-admin 綁給 namespace 的 default ServiceAccount、多個副本共用 ReadWriteOnce 的 PVC 與沿用 Delete 回收政策的 PV；各自在 kind 三節點叢集實跑的輸出、出事時排查要懂的概念、在既有叢集找出同類寫法的 kubectl 查詢，以及理解延後到出錯之後的代價依出錯的影響範圍與後果能否撤回分成哪幾種，和這些檢查降低與帶進的成本"
weight: 12
tags: ["backend", "deployment", "kubernetes", "cost", "ai-assisted-ops"]
---

這篇整理 Kubernetes 的 manifest 由 AI 產出之後，負責上線的工程師要自己讀懂、不能只看 `kubectl apply` 成功與 Pod 進入 `Running` 的寫法，依類別分成資源限制、probe、權限與儲存。資源限制：容器的記憶體上限（memory limit）在正式資料量下讓容器被終止，CPU 上限（CPU limit）在尖峰負載下拉長 probe 的回應時間。probe：liveness probe 檢查資料庫時，資料庫停機會讓所有副本一起被重啟；沒有 readiness probe 時，滾動更新期間新的 Pod 在開始監聽之前就收到請求。權限：Pod 沒有指定 ServiceAccount、而所在 namespace 的 `default` 帳號被綁上 `cluster-admin` 時，Pod 裡的程式讀得到整個叢集的 Secret。儲存：多個副本共用一個 ReadWriteOnce 的 PersistentVolumeClaim（PVC）、而 PersistentVolume（PV）綁在單一節點時，副本被排到同一個節點；PV 沿用 `Delete` 回收政策時，刪掉 PVC 也刪掉資料。每一類寫出它在什麼條件下出錯、出事時排查要懂的概念，以及在既有叢集上一次找出同類寫法的 `kubectl` 查詢；最後依出錯的影響範圍與後果能否撤回，寫理解延後到出錯之後的代價在本機練習叢集、一次性的 Job 與正式叢集上的服務各是什麼，以及這些檢查降低與帶進的成本。文中的輸出除了另外註明的，都在 macOS 上用 kind 0.33 建的三節點叢集（Kubernetes 1.37.0）實跑。

Deployment、Service、Pod 這幾個物件各負責什麼，在 [Kubernetes 的元件與請求路徑：控制平面、節點、Pod、Deployment、Service 與 Ingress](/backend/05-deployment-platform/vendors/kubernetes/components-and-request-path/)。各類寫法的設定取捨另有專篇，本篇寫到時連過去：記憶體與 CPU 上限怎麼從量測推出來在 [容器化資源設計](/devops/operations/05-capacity-planning/container-resource-design/)，startup、readiness、liveness 與服務排空（draining）各自在服務生命週期的哪一段起作用在 [5.6 Platform Lifecycle Contract](/backend/05-deployment-platform/platform-lifecycle-contract/)，readiness 該檢查到多深在 [5.2 Kubernetes 部署策略](/backend/05-deployment-platform/kubernetes-deployment/) 的〈Readiness probe 的深度選擇〉，Pod 終止時 SIGTERM、preStop 與寬限期的時序在 [Kubernetes Graceful Shutdown：termination 序列跟你以為的不一樣](/backend/05-deployment-platform/vendors/kubernetes/graceful-shutdown/)。另外幾類要讀懂的設定不在本篇：容器以 root 或特權模式執行時的限制在 Pod Security Admission（Pod 安全准入）卡，Secret 怎麼保管與輪替在 Secret Management 卡，容器映像（image）的建置、掃描與來源在 [Image build、scan、registry 與 promotion 流程](/devops/ci/docker-deploy/image-supply-chain-flow/)，Pod 之間能互連的範圍由 NetworkPolicy 決定，副本能不能分散到不同節點、維護時至少留幾個副本由 topologySpreadConstraints 與 PodDisruptionBudget 決定；本篇只寫資源限制、probe、權限與儲存。

## 在開發叢集上測試通過、要等特定條件成立才出錯的寫法：AI 產出裡要自己讀懂的範圍

知識成本是工程師從不會到會用一項技術之間花的時間，包括學會概念與名詞、寫出第一份能用的設定，以及看懂它出錯時印出的訊息；AI 縮短的是其中「知道要寫什麼」的那一段：工程師描述部署需求，AI 產出 Deployment、Service、PVC 與 RBAC 的 manifest 初稿。這一段與 AI 帶進的成本，寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈AI：降低「知道要寫什麼」的知識成本〉。需求描述沒寫出最大的一筆請求要多少記憶體、尖峰時同時有幾個請求、資料庫停機時服務該怎麼反應、程式要對 API server 做哪些動作、資料放在哪個節點時，這些設定由 AI 自己選一種能跑的寫法補上；補上的值是否符合這個服務的條件，要懂 Kubernetes 的人讀過才判斷得了，成本面向那一篇把「檢查 AI 補上的值」這件事稱為驗證成本。

manifest 裡的寫法分成兩種：錯誤會由 apply、Pod 的狀態或測試請求報出來的，以及不會報出來的。image 名稱打錯時 Pod 停在 `ImagePullBackOff`，Service 的 `targetPort` 跟容器監聽的埠不同時第一個測試請求就失敗，這類錯誤在 apply 之後馬上看得到，測試會替工程師抓到。下表的寫法在開發叢集上 apply 成功、Pod 進入 `Running`、測試也通過，要等某個條件成立才出錯；它們的徵兆只有讀懂的人看得出來：〈一段訂單服務的部署需求與照它寫成的 manifest〉裡部署之後的輸出，`RESTARTS` 欄露出 liveness 檢查資料庫，`NODE` 欄露出兩個副本共用 ReadWriteOnce 的 PVC。所以本篇把讀懂的範圍定在表裡這幾種寫法：

| 寫法                                                                                          | 出錯的條件                                                                                                                    | 出事時看到的現象                                           |
| --------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| 記憶體上限沒有經過量測                                                                        | 單一請求的記憶體隨資料筆數成長，正式資料量下超過上限                                                                          | 容器被 `OOMKilled` 後重啟，處理中的請求斷線                |
| CPU 上限偏低，liveness 用預設的 1 秒逾時                                                      | probe 跟請求排同一個佇列（單一 worker、執行緒用完），尖峰負載下 CPU 被節流（throttling），排隊時間超過逾時                    | 容器在負載最高時因 liveness 失敗被重啟                     |
| liveness 檢查資料庫連線                                                                       | 資料庫停機或還在啟動                                                                                                          | 所有副本同時被重啟，不需要資料庫的請求也失敗               |
| 沒有 readiness probe                                                                          | 滾動更新（rolling update）時有流量，容器啟動後要先初始化幾秒                                                                  | `kubectl rollout status` 回報成功之後，請求連續失敗數秒    |
| 沒有指定 ServiceAccount 的 Pod 用 namespace 的 `default`，而 `default` 被綁上 `cluster-admin` | 這個 namespace 裡任何一個沒有指定 ServiceAccount 的 Pod 被入侵，或有人在這個 namespace 建得了工作負載                         | 從 Pod 裡讀得到全叢集的 Secret                             |
| 多個副本共用一個 ReadWriteOnce 的 PVC                                                         | PV 綁在單一節點（local-path 這類）的多節點叢集；維護 PV 所在的節點                                                            | 副本都被排到同一個節點，`kubectl drain` 那個節點時服務全停 |
| 多個副本共用一個 ReadWriteOnce 的 PVC                                                         | 雲端區塊儲存；副本被排到不同的節點                                                                                            | 排到另一個節點的副本掛不上磁碟區而起不來                   |
| 動態建立的 PV 沿用 StorageClass 的 `reclaimPolicy: Delete`                                    | 刪掉 PVC：刪整個 namespace 重建環境、`kubectl delete -f` 同一份檔案、`helm uninstall`、GitOps 工具在 PVC 從 repo 移除後清掉它 | PV 與上面的資料一起刪除                                    |

下面各節逐列展開，各節用的是同一份訂單服務的 manifest。

這幾類寫法沒讀懂就上線，留下的是 Comprehension Debt（理解債）：出事時排查的人要在服務重啟、部署中斷的當下補學 cgroup（控制群組）、probe 與 PV 的概念，而 CPU 上限與 liveness 檢查資料庫這兩類的條件正好是負載尖峰與資料庫故障，也就是服務最需要回應的時候；權限與回收政策的錯誤則一發生就撤不回，事後讀懂只能讓下一次不再發生。延後的代價依錯誤的後果分成哪幾種、各種產出的理解可以延到什麼時候，寫在〈理解延後到出錯之後的代價：本機練習叢集、一次性的 Job 與正式叢集上的服務〉。要套到正式或共用叢集的 manifest，讀懂的時間在導入時（manifest 第一次套上這個叢集、服務還沒有正式流量的時候）付最划算，那時叢集上還沒有這個服務的正式資料，錯誤留下的後果還撤得回；下面各節都附了 `kubectl` 查詢，在既有的叢集上跑一次，列出同類寫法的候選，每條查詢涵蓋的物件種類與限制寫在它旁邊。這些查詢用 `-A` 讀所有 namespace，也讀 ClusterRoleBinding 與 PV 這類不屬於任何 namespace 的物件，`kubectl auth can-i --as=` 另外要 impersonate 權限；只有 namespace 權限的人把 `-A` 換成 `-n <namespace>`，不屬於 namespace 的那幾類交給叢集管理者查。

## 一段訂單服務的部署需求與照它寫成的 manifest

本篇的例子是一個小型訂單服務的 API，部署需求如下：

> 把訂單 API 部署到 Kubernetes，跑兩個副本。API 連叢集外的 PostgreSQL；要有健康檢查，資料庫連不上時要看得出來。顧客上傳的收據要保存下來。功能開關放在 ConfigMap，改了不必重啟服務。

下面的 manifest 是作者照這段描述寫成、在開發叢集上能跑的一份，用來代表需求沒寫出約束時可能被補上的寫法，不是哪一個 AI 工具的原樣輸出。需求沒寫出的約束，在這份 manifest 裡各是一種能跑的寫法：資源上限用 `256Mi` 與 `500m`，沒有經過量測；健康檢查寫成 liveness probe，probe 送往的 `/healthz` 會檢查資料庫連線；收據存在一個 ReadWriteOnce 的 PVC，兩個副本都掛載它；沒有寫 readiness probe，也沒有指定 ServiceAccount。Service 與 ConfigMap 兩段沒有列出：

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

實驗用的叢集是 kind 建的三節點叢集：一個控制平面節點與 `ailab-worker`、`ailab-worker2` 兩個工作節點。叢集外的 PostgreSQL 用 `infra` namespace 裡的一個 PostgreSQL Deployment 代替，資料庫停機用 `kubectl scale --replicas=0` 模擬。訂單 API 是一支用 Python 寫的示範程式，一次只處理一個請求，跟只開一個同步 worker 的 gunicorn、或只有一個事件迴圈（event loop）的 Node.js 一樣：一段 CPU 計算進行時，後到的請求排隊等它結束。程式啟動後先花 `STARTUP_DELAY` 秒初始化才開始監聽；`/healthz` 對資料庫的 5432 埠建一條 TCP 連線，連不上時回 503；`/orders/export?rows=<筆數>` 把指定筆數的訂單讀進記憶體再輸出；`/report?n=<次數>` 做 n 次 SHA-256 計算。測試請求都從 `infra` namespace 裡一個叫 `client` 的 Pod 送出。下文的開發叢集指這個 kind 叢集。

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

Kubernetes 透過 Linux 的 cgroup（控制群組）執行容器的資源上限（Resource Limit）：容器用的記憶體超過 `limits.memory` 時，核心的 OOM（out of memory）killer 可能終止容器裡的程序；容器用到 `limits.cpu` 時，核心以節流限制它能用的 CPU 時間（Kubernetes 文件〈Resource Management for Pods and Containers〉）。開發叢集上的用量碰不到這兩種上限：開發資料量小，單一請求要的記憶體遠低於上限；測試一次送一個請求，CPU 也用不滿。

### 記憶體上限：正式資料量的單一請求造成的 OOMKilled，以及用 memory.peak 量最高用量

manifest 裡的 `256Mi` 沒有經過量測。匯出 30 萬筆訂單時請求成功；匯出 120 萬筆時，用戶端在收到回應之前連線就被關閉，容器被終止後重啟。這一次的請求改用 Python 送，因為 `wget -q` 不印連線被關閉的原因，Python 印得出例外的類型：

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
$ kubectl -n shop describe pod shop-api-69969bf99b-skcjf    # 節錄 Containers 段；Pod 名稱是被終止的那一個，〈列出容器的上限與 probe、找出被 OOMKilled 的容器的查詢〉裡找 OOMKilled 的那條查詢列得出來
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

`Last State` 是容器上一次結束時的狀態：`OOMKilled` 與退出碼 137 代表程序被核心以 SIGKILL 終止（137 是 128 加上 SIGKILL 的編號 9，見 [OOM Killer and Exit Code 137（OOM killer 與退出碼 137）](/linux/dotfile/knowledge-cards/oom-exit-code-137/) 卡）。`Restart Count` 是這個容器被重啟的總次數，包括其他原因的重啟。這個服務最大的一筆請求在正式資料量下要多少記憶體，是排查時要知道的量。`memory.peak` 記錄容器啟動以來用過的最高記憶體；上限低於尖峰用量時，程序在用量到達尖峰之前就被終止，量不到真正的最高值，所以實驗把上限暫時調到 `1Gi`、重新部署，讓 120 萬筆的匯出跑完，再讀這個值：

```console
$ kubectl -n shop exec shop-api-8ddc7846c-rz5wg -- cat /sys/fs/cgroup/memory.peak
355733504
```

355733504 bytes 是 339 MiB，比原本的 `256Mi` 多出三成；這個值包含檔案快取（page cache），核心在記憶體吃緊時會先回收快取，只看程式本身用的記憶體時讀 `memory.stat` 的 `anon`。調高上限只讓 120 萬筆這一次通過；訂單繼續增加時，匯出要的記憶體跟著筆數長，改成分批讀取、邊讀邊輸出之後，記憶體用量才跟筆數脫鉤。`limits.memory` 沒寫、namespace 也沒有 LimitRange 定的預設值時，容器的記憶體用量沒有上限（Kubernetes 文件〈Assign Memory Resources to Containers and Pods〉），用到節點的記憶體吃緊時才由 kubelet 驅逐或由核心終止；這個預設值服務的情境，〈Assign Memory Resources to Containers and Pods〉與〈Resource Management for Pods and Containers〉都沒有說明。上限的值怎麼從量到的基準用量（baseline）推出來，在 [容器化資源設計](/devops/operations/05-capacity-planning/container-resource-design/) 的〈Memory 限制：從 baseline 推，不從猜〉。`memory.peak` 要節點用 cgroup v2、而且 Linux 核心 5.19 以上才有（核心的 `Documentation/admin-guide/cgroup-v2.rst` 從 5.19 起列出它）；cgroup v1 的節點讀 `memory.max_usage_in_bytes`，兩個都沒有時，在負載下定期讀 `memory.current` 取最大值，代價是兩次讀取之間的尖峰會漏掉。`shop-api-8ddc7846c-rz5wg` 是重新部署之後那個 Pod 的名稱，名稱每次部署都不同。

節點的記憶體吃緊時，被驅逐的先後依 `requests` 而定：`requests` 是排程器把 Pod 放到有空間的節點時依據的值，kubelet 先驅逐用量超過 `requests` 的 Pod（Kubernetes 文件 [Node-pressure Eviction](https://kubernetes.io/docs/concepts/scheduling-eviction/node-pressure-eviction/)）。manifest 整段沒寫 `resources`、namespace 也沒有 LimitRange 定的預設值時，容器的 `requests` 是 0，用了任何記憶體就算是用量超過 `requests` 的 Pod，排在先被驅逐的那一批；只寫 `limits` 時，Kubernetes 拿 `limits` 的值當 `requests`（〈Resource Management for Pods and Containers〉）。

### CPU 上限：尖峰負載下排在請求後面的 probe

CPU 上限讓每個請求的處理時間變長，容器本身不會因此被終止。同一段 100 萬次 SHA-256 的計算，在沒有 CPU 上限的 `client` Pod 裡花 0.286 秒，在 `limits.cpu: 500m` 的容器裡花 0.495 秒。容器的 `/sys/fs/cgroup/cpu.max` 是 `50000 100000`，代表每 100 毫秒的週期裡最多用 50 毫秒的 CPU 時間；`cpu.stat` 的 `nr_throttled` 記錄有幾個週期在用完這份配額之後被暫停，跑完兩段計算之後，`nr_periods`（經過的週期數）是 23，`nr_throttled` 是 16。

liveness probe 的回應時間跟著處理時間變長。probe 的三個欄位沒寫時用預設值：`timeoutSeconds` 1 秒、`periodSeconds` 10 秒、`failureThreshold` 3 次（Kubernetes 文件〈Liveness, Readiness, and Startup Probes〉）。kubelet 每 10 秒對 `/healthz` 送一次 probe，1 秒內沒收到回應就算失敗，連續 3 次失敗時終止並重啟容器。示範程式一次處理一個請求，probe 要排在處理中與排隊中的請求後面；服務能同時處理的請求數越多，probe 排隊等候的時間越短，所以 probe 排隊等候的時間，在示範程式上最長。同時處理好幾個請求的服務，probe 不必排隊，但這些請求共用同一份 CPU 配額，配額在每個週期裡更早用完、容器被暫停到下一個週期，處理 probe 的那一段程式一樣跟著變慢；從機制推論，執行緒還夠用時多等的時間大致在一個週期（100 毫秒）以內，執行緒用完、請求開始排隊時才會拉長到秒級，所以決定 liveness 會不會逾時的是 probe 有沒有跟請求排同一個佇列，CPU 上限把排隊的時間拉長，probe 的回應時間要在負載下量。

用 6 個並行的用戶端連續送 `/report`（每次 100 萬次計算）90 秒，兩種設定的結果：

| 設定                               | 成功的請求 | 失敗的請求 | 回應時間 p50／p95 | liveness 逾時的次數 | 容器重啟        |
| ---------------------------------- | ---------- | ---------- | ----------------- | ------------------- | --------------- |
| `limits.cpu: 500m`                 | 286        | 27         | 1.86 秒／3.40 秒  | 10                  | 兩個副本各 1 次 |
| 拿掉 `limits.cpu`，`requests` 不變 | 597        | 0          | 0.85 秒／1.65 秒  | 5                   | 0               |

兩種設定都有 liveness 逾時，差別在逾時是否連續 3 次。沒有 CPU 上限時的 5 次逾時：p95 是 1.65 秒，排隊的 probe 偶爾也超過 1 秒，但沒有連續 3 次，kubelet 沒有重啟容器。加上 CPU 上限之後，每個請求的處理時間拉長，probe 連續逾時，容器在負載最高的時候被重啟；逾時的那幾次，`kubectl get events` 印出的訊息是 `Liveness probe failed: Get "http://10.244.2.3:8080/healthz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`。27 次失敗的請求裡，2 次是處理中的連線在容器被終止時斷開（`RemoteDisconnected` 與 `ConnectionResetError` 各 1 次），另外 25 次 `Connection refused` 落在重啟之後 8 秒的初始化期間：這個副本照樣收到請求而還沒開始監聽（沒有 readiness probe 的影響在〈沒有 readiness probe：滾動更新回報成功之後的空檔〉）。Kubernetes 文件在 liveness probe 的說明裡列了同一串後果：liveness 設錯時，容器在高負載下被重啟、用戶端的請求失敗、其餘的 Pod 負擔增加（〈Liveness, Readiness, and Startup Probes〉）。

尖峰時一個 probe 從送出到收到回應要多久、liveness 設定的逾時是多少，是排查時要比較的兩個值。probe 的回應時間跟 CPU 上限、服務同時處理的請求數與請求的份量都有關，要在負載下量；逾時寫在 manifest 的 `timeoutSeconds`。CPU 該設成硬上限還是相對權重的取捨，在 [容器化資源設計](/devops/operations/05-capacity-planning/container-resource-design/) 的〈CPU 限制：hard limit 還是相對權重〉；那一節用 Docker 的 `--cpus` 與 `--cpu-shares` 寫，換到 Kubernetes 時，`limits.cpu` 對應硬上限，`requests.cpu` 換算成 cgroup 的相對權重。

### 列出容器的上限與 probe、找出被 OOMKilled 的容器的查詢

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

每一列是一個容器，查的是 Deployment、StatefulSet 與 DaemonSet 的 Pod template，Job、CronJob 與用 CRD 定義的工作負載（例如 Argo Rollouts 的 Rollout）不在清單上，`kube-` 開頭的 namespace 排除在外。第四、五欄是記憶體與 CPU 上限，`-` 代表沒寫；第六、七欄是 liveness 的 HTTP 路徑與逾時秒數，第八欄是 readiness 的 HTTP 路徑；第八欄的 `-` 代表沒有 readiness probe，或 readiness 是 exec、tcpSocket 型，這一欄分不出兩者，readiness 的逾時也不在這條查詢裡。probe 是 exec 或 tcpSocket 型時，查詢在路徑那一欄印出 `-`，逾時那一欄照樣有值；兩欄都是 `-` 代表沒有 liveness probe。這條查詢只列出設定，讀清單的人判斷時還要補上兩件只有讀應用程式的程式碼與量測才查得到的事：這個路徑在程式裡檢查了什麼，以及最大的請求要多少記憶體、尖峰時 probe 排隊多久。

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

第四欄是重啟次數，第五欄是被終止的時間；這段輸出取自另一次 OOMKilled 的實驗，所以 Pod 名稱跟上面 `describe` 的不同。`lastState` 只保留容器最近一次結束的原因，同一個容器之後又因為 liveness 或別的原因重啟過，這一列就不再出現，所以這條查詢列出的是下限。

## probe：liveness 檢查的對象，以及 readiness 決定新 Pod 收到流量的時機

liveness 與 readiness 的結果觸發不同的動作。liveness 連續失敗 `failureThreshold` 次時，kubelet 終止容器，照 Pod 的重啟政策重新啟動它；readiness 失敗時，EndpointSlice controller 把這個 Pod 在所屬 Kubernetes Service 的 EndpointSlice（記錄 Service 後面有哪些 Pod 端點、各自是否就緒的物件）裡標成未就緒（`ready: false`），Pod 不再收到經由 Service 送來的流量；〈Liveness, Readiness, and Startup Probes〉把這一步寫成從 EndpointSlice 移除 Pod 的 IP，而實測時這個端點還在同一個 EndpointSlice 裡，只是 `ready` 條件變成 `false`，實測的輸出在 [Kubernetes 的元件與請求路徑：控制平面、節點、Pod、Deployment、Service 與 Ingress](/backend/05-deployment-platform/vendors/kubernetes/components-and-request-path/) 的〈readiness 失敗的 Pod 在 EndpointSlice 裡的狀態與流量去向〉。manifest 沒有替容器寫某一種 probe 時，kubelet 把那一種的結果一律當成成功（〈Liveness, Readiness, and Startup Probes〉）。所以重啟能修好的故障（程序停止回應、死結）適合用 liveness 偵測，這個 Pod 暫時接不了請求的情形（還在初始化）適合用 readiness 偵測；兩種 probe 與 startup 各自在服務生命週期的哪一段起作用，在 [5.6 Platform Lifecycle Contract](/backend/05-deployment-platform/platform-lifecycle-contract/)。

### liveness 檢查資料庫時，資料庫停機期間副本的重啟

manifest 的 liveness probe 送往 `/healthz`，而 `/healthz` 檢查資料庫連線，所以 kubelet 判斷容器要不要重啟的依據，變成 `/healthz` 對資料庫 5432 埠的 TCP 連線是否建得起來。兩個副本連的是同一個資料庫，資料庫停機時它們的 probe 在同一段時間失敗；重啟應用程式修不好資料庫，資料庫恢復之前，每次重啟後的容器都會再失敗。

資料庫連不上而兩個副本一起被重啟，在開發叢集第一次部署時就發生過一次：資料庫的 image 下載花了 1 分 9 秒，資料庫還沒啟動，這段期間 `/healthz` 回 503，兩個副本各被重啟一次，也就是部署之後 `kubectl get pods,pvc -o wide` 輸出裡 `RESTARTS` 欄的 1。下面把資料庫在 09:00:05 縮到 0 個副本、09:02:36 恢復，`client` 每 0.5 秒對不需要資料庫的 `/` 送一次請求，每 10 秒統計一次成功與失敗的次數（時間是 UTC，`+Ns` 是從 08:59:46 開始送請求起算的秒數，節錄資料庫停機期間與恢復之後）：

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

這段時間裡 kubelet 在 09:01:03、09:02:03 與 09:03:04 三次重啟兩個副本，兩個副本的重啟時間相差不到 1 秒；每次重啟之後的 8 秒初始化期間，兩個副本都還沒開始監聽，`/` 的請求連續失敗。重啟的間隔是 60 秒：新的容器啟動後約 30 秒內累積到 3 次失敗，kubelet 開始終止它，再等 30 秒。多等的 30 秒來自示範程式以 PID 1 執行而沒有處理 SIGTERM：Linux 不對 PID 1 的程序套用 SIGTERM 的預設動作，程式自己沒有處理時，收到 SIGTERM 也不會結束，kubelet 等滿寬限期（`terminationGracePeriodSeconds` 預設 30 秒）才送 SIGKILL，SIGTERM、preStop 與寬限期的時序在 [Kubernetes Graceful Shutdown：termination 序列跟你以為的不一樣](/backend/05-deployment-platform/vendors/kubernetes/graceful-shutdown/)。資料庫在 09:02:36 恢復之後，09:03:04 仍有一次重啟：第三次判定失敗的 probe 在 09:02:33，比資料庫恢復早 3 秒，終止的流程已經開始。liveness 檢查資料庫與沒有 readiness probe 這兩種寫法，修法是同一份 probe 設定，修正版的 manifest 與它在資料庫停機時的結果寫在〈沒有 readiness probe：滾動更新回報成功之後的空檔〉的後半。

### 沒有 readiness probe：滾動更新回報成功之後的空檔

Deployment 的滾動更新先建新的 Pod，等它變成可用（available）之後才移除舊的 Pod。兩個副本、`maxSurge` 與 `maxUnavailable` 用預設的 25% 時，`maxSurge` 無條件進位成 1、`maxUnavailable` 無條件捨去成 0，所以 Deployment 一次多建一個新 Pod，而且可用的副本不少於兩個；`minReadySeconds` 預設 0，新 Pod 一變成 ready 就算可用（Kubernetes 文件〈Deployments〉）。沒有 readiness probe 的容器，kubelet 在它一啟動就判成 ready，所以新 Pod 還在初始化，Deployment 就移除了舊的 Pod。

09:07:55 執行 `kubectl rollout restart` 之後，`kubectl rollout status` 在 09:07:56 就印出 `deployment "shop-api" successfully rolled out`；同一個 10 秒內，`client` 對 `/` 的請求成功 4 次、失敗 16 次，其餘時段沒有失敗。Deployment 先建一個新 Pod，它一啟動就被判成 ready，舊 Pod 隨即被移除，第二個新 Pod 接著照同樣的順序取代另一個舊 Pod；兩個舊 Pod 就這樣在 1 秒內都被取代，接下來的 8 秒兩個新 Pod 都還沒開始監聽。

修正版的 manifest 讓兩種 probe 只檢查程序本身：readiness 與 liveness 都送往 `/livez`，這個路徑只要程序在監聽就回 200。示範程式初始化完成之前不監聽，所以「在監聽」就代表可以接請求，兩種 probe 共用這個端點，差別在觸發的動作與 `periodSeconds`、`timeoutSeconds`；[5.6 Platform Lifecycle Contract](/backend/05-deployment-platform/platform-lifecycle-contract/) 的〈常見誤區〉不建議所有 probe 共用一個端點，理由是初始化完成不代表依賴就緒、依賴暫時連不上不代表服務壞了；示範程式的 `/livez` 不檢查依賴，初始化完成又等於可以接請求，那兩種落差在這裡不存在。檢查資料庫的 `/healthz` 留給監控系統定期呼叫，資料庫連不上時由監控發告警。

沒寫 readiness probe 時 kubelet 一律判成成功，適合程序一啟動就能接請求的服務；這是從機制推出的情境，〈Liveness, Readiness, and Startup Probes〉沒有說明這個預設值服務的情境。

這一版只改 probe，資源上限維持 `limits.cpu: 500m` 與 `limits.memory: 256Mi`。liveness 的逾時同時從預設的 1 秒放寬到 5 秒，比〈CPU 上限：尖峰負載下排在請求後面的 probe〉那張表裡加了 CPU 上限時請求的 p95（3.40 秒）長；示範程式一次處理一個請求，probe 排在請求後面，請求的回應時間就是 probe 等待的上限；換成同時處理多個請求的服務時，probe 不排隊，請求的 p95 會高估 probe 的時間，要在負載下另外對 probe 的路徑計時（例如在 Pod 裡反覆對 `/livez` 送請求）。文件同樣沒有說明 1 秒服務的情境，從機制推論，短的逾時讓 kubelet 較快判定程序沒有回應，代價是負載高時的正常延遲也被算成失敗。兩版都留著的 `initialDelaySeconds: 5` 讓 kubelet 在容器啟動 5 秒之後才送第一次 liveness probe；預設是 0，這個預設值服務的情境〈Liveness, Readiness, and Startup Probes〉也沒有說明。

readiness 的 `periodSeconds` 從預設的 10 秒改成 2 秒，新 Pod 開始監聽之後約 2 秒內就被判成 ready，滾動更新跟著變快，代價是 kubelet 每 2 秒送一次 probe；10 秒這個預設值服務的情境，〈Liveness, Readiness, and Startup Probes〉沒有說明：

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

同樣的 `kubectl rollout restart` 在修正版上從 09:10:32 跑到 09:10:52，花了 20 秒，`client` 的請求沒有失敗。資料庫在 09:12:29 縮到 0、09:15:00 恢復，150 秒裡 `/` 的請求全部成功，兩個副本都沒有被重啟；停機期間 `/healthz` 回 `503 db unreachable`，監控系統定期呼叫 `/healthz` 時從這個回應得知資料庫連不上，需求裡的「資料庫連不上時要看得出來」改由監控系統的這個呼叫滿足。

修正版只在滾動更新與資料庫停機兩個條件下量過，沒有放進〈CPU 上限：尖峰負載下排在請求後面的 probe〉的負載。它的 readiness 沒寫 `timeoutSeconds`，用的是預設的 1 秒；從機制推論，那個負載下 probe 偶爾超過 1 秒，readiness 每 2 秒送一次，連續 3 次逾時只要約 6 秒就湊滿，兩個副本吃的是同一份負載，會在尖峰時一起被標成未就緒，Service 後面沒有就緒的 Pod。所以 readiness 的逾時要跟 liveness 一樣，拿負載下量到的回應時間決定。

修正版的 readiness 也不檢查資料庫，理由是同一個流量入口後面的每個副本連的是同一個資料庫，沒有連得上別的資料庫的端點（例如另一個叢集）可以接手：readiness 檢查資料庫的話，資料庫停機時兩個副本的 readiness 會一起失敗，Service 後面沒有任何就緒的 Pod，`/` 一樣全部失敗。〈Liveness, Readiness, and Startup Probes〉建議應用程式嚴格依賴後端服務時讓 readiness 一併檢查後端，[5.6 Platform Lifecycle Contract](/backend/05-deployment-platform/platform-lifecycle-contract/) 的〈Readiness 設計的核心取捨〉與 [5.2 Kubernetes 部署策略](/backend/05-deployment-platform/kubernetes-deployment/) 的〈Readiness probe 的深度選擇〉也列出讓 readiness 檢查資料庫連線池的做法；readiness 檢查後端的效果，成立在部分副本連不上後端、其餘副本還連得上的情形（各副本連到不同的資料庫節點、或各自的連線池耗盡），摘掉連不上的副本之後，流量轉給還連得上的副本。所有副本共用同一個依賴而一起失敗時，摘掉的是全部副本，沒有副本可以接手流量。兩種情形並存的服務（每個副本有自己的連線池，連的是同一個資料庫），readiness 可以只檢查副本自己的狀態（連線池是否耗盡），不對資料庫建新連線：連線池耗盡的副本被摘掉，資料庫停機時各副本的連線池狀態不變，不會一起被摘掉。

liveness 容許的初始化時間有一個區間：kubelet 依固定的週期送 probe，`initialDelaySeconds` 只讓這段時間內的週期點跳過，所以第一次 probe 落在 `initialDelaySeconds` 之後的第一個週期點，最多晚一個 `periodSeconds`；第 3 次失敗因此落在 `initialDelaySeconds` 加上（`failureThreshold` 減 1）乘 `periodSeconds`，到 `initialDelaySeconds` 加上 `failureThreshold` 乘 `periodSeconds` 之間，兩版共用的 5 秒、10 秒與 3 次下是 25 到 35 秒。〈Liveness, Readiness, and Startup Probes〉寫的是上限那一個式子；〈liveness 檢查資料庫時，資料庫停機期間副本的重啟〉量到的約 30 秒落在這個區間裡。初始化要做的事隨正式資料量變長、超過這個範圍時，kubelet 在初始化完成之前就重啟容器，每一次重啟都從頭初始化，容器一直到不了 ready。Startup Probe 把啟動期與運行期的判斷分開：manifest 寫了 Startup Probe 時，它成功之前 kubelet 不執行 liveness 與 readiness（〈Liveness, Readiness, and Startup Probes〉），啟動期可以容許比運行期長的時間。

liveness 檢查資料庫與沒有 readiness probe 這兩種寫法，在〈列出容器的上限與 probe、找出被 OOMKilled 的容器的查詢〉裡列上限與 probe 的那條查詢就看得到：`shop-api` 那一列的 liveness 路徑是 `/healthz`、readiness 是 `-`。liveness 的路徑在程式裡檢查了什麼，要讀程式才知道。

## 權限：Pod 用哪個 ServiceAccount 呼叫 API server，以及綁給它的角色

Pod 裡的程式呼叫 API server 時用的身分是 ServiceAccount。Pod 沒有指定時，Kubernetes 指派所在 namespace 的 `default` 給它，並且預設把這個帳號的 token 掛進容器的 `/var/run/secrets/kubernetes.io/serviceaccount/`（Kubernetes 文件〈Service Accounts〉）。帳號能對哪些資源做哪些動作，由綁給它的 Role 或 ClusterRole 決定；Role、ClusterRole 與把它們綁給帳號的 RoleBinding、ClusterRoleBinding 各管哪個範圍，在 Kubernetes RBAC（角色型存取控制）卡。綁給 `default` 的權限，namespace 裡每一個沒有指定 `serviceAccountName` 的 Pod 都拿得到；`cluster-admin` 能對任何資源做任何動作，用 ClusterRoleBinding 綁定時涵蓋叢集裡的所有 namespace（Kubernetes 文件〈Using RBAC Authorization〉）。

需求裡的「功能開關改了不必重啟」在程式裡可以寫成定期向 API server 讀 `shop-flags` 這個 ConfigMap。示範程式裡沒有這一段，下面在 `shop-api` 的 Pod 裡用一支 Python 腳本，帶著自動掛上的 token 對 API server 送 GET，看這個身分讀得到什麼。剛部署完時兩個請求都被拒絕：

```text
/api/v1/namespaces/shop/configmaps/shop-flags -> 403 configmaps "shop-flags" is forbidden: User "system:serviceaccount:shop:default" cannot get resource "configmaps" in API group "" in the namespace "shop"
/api/v1/namespaces/billing/secrets/payment-gateway-key -> 403 secrets "payment-gateway-key" is forbidden: User "system:serviceaccount:shop:default" cannot get resource "secrets" in API group "" in the namespace "billing"
```

錯誤訊息裡的 `system:serviceaccount:shop:default` 就是 `shop` namespace 的 `default` 帳號。把這段訊息交給 AI 修時，可能拿到的一種修法是把 `cluster-admin` 綁給這個帳號：綁上之後，這個錯誤與之後所有權限不足的錯誤都不再出現，開發叢集上的測試全部通過：

```yaml
# 權限過寬的修法，本篇拿它示範出錯的條件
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
$ kubectl auth can-i --list --as=system:serviceaccount:shop:default -n shop | head -3    # head -3 只為節錄；查自己的帳號時拿掉
Resources                                       Non-Resource URLs                      Resource Names   Verbs
*.*                                             []                                     []               [*]
                                                [*]                                    []               [*]
```

`*.*` 加上 `[*]` 代表所有 API group 的所有資源、所有動作。權限沒有這麼寬的帳號會列出很多列，讀 Secret 的權限看 `secrets` 那一列，Verbs 欄有 `get`、`list` 或 `watch` 就讀得到。在 `shop` namespace 另外起一個沒有指定 ServiceAccount 的 Pod（`nightly-report`），它用的也是 `default`，同樣讀得到 `billing` 的金鑰。出錯的條件有兩種。第一種不需要任何入侵：在 `shop` namespace 建得了 Pod、Deployment 或 Job 的人，讓工作負載用 `default` 跑起來，就拿到 `cluster-admin`，共用叢集上常有人只有某個 namespace 的編輯權限。第二種是容器裡的程式被別人控制：token 是容器裡的一個檔案，攻擊者利用能讀容器檔案的漏洞（任意檔案讀取、遠端執行程式碼）就拿得到它，拿到之後就能以 `cluster-admin` 的身分操作整個叢集。開發叢集上沒有人攻擊，這個綁定看起來只是讓程式能讀 ConfigMap。

修法的第一步是刪掉綁給 `default` 的 `cluster-admin`（`kubectl delete clusterrolebinding shop-api-admin`）：只替 `shop-api` 換帳號的話，`nightly-report` 這類沒有指定帳號的 Pod 照樣讀得到 `billing` 的金鑰。刪掉之後，用同一個 `kubectl auth can-i` 以 `--as=system:serviceaccount:shop:default` 檢查讀 `billing` 的 Secret，結果要是 `no`。接下來的做法依程式是否呼叫 API server 分兩種。程式要呼叫時，寫 manifest 的人替它建一個自己的 ServiceAccount，用 RoleBinding 綁上只開它要的動作與資源的 Role，也就是最小權限（Least Privilege），再讓 Deployment 的 Pod 用這個帳號：

```yaml
# 程式要呼叫 API server 時：自己的 ServiceAccount、Role 與 RoleBinding
apiVersion: v1
kind: ServiceAccount
metadata:
  name: shop-api
  namespace: shop
---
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
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: shop-api-read-shop-flags
  namespace: shop
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: read-shop-flags
subjects:
- kind: ServiceAccount
  name: shop-api
  namespace: shop
---
# Deployment 的 Pod template 裡
    spec:
      serviceAccountName: shop-api
```

用 RoleBinding 把這個 Role 綁給 `shop` namespace 的 `shop-api` 帳號之後，以 `kubectl auth can-i <動作> <資源> -n <namespace> --as=system:serviceaccount:shop:shop-api` 逐項檢查（`<動作>` 填 `get` 或 `list`，`<資源>` 填 `configmap/shop-flags` 這類物件），結果是：讀 `shop-flags` 是 `yes`，讀其他 ConfigMap、列出 ConfigMap 與讀 `billing` 的 Secret 都是 `no`。RBAC 用 `resourceNames` 只限制得了針對單一物件的動作：`create` 不能用它限制，`list` 與 `watch` 用它限制時，用戶端的請求要帶 `metadata.name` 的欄位篩選條件（field selector），見〈Using RBAC Authorization〉；所以這個 Role 只開 `get`。

程式不必呼叫 API server 時，寫 manifest 的人可以把 ConfigMap 透過磁碟區（volume）掛成容器裡的檔案，再用下面的 `automountServiceAccountToken: false` 讓 Pod 不掛 token。ConfigMap 更新之後，掛成磁碟區的檔案最晚在 kubelet 的同步週期加上快取的傳播延遲之後跟著更新，程式重讀檔案就拿到新的值；用 `subPath` 掛載的檔案不會更新，以環境變數（`env`、`envFrom`）注入的值也不會更新，要重啟 Pod 才換得到新值（Kubernetes 文件〈ConfigMaps〉）。`automountServiceAccountToken` 沒寫時，Kubernetes 預設把 token 掛進 Pod，要呼叫 API server 的程式不必另外設定就有身分可用，〈Service Accounts〉列的第一個使用情境就是 Pod 要跟 API server 溝通。ServiceAccount 設了 `automountServiceAccountToken: false` 之後，用它的 Pod 不再掛 token；Pod 的 spec 也寫了這個欄位時，以 Pod 的為準（Kubernetes 文件〈Configure Service Accounts for Pods〉）：

```yaml
# 程式不呼叫 API server 時：不掛 token 的 ServiceAccount，ConfigMap 掛成檔案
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
          readOnly: true             # 欄位預設 false；configMap 磁碟區本身就掛成唯讀目錄（〈Volumes〉），這裡照〈ConfigMaps〉的範例寫明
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
```

```text
infra	client	default
infra	db-58bdff494b-v56xr	default
local-path-storage	local-path-provisioner-75f7fc7dc5-zqc5k	local-path-provisioner-service-account
shop	shop-api-69969bf99b-6xzmj	default
shop	shop-api-69969bf99b-955zb	default
```

第一段每一列是一個 binding：種類、所在的 namespace（ClusterRoleBinding 那一列在這一欄印出 `(cluster)`）、名稱、綁的角色與被綁的帳號；它只挑種類是 ServiceAccount 的對象，綁給 `system:serviceaccounts` 或 `system:serviceaccounts:shop` 這類群組的權限同樣適用於 `default`，卻不在清單上；它也只認得 `cluster-admin` 這個角色名稱，內建的 `admin`、`edit` 或自訂的 Role 同樣讀得到 Secret，綁給任何帳號都不在清單上，那類權限用上面 `kubectl auth can-i --list` 看 `secrets` 那一列的讀法逐一確認。第二段每一列是一個掛著 token 的 Pod 與它用的帳號，`kube-` 開頭的 namespace 排除在外，列出的是帶有 `serviceAccountToken` 來源的投射磁碟區（projected volume）的 Pod，所以實際沒有掛上 token 的 Pod（Pod 設了 `automountServiceAccountToken: false`，或 ServiceAccount 設了 `false` 而 Pod 沒有另外設成 `true`）不在清單上。讀清單的人逐一判斷每個 Pod 裡的程式是否呼叫 API server（程式用的函式庫自動讀取 Pod 裡的身分時，從程式碼看不出來；在非正式環境把 `automountServiceAccountToken` 設成 `false` 跑一輪，有沒有出現權限或身分的錯誤就知道）：`local-path-provisioner` 要替 PVC 建立 PV，需要 token；`db` 是 PostgreSQL，不呼叫 API server，這個 token 是可以拿掉的。

## 儲存：共用 ReadWriteOnce PVC 的副本被排到的節點，以及 PV 的回收政策

PVC 是 Pod 對儲存空間的請求，provisioner 依 PVC 指定的 StorageClass 動態建立 PV。kind 預設的 StorageClass `standard` 指定 local-path provisioner，它建的每個 PV 是某一個節點上的一個目錄，PV 帶著節點親和性（node affinity），用這個 PV 的 Pod 只會被排到那個節點。StorageClass 設了 `volumeBindingMode: WaitForFirstConsumer` 時，provisioner 等到第一個用這個 PVC 的 Pod 被排程之後才建立 PV，依那個 Pod 的排程條件決定建在哪裡。ReadWriteOnce 代表同一時間只有一個節點能以讀寫模式掛載這個磁碟區，同一個節點上的幾個 Pod 可以一起讀寫（Kubernetes 文件〈Persistent Volumes〉〈Storage Classes〉）。

### 兩個副本共用 ReadWriteOnce 的 PVC 時副本的排程位置

第一個副本被排到 `ailab-worker2` 之後，PV 在那個節點上建立，第二個副本也只能排到 `ailab-worker2`。兩個副本在同一個節點上，ReadWriteOnce 允許它們一起掛載，上傳與讀取收據都正常：

```console
$ kubectl get pv -o 'custom-columns=NAME:.metadata.name,CLAIM:.spec.claimRef.name,RECLAIM:.spec.persistentVolumeReclaimPolicy,NODE:.spec.nodeAffinity.required.nodeSelectorTerms[0].matchExpressions[0].values[0]'
NAME                                       CLAIM      RECLAIM   NODE
pvc-420b305b-921f-4900-bcc9-e4d617e6f9bc   receipts   Delete    ailab-worker2
```

`NODE` 欄取的是 PV 節點親和性第一個條件的第一個值，local-path 建的 PV 只有這一個值；節點親和性有多個條件或多個值時，完整的內容看 `kubectl get pv <PV 名稱> -o yaml` 的 `nodeAffinity`。

出錯的條件是那個節點要維護：替節點升級核心、做硬體維護之前，管理者先 drain 這個節點，把它標成不可排程、把上面的 Pod 驅逐到別的節點（Kubernetes 文件〈Safely Drain a Node〉）；這裡的 drain 指節點，跟 5.6 講的服務排空是兩件事。09:38:51 對 `ailab-worker2` 執行 `kubectl drain`，兩個副本被驅逐，Deployment 建的兩個新 Pod 都停在 `Pending`：

```console
$ kubectl drain ailab-worker2 --ignore-daemonsets --delete-emptydir-data    # 節錄，省略略過 DaemonSet Pod 的 Warning 那一行
node/ailab-worker2 cordoned
evicting pod shop/shop-api-69969bf99b-955zb
evicting pod shop/shop-api-69969bf99b-6xzmj
pod/shop-api-69969bf99b-955zb evicted
pod/shop-api-69969bf99b-6xzmj evicted
node/ailab-worker2 drained
$ kubectl -n shop get pods --no-headers
shop-api-69969bf99b-gqswc   0/1   Pending   0     47s
shop-api-69969bf99b-hnsnt   0/1   Pending   0     47s
$ kubectl -n shop get events --field-selector reason=FailedScheduling,involvedObject.name=shop-api-69969bf99b-hnsnt -o custom-columns=POD:.involvedObject.name,MESSAGE:.message    # 這個指令寫法是叢集拆掉之後整理的，沒有實跑；MESSAGE 欄是 drain 當時記下的同一則事件訊息
POD                         MESSAGE
shop-api-69969bf99b-hnsnt   0/3 nodes are available: 1 node(s) didn't match PersistentVolume's node affinity, 1 node(s) had untolerated taint(s), 1 node(s) were unschedulable. preemption: 0/3 nodes are available: 3 Preemption is not helpful for scheduling.
```

drain 加上 `--ignore-daemonsets` 時略過 DaemonSet 管理的 Pod（kind 每個節點上的 `kindnet` 與 `kube-proxy`），沒有這個選項時，節點上有這類 Pod 就不會進行；加上 `--delete-emptydir-data` 時，節點上有使用 emptyDir 的 Pod 也照樣進行，emptyDir 的資料跟著刪除（`kubectl drain --help`）。

events 指令裡的 `involvedObject.name` 要填停在 `Pending` 的 Pod 名稱，篩出的是那一個 Pod 的排程失敗訊息。排程器在訊息裡逐一寫出三個節點不能用的原因：`ailab-worker` 不在 PV 的節點親和性裡，控制平面節點有新 Pod 不容忍的汙點（taint，見 Taint 與 Toleration 卡），`ailab-worker2` 正在 drain、標成不可排程。

`client` 對 `/` 的請求在 drain 之後還成功了 30 秒，從 09:39:21 起全部失敗，直到 09:40:28 執行 `kubectl uncordon ailab-worker2`；兩個新 Pod 在 uncordon 之後的下一秒就被判成 ready，`/` 的請求要到 8 秒的初始化結束之後才恢復成功，因為這份 manifest 沒有 readiness probe。drain 之後到 09:39:21 這 30 秒還成功的請求，是舊 Pod 在回應：示範程式沒有處理 SIGTERM，舊 Pod 在寬限期內繼續回應；Service 的所有端點都在終止中時，Service proxy（各節點上依 EndpointSlice 轉送 Service 流量的元件，例如 kube-proxy）可以把流量送到還在回應的終止中端點（Kubernetes 文件〈EndpointSlices〉）。

只有一個節點的叢集上（kind 或 minikube 預設建的那種），所有 Pod 本來就在同一個節點，看不出副本跟著 PV 綁在同一個節點；多節點叢集上，兩個副本看起來是兩份冗餘，而它們跟著 PV 綁在同一個節點上，那個節點維護時兩份一起停止回應。Deployment 有 PodDisruptionBudget（例如 `minAvailable: 1`）時，現象換成維護做不下去：drain 驅逐第一個副本之後，新的 Pod 因為 PV 的節點親和性停在 `Pending`，第二個副本的驅逐被 PodDisruptionBudget 擋下，drain 卡住，服務留著一個副本（Kubernetes 文件〈API-initiated Eviction〉）。雲端的區塊儲存（block storage）把磁碟區掛到節點上，ReadWriteOnce 的磁碟區同一時間只能掛在一個節點；第二個副本被排到另一個節點時，它掛不上這個磁碟區而起不來。雲端區塊儲存掛不上的這種情形，本篇在 kind 叢集上量不到，是照〈Persistent Volumes〉的存取模式定義推出的結果。

收據的存放可以這樣改：收據改存物件儲存（Object Storage），API 的 Pod 不保存任何資料，兩個副本可以分散在不同節點，副本數也不受磁碟區的限制；或者只跑一個副本，PVC 改用 `ReadWriteOncePod`（同一時間整個叢集只有一個 Pod 能讀寫；〈Persistent Volumes〉寫明這個存取模式只支援 CSI（Container Storage Interface，儲存外掛的標準介面）建的磁碟區，本篇 kind 用的 local-path 不走 CSI，在這種儲存上維持 `ReadWriteOnce`，靠單一副本與 Recreate 避免兩個 Pod 同時掛載），Deployment 從預設的 `RollingUpdate`（新舊 Pod 在更新期間並存，可用的副本維持在設定的數量以上）改用 `strategy: Recreate`，舊 Pod 全部終止之後才建新的（〈Deployments〉），代價是每次部署期間服務停止回應。單一副本的改法解決的是兩個 Pod 同時掛載同一個磁碟區的衝突；在 local-path 這類 PV 綁在單一節點的儲存上，唯一的副本仍然跟著 PV 綁在那個節點，drain 那個節點時服務照樣全停，要讓副本離開那個節點，只有改存物件儲存做得到。Recreate 在雲端區塊儲存上另有一個作用：單一副本用 RollingUpdate 時，新 Pod 被排到另一個節點會掛不上還被舊 Pod 掛著的磁碟區，更新卡住（從〈Persistent Volumes〉的存取模式推論）。另一種做法是 ReadWriteMany 的檔案儲存（NFS 這類），多個節點能同時讀寫，副本可以分散，代價是多一套網路檔案儲存要維運。

### PV 的回收政策：刪掉 PVC 時資料是否保留

動態建立的 PV 繼承 StorageClass 的回收政策（reclaim policy），StorageClass 沒寫時預設是 `Delete`。回收政策是 `Delete` 時，PVC 被刪除之後，PV 物件與底層的儲存一起被刪除；是 `Retain` 時，PVC 被刪除之後 PV 留著並進入 `Released` 狀態，上面的資料也留著，在管理者手動處理之前不能被另一個 PVC 使用（〈Persistent Volumes〉〈Storage Classes〉）。刪掉整個 namespace 再重新 apply 是重建環境的一種做法，這個動作也刪掉 namespace 裡的 PVC；PVC 跟 Deployment 寫在同一份檔案時，`kubectl delete -f` 那份檔案、`helm uninstall` 含 PVC 的 chart，以及 GitOps 工具在 PVC 從 repo 移除之後清掉它，也都會刪掉 PVC。

刪除之前，`ailab-worker2` 上 PV 的目錄裡有三張收據；`kubectl delete namespace shop` 之後，PV 與目錄一起消失，重新 apply 得到的是一個新的空 PV。刪除的當下，`kubectl delete namespace` 只印出一行 `namespace "shop" deleted`，沒有列出跟著被刪掉的 PV，也沒有要求確認：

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

`docker exec ailab-worker2` 在 kind 用容器模擬的節點裡執行指令，`/var/local-path-provisioner/` 是 local-path provisioner 放 PV 目錄的位置；雲端的 PV 在雲端的主控台或 CLI 裡查。回收政策在 PVC 被刪除的那一刻才套用，所以另外重做一次同樣的實驗，在刪 namespace 之前先把 PV 改成 `Retain`：刪除之後 PV 留在 `Released` 狀態，節點上的收據檔也還在（這一次的輸出沒有列出）。回收政策維持預設的 `Delete` 時，PVC 刪除之後不留下要手動清理的磁碟區，適合放能重新產生的資料；這是從機制推出的情境，〈Persistent Volumes〉與〈Storage Classes〉沒有說明這個預設值服務的情境。

改回收政策有兩個位置：已經建立的 PV 用 `kubectl patch` 改；之後建立的 PV 由 StorageClass 決定，存資料的 PVC 用 `storageClassName` 指定一個 `reclaimPolicy: Retain` 的 StorageClass（PVC 建立之後這一欄不能改，要在建立時寫）。`provisioner` 填叢集實際使用的那一個，`kubectl get storageclass` 的 PROVISIONER 欄列得出來：

```yaml
# 已經建立的 PV：<PV 名稱> 取自 kubectl get pv 的 NAME 欄
# kubectl patch pv <PV 名稱> -p '{"spec":{"persistentVolumeReclaimPolicy":"Retain"}}'
---
# 之後建立的 PV：Retain 的 StorageClass，以及指定它的 PVC
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: standard-retain
provisioner: rancher.io/local-path
reclaimPolicy: Retain
volumeBindingMode: WaitForFirstConsumer   # 預設 Immediate；保留跟 standard 相同的值，PV 建在 Pod 被排到的節點
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: receipts
  namespace: shop
spec:
  storageClassName: standard-retain
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 1Gi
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
```

```text
pvc-420b305b-921f-4900-bcc9-e4d617e6f9bc	shop/receipts	standard	Bound
```

第一段每一列是一個 Deployment：namespace、名稱、副本數與它掛載的 ReadWriteOnce PVC；它只查 Deployment，StatefulSet、Job 與用 CRD 定義的工作負載掛的 PVC 不在清單上，副本數取的是叢集上目前的值，現在是 1、之後才被擴充的 Deployment 也不在清單上。第二段每一列是一個回收政策為 `Delete` 的 PV：名稱、綁定的 PVC、StorageClass 與狀態；還沒綁定的 PV 在第二欄印 `null/null`、狀態是 `Available`；這一段只列已經建立的 PV，之後才建立的 PV 的回收政策看 `kubectl get storageclass` 的 RECLAIMPOLICY 欄。第二段列出的 PV 要不要改，看 PV 上放的資料：放快取或能重新產生的資料的 PV，刪除時一起清掉正好省下手動清理；存收據、上傳檔這類只有一份的資料的 PV，PVC 一被刪除資料就跟著消失，只有改成 `Retain` 或另有備份時留得下來。

## 理解延後到出錯之後的代價：本機練習叢集、一次性的 Job 與正式叢集上的服務

資源限制、probe、權限與儲存這幾類寫法要等某個條件成立才出錯，讀懂它們的時間可以在導入時付，也可以延到出錯之後。延到出錯之後的代價看影響範圍與後果能否撤回，對應 Comprehension Debt（理解債）卡〈判斷條件與後果〉的兩個條件。影響範圍是這份 manifest 管的元件出錯時波及的對象：只影響一次執行、能整份刪掉重建的，或是正式的服務、存資料的 PV 與叢集的權限。後果能否撤回看錯誤的後果留在哪裡：資源上限、probe 與 ReadWriteOnce 這幾類的錯誤只留在出錯的當下，改掉 manifest、重新部署之後就消失；權限與回收政策這兩類一發生就撤不回，被讀走的 Secret 收不回來，被刪掉的 PV 連同資料一起消失。卡上還列了第三種情形：錯誤寫進持久保存的資料（例如存下來的金額換算錯），改掉產出之後，既有的資料要逐筆判斷才修得回來；manifest 的這幾類錯誤本身不改寫應用程式存下的資料，刪掉資料歸在撤不回的那一種；例外是程式的寫入不冪等、也沒有交易包住時，資源上限與 probe 造成的終止會把寫到一半的資料留下，這時錯誤落在第三種情形；這種例外在一次性 Job 與正式叢集上的服務出現的樣子，寫在下面那兩項。依影響範圍與後果能否撤回，常見的產出分成下面幾種：

- **本機練習叢集裡的 manifest**（能整個刪掉重建，沒有別人的資料與權限）：出錯的代價是重建一次，理解可以延後。延後的期限是這份 manifest apply 到共用叢集的那一刻：從那時起，PV 裡的資料與叢集的權限有別人在用，權限與回收政策的錯誤變成撤不回的那一種，本篇各節的查詢列得出要先讀懂的那幾處；資源上限與 probe 的錯誤在共用而不是正式的叢集（staging、團隊共用的開發叢集）上仍然撤得回，可以延到上正式叢集之前。
- **在自己的 namespace 跑完就刪的一次性 Job 與除錯用的 Pod**（執行一次）：資源上限與 probe 的錯誤只影響這一次的執行，理解可以延後。它掛上的 ServiceAccount 與 PVC 是例外：權限過寬的帳號在 Pod 被入侵時讓 Secret 外流，掛載存正式資料的 PVC 讓這一次的執行碰得到正式資料，這兩項的後果超出這一次的執行，而且撤不回。程式會寫叢集外的持久資料（回填資料庫、匯入物件儲存）時也是例外：記憶體上限造成的 OOMKilled 會在寫到一半時中斷，Job 依 `restartPolicy` 與 `backoffLimit` 重跑同一段程式（Kubernetes 文件〈Jobs〉的〈Handling Pod and container failures〉），寫入不冪等時資料被寫一半或寫兩次，理解要在第一次執行之前付。
- **正式叢集上的服務、存資料的 PVC 與 RBAC 的綁定**：記憶體上限的錯誤讓副本被終止、處理中的請求斷線，CPU 上限與 probe 的錯誤在尖峰與故障時、ReadWriteOnce 的錯誤在節點例行維護時讓服務停止回應，延後的代價是服務出錯時的排查時間（一個請求有幾次寫入而沒有交易包住時，被終止的請求另外留下寫到一半的資料）；權限與回收政策的錯誤讓 Secret 外流、資料被刪，事後讀懂追不回，所以這一種的理解要在上線之前付。

## 讀懂資源限制、probe、權限與儲存的寫法並跑 kubectl 查詢時降低與帶進的成本

讀懂這幾類寫法、跑 `kubectl` 查詢，是把用 AI 產出時延後的知識成本在導入時付掉；照 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 列的成本面向與故障面、責任逐一看，這些檢查在各面向的作用如下：

| 面向           | 這些檢查的作用                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 帶進：工程師要懂 cgroup 怎麼執行記憶體與 CPU 上限、liveness 與 readiness 各自觸發的動作與預設值、ServiceAccount 與 RBAC 的綁定、PV 的節點親和性與回收政策。學這些的時間在導入時付，代替出事時在服務重啟或資料被刪的狀態下補學                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| 重複與遺忘成本 | 降低：要看哪幾處原本記在審查者的記憶裡，改成記在兩份檔案：本篇的查詢存成的腳本，以及一份判定過的清單（判定留著的項目，例如需要 token 的 `local-path-provisioner`、放快取而沿用 `Delete` 的 PV）。腳本的輸出減去清單得到的差集，就是新出現、還沒判定的項目；差集是否為空由程式判斷，部署流程在每次部署之後跑一次腳本、把差集不為空設成這一步的失敗條件，該看哪幾處就由這兩份檔案記住，不靠審查的人記得。部署之後才跑的檢查，對撤不回的權限與回收政策兩類來得太晚，這兩類要在 apply 之前擋下（〈延伸閱讀〉的 admission controller）。差集的鍵用工作負載與它的設定（Pod template 的 `serviceAccountName`），不用每次部署都換的 Pod 名稱；OOMKilled 那條查詢列的是發生過的事件，不進差集。執行腳本的帳號權限不足時，`kubectl` 把錯誤印到 stderr、`jq` 讀到空輸入，差集也是空的，所以腳本要開 `set -o pipefail`，並確認一列一定會出現的已知項目（例如 `local-path-provisioner`）有列出來 |
| 可見性成本     | 降低：上限、probe、綁定與回收政策原本要逐份讀 manifest 才知道；查詢讀的是叢集目前的狀態，用 `kubectl create` 直接建立、或用 `kubectl patch` 直接改過而沒寫進 manifest 的設定也列得出來                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| 等待成本       | 帶進：加上 readiness probe 之後，本篇的滾動更新從 1 秒變成 20 秒，部署的人要等新 Pod 逐一通過 readiness；換到的是更新期間沒有失敗的請求                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| 資源成本       | 帶進：改成 `Retain` 的 PV 在 PVC 刪除之後繼續佔著磁碟，要有人手動刪除；選擇拿掉 CPU 上限時，容器在負載高時用掉節點上空閒的 CPU，這些空閒的 CPU 不再留給同一個節點的其他 Pod；CPU 吃緊時，各容器依 `requests.cpu` 換算的權重分配，其他 Pod 仍分得到依它們 `requests` 的比例那一份                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| 財務成本       | 帶進：在依配置容量計費的雲端區塊儲存上，保留下來的磁碟區在被刪除之前持續被計費                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 協作成本       | 降低：每個工作負載用自己的 ServiceAccount 之後，誰有哪些權限寫在各自的 binding 上；同一個 namespace 裡新加的服務，不會繼承前一個服務的負責人為了消掉錯誤而綁給 `default` 的權限                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| 故障面與責任   | 失效方式不變：這些檢查不減少 Kubernetes 會壞的地方，節點故障、資料庫停機照樣發生。作用在找出預設值上：liveness 的逾時預設 1 秒、沒寫 readiness 時一律判成 ready、沒指定 ServiceAccount 時用 `default` 而且自動掛 token、動態 PV 沿用 `Delete` 回收政策，這幾個預設行為在導入時就被負責的人發現並判定，不到運行之後才出事。PV 被刪掉之後救不救得回來，這些檢查管不到，要靠備份                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |

## 延伸閱讀：在 apply 時擋下資源限制、probe、權限與儲存的寫法、單機叢集量不到的行為、同一套成本面向在其他技術上的專篇

本篇的查詢列出的是已經 apply 到叢集的寫法。API server 寫入物件之前檢查請求的 admission controller，能在 apply 的當下擋下這幾類寫法（例如拒絕把 `cluster-admin` 綁給 ServiceAccount 的 binding、拒絕沒有 readiness probe 的 Deployment）：內建的 Pod Security Admission（Pod 安全准入）依 Pod 的安全設定分級拒絕；本篇這幾類寫法要用 Kyverno、OPA Gatekeeper 這類政策引擎寫成拒絕規則。

本篇的實驗都在一台電腦上的 kind 叢集跑，節點實際故障這類單機叢集量不到的行為，與單機上量得到的行為的對照，在 [單機練習用的 Kubernetes：kind、k3d 與 minikube 的節點模擬方式、預設元件、主機連線與單機上量得到和量不到的行為](/backend/05-deployment-platform/vendors/kubernetes/local-practice-clusters/) 的〈單機上量得到與量不到的行為〉。

同一個知識成本換成 PostgreSQL 時，在 [PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限](/backend/01-database/vendors/postgresql/verify-ai-written-schema-and-sql/)：AI 產出的 schema 與查詢在開發資料上跑出正確結果，而金額的型別、時間欄位的時區、外鍵與報表條件的索引、表的擁有者與授權這幾類寫法要等資料量長大或權限被用到時才出錯，那篇寫出各自出錯的條件與找出它們的系統目錄查詢。成本面向換成其他幾個時，專篇列在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈延伸閱讀：框架套在個別技術上的專篇〉：CI pipeline 那一篇寫等待、財務與協作，SQLite 的備份與換機兩篇、PostgreSQL 的還原演練排程腳本那一篇寫重複與遺忘，長期上線主機的維護與單機練習用的 Kubernetes 那兩篇寫資源。
