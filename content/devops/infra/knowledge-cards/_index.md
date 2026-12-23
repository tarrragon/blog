---
title: "Infra 知識卡"
date: 2026-06-26
description: "基礎設施領域的核心術語與概念定義"
weight: 101
tags: ["infra", "knowledge-cards"]
aliases: ["/infra/knowledge-cards/"]
---

Infra 知識卡收錄基礎設施領域的核心術語。每張卡自包含、可獨立閱讀，讀者可以從任何一張卡進入、透過鄰卡連結導航到相關概念。

知識卡的職責是建立術語的語意錨點。教學模組負責情境推導與操作判斷標準，知識卡負責「這個詞是什麼、什麼時候會碰到、使用時要決定什麼」。兩者互相引用但各自完整。

PHP 執行模型的術語（SAPI、mod_php、PHP-FPM、OPcache）在 [PHP 知識卡](/programming/php/knowledge-cards/)。

## 卡片清單

| 卡片                                                                                                      | 說明                                                                                        |
| --------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| [ALB](/devops/infra/knowledge-cards/alb/)                                                                 | Application Load Balancer — 流量進入系統的第一站，負責 listener 路由、健康檢查與 TLS 終結   |
| [CIDR](/devops/infra/knowledge-cards/cidr/)                                                               | 用前綴長度表示 IP 地址範圍的表示法，決定 VPC 與 subnet 的地址空間大小                       |
| [CloudTrail](/devops/infra/knowledge-cards/cloudtrail/)                                                   | AWS 的 API 層稽核日誌服務，記錄誰在什麼時候對什麼資源做了什麼操作                           |
| [Drift](/devops/infra/knowledge-cards/drift/)                                                             | IaC 宣告的設定與雲端實際狀態之間的不一致，通常因為繞過 IaC 直接在 Console 改設定            |
| [ECS](/devops/infra/knowledge-cards/ecs/)                                                                 | AWS 受管容器編排服務，用 task definition 描述容器配置、由平台負責排程與健康管理             |
| [IAM](/devops/infra/knowledge-cards/iam/)                                                                 | 雲端平台的授權系統，回答「某個身分能不能對某個資源做某件事」                                |
| [IaC](/devops/infra/knowledge-cards/iac/)                                                                 | 用程式碼描述基礎設施的最終狀態，由工具負責收斂現實與描述的差異                              |
| [NAT Gateway](/devops/infra/knowledge-cards/nat/)                                                         | 讓 private subnet 的資源主動對外連線、同時不被外部入站觸及                                  |
| [OIDC Federation（OIDC 聯合）](/devops/infra/knowledge-cards/oidc/)                                       | 讓 CI/CD 平台用短期 token 取代長期 access key 存取雲端資源                                  |
| [Security Group](/devops/infra/knowledge-cards/security-group/)                                           | 掛在資源網卡層級的有狀態防火牆，逐埠決定哪些來源能連進這個資源                              |
| [State](/devops/infra/knowledge-cards/state/)                                                             | IaC 工具用來記錄每個納管資源在雲端真實樣貌的快照                                            |
| [Subnet](/devops/infra/knowledge-cards/subnet/)                                                           | VPC 內按可用區與暴露程度切出的子網段，決定資源有沒有通往網際網路的路徑                      |
| [VPC](/devops/infra/knowledge-cards/vpc/)                                                                 | 雲端帳號內的一塊邏輯隔離私有網段，是所有網路切分的起點與容器                                |
| [checkov](/devops/infra/knowledge-cards/checkov/)                                                         | IaC 靜態安全掃描工具，比對 HCL 裡的已知壞寫法與安全反模式                                   |
| [Deletion Protection](/devops/infra/knowledge-cards/deletion-protection/)                                 | 防止誤刪 stateful 資源的平台級保護機制，開啟後刪除需先顯式關閉保護                          |
| [Orphaned Resource（孤兒資源）](/devops/infra/knowledge-cards/orphaned-resource/)                         | 主機刪除或停用之後仍然存在、各自計費的磁碟、保留 IP、快照與網路元件                         |
| [Fargate](/devops/infra/knowledge-cards/fargate/)                                                         | AWS ECS 的無伺服器容器執行模式，不需管理 EC2 instance                                       |
| [Remote State Backend](/devops/infra/knowledge-cards/remote-state-backend/)                               | 團隊共享、有鎖、有加密的 state 存放機制                                                     |
| [Route Table](/devops/infra/knowledge-cards/route-table/)                                                 | subnet 的流量轉送規則，決定封包離開 subnet 後往哪走                                         |
| [SCP](/devops/infra/knowledge-cards/scp/)                                                                 | Organizations 層級的權限天花板，連管理員都越不過                                            |
| [Trust Policy](/devops/infra/knowledge-cards/trust-policy/)                                               | IAM role 的信任關係設定，控制誰能 assume 這個 role                                          |
| [Environment Separation（環境分離）](/devops/infra/knowledge-cards/environment-separation/)               | 把同一套基礎設施定義複製成多份隔離的執行實例，各有獨立 state 與故障半徑                     |
| [phpMyAdmin](/devops/infra/knowledge-cards/phpmyadmin/)                                                   | Web 介面的 MySQL / MariaDB 管理工具，無 SSH 環境的主要 DB 管理入口                          |
| [FileZilla](/devops/infra/knowledge-cards/filezilla/)                                                     | 跨平台 FTP/SFTP client，提供目錄同步瀏覽和檔案比較功能                                      |
| [cPanel](/devops/infra/knowledge-cards/cpanel/)                                                           | Web 主機管理面板，整合 PHP 版本切換、cron、email、SSL、備份的圖形介面                       |
| [CGI](/devops/infra/knowledge-cards/cgi/)                                                                 | web 伺服器為每個請求啟動一個外部程式、用環境變數與標準輸入輸出傳遞請求的介面                |
| [Apache MPM](/devops/infra/knowledge-cards/apache-mpm/)                                                   | Apache 用程序或執行緒處理並發連線的模組，決定能不能搭配 mod_php                             |
| [.htaccess](/devops/infra/knowledge-cards/htaccess/)                                                      | Apache 的目錄層級設定檔，控制 URL rewrite、存取權限、PHP 設定覆寫                           |
| [.env](/devops/infra/knowledge-cards/dotenv/)                                                             | 存放環境變數的純文字檔案，把機密值從程式碼分離出來                                          |
| [php.ini / .user.ini](/devops/infra/knowledge-cards/php-ini/)                                             | PHP 的執行期設定檔，控制記憶體上限、上傳大小、錯誤報告等 runtime 行為                       |
| [Composer](/devops/infra/knowledge-cards/composer/)                                                       | PHP 的套件管理工具，管理第三方依賴、版本鎖定與安全掃描                                      |
| [mysqldump](/devops/infra/knowledge-cards/mysqldump/)                                                     | MySQL/MariaDB 的 CLI 備份工具，把資料庫匯出成 SQL 純文字檔                                  |
| [Reverse Proxy](/devops/infra/knowledge-cards/reverse-proxy/)                                             | 代替後端服務接收外部請求的中介層，承擔 TLS 終結、負載平衡與路由分流                         |
| [動靜分離](/devops/infra/knowledge-cards/static-dynamic-separation/)                                      | 靜態資源直接回、動態請求才轉後端的入口層分流做法                                            |
| [Database Migration](/devops/infra/knowledge-cards/database-migration/)                                   | 用版本化的 SQL 腳本管理資料庫 schema 的變更歷程                                             |
| [Prometheus](/devops/infra/knowledge-cards/prometheus/)                                                   | 開源的 metrics 收集與告警系統，用 pull 模式從 target 拉取指標                               |
| [Grafana](/devops/infra/knowledge-cards/grafana/)                                                         | 開源的監控視覺化平台，從 Prometheus / Loki 等資料源建立 dashboard                           |
| [HashiCorp Vault](/devops/infra/knowledge-cards/vault/)                                                   | 機密管理系統，集中存放密碼與 API key，提供存取控制與稽核                                    |
| [Harbor](/devops/infra/knowledge-cards/harbor/)                                                           | 開源的 container image registry，支援映像掃描、RBAC、複製                                   |
| [Helm](/devops/infra/knowledge-cards/helm/)                                                               | Kubernetes 的套件管理工具，用 chart 打包一組 K8s 資源部署定義                               |
| [EC2](/devops/infra/knowledge-cards/ec2/)                                                                 | AWS 的虛擬機器服務，由 AMI、instance type、EBS、security group 與 IAM role 組成             |
| [AMI](/devops/infra/knowledge-cards/ami/)                                                                 | EC2 instance 的作業系統映像快照，從同一份 AMI 開出的 instance 起始狀態相同                  |
| [EBS](/devops/infra/knowledge-cards/ebs/)                                                                 | 掛在 instance 上的持久化區塊儲存，生命週期與 instance 獨立、支援 snapshot                   |
| [Identity-Aware Proxy（身分感知代理）](/devops/infra/knowledge-cards/identity-aware-proxy/)               | 依帳號身分決定是否替外部連線開到內部主機的代理服務，主機不必持有公開 IP                     |
| [Bastion Host（跳板機）](/devops/infra/knowledge-cards/bastion-host/)                                     | 放在公開網段、只負責轉接管理連線的主機，其他主機只接受來自它的 SSH                          |
| [SSH Certificate（SSH 憑證）](/devops/infra/knowledge-cards/ssh-certificate/)                             | SSH CA 簽發的短期使用者憑證，到期自動失效，主機只信任 CA 公鑰                               |
| [OS Login](/devops/infra/knowledge-cards/os-login/)                                                       | GCP 依 Google 帳號與 IAM role 決定 VM 登入與 sudo 權限的機制                                |
| [Service Account（服務帳號）](/devops/infra/knowledge-cards/service-account/)                             | 給程式使用的身分，權限分成「它能做什麼」與「誰能以它的身分行事」兩邊設定                    |
| [Serial Console（序列主控台）](/devops/infra/knowledge-cards/serial-console/)                             | 不經過主機作業系統的網路設定與 sshd 的救援登入路徑，管理通道斷掉時的備用入口                |
| [Availability Zone（可用區）](/devops/infra/knowledge-cards/availability-zone/)                           | 區域裡彼此隔離的資料中心，決定容量配額與主機能掛哪些磁碟                                    |
| [Fault Domain（故障域）](/devops/infra/knowledge-cards/fault-domain/)                                     | 可用區內部的一組實體硬體，讓同一個服務的主機不落在同一組硬體上                              |
| [Instance Metadata Service（實例中繼資料服務）](/devops/infra/knowledge-cards/instance-metadata-service/) | 主機查詢自己的設定與身分憑證的本機端點，第二版的存取驗證用來擋 SSRF                         |
| [Managed Instance Group（MIG，代管執行個體群組）](/devops/infra/knowledge-cards/managed-instance-group/)  | GCP 依 instance template 自動建立、修復、擴增與更新一組 VM，持久設定要寫進 template         |
| [Network Tag（GCP 網路標籤）](/devops/infra/knowledge-cards/network-tag/)                                 | 貼在 GCP VM 上、讓防火牆規則選出要套用的 VM 的標籤                                          |
| [SSH Host Key 與 known_hosts（主機金鑰）](/devops/infra/knowledge-cards/ssh-host-key/)                    | 主機向用戶端證明身分的金鑰，用戶端記在 known_hosts 比對，首次連線靠使用者確認指紋           |
| [S3](/devops/infra/knowledge-cards/s3/)                                                                   | 物件儲存服務，用 bucket + key 組織檔案，提供 versioning、加密與 lifecycle                   |
| [RDS](/devops/infra/knowledge-cards/rds/)                                                                 | 受管關聯式資料庫服務，代管備份、更新與 failover                                             |
| [MySQL](/devops/infra/knowledge-cards/mysql/)                                                             | 最廣泛使用的開源關聯式資料庫，大版本升級帶認證方式與查詢行為的破壞性變更                    |
| [nginx](/devops/infra/knowledge-cards/nginx/)                                                             | 高效能 Web Server 與 Reverse Proxy，用集中設定檔取代分散在目錄裡的設定                      |
| [DNS](/devops/infra/knowledge-cards/dns/)                                                                 | 把域名轉成 IP 的系統，以及 A record、CNAME、NS 與 TTL 各自的角色                            |
| [SSL / TLS](/devops/infra/knowledge-cards/ssl-tls/)                                                       | 加密 client 與 server 通訊的協定，決定 HTTPS 能否成立                                       |
| [SSH](/devops/infra/knowledge-cards/ssh/)                                                                 | 加密的遠端 shell 連線，它的有無決定整條 CLI 工具鏈能不能用                                  |
| [FTP](/devops/infra/knowledge-cards/ftp/)                                                                 | 檔案傳輸協定，無 SSH 環境的主要檔案管理方式，SFTP 與 FTPS 是加密變體                        |
| [cron](/devops/infra/knowledge-cards/cron/)                                                               | 按時間表自動執行指令的排程系統，接手維運時要先盤點既有 job                                  |
| [HCL](/devops/infra/knowledge-cards/hcl/)                                                                 | Terraform 的宣告式設定語言，用 resource block 描述目標狀態                                  |
| [terraform plan / apply](/devops/infra/knowledge-cards/terraform-plan-apply/)                             | IaC 的兩個核心操作：plan 只產出差異報告、apply 才執行差異                                   |
| [CDN（內容遞送網路）](/devops/infra/knowledge-cards/cdn/)                                                 | 代替源站接收連線、在邊緣快取與過濾的機房網路，經由它的請求在源站看來來自 CDN 的位址         |
| [DNAT（目的位址轉換）](/devops/infra/knowledge-cards/dnat/)                                               | 改寫入站封包目的地的動作，Docker 發佈的連接埠經由它繞過寫在 input 路徑上的主機防火牆        |
| [conntrack（連線追蹤）](/devops/infra/knowledge-cards/conntrack/)                                         | 核心記錄每條連線狀態與位址轉換對應的表，有狀態防火牆與比對原始連接埠都靠它                  |
| [Network Namespace（網路命名空間）](/devops/infra/knowledge-cards/network-namespace/)                     | 核心切出的獨立網路環境，容器的網路隔離與在一台主機上模擬不同來源都用它                      |
| [DOCKER-USER（Docker 留給使用者的轉送規則鏈）](/devops/infra/knowledge-cards/docker-user/)                | 發佈的連接埠在轉送路徑上第一個能寫限制的位置，存續依防火牆而異                              |
| [Userland Proxy（使用者空間的連接埠轉送程式）](/devops/infra/knowledge-cards/userland-proxy/)             | 在主機上接聽再轉進容器的程式，入站規則管得到、容器看不到真實來源                            |
| [TOML](/devops/infra/knowledge-cards/toml/)                                                               | 型別由寫法決定、可寫註解、用表頭分組的設定檔格式，1.0 與 1.1 的解析器支援範圍不同           |
| [YAML](/devops/infra/knowledge-cards/yaml/)                                                               | 用縮排表示結構的資料格式，不加引號的值由解析器依 YAML 1.1 或 1.2 的規則推測型別             |
| [Configuration Management（組態管理）](/devops/infra/knowledge-cards/configuration-management/)           | 把一群主機內部的套件、設定檔與服務寫成宣告再套用；inventory 的分層與合併規則、跟 IaC 的分界 |
| [VNIC（虛擬網路卡）](/devops/infra/knowledge-cards/vnic/)                                                 | 主機接上虛擬網路的網卡，私有 IP 與網卡層的防火牆規則掛在它上面，主機重建時跟著換新          |
| [CGNAT（電信業者級 NAT）](/devops/infra/knowledge-cards/cgnat/)                                           | 電信業者讓多戶共用一個公開 IPv4 位址的位址轉換，家用主機在它後面時連接埠轉送沒有作用        |
| [Mesh VPN（網狀 VPN）](/devops/infra/knowledge-cards/mesh-vpn/)                                           | 每台裝置裝用戶端、裝置之間各自加密互連的 VPN，加入網路之後預設全部互通                      |
| [Authoritative Resource（權威資源）](/devops/infra/knowledge-cards/authoritative-resource/)               | 宣告內容等於某個範圍完整清單的 IaC 資源，範圍裡多出來的規則、政策或成員由 apply 移除        |
| [Unmanaged Resource（未納管資源）](/devops/infra/knowledge-cards/unmanaged-resource/)                     | 雲端上存在而沒有登記在 State 裡的資源，被新建、修改或刪除時 plan 都不列                     |
| [terraform import](/devops/infra/knowledge-cards/terraform-import/)                                       | 把雲端上既有的資源登記進 State，指令與 import 區塊兩種寫法，以及匯入後零變更不涵蓋的範圍    |
