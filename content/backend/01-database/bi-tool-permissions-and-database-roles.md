---
title: "1.22 給不寫 SQL 的人看資料：BI 工具的權限、資料庫唯讀角色與兩者的分工"
slug: "bi-tool-permissions-and-database-roles"
date: 2026-12-08
description: "營運、客服這些不寫 SQL 的人經由商業智慧（BI）工具讀 PostgreSQL 時，讀得到的表與欄、自己組查詢與寫 SQL 的權限、存好的查詢、下載與查詢的執行時間，各自由資料庫角色還是 BI 工具的群組權限限制；Metabase 開源版接 PostgreSQL 17 實跑的結果，包括存好的查詢讓沒有查詢權限的人讀到另一條 Metabase 連線的資料、下載設定在開源版不生效、在查詢前加 SET 改掉的 statement_timeout 經由連線池作用到其他人的查詢；開源版補上這些缺口的做法：依讀者群分連線與存放查詢的 collection、從資料庫端取消執行太久的查詢、連到唯讀副本，以及付費版 impersonation 能取代依讀者群分連線、取代不了逾時與取消的部分；Metabase 自己保存的連線密碼、查詢結果快取與只存在介面裡的權限設定，以及 BI 工具降低與帶進的成本"
weight: 22
tags: ["backend", "database", "postgresql", "security", "bi", "metabase", "cost"]
---

這篇整理在 PostgreSQL 前面架一個商業智慧（Business Intelligence，BI）工具、讓營運與客服這些不寫 SQL 的人自己看資料時，各項限制要放在資料庫還是 BI 工具裡。開頭是不寫 SQL 的人等工程師查資料的時間，也就是 BI 工具降低的可見性成本。接著寫 BI 工具用一組共用的資料庫帳號連線時（Metabase 開源版就是這樣），資料庫角色與 BI 工具的群組權限各自管哪幾項限制、各自防得住誰。然後是用 Metabase 開源版接 PostgreSQL 17 實跑的結果：資料庫角色沒授權的表、只能用圖形介面組查詢的群組讀到存好的 SQL 與另一條 Metabase 連線的資料、下載設定在開源版不生效，以及能寫 SQL 的人在查詢前加 `SET` 改掉的逾時經由連線池（Connection Pool）作用到別人的查詢。再來是 Metabase 開源版補上這些缺口的做法：依讀者群分連線與 collection（Metabase 放存好的查詢與儀表板的資料夾）、下載的處理、從資料庫端取消執行太久的查詢、連到唯讀副本，以及付費版 impersonation（依使用者切換資料庫角色）能取代與取代不了哪幾項。之後是 Metabase 自己的應用程式資料庫保存的連線密碼、查詢結果快取與只存在介面裡的權限設定。最後依成本面向寫 BI 工具降低與帶進的成本。

實跑的環境是 Metabase v0.65.9 開源版（官方的 Docker 映像檔，在 macOS 的 OrbStack 上執行）與 Homebrew 安裝的 PostgreSQL 17.12；付費版（Pro、Enterprise）的功能沒有實跑，寫到時引 Metabase 官方文件並標明。資料庫角色與檢視表的做法沿用 [1.21 資安、權限與合規決定的資料表設計：軟刪除與唯一約束、多租戶子表與列級安全性、RBAC 與非同步任務複查、存取憑證撤銷與優先序、個資分離與不可變稽核、角色預設權限與逾時護欄](/backend/01-database/security-and-compliance-schema-decisions/)（下文稱 1.21）：個資拆進獨立的表，分析用的唯讀角色只拿到拆表後不含個資的主表，或受控檢視表（只投影不含個資的欄位的檢視表，唯讀角色只讀它、不讀原表）的 `SELECT`，以及設在登入帳號上的 `statement_timeout`，各自的設計理由在 1.21 的〈個資分離、受控檢視表與唯附寫稽核的衝突化解〉與〈角色層的預設權限與資源逾時護欄〉。角色與 `GRANT` 的授權單位在 [SQL.16 SQL 的權限模型：角色、GRANT 的授權單位與最小權限](/backend/01-database/sql/privilege-model/)。BI 工具之間的比較、資料倉儲與 ETL、單一登入（SSO）的設定、儀表板的設計，以及證明誰讀過哪些資料的稽核紀錄不在這篇；稽核表的設計在 1.21 的〈個資分離、受控檢視表與唯附寫稽核的衝突化解〉。

## 不寫 SQL 的人等工程師查資料的時間：BI 工具降低的可見性成本

可見性成本是需要知道系統狀態的人，從想知道到知道之間花的時間，定義在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/)（下文稱成本框架）的〈可見性成本：看出系統現在處在什麼狀態〉。資料庫裡的業務資料也是一種狀態：營運要知道這週的退款金額、客服要找一位顧客的聯絡電話時，不寫 SQL 的人要請工程師查，工程師寫一條查詢、把結果貼回去，這段時間的長短取決於工程師手上的工作。問一次就等一次，營運詢問的次數因此變少；退款比例在某一天突然升高，要等到下一次有人問起才被發現。

BI 工具用兩種做法縮短這段等待。工程師或分析師寫一次查詢、存在工具裡（Metabase 把存好的查詢叫 question），營運之後自己打開就看得到最新的結果；營運也可以用圖形介面組查詢（Metabase 的 query builder：在介面上選表、篩選與分組，由工具產生 SQL），不必等任何人。這段縮短的時間是讓更多人讀資料換來的：讀資料的人從幾位工程師擴大到整個營運與客服團隊，而在 Metabase 開源版裡，他們都經由同一組資料庫帳號讀資料。

## 資料庫角色與 BI 工具權限的分工：連線帳號、Metabase 開源版的權限項目與各項限制設在哪一層

Metabase 的每一條資料庫連線只存一組資料庫帳號，工具裡每一個使用者的查詢都用那組帳號送出。這裡的資料庫連線是 Metabase 裡的一項設定（介面上稱為一個 database，下文簡稱連線），記著主機、帳號與密碼，存在 Metabase 自己的應用程式資料庫（application database：存 Metabase 的使用者、權限與連線設定的那個資料庫，跟訂單服務的資料庫是兩個資料庫）裡。PostgreSQL 為每個用戶端各開一條連線，這種連線下文稱後端連線（backend connection），一條後端連線對應一個 `pg_backend_pid()`；Metabase 的一條連線底下，同時會有好幾條後端連線。

實跑時在 PostgreSQL 對 `bi_login` 開了語句紀錄，用來觀察 Metabase 送出什麼。執行 `ALTER ROLE bi_login SET log_statement = 'all'` 之後，PostgreSQL 把這個帳號送出的每一句都寫進紀錄（預設是 `none`，一般的語句不記錄；PostgreSQL 文件〈What to Log〉沒有說明這個預設值服務的情境，從機制推論，不記錄讓紀錄檔不隨查詢量增長，也不把語句裡的值寫進紀錄）；`log_line_prefix` 加上 `user=%u app=%a`，讓每一行帶著登入帳號與用戶端程式名（預設是 `'%m [%p] '`，只有時間與程序編號）。營運用圖形介面組了一條查詢、分析師寫了一條 SQL，兩筆在紀錄裡是這樣（時間與 `application_name` 裡的實例代號省略）：

```text
[94847] user=bi_login app=Metabase v0.65.9 [e1b84d20-…] LOG:  execute <unnamed>: -- Metabase:: userID: 2 queryType: MBQL queryHash: d83c837a…
	SELECT "shop"."orders"."status" AS "status", COUNT(*) AS "count" FROM "shop"."orders" GROUP BY "shop"."orders"."status" ORDER BY "shop"."orders"."status" ASC
[95089] user=bi_login app=Metabase v0.65.9 [e1b84d20-…] LOG:  execute <unnamed>: -- Metabase:: userID: 3 queryType: native queryHash: a3dd8114…
	SELECT current_setting('statement_timeout'), pg_backend_pid()
```

兩筆的角色都是 `bi_login`。`queryType: MBQL` 是圖形介面組出的查詢（MBQL 是 Metabase 內部表示這類查詢的格式，送到資料庫之前轉成 SQL），`native` 是使用者自己寫的 SQL。送出查詢的人只出現在 Metabase 加在 SQL 前面的註解裡，而且是 Metabase 內部的使用者編號（`userID: 2`），要對回 Metabase 的使用者清單才知道是誰，也只有開了語句紀錄時才留得下來。所以資料庫角色決定的是經由這條連線讀得到的範圍，這個範圍對工具裡的每一個人一起生效，包括 Metabase 的管理員；BI 工具的管理員在這個範圍裡面，再依群組分配權限。

Metabase 開源版的權限以「群組 × 連線」為單位設定。各項的名稱與開源版能設的值如下，取自 Metabase 文件〈Data permissions〉與〈Collection permissions〉，實跑時權限設定 API 的回應與文件一致：

- **Create queries**：這個群組在這條連線上可以用哪些方式自己組查詢。值由寬到窄是 Query builder and native（圖形介面與 SQL 都可以）、Query builder only（只能用圖形介面）、No；另有 Granular，依 schema 或表各自設 Query builder only 或 No，SQL 只能以整條連線為單位開放。
- **View data**：這個群組讀得到這條連線上的哪些資料。開源版固定是 Can view；把某些表設成 Blocked、依使用者過濾列與欄（Row and column security）、改用使用者自己的資料庫角色（Impersonated）都只在付費版。
- **Download results**：這個群組可以下載哪些查詢結果、最多幾列，文件寫明只在付費版。
- **collection 權限**：collection 是 Metabase 放存好的查詢與儀表板的資料夾，權限有 Curate（可以新增與修改裡面的項目）、View 與 No access。

Create queries 與下載的預設值依群組而定。All Users 是每個使用者都屬於的群組，實跑時它在每一條連線上都是 Query builder and native、下載不限制（API 的值是 `full`）。新建的群組，〈Data permissions〉寫明它在建立的當下，Create queries 與下載取 All Users 在那條連線上的等級：All Users 維持預設時，新群組也是這兩個值；All Users 的 Create queries 改成 No 之後，新群組的 Create queries 也是 No。這是建立當下取一次值；各群組的設定各自存放，之後再改 All Users，已建立的群組自己那一格的值不變，一個人實際拿到的權限另照群組取最寬算。文件沒有說明 All Users 這個預設值服務的情境；從預設值推論，它讓每個登入的人一加入就能查詢與寫 SQL，適合用 Metabase 的人都可以讀到連線帳號讀得到的全部資料的情形，例如只有幾位工程師在用時。

群組的權限取最寬：一個人屬於幾個群組時，拿到的是這些群組裡最寬的那一組（〈Permissions introduction〉：「If a person is in multiple groups, they will have the most permissive access granted to them across all of their groups.」），而每個人都屬於 All Users。實跑時先讓 All Users 在 `bi_login` 那條連線維持 Query builder and native，營運群組只給 Query builder only，營運的使用者照樣送得出 SQL（`SELECT current_user` 回 `bi_login`）；把 All Users 的 Create queries 設成 No 之後，同一條 SQL 被 Metabase 擋下，回 HTTP 403 與 `You do not have permissions to run this query.`。所以 All Users 的 Create queries 是 No 時，其他群組的設定才生效：All Users 比它們寬時，取最寬會讓 All Users 的值蓋過它們；〈Data permissions〉寫的開源版做法也是這樣：「On the open-source version, set the All Users group's Create queries permission to No, and use collection permissions to control which questions and dashboards people can see.」

下表列出讀資料時要限制的幾件事，各自設在哪一層、Metabase 開源版的支援情形與防得住哪些人；依使用者不同的列與欄是付費版的功能、沒有實跑，其餘各列的實跑結果在〈各項限制在 Metabase 開源版接 PostgreSQL 17 上的實際行為：連線帳號沒有授權的表、存好的查詢、下載、查詢的執行時間〉底下的各小節：

| 限制                   | 設在哪一層                                                                      | Metabase 開源版      | 防得住誰                                                                                                                                                                                                                                                                                                                                     |
| ---------------------- | ------------------------------------------------------------------------------- | -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 讀得到的表與欄         | 資料庫角色：`GRANT`、受控檢視表                                                 | 做得到（設在資料庫） | 經由這條連線的每一個人，包括 Metabase 的管理員與能寫 SQL 的人；開了查詢結果快取時，收窄資料庫角色的授權之前快取下來的結果，在過期之前照樣由 Metabase 回給讀者，不經過資料庫角色；篩選器的候選值另有一份預設就開著的掃描快取（見〈BI 工具自己保存的資料〉）                                                                                   |
| 自己組查詢與寫 SQL     | BI 工具：Create queries                                                         | 做得到               | 一個人實際拿到的，是他所屬的群組（含 All Users）在這條連線上最寬的那一級；每個群組都設成要給他的那一級或更窄時，防得住他在 BI 工具介面裡多拿權限；拿到連線帳號密碼、直接連資料庫的人不受這一項限制                                                                                                                                           |
| 存好的查詢的讀者       | BI 工具：collection 權限                                                        | 做得到               | 防得住看不到這個 collection 的人在 Metabase 介面裡讀它；看得到的人讀得到裡面每個查詢的結果與 SQL 原文，不論他在這份查詢用的那條連線上的 Create queries 是什麼，也能把它設成通知（alert）寄出結果（見〈Metabase 開源版補上各項限制的缺口：依讀者群分連線與 collection、下載的處理、從資料庫端取消執行太久的查詢、連到唯讀副本〉的下載那一項） |
| 依使用者不同的列與欄   | 付費版：Row and column security、Impersonated；開源版的代替做法是依讀者群分連線 | 沒有這項設定         | 開源版裡，同一條連線上的每一個人讀到同一組列與欄                                                                                                                                                                                                                                                                                             |
| 下載查詢結果           | 付費版：Download results                                                        | 設定被接受而不生效   | 開源版裡，看得到結果的人都下載得到                                                                                                                                                                                                                                                                                                           |
| 一條查詢的執行時間上限 | 資料庫角色：`statement_timeout`                                                 | 做得到（設在資料庫） | 只能用圖形介面組查詢的人；能寫 SQL 的人改得掉：用 `SET` 改的值留在連線池的後端連線上，作用到之後借用那條後端連線的其他人；用 `ALTER ROLE` 改自己帳號的預設值時，作用到這組帳號之後每一條新的後端連線                                                                                                                                         |

## 各項限制在 Metabase 開源版接 PostgreSQL 17 上的實際行為：連線帳號沒有授權的表、存好的查詢、下載、查詢的執行時間

實跑用的是一個訂單服務的資料庫：`shop.orders` 三百萬筆、`shop.customers` 五萬筆，姓名、Email 與電話照 1.21〈個資分離、受控檢視表與唯附寫稽核的衝突化解〉的做法拆進 `shop.customer_pii`。不含個資的兩張表授權給分析用的唯讀角色 `bi_readonly`，Metabase 用的登入帳號 `bi_login` 繼承這個角色，逾時設在登入帳號上：

```sql
CREATE ROLE bi_readonly NOLOGIN;
GRANT USAGE ON SCHEMA shop TO bi_readonly;
GRANT SELECT ON shop.customers, shop.orders TO bi_readonly;
CREATE ROLE bi_login LOGIN PASSWORD '<bi_login 的密碼>' IN ROLE bi_readonly;
ALTER ROLE bi_login SET statement_timeout = '1s';
```

`bi_readonly` 不能登入，只用來收授權；之後要替另一群讀者另開一組登入帳號時，用 `IN ROLE bi_readonly` 就拿到同一組授權，不必再逐表 `GRANT`。PostgreSQL 取消執行超過 `statement_timeout` 的查詢；這個參數的預設值是 0，也就是不限制（PostgreSQL 文件〈Client Connection Defaults〉）。同一份文件寫「Setting statement_timeout in postgresql.conf is not recommended because it would affect all sessions.」：設在全域時每一條後端連線都受限，執行很久的批次與維護作業也會被取消；依這句推論，不限制的預設值服務的就是這些作業，要限制的帳號各自設。在 BI 的登入帳號上設逾時，要防的是一條報表查詢長時間佔著資料庫的 CPU 與磁碟讀取，讓同一個資料庫上訂單服務的請求跟著變慢。這裡設成 1 秒是配合這台機器上的實驗：一條依分鐘分組、計算不重複顧客數的查詢，用 `psql` 量要 1.48 秒，設 1 秒它就會逾時。正式環境的門檻要依報表查詢實際的耗時量測決定，並把 Metabase 自己用同一組帳號跑的同步與掃描（sync、scan）查詢算進去（〈Impersonation permissions〉寫明連線帳號要負責同步與掃描；〈Syncing and scanning databases〉的掃描查詢對欄位做分組取值；這兩種查詢的耗時沒有實測），門檻過短與過長各自的後果寫在 1.21 的〈角色層的預設權限與資源逾時護欄〉。

Metabase 裡的實驗設定是兩個群組、一個 collection 與一條客服用的連線。營運群組在 `bi_login` 這條連線上的 Create queries 是 Query builder only，分析師群組是 Query builder and native，All Users 改成 No。collection「營運報表」給營運 View（只讀）、給分析師 Curate（要在裡面存查詢）；〈Collection permissions〉與〈Permissions introduction〉沒有寫各群組在 collection 上的預設權限，只寫新的子 collection 繼承上一層的權限，以及 All Users 要先擋下、再授權給其他群組。客服用的連線另用一組帳號 `bi_support_login`，它只讀得到一個含姓名與電話的檢視表 `shop.v_support_contact`，營運在這條連線上的 Create queries 是 No。

### 連線帳號沒有授權的表：Metabase 的同步、寫 SQL 時的錯誤與各自擋下的對象

Metabase 裡列出的表與欄位，來自它加入一條連線時用連線帳號做的掃描（sync），所以連線帳號沒有授權的表不會出現在 Metabase 裡。實跑時管理員、分析師與營運在這條連線上看到的都只有 `shop.customers` 與 `shop.orders`，圖形介面的選表清單裡沒有 `bi_login` 讀不到的 `shop.customer_pii`。分析師直接寫 SQL 去讀它，錯誤來自 PostgreSQL：

```text
SELECT email FROM shop.customer_pii LIMIT 3
→ ERROR: permission denied for table customer_pii
```

同一條 SQL 由營運送出時，錯誤來自 Metabase：`You do not have permissions to run this query.`（HTTP 403），查詢沒有送到資料庫。Metabase 與 PostgreSQL 擋下的是不同的人：Metabase 回 403，擋的是在介面上沒有 SQL 權限的人；PostgreSQL 回 permission denied，擋的是每一個經由 `bi_login` 送查詢的人，包括有 SQL 權限的分析師與 Metabase 的管理員。個資這類任何人都不該經由 BI 工具讀到的資料，因此只能靠資料庫角色擋下；Metabase 文件〈Database users, roles, and privileges〉同樣建議替 Metabase 建專用的唯讀帳號，只把分析用得到的表授權給它。

### 存好的查詢：collection 權限、SQL 原文與另一條連線的資料

collection 權限管的是存好的查詢：Metabase 依 collection 權限決定誰讀得到一份存好的查詢，不比對讀的人在那條連線上的 Create queries。實跑時分析師在「營運報表」存了一條 SQL 查詢（各狀態的訂單金額），營運打開它，結果照常顯示，查詢的定義裡帶著完整的 SQL 原文。〈Collection permissions〉寫明 View 權限包含每個項目的查詢定義，SQL 查詢的原文也在內；所以寫進 SQL 的表名、欄位名與篩選條件，看得到那個 collection 的人都讀得到。分析師為了追一位顧客的問題，把他的 Email 寫進 `WHERE` 條件時，即使查詢結果不含 Email，那個值也跟著 SQL 原文給了看得到這個 collection 的人；之後把 SQL 改掉，舊版仍存在 Metabase 的修訂紀錄（History）裡（依機制，沒有實跑）。

讀客服連線的查詢存進營運看得到的 collection 時，營運讀到他自己的連線讀不到的資料。管理員把一條讀客服名單（`shop.v_support_contact`）的查詢存進「營運報表」之後，營運打開它，讀到顧客的姓名與電話，下載 CSV 也成功。營運不能在客服的連線上自己組查詢，卻讀得到別人存在他看得到的 collection 裡的結果；開源版的 View data 固定是 Can view，所以這件事在開源版只能靠查詢存放的位置控制。在開源版，一份存好的查詢有哪些人讀得到，由它放在哪一個 collection 決定；資料庫角色決定的是這份查詢用的那條連線讀得到哪些資料。

### 下載與 View data：開源版對這兩項付費版設定的處理方式

開源版限制不了下載，實跑結果跟〈Data permissions〉寫的「Download permissions are only available on Pro and Enterprise plans.」一致。實跑時用權限設定的 API 把 All Users 與營運在每條連線上的下載都設成 none，Metabase 回應成功，API 之後回傳的權限設定裡也沒有了下載這一項；接著營運下載「各狀態的訂單金額」與客服名單這兩條存好的查詢的 CSV，兩次都成功，客服名單的 CSV 裡有姓名與電話。用同一個 API 把營運的 View data 設成 Blocked 時，Metabase 直接拒絕，回 HTTP 402：`The blocked permissions functionality is only enabled if you have a premium token with the advanced-permissions feature.`。兩項都是付費版功能，開源版對它們的處理卻不同：Blocked 被拒絕，設定的人當場知道沒有生效；下載的設定被接受，從回應看不出它不生效，要像這次一樣用另一個帳號實際下載一次才知道。

下載的限制本身只管得到下載這個動作：看得到結果的人，仍然可以把畫面上的表格複製或截圖。在開源版，看得到結果的人都拿得到那份資料，處理方式寫在〈Metabase 開源版補上各項限制的缺口：依讀者群分連線與 collection、下載的處理、從資料庫端取消執行太久的查詢、連到唯讀副本〉的下載那一項。

### 查詢的執行時間：statement_timeout、在查詢前加 SET 與 Metabase 的連線池

`bi_login` 的 `statement_timeout` 擋得住營運：營運用圖形介面組出那條依分鐘分組的查詢，Metabase 顯示 `ERROR: canceling statement due to statement timeout`。這個 1 秒是用 `ALTER ROLE` 設在 `bi_login` 上的預設值。PostgreSQL 在每一條新的後端連線開始時套用它；後端連線裡執行 `SET` 之後，PostgreSQL 改用 `SET` 的值。設定的這幾層由誰蓋過誰，寫在 GUC（PostgreSQL 的設定參數）知識卡的逐層覆蓋。`statement_timeout` 在 `pg_settings` 的 `context` 是 `user`，也就是一般角色就能在自己的後端連線裡改的那一級。

一條報表查詢被 1 秒的逾時擋下、寫 SQL 的人想讓它跑完時，在查詢前加一句 `SET` 就能拿掉逾時。實跑時分析師在 Metabase 的 SQL 編輯器送出 `SET statement_timeout = 0; SELECT 1`，Metabase 回報失敗：`Select statement did not produce a ResultSet for native query`。PostgreSQL 的紀錄裡看得到實際執行的順序：

```text
[95089] user=bi_login … LOG:  execute <unnamed>: -- Metabase:: userID: 3 queryType: native queryHash: 4bb0dcf6…
	SET statement_timeout = 0
[95089] user=bi_login … LOG:  execute <unnamed>:  SELECT 1
```

PostgreSQL 的 JDBC 驅動把兩句拆成兩次執行，後端連線處在自動提交（autocommit）模式，所以 `SET statement_timeout = 0` 先執行完並生效，Metabase 是在拿到 `SET` 那一句的回應、發現 `SET` 那一句沒有查詢結果時才報錯。之後在同一條後端連線（同一個 `pg_backend_pid()`，95089）上讀回 `statement_timeout`，值是 `0`。分析師改送一句 `SELECT set_config('statement_timeout', '0', false)` 時，PostgreSQL 同樣把設定留在後端連線上（第三個引數 `false` 讓設定作用到整條後端連線，`true` 只作用到這筆交易結束），而且 Metabase 回報成功。

設定留在後端連線上，受影響的就不只分析師。Metabase 替每一條連線維持一個連線池，工具裡所有使用者的查詢輪流借用池裡的後端連線；紀錄裡 Metabase 在每次查詢前後只送 `SET SESSION CHARACTERISTICS AS TRANSACTION ISOLATION LEVEL …`，不把其他設定改回預設。實跑時分析師改掉逾時之後，營運再跑同一條依分鐘分組的查詢三次，三次都跑完（1243、1468、1284 毫秒），沒有一次被 1 秒擋下。分析師與營運兩邊都看不到這件事：送出 `SET …; SELECT` 的分析師看到的是 Metabase 回報失敗，會以為設定沒有生效；營運的查詢只是不再被取消，營運沒有任何錯誤可看。GUC 知識卡寫的是 Transaction Pooling 下，`SET` 改掉的值留在後端連線上，下一個拿到這條後端連線的用戶端沿用它；這次的實跑顯示 Metabase 自己的連線池也是這樣。所以角色層的逾時防得住只能用圖形介面組查詢的群組，防不住在 BI 介面裡能寫 SQL 的群組；能寫 SQL 的群組裡任何一個人改掉的值，會讓同一條 Metabase 連線上、之後借到那條後端連線的其他人的查詢也不再受逾時限制。

寫 SQL 的人還有一條路，改掉的範圍更大：一般角色可以用 `ALTER ROLE` 改自己帳號的預設值（PostgreSQL 文件〈ALTER ROLE〉：「Ordinary roles can only set defaults for themselves.」）；經由 Metabase 送出時，「自己」就是共用的連線帳號 `bi_login`。在 `bi_login` 的連線上送出 `ALTER ROLE bi_login SET statement_timeout = 0` 之後，這組帳號之後每一條新的後端連線都沒有逾時，重啟 Metabase 或換掉連線池也一樣；角色上目前的預設值要從 `pg_db_role_setting` 查。同一份文件也寫一般角色能改自己的密碼，所以寫 SQL 的人改得掉這組帳號的密碼，共用這組帳號的 Metabase 連線都會連不上。這兩項依文件，沒有實跑。1.21〈角色層的預設權限與資源逾時護欄〉的 `USERSET` 那一項寫的是同一個邊界；那一項另外寫了在 PgBouncer 的交易模式下，要單次放寬逾時時改用交易內的 `SET LOCAL`。

## Metabase 開源版補上各項限制的缺口：依讀者群分連線與 collection、下載的處理、從資料庫端取消執行太久的查詢、連到唯讀副本

Metabase 開源版的缺口，有幾項可以用付費版的功能補上，有幾項付費版也照樣要另外處理。依讀者群分連線代替付費版依使用者切換資料庫角色；依讀者群分 collection 與下載的處理，代替付費版的 View data 與 Download results 設定；從資料庫端取消執行太久的查詢與連到唯讀副本，補的是逾時被拿掉之後的執行時間上限與資源爭用，用了付費版照樣需要。依讀者群分連線在付費版也還用得到：逾時與從資料庫端取消都依登入帳號，要讓不同讀者群有不同的門檻，仍要各用一組登入帳號。

付費版的 impersonation 讓每個使用者讀得到的範圍由他對應的資料庫角色決定：Metabase 依使用者的屬性，在執行查詢之前對後端連線送 `SET ROLE`，換成那個使用者對應的資料庫角色（Metabase 文件〈Impersonation permissions〉）。這裡的 impersonation 是 Metabase 切換資料庫角色，跟客服用使用者的身分登入後台的代登入不是同一件事。文件同時寫了 impersonation 的條件：連線帳號要讀得到每一個群組需要的資料加起來的範圍；只要有一個群組在某一條連線上用了 impersonation，非管理員在那條連線上只能送單一一句 `SELECT`，`set_config`、`pg_sleep`、`SET ROLE` 這類呼叫會被拒絕；Metabase 的管理員可以送單一一句非 `SELECT` 的語句；包括管理員在內，沒有人能送分號隔開的多句。`SET` 與 `set_config` 都不是單一一句 `SELECT`，所以非管理員在這條連線上改不掉逾時；Metabase 的管理員仍送得出單一一句 `SET` 或 `ALTER ROLE`。

impersonation 也不讓各角色有各自的逾時。PostgreSQL 的 `SET ROLE` 不套用寫在角色上的設定（PostgreSQL 文件〈ALTER ROLE〉：「Role-specific variable settings take effect only at login; SET ROLE and SET SESSION AUTHORIZATION do not process role-specific variable settings.」）。所以 Metabase 換成某個使用者的角色之後，那個角色上即使設了 `statement_timeout` 也不生效，逾時仍是登入帳號的值。這兩段依文件，付費版沒有實跑。

**依讀者群分連線**：客服一條連線，帳號只拿到客服用的檢視表的 `SELECT`；營運一條連線，帳號只拿到不含個資的表；寫 SQL 的分析師再一條。實跑時替分析師另建 `bi_analyst_login`（同樣 `IN ROLE bi_readonly`、逾時 1 秒），在 Metabase 加一條用它的連線，分析師只在這條連線上有 Query builder and native，在 `bi_login` 那條改成 No。分析師在自己的連線上 `SET statement_timeout = 0` 之後，營運在 `bi_login` 上跑同一條慢查詢兩次，兩次都被 1 秒擋下：兩條連線用的是不同的資料庫帳號，Metabase 也替每一條連線各開一個連線池，分析師改掉的設定只留在他那條連線的池裡的後端連線上；他改用 `ALTER ROLE` 改自己帳號的預設值時，改到的也只有 `bi_analyst_login`。每一條連線的池最多開 15 條後端連線（環境變數 `MB_JDBC_DATA_WAREHOUSE_MAX_CONNECTION_POOL_SIZE` 的預設值），所以分連線也讓一群讀者的慢查詢佔不到別群的後端連線。Metabase 與 PostgreSQL 之間還有 PgBouncer 這類連線池代理（Connection Pooler）時，PgBouncer 依資料庫帳號與資料庫分池。PgBouncer 預設的 session 模式，在用戶端斷線、把後端連線放回池裡時執行 `DISCARD ALL`，清掉 `SET` 的值；transaction 模式不執行（PgBouncer 文件的 `pool_mode` 與 `server_reset_query`）。所以在 transaction 模式下，兩條 Metabase 連線共用同一組帳號時，`SET` 改掉的值會留在 PgBouncer 的後端連線上，被另一群讀者的查詢借到；`ALTER ROLE` 改的預設值存在帳號上，不論哪一種模式，這組帳號的每一條新的後端連線都套用它。這兩件事都靠每一群讀者用不同的資料庫帳號隔開（依文件與分池方式推論，沒有實跑）。依讀者群分連線之後，每一群讀者自己組的查詢讀得到的範圍由各自的資料庫角色決定，寫 SQL 的群組改掉的設定也不會作用到別的群組；存好的查詢由誰讀得到，仍然看它放在哪個 collection。代價是帳號與連線的數目跟著讀者群增加，每一組都要授權、輪換密碼，之後新增的表也要記得授權給對應的角色（預設權限的設法在 1.21〈角色層的預設權限與資源逾時護欄〉）；一份存好的查詢屬於一條連線，同一份報表要給幾群讀者看，就要在幾條連線上各存一份。讀者群切得越細，代價越大：每家門市只能看自己的訂單時，讀者群就是每一家門市，連線與帳號的數目跟著門市數增加，後端連線最多會開到門市數乘上每池的上限（兩百家就是三千條），而 PostgreSQL 的 `max_connections` 預設是 100，還要留給訂單服務。每個登入帳號可以用 `ALTER ROLE … CONNECTION LIMIT` 限制它的後端連線數；讀者群多到這個量級時，依使用者過濾列要改用付費版的 Row and column security 或 impersonation。

**依讀者群分 collection**：Metabase 不檢查一份存好的查詢讀的是哪一條連線、存在哪一個 collection，所以存好的查詢由誰讀得到，只取決於它存放的位置；分連線管得到的只有各群讀者自己組的查詢。客服名單那次實跑（〈存好的查詢：collection 權限、SQL 原文與另一條連線的資料〉）裡，營運從自己看得到的 collection 讀到了客服連線的資料。讀客服連線的查詢存進客服的 collection、營運的 collection 只放讀營運連線的查詢時，各群讀者讀得到的存好的查詢跟各自的連線一致；放錯位置時沒有任何設定擋得下。下文用 API 匯出的權限檔不記查詢放在哪個 collection，比對權限檔也看不出放錯；要發現放錯，管理員得逐一打開各 collection 裡的查詢、看它用的是哪一條連線（這次沒有實跑定期核對的做法）。

**下載**：開源版裡看得到結果就拿得到資料，所以「哪些資料不能離開 BI 工具」在開源版只能換成「哪些人讀不到這份資料」：用資料庫角色與 collection 讓那群人讀不到，或接受讀得到的人都拿得到一份。要讓同一群人在畫面上看得到、又不讓他們下載，要用付費版的 Download results 設定。開源版還有兩條讓結果離開 Metabase 的路。看得到一份儀表板的人，可以把它設成訂閱（dashboard subscription），寄給沒有這個 collection 權限、甚至沒有 Metabase 帳號的信箱並附上 CSV，收件人看到的是建立訂閱的人讀得到的資料；看得到一份存好的查詢的人，可以設通知（alert），把結果以 CSV 寄出（〈Alerts〉沒有寫能不能寄給沒有帳號的信箱）。All Users 預設就能建立這兩種，限制收件網域在付費版（Metabase 文件〈Notification permissions〉、〈Dashboard subscriptions〉與〈Alerts〉）。管理員建的公開連結不必登入就看得到，question 的公開連結還能下載結果（〈Public sharing〉；`MB_ENABLE_PUBLIC_SHARING` 預設開啟）。用不到這兩條路時，開源版的關法是不設定寄信與 Slack、把 `MB_ENABLE_PUBLIC_SHARING` 設成 `false`。這兩條路依文件，沒有實跑。

**從資料庫端取消執行太久的查詢**：開了 SQL 權限的連線上，逾時是寫 SQL 的人拿得掉的預設值。Metabase 自己另有一個上限（Metabase 的查詢逾時）：它替每一條查詢設 JDBC 的查詢逾時，值是環境變數 `MB_DB_QUERY_TIMEOUT_MINUTES`，預設 20 分鐘，寫 SQL 的人改不掉；這個值以分鐘計、整個實例共用一個，分不開讀者群（環境變數文件，以及 v0.65.9 原始碼的 `driver/settings.clj` 與 `driver/sql_jdbc/execute.clj`，沒有實跑）。要依讀者群設更短的上限時，由資料庫端執行取消。BI 的查詢跟訂單服務共用同一個資料庫時，這個上限保護的是訂單服務的請求；BI 的連線指向唯讀副本時，保護的是副本上其他 BI 讀者的查詢。實跑時分析師在自己的連線上執行 `SELECT pg_sleep(20)`（那條後端連線的逾時已經被改成 0），執行期間在另一條 `psql` 的連線上執行下面這條查詢，取消執行超過 3 秒的查詢：

```sql
SELECT pid, usename, now() - query_start AS running, pg_cancel_backend(pid) AS cancelled
FROM pg_stat_activity
WHERE usename = 'bi_analyst_login'
  AND state = 'active'
  AND now() - query_start > interval '3 seconds';
```

這條查詢回傳的 `running` 是 00:00:04.569、`cancelled` 是 `t`，Metabase 顯示 `ERROR: canceling statement due to user request`。`usename` 決定這條查詢管哪一組 BI 帳號，`interval` 是那組帳號的查詢允許執行的時間；要管的帳號有幾組、各組的門檻不同時各寫一條，門檻相同時把條件換成 `usename IN (…)`；這條查詢要由排程（cron，或 pg_cron 這類在資料庫裡執行的排程擴充）每隔一段時間執行，一條查詢實際最多跑到 `interval` 加上排程的間隔（每分鐘執行一次、門檻 3 秒時，推算最多約 63 秒）；這次只手動執行一次，排程沒有實跑。執行它的帳號不必是超級使用者（superuser）：PostgreSQL 文件〈Server Signaling Functions〉寫明，屬於被取消的那個角色、或擁有 `pg_signal_backend` 權限的角色，就能取消那些後端連線上的查詢（超級使用者的後端連線除外）。`pg_cancel_backend` 只取消當下那一句，後端連線還在，寫 SQL 的人用 `SET` 改掉的逾時也還留在那條後端連線上。改用 `pg_terminate_backend` 時，那條後端連線連同改掉的值一起關掉，Metabase 下次借出連線之前會先測試、換一條新的；不處理時，那條後端連線閒置約 5 分鐘後由 Metabase 的連線池關掉（v0.65.9 原始碼 `driver/sql_jdbc/connection.clj` 的 `maxIdleTimeExcessConnections` 是 300 秒，沒有實跑）。所以這條排程是補在逾時之外的上限，兩者並用。

**連到唯讀副本**：BI 的連線指向唯讀副本（read replica）時，也就是把分析查詢移出主庫（[OLAP Offload](/backend/knowledge-cards/olap-offload/)）的輕量做法，失控的查詢用掉的是副本的 CPU 與磁碟讀取，主庫上訂單服務的寫入與查詢不跟它爭用這些資源；副本上的 BI 讀者之間仍然互相爭用，所以逾時與從資料庫端取消在副本上照樣需要。代價是報表讀到的是複製延遲（Replication Lag）之前的資料：營運看上週的退款不受影響，客服查一筆剛成立的訂單時，在副本上可能還查不到。副本上執行很久的查詢可能跟複製的重放（replay：副本套用主庫寫入紀錄的過程）衝突，衝突時 PostgreSQL 讓重放等到 `max_standby_streaming_delay` 之後就取消那條查詢（PostgreSQL 文件〈Hot Standby〉）。減少取消的兩種設定各有代價：`hot_standby_feedback` 免掉的是主庫清理舊資料列造成的那一類衝突，開了之後，副本上執行很久的查詢讓主庫的 vacuum 晚一點清掉舊的資料列，主庫的表因此變大；調大 `max_standby_streaming_delay` 則讓複製延遲變長。副本的架設與延遲的取捨在 [PostgreSQL Replication Topology：async / sync / quorum 在 durability、latency、consistency 上的取捨，與 LSN + replication slot](/backend/01-database/vendors/postgresql/replication-topology/)，這次沒有實跑副本。

## BI 工具自己保存的資料：連線密碼、查詢結果快取與只在介面裡的權限設定

BI 工具本身是另一個存著資料的服務。Metabase 的應用程式資料庫保存著資料庫的連線密碼、篩選器的候選值、開了快取時的查詢結果，以及群組與 collection 的權限設定。Metabase 預設的應用程式資料庫是內建的 H2，文件〈Configuring the Metabase application database〉建議正式環境改用 PostgreSQL；這次實跑用 PostgreSQL，所以下面幾項都能直接查表看到。

**連線密碼**：每條連線的主機、帳號與密碼存在 `metabase_database` 表的 `details` 欄。沒設加密金鑰時，密碼是原文；下面是 `psql -At` 的輸出，密碼換成了佔位字：

```text
2|shop (bi_login)|{"host":"host.docker.internal","port":55433,"dbname":"shopdb","user":"bi_login","password":"<密碼原文>","ssl":false}
```

讀得到 Metabase 的應用程式資料庫或它的備份的人，因此拿得到 `bi_login` 的密碼；他直接連資料庫時，Metabase 的 Create queries 與 collection 權限都管不到他，限制他的只剩資料庫角色。Metabase 用環境變數 `MB_ENCRYPTION_SECRET_KEY` 加密這些連線資訊（文件〈Encrypting your database connection〉：金鑰至少 16 個字元，用 `openssl rand -base64 32` 產生）；這個變數預設沒有設定，連線資訊以原文保存，文件沒有說明不加密這個預設服務的情境。對已經存了連線的實例補設金鑰時，v0.65.9 直接帶金鑰啟動會失敗（訊息是 `MB_ENCRYPTION_SECRET_KEY is set but the database is not marked as encrypted and already contains data the key does not decrypt. …`），要先執行一次 Metabase 的 `enable-encryption` 指令，把既有的連線資訊改寫成密文；〈Encrypting your database connection〉要求執行之前停掉 Metabase，並建議先備份應用程式資料庫（依機制推論：`enable-encryption` 就地把連線資訊改寫成密文，中途失敗時要靠這份備份還原）。實跑之後 `details` 欄變成密文，Metabase 帶著同一把金鑰正常啟動。之後每次啟動都要帶這把金鑰；金鑰與應用程式資料庫的備份放在一起時，拿到備份的人也拿到解密的金鑰，所以兩者分開保存（金鑰管理（[Key Management](/backend/knowledge-cards/key-management/)））。

**查詢結果快取**：Metabase 預設不快取查詢結果，實跑時 `query_cache` 表是空的；從機制推論，不快取讓每次打開存好的查詢都重新向資料庫查詢、讀到當下的資料，代價是每次都佔用資料庫的執行時間。開了快取之後，結果存進 Metabase 的應用程式資料庫。實跑時為了觀察存進去的內容，把預設的快取策略設成 Adaptive（文件〈Caching query results〉：保存時間是這條查詢的平均執行時間乘上設定的倍數），客服名單的查詢第二次執行時，回應帶著快取的時間，`query_cache` 多了一列 640 位元組的 gzip 資料，解壓之後看得到查詢的 SQL 原文與「customer 1」「0900007919」這些姓名與電話。快取開著時，應用程式資料庫與它的備份也存著查詢結果的副本，這份副本不在資料庫角色的管轄範圍裡；個資的保存期限與刪除義務，要把這裡也算進去。收回授權也有同樣的時間差：發現 BI 帳號多授權了一張含個資的表、把授權收回之後，從機制推論，已經快取的結果在過期之前照樣由 Metabase 回給讀者，那段期間的查詢不送到資料庫，語句紀錄也記不到這些讀取。掃描另有一份預設就開著的快取：欄位被拿來當篩選器時，Metabase 每天掃描時把最多 1,000 個不重複值存下來當篩選器的候選值，有效 14 天，管理員可以手動丟棄某張表或某個欄位的快取值（文件〈Syncing and scanning databases〉）。客服名單的姓名或電話欄當過篩選器時，這些值也成了應用程式資料庫裡的個資副本；收回授權之後，管理員丟棄之前都還在，文件只寫 14 天內直接使用快取，沒有寫過期之後是否刪除（沒有實跑）。Adaptive 在 v0.65.9 開源版設得起來（這次實跑）；固定時長、依排程與分別對資料庫、儀表板、單一查詢設定的策略，〈Caching query results〉標成付費版。

**只在介面裡的權限設定**：群組、各連線的 Create queries 與 collection 權限都在 Metabase 的介面上設定，存在應用程式資料庫，沒有對應的文字檔；成本框架〈圖形介面：降低可見性成本〉寫的「設定沒有留下文字紀錄，沒有可以比對的前後版本」在這裡成立。付費版的 serialization 把存好的查詢、儀表板與 collection 匯出成 YAML 檔、可以放進版本控制，而文件〈Serialization〉把群組與權限列在不匯出的項目裡；所以不論開源版或付費版，權限的文字紀錄都要從 API 取。權限設定的 API 回傳整份權限圖，下面兩條指令把資料權限存成資料權限檔 `permissions-graph.json`、把 collection 權限存成 collection 權限檔 `collection-graph.json`：

```bash
curl -s -H "X-Metabase-Session: $MB_SESSION" <Metabase 的網址>/api/permissions/graph \
  | python3 -m json.tool --sort-keys > permissions-graph.json
curl -s -H "X-Metabase-Session: $MB_SESSION" <Metabase 的網址>/api/collection/graph \
  | python3 -m json.tool --sort-keys > collection-graph.json
```

`MB_SESSION` 是管理員登入（`POST /api/session`）之後拿到的 Metabase 登入工作階段代號。加上 `--sort-keys` 之後，`json.tool` 依鍵名排序輸出，所以同一種檔前後兩次匯出之間用 `diff` 比出來的差異，只剩權限本身的變動。實跑時資料權限檔是 133 行，依「群組編號 → 連線編號 → 各項權限」排列；collection 權限檔是 19 行，依「群組編號 → collection 編號 → `read` 或 `write`」排列，沒有權限的組合不列出。兩種檔都只寫編號，群組、連線與 collection 的名稱要另外對照；裡面的 `revision` 每改一次權限加一，比對時從它看得出這段期間有人改過權限。有人把 All Users 的 Create queries 放寬時，因為群組取最寬，每一群都拿到這個權限，而營運群組自己那一段的值不變，差異只出現在 All Users 那一段。這兩種檔記下的是權限，存好的查詢放在哪個 collection 不在裡面，群組有哪些成員也不在裡面：把營運的某個人加進分析師群組，他就拿到 SQL 權限，兩種檔的 `diff` 與 `revision` 都不變；成員要另外從使用者與群組的 API 取（這次沒有實跑）。

## BI 工具、資料庫角色與 BI 工具的群組權限降低與帶進的成本

照成本框架列的面向與故障面、責任逐一看，BI 工具與資料庫角色、BI 工具群組權限的分工在各面向的作用如下：

| 面向           | 作用                                                                                                                                                                                                                                                                                                                                                                                                                 |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 可見性成本     | 降低：營運與客服自己打開存好的查詢、或用圖形介面組查詢，從想知道到知道不再等工程師；看一次的時間短了，看的次數跟著增加，退款比例這類異常發現得早                                                                                                                                                                                                                                                                     |
| 知識成本       | 帶進：管 BI 工具的人要懂資料庫角色與群組權限的分工、群組取最寬的規則、連線池與 `SET` 的作用範圍，以及開源版哪些設定不生效；營運要學怎麼用圖形介面組查詢                                                                                                                                                                                                                                                              |
| 重複與遺忘成本 | 降低：工程師為不同的人重複寫的同一條取數查詢，存一次之後不再重寫。帶進：BI 工具是另一個要更新的服務；每一群讀者一組資料庫帳號與一條連線，密碼要輪換、新表要授權；加密金鑰要跟 Metabase 的應用程式資料庫的備份分開保管；collection 裡的查詢讀哪一條連線要定期核對                                                                                                                                                     |
| 等待成本       | 帶進：BI 的查詢跟訂單服務這類業務應用程式用同一個資料庫時，執行很久的報表查詢佔著 CPU 與磁碟讀取，業務應用程式的請求跟著變慢；逾時與從資料庫端取消限制一條查詢佔用的時間，BI 的連線改指唯讀副本時，這段爭用不在主庫上                                                                                                                                                                                                |
| 資源成本       | 帶進：Metabase 是 Java 程式，實跑的容器在跑過幾十筆查詢之後佔 1.59 GiB 記憶體；JVM 的堆積（heap）上限沒有設定時取 JVM 看得到的記憶體的四分之一（容器設了記憶體上限時看得到的是那個上限；這次的容器沒有設，看得到的是 OrbStack 虛擬機的 15.66 GiB，上限約 3.9 GiB），佔用量要在自己的主機上用 `docker stats` 量。Metabase 的應用程式資料庫另佔一個資料庫；BI 查詢用掉的 CPU 與磁碟讀取，連到唯讀副本時改由副本負擔    |
| 財務成本       | 帶進：開源版自架時是主機與 Metabase 的應用程式資料庫的費用。impersonation、Row and column security、下載權限與 serialization 在付費版，價格依方案與使用者數而定，以 Metabase 的價格頁為準                                                                                                                                                                                                                            |
| 協作成本       | 帶進：權限與 collection 的設定只在介面上，交接時接手的人要逐頁讀介面才知道現況；定期用 API 存成資料權限檔與 collection 權限檔之後，接手的人讀檔案就看得到權限的變動，而存好的查詢放在哪個 collection、群組有哪些成員不在檔案裡，交接時仍要另外列出                                                                                                                                                                   |
| 故障面與責任   | 帶進新的失效方式與外洩路徑：BI 工具停機時營運看不到資料；Metabase 的應用程式資料庫存著連線密碼，開了快取時還存著查詢結果，它與它的備份成為另一個要保護的位置；開源版裡看得到結果就下載得到、設得成訂閱寄出去，存錯 collection 的查詢讓另一群人讀到不該讀的資料；能寫 SQL 的人改得掉共用帳號的逾時預設值與密碼。資料庫角色的授權、BI 工具的群組與 collection、Metabase 的應用程式資料庫的加密金鑰，各要有一個負責的人 |

## 延伸閱讀：資料庫裡的權限設計、列級安全性、應用程式帳號的授權與成本框架

`bi_readonly` 讀得到的範圍怎麼在資料庫裡切出來，寫在 [1.21 資安、權限與合規決定的資料表設計：軟刪除與唯一約束、多租戶子表與列級安全性、RBAC 與非同步任務複查、存取憑證撤銷與優先序、個資分離與不可變稽核、角色預設權限與逾時護欄](/backend/01-database/security-and-compliance-schema-decisions/) 的〈個資分離、受控檢視表與唯附寫稽核的衝突化解〉：個資拆進獨立的表，分析用的唯讀角色只拿到拆表後不含個資的主表，或只投影非個資欄位的受控檢視表，以及檢視表加上 `security_barrier` 的條件；之後新增的表怎麼自動授權給這些角色，寫在同一篇的〈角色層的預設權限與資源逾時護欄〉。依租戶或使用者在資料庫裡過濾列的做法在 [PostgreSQL Security / RLS / Audit Logging](/backend/01-database/vendors/postgresql/security-rls-audit-logging/)；BI 工具用同一組帳號連線時，所有人在資料庫裡是同一個角色，列級安全性要依使用者不同，得靠付費版的 impersonation 或依讀者群分連線。應用程式與客服帳號的授權範圍、以及用系統目錄查詢列出每個角色能對哪些表做什麼，在 [PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限](/backend/01-database/vendors/postgresql/verify-ai-written-schema-and-sql/) 的〈權限：應用程式的連線帳號、客服帳號的授權範圍與之後新增的表〉，`bi_login` 這類 BI 登入帳號的授權可以用同一組查詢核對。圖形介面降低可見性成本、同時讓設定只在介面裡而不進版本控制的整體取捨，在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈圖形介面：降低可見性成本〉。
