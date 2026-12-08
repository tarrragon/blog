---
title: "1.22 給不寫 SQL 的人看資料：BI 工具的權限、資料庫唯讀角色與兩者的分工"
slug: "bi-tool-permissions-and-database-roles"
date: 2026-12-08
description: "營運、客服這些不寫 SQL 的人經由商業智慧（BI）工具讀 PostgreSQL 時，讀得到的表與欄、自己組查詢與寫 SQL 的權限、存好的查詢、下載與查詢的執行時間，各自由資料庫角色還是 BI 工具的群組權限限制；Metabase 開源版接 PostgreSQL 17 實跑的結果，包括存好的查詢讓沒有查詢權限的人讀到另一條連線的資料、下載設定在開源版不生效、在查詢前加 SET 改掉的 statement_timeout 經由連線池作用到其他人的查詢；依讀者群分連線與 collection、從資料庫端取消執行太久的查詢，BI 工具自己保存的連線密碼與查詢結果快取，以及 BI 工具降低與帶進的成本"
weight: 22
draft: true
tags: ["backend", "database", "postgresql", "security", "bi", "metabase", "cost"]
---

這篇整理在 PostgreSQL 前面架一個商業智慧（Business Intelligence，BI）工具、讓營運與客服這些不寫 SQL 的人自己看資料時，各項限制要放在資料庫還是 BI 工具裡。內容依序是：不寫 SQL 的人等工程師查資料的時間，也就是 BI 工具降低的可見性成本；BI 工具只用一組資料庫帳號連線，所以資料庫角色與 BI 工具的群組權限各自管哪幾項限制、各自防得住誰；用 Metabase 開源版接 PostgreSQL 17 實跑的結果，涵蓋資料庫角色沒授權的表、只能用圖形介面組查詢的群組讀到存好的 SQL 與另一條連線的資料、下載設定在開源版不生效，以及能寫 SQL 的人在查詢前加 `SET` 改掉的逾時經由連線池作用到別人的查詢；開源版用來代替「每個使用者各自對應一個資料庫角色」的做法，包括依讀者群分連線與 collection、從資料庫端取消執行太久的查詢；BI 工具自己保存的連線密碼、查詢結果快取與只存在介面裡的權限設定；最後依成本面向寫 BI 工具降低與帶進的成本。

實跑的環境是 Metabase v0.65.9 開源版（官方的 Docker 映像檔，在 macOS 的 OrbStack 上執行）與 Homebrew 安裝的 PostgreSQL 17.12；付費版（Pro、Enterprise）的功能沒有實跑，寫到時引 Metabase 官方文件並標明。資料庫角色與檢視表的做法沿用 [1.21 資安、權限與合規決定的資料表設計：軟刪除與唯一約束、多租戶子表與列級安全性、RBAC 與非同步任務複查、存取憑證撤銷與優先序、個資分離與不可變稽核、角色預設權限與逾時護欄](/backend/01-database/security-and-compliance-schema-decisions/)：個資拆進獨立的表、分析角色只授權不含個資的表或受控檢視表，以及設在角色上的 `statement_timeout`，各自的設計理由在那一篇的〈個資分離、受控檢視表與唯附寫稽核的衝突化解〉與〈角色層的預設權限與資源逾時護欄〉。角色與 `GRANT` 的授權單位在 [SQL.16 SQL 的權限模型：角色、GRANT 的授權單位與最小權限](/backend/01-database/sql/privilege-model/)。BI 工具之間的比較、資料倉儲與 ETL、單一登入（SSO）的設定與儀表板的設計不在這篇。

## 不寫 SQL 的人等工程師查資料的時間：BI 工具降低的可見性成本

可見性成本是需要知道系統狀態的人，從想知道到知道之間花的時間（[技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/)〈可見性成本：看出系統現在處在什麼狀態〉）。資料庫裡的業務資料也是一種狀態：營運要知道這週的退款金額、客服要找一位顧客的聯絡電話時，不寫 SQL 的人要請工程師查，工程師寫一條查詢、把結果貼回去，這段時間的長短取決於工程師手上的工作。問一次就等一次，營運詢問的次數因此變少；退款比例在某一天突然升高，要等到下一次有人問起才被發現。

BI 工具用兩種做法縮短這段等待。工程師或分析師寫一次查詢、存在工具裡（Metabase 把存好的查詢叫 question），營運之後自己打開就看得到最新的結果；營運也可以用圖形介面組查詢（Metabase 的 query builder：在介面上選表、篩選與分組，由工具產生 SQL），不必等任何人。這段縮短的時間是讓更多人讀資料換來的：讀資料的人從幾位工程師擴大到整個營運與客服團隊，而他們都經由 BI 工具的同一組資料庫帳號讀資料。

## 資料庫角色與 BI 工具權限的分工：連線帳號、Metabase 開源版的權限項目與各項限制設在哪一層

BI 工具連資料庫的方式決定了權限要分成兩層。Metabase 把每一條資料庫連線（Metabase 在介面上稱為一個 database）的主機、帳號與密碼存在自己的應用程式資料庫裡，工具裡每一個使用者的查詢都用那組帳號送出。實跑時在 PostgreSQL 對 `bi_login` 開了語句紀錄（`ALTER ROLE bi_login SET log_statement = 'all'`，紀錄每一行的前綴加上 `user=%u app=%a`；`log_statement` 的預設是 `none`，`all` 把每一句都寫進紀錄，這裡只為了觀察 Metabase 送出什麼而開），營運用圖形介面組了一條查詢、分析師寫了一條 SQL，兩筆在紀錄裡是這樣（時間與 `application_name` 裡的實例代號省略）：

```text
[94847] user=bi_login app=Metabase v0.65.9 [e1b84d20-…] LOG:  execute <unnamed>: -- Metabase:: userID: 2 queryType: MBQL queryHash: d83c837a…
	SELECT "shop"."orders"."status" AS "status", COUNT(*) AS "count" FROM "shop"."orders" GROUP BY "shop"."orders"."status" ORDER BY "shop"."orders"."status" ASC
[95089] user=bi_login app=Metabase v0.65.9 [e1b84d20-…] LOG:  execute <unnamed>: -- Metabase:: userID: 3 queryType: native queryHash: a3dd8114…
	SELECT current_setting('statement_timeout'), pg_backend_pid()
```

兩筆的角色都是 `bi_login`。`queryType: MBQL` 是圖形介面組出的查詢（MBQL 是 Metabase 內部表示這類查詢的格式，送到資料庫之前轉成 SQL），`native` 是使用者自己寫的 SQL。送出查詢的人只出現在 Metabase 加在 SQL 前面的註解裡，而且是 Metabase 內部的使用者編號（`userID: 2`），要對回 Metabase 的使用者清單才知道是誰，也只有開了語句紀錄時才留得下來。所以資料庫角色決定的是經由這條連線讀得到的範圍，這個範圍對工具裡的每一個人一起生效，包括 Metabase 的管理員；BI 工具的權限在這個範圍裡面再分給各個群組。

Metabase 開源版的權限以「群組 × 資料庫連線」為單位設定。各項的名稱與開源版能設的值如下，取自 Metabase 文件〈Data permissions〉與〈Collection permissions〉，實跑時權限設定 API 的回應與文件一致：

- **Create queries**：這個群組在這條連線上可以用哪些方式自己組查詢。值有 Query builder and native（圖形介面與 SQL 都可以）、Query builder only（只能用圖形介面）、No。
- **View data**：這個群組讀得到這條連線上的哪些資料。開源版固定是 Can view；把某些表設成 Blocked、依使用者過濾列與欄（Row and column security）、改用使用者自己的資料庫角色（Impersonated）都只在付費版。
- **Download results**：這個群組可以下載哪些查詢結果、最多幾列，文件寫明只在付費版。
- **collection 權限**：collection 是 Metabase 放存好的查詢與儀表板的資料夾，權限有 Curate（可以新增與修改裡面的項目）、View 與 No access。

實跑時看到的預設值：每個使用者都屬於的 All Users 群組，以及新建的群組，在每一條連線上都是 Query builder and native、下載 full。〈Data permissions〉沒有說明這個預設值服務的情境；從預設值推論，它讓每個登入的人加入之後就能查詢與寫 SQL，適合使用 Metabase 的人都可以讀到連線帳號讀得到的全部資料的情形，例如只有幾位工程師在用時。一個人屬於幾個群組時，拿到的是這些群組裡最寬的那一組（〈Permissions introduction〉：「If a person is in multiple groups, they will have the most permissive access granted to them across all of their groups.」）。實跑時把 All Users 在 `bi_login` 那條連線改回 Query builder and native，營運群組只給了 Query builder only，營運的使用者照樣送得出 SQL（`SELECT current_user` 回 `bi_login`）；改回 No 之後，同一條 SQL 被 Metabase 擋下。所以文件給開源版的做法是先把 All Users 的 Create queries 設成 No，再用 collection 權限控制誰看得到哪些存好的查詢。

下表列出讀資料時要限制的幾件事，各自設在哪一層、Metabase 開源版的支援情形與防得住哪些人；每一列的實跑結果在〈實跑：Metabase 開源版接 PostgreSQL 17，營運只能用圖形介面、分析師可以寫 SQL〉底下的各小節：

| 限制                   | 設在哪一層                                                              | Metabase 開源版      | 防得住誰                                                                                                      |
| ---------------------- | ----------------------------------------------------------------------- | -------------------- | ------------------------------------------------------------------------------------------------------------- |
| 讀得到的表與欄         | 資料庫角色：`GRANT`、受控檢視表                                         | 做得到（設在資料庫） | 經由這條連線的每一個人，包括 Metabase 的管理員與能寫 SQL 的人                                                 |
| 自己組查詢與寫 SQL     | BI 工具：Create queries                                                 | 做得到               | 在 BI 工具介面裡操作的人；拿到連線帳號密碼、直接連資料庫的人不受這一項限制                                    |
| 存好的查詢的讀者       | BI 工具：collection 權限                                                | 做得到               | 看得到 collection 的人讀得到裡面每個查詢的結果與 SQL 原文，不論他在那條連線上的 Create queries 是什麼         |
| 依使用者不同的列與欄   | 付費版：Row and column security、Impersonated；開源版改成依讀者群分連線 | 沒有這項設定         | 開源版裡，同一條連線上的每一個人讀到同一組列與欄                                                              |
| 下載查詢結果           | 付費版：Download results                                                | 設定被接受而不生效   | 開源版裡，看得到結果的人都下載得到                                                                            |
| 一條查詢的執行時間上限 | 資料庫角色：`statement_timeout`                                         | 做得到（設在資料庫） | 只能用圖形介面組查詢的人；能寫 SQL 的人改得掉，而且改掉的值留在連線池的連線上，作用到之後借用那條連線的其他人 |

## 實跑：Metabase 開源版接 PostgreSQL 17，營運只能用圖形介面、分析師可以寫 SQL

實跑的資料庫是一個訂單服務：`shop.orders` 三百萬筆、`shop.customers` 五萬筆，姓名、Email 與電話照 1.21 的做法拆進 `shop.customer_pii`。分析用的角色只授權不含個資的兩張表，Metabase 用的登入帳號 `bi_login` 繼承這個角色，逾時設在登入帳號上：

```sql
CREATE ROLE bi_readonly NOLOGIN;
GRANT USAGE ON SCHEMA shop TO bi_readonly;
GRANT SELECT ON shop.customers, shop.orders TO bi_readonly;
CREATE ROLE bi_login LOGIN PASSWORD '<bi_login 的密碼>' IN ROLE bi_readonly;
ALTER ROLE bi_login SET statement_timeout = '1s';
```

`bi_readonly` 不能登入，只用來收授權；之後要替另一群讀者另開一組登入帳號時，用 `IN ROLE bi_readonly` 就拿到同一組授權，不必再逐表 `GRANT`。`statement_timeout` 讓執行超過這個時間的查詢被取消，PostgreSQL 的預設值是 0，也就是不限制（PostgreSQL 文件〈Client Connection Defaults〉）；文件沒有說明這個預設值服務的情境，從機制推論，不限制讓執行很久的批次與維護作業照常跑完，而 BI 的登入帳號要的是相反的保護，所以設在這個帳號上。這裡設成 1 秒是配合這台機器上的實驗：一條依分鐘分組、計算不重複顧客數的查詢，用 `psql` 量要 1.48 秒，設 1 秒它就會逾時。正式環境的門檻要依報表查詢實際的耗時量測決定，門檻過短與過長各自的後果寫在 1.21 的〈角色層的預設權限與資源逾時護欄〉。Metabase 裡建了兩個群組：營運在這條連線上的 Create queries 是 Query builder only，分析師是 Query builder and native，All Users 改成 No；另外建一個 collection「營運報表」，營運有 View、分析師有 Curate。

### 連線帳號沒有授權的表：Metabase 的同步、寫 SQL 時的錯誤與各自擋下的對象

`bi_login` 讀不到的 `shop.customer_pii`，在 Metabase 裡不存在。Metabase 加入一條連線時，會用連線帳號掃描（sync）資料庫裡的表與欄位，實跑之後管理員、分析師與營運在這條連線上看到的都只有 `shop.customers` 與 `shop.orders`，圖形介面的選表清單裡沒有個資表。分析師直接寫 SQL 去讀它，錯誤來自 PostgreSQL：

```text
SELECT email FROM shop.customer_pii LIMIT 3
→ ERROR: permission denied for table customer_pii
```

同一條 SQL 由營運送出時，錯誤來自 Metabase：`You do not have permissions to run this query.`（HTTP 403），查詢沒有送到資料庫。Metabase 與 PostgreSQL 擋下的是不同的人：Metabase 回 403，擋的是在介面上沒有 SQL 權限的人；PostgreSQL 回 permission denied，擋的是每一個經由 `bi_login` 送查詢的人，包括有 SQL 權限的分析師與 Metabase 的管理員。個資這類任何人都不該經由 BI 工具讀到的資料，因此只能靠資料庫角色擋下；Metabase 文件〈Database users, roles, and privileges〉同樣建議替 Metabase 建專用的唯讀帳號，只授權分析用得到的表。

### 存好的查詢：collection 權限、SQL 原文與另一條連線的資料

collection 權限管的是存好的查詢，不看讀的人在那條連線上的 Create queries。實跑時分析師在「營運報表」存了一條 SQL 查詢（各狀態的訂單金額），營運打開它，結果照常顯示，查詢的定義裡帶著完整的 SQL 原文。〈Collection permissions〉寫明 View 權限包含每個項目的查詢定義，SQL 查詢的原文也在內；所以寫進 SQL 的表名、欄位名與篩選條件，看得到那個 collection 的人都讀得到。

讀另一條連線的查詢放進同一個 collection 時，影響更大。客服用的連線是另一組帳號 `bi_support_login`，它只讀得到一個含姓名與電話的檢視表 `shop.v_support_contact`，營運在這條連線上的 Create queries 是 No。管理員把一條讀客服名單的查詢存進「營運報表」之後，營運打開它，讀到顧客的姓名與電話，下載 CSV 也成功。營運不能在客服的連線上自己組查詢，卻讀得到別人存在他看得到的 collection 裡的結果；開源版的 View data 固定是 Can view，所以這件事在開源版只能靠查詢存放的位置控制。在開源版，一份存好的查詢有哪些人讀得到，由它放在哪一個 collection 決定；資料庫角色決定的是建立它的那條連線讀得到哪些資料。

### 下載與 View data：開源版對這兩項付費版設定的處理方式

開源版限制不了下載，實跑結果跟〈Data permissions〉寫的「Download permissions are only available on Pro and Enterprise plans.」一致。實跑時用權限設定的 API 把 All Users 與營運在每條連線上的下載都設成 none，Metabase 回應成功，權限設定裡下載那一項也不見了；接著營運下載兩條存好的查詢的 CSV，兩次都成功，內容包括客服名單的姓名與電話。用同一個 API 把營運的 View data 設成 Blocked 時，Metabase 直接拒絕，回 HTTP 402：`The blocked permissions functionality is only enabled if you have a premium token with the advanced-permissions feature.`。兩項都是付費版功能，開源版對它們的處理卻不同：Blocked 被拒絕，設定的人當場知道沒有生效；下載的設定被接受，從回應看不出它不生效，要像這次一樣用另一個帳號實際下載一次才知道。

下載的限制本身只管得到下載這個動作：看得到結果的人，仍然可以把畫面上的表格複製或截圖。在開源版，看得到結果的人都拿得到那份資料，處理方式寫在〈開源版的替代做法：依讀者群分連線與 collection，從資料庫端取消執行太久的查詢〉的下載那一項。

### 查詢的執行時間：statement_timeout、在查詢前加 SET 與 Metabase 的連線池

`bi_login` 的 `statement_timeout` 擋得住營運：營運用圖形介面組出那條依分鐘分組的查詢，Metabase 顯示 `ERROR: canceling statement due to statement timeout`。這個值設在角色上，角色上的設定只是新連線開始時的預設值（GUC（PostgreSQL 的設定參數）卡的逐層覆蓋），連線裡執行的 `SET` 蓋過它；`statement_timeout` 在 `pg_settings` 的 `context` 是 `user`，一般角色就能在自己的連線裡改。

分析師在 Metabase 的 SQL 編輯器送出 `SET statement_timeout = 0; SELECT 1`，Metabase 回報失敗：`Select statement did not produce a ResultSet for native query`。PostgreSQL 的紀錄裡看得到實際執行的順序：

```text
[95089] user=bi_login … LOG:  execute <unnamed>: -- Metabase:: userID: 3 queryType: native queryHash: 4bb0dcf6…
	SET statement_timeout = 0
[95089] user=bi_login … LOG:  execute <unnamed>:  SELECT 1
```

PostgreSQL 的 JDBC 驅動把兩句拆成兩次執行，連線處在自動提交（autocommit）模式，所以 `SET statement_timeout = 0` 先執行完並生效，Metabase 是在拿到 `SET` 那一句的回應、發現它沒有查詢結果時才報錯。之後在同一條連線（同一個 `pg_backend_pid()`，95089）上讀回 `statement_timeout`，值是 `0`。只寫一句 `SELECT set_config('statement_timeout', '0', false)` 也把設定留在連線上，而且 Metabase 回報成功。

設定留在連線上，受影響的就不只分析師。Metabase 對每一條資料庫連線維持一個連線池（Connection Pool），工具裡所有使用者的查詢輪流借用池裡的連線；紀錄裡 Metabase 在每次查詢前後只送 `SET SESSION CHARACTERISTICS AS TRANSACTION ISOLATION LEVEL …`，不把其他設定改回預設。實跑時分析師改掉逾時之後，營運再跑同一條依分鐘分組的查詢三次，三次都跑完（1243、1468、1284 毫秒），沒有一次被 1 秒擋下。GUC 卡寫的「`SET` 的值經過連線池會留給下一個用戶端」，在 BI 工具的連線池上同樣成立。1.21 把角色層逾時的作用範圍寫成「經應用層或受控 BI 介面送入的參數失控查詢」；依這次的實跑，那個範圍要再收窄一層：在 BI 介面裡能寫 SQL 的群組不在逾時防得住的範圍內，而且這個群組改掉的值，會讓同一條連線上其他人的查詢也不再受逾時限制。

## 開源版的替代做法：依讀者群分連線與 collection，從資料庫端取消執行太久的查詢

開源版的替代做法是讓 BI 工具裡的每一群讀者各自用一條連線、各自一組資料庫帳號，因為開源版不能依使用者切換資料庫角色。付費版的 impersonation 是由工具做同一件事：Metabase 依使用者的屬性，在執行查詢之前對連線送 `SET ROLE`，換成那個使用者對應的資料庫角色（Metabase 文件〈Impersonation permissions〉）。文件同時寫了它的條件：連線帳號要讀得到任何一個群組需要的全部資料；只要有一個群組在某個資料庫上用了 impersonation，那個資料庫的 SQL 查詢就只接受單一一句 `SELECT`，管理員也一樣。

**依讀者群分連線**：客服一條連線，帳號只授權客服用的檢視表；營運一條連線，帳號只授權不含個資的表；寫 SQL 的分析師再一條。實跑時替分析師另建 `bi_analyst_login`（同樣 `IN ROLE bi_readonly`、逾時 1 秒），在 Metabase 加一條用它的連線，分析師只在這條連線上有 Query builder and native，在 `bi_login` 那條改成 No。分析師在自己的連線上 `SET statement_timeout = 0` 之後，營運在 `bi_login` 上跑同一條慢查詢兩次，兩次都被 1 秒擋下：連線池依連線分開，分析師改掉的設定只留在他那條連線的池裡。分連線換到兩件事：每一群讀者讀得到的範圍由各自的資料庫角色決定，以及寫 SQL 的群組改掉的連線設定不會作用到別的群組。代價是帳號與連線的數目跟著讀者群增加，每一組都要授權、輪換密碼，之後新增的表也要記得授權給對應的角色（預設權限的設法在 1.21）。

**依讀者群分 collection**：分連線管得到的是各群讀者自己組的查詢。客服名單那次實跑（〈存好的查詢：collection 權限、SQL 原文與另一條連線的資料〉）裡，營運從自己看得到的 collection 讀到了客服連線的資料：存好的查詢放進哪個 collection，看得到那個 collection 的人就讀得到它的結果。所以讀客服連線的查詢只存進客服的 collection，營運的 collection 只放讀營運連線的查詢。放錯位置的那一次要靠人發現，所以這一項要有人定期核對各 collection 裡的查詢讀的是哪一條連線。

**下載**：開源版裡看得到結果就拿得到資料，所以「哪些資料不能離開 BI 工具」在開源版只能換成「哪些人讀不到這份資料」：用資料庫角色與 collection 讓那群人讀不到，或接受讀得到的人都拿得到一份。要讓同一群人在畫面上看得到、又不讓他們下載，要用付費版的 Download results 設定。

**從資料庫端取消執行太久的查詢**：開了 SQL 權限的連線上，逾時是寫 SQL 的人拿得掉的預設值，上限要改由 BI 工具與那條連線以外的一方執行。實跑時分析師在自己的連線上執行 `SELECT pg_sleep(20)`（那條連線的逾時已經被改成 0），5 秒時另一條管理用的連線執行下面這條查詢，取消執行超過 3 秒的查詢：

```sql
SELECT pid, usename, now() - query_start AS running, pg_cancel_backend(pid) AS cancelled
FROM pg_stat_activity
WHERE usename = 'bi_analyst_login'
  AND state = 'active'
  AND now() - query_start > interval '3 seconds';
```

那筆查詢跑到 4.57 秒時被取消，Metabase 顯示 `ERROR: canceling statement due to user request`。`usename` 填要管的那組 BI 帳號，`interval` 填這組帳號的查詢允許跑多久；這條查詢要由排程（cron，或 pg_cron 這類在資料庫裡執行的排程擴充）每隔一段時間執行，這次只手動執行一次，排程沒有實跑。執行它的帳號不必是超級使用者：PostgreSQL 文件〈Server Signaling Functions〉寫明，屬於被取消的那個角色、或擁有 `pg_signal_backend` 權限的角色，就能取消那些連線上的查詢（超級使用者的連線除外）。`pg_cancel_backend` 只取消當下那一句，連線還在，寫 SQL 的人改掉的逾時也還留在那條連線上；所以這條排程是補在逾時之外的上限，兩者並用。

**連到唯讀副本**：BI 的連線指向唯讀副本時，失控的查詢用掉的是副本的 CPU 與磁碟讀取，主庫上的寫入不跟它爭用這些資源。代價是報表讀到的是複製延遲（Replication Lag）之前的資料；副本上執行很久的查詢還會跟複製的重放衝突，PostgreSQL 讓重放等到 `max_standby_streaming_delay` 之後就取消那條查詢（PostgreSQL 文件〈Hot Standby〉）。副本的架設與延遲的取捨在 [PostgreSQL Replication Topology：async / sync / quorum 在 durability、latency、consistency 上的取捨，與 LSN + replication slot](/backend/01-database/vendors/postgresql/replication-topology/)，這次沒有實跑副本。

## BI 工具自己保存的資料：連線密碼、查詢結果快取與只在介面裡的權限設定

BI 工具本身是另一個存著資料的服務，它的應用程式資料庫保存著資料庫的連線密碼、開了快取時的查詢結果，以及群組與 collection 的權限設定。Metabase 預設的應用程式資料庫是內建的 H2，文件〈Configuring the Metabase application database〉建議正式環境改用 PostgreSQL；這次實跑用 PostgreSQL，所以下面幾項都能直接查表看到。

**連線密碼**：每條資料庫連線的主機、帳號與密碼存在 `metabase_database` 表的 `details` 欄。沒設加密金鑰時，密碼是原文；下面是 `psql -At` 的輸出，密碼換成了佔位字：

```text
2|shop (bi_login)|{"host":"host.docker.internal","port":55433,"dbname":"shopdb","user":"bi_login","password":"<密碼原文>","ssl":false}
```

讀得到應用程式資料庫或它的備份的人，因此拿得到 `bi_login` 的密碼；他直接連資料庫時，Metabase 的 Create queries 與 collection 權限都管不到他，限制他的只剩資料庫角色。Metabase 用環境變數 `MB_ENCRYPTION_SECRET_KEY` 加密這些連線資訊（文件〈Encrypting your database connection〉：金鑰至少 16 個字元，用 `openssl rand -base64 32` 產生）；這個變數預設沒有設定，連線資訊以原文保存，文件沒有說明不加密這個預設服務的情境。對已經存了連線的實例補設金鑰時，v0.65.9 直接啟動會失敗，訊息是 `MB_ENCRYPTION_SECRET_KEY is set but the database is not marked as encrypted and already contains data the key does not decrypt. If you have just added the key to an existing instance, stop Metabase and run enable-encryption …`。照訊息停掉 Metabase，用同一組應用程式資料庫的設定加上金鑰，執行一次 `enable-encryption`：

```bash
docker run --rm \
  -e MB_DB_TYPE=postgres -e MB_DB_HOST=<應用程式資料庫的主機> -e MB_DB_PORT=<埠> \
  -e MB_DB_DBNAME=<應用程式資料庫名稱> -e MB_DB_USER=<帳號> -e MB_DB_PASS=<密碼> \
  -e MB_ENCRYPTION_SECRET_KEY=<金鑰> \
  metabase/metabase:<版本> enable-encryption
```

`MB_DB_*` 指向正在用的那個應用程式資料庫，跟平常啟動 Metabase 時的值相同；`<版本>` 填正在用的版本（這次是 v0.65.9）；最後的 `enable-encryption` 取代平常的啟動，執行完就結束，輸出 `Encryption enabled OK.`。實跑之後 `details` 欄變成密文，Metabase 帶著同一把金鑰正常啟動。之後每次啟動都要帶這把金鑰；金鑰與應用程式資料庫的備份放在一起時，拿到備份的人也拿到解密的金鑰，所以兩者分開保存。

**查詢結果快取**：Metabase 預設不快取查詢結果，實跑時 `query_cache` 表是空的；從機制推論，不快取讓每次打開存好的查詢都重新向資料庫查詢、讀到當下的資料，代價是每次都佔用資料庫的執行時間。開了快取之後，結果存進應用程式資料庫。實跑時為了觀察存進去的內容，把預設的快取策略設成 Adaptive（文件〈Caching query results〉：保存時間是這條查詢的平均執行時間乘上設定的倍數），客服名單的查詢第二次執行時，回應帶著快取的時間，`query_cache` 多了一列 640 位元組的 gzip 資料，解壓之後看得到查詢的 SQL 原文與「customer 1」「0900007919」這些姓名與電話。快取開著時，應用程式資料庫與它的備份也存著查詢結果的副本，這份副本不在資料庫角色的管轄範圍裡；個資的保存期限與刪除義務，要把這裡也算進去。〈Caching query results〉沒有把 Adaptive 標成付費版，固定時長、依排程與分別對資料庫、儀表板、單一查詢設定的策略標成付費版。

**只在介面裡的權限設定**：群組、各連線的 Create queries 與 collection 權限都在 Metabase 的介面上設定，存在應用程式資料庫，沒有對應的文字檔；成本框架那一篇〈圖形介面：降低可見性成本〉寫的「設定沒有留下文字紀錄，沒有可以比對的前後版本」在這裡成立。把整個實例的設定匯出成 YAML 檔、放進版本控制的 serialization 只在付費版（文件〈Serialization〉）。開源版能做的是用 API 把兩份權限設定定期存成文字檔，前後兩份用 `diff` 比對：

```bash
curl -s -H "X-Metabase-Session: $MB_SESSION" <Metabase 的網址>/api/permissions/graph \
  | python3 -m json.tool --sort-keys > permissions-graph.json
curl -s -H "X-Metabase-Session: $MB_SESSION" <Metabase 的網址>/api/collection/graph \
  | python3 -m json.tool --sort-keys > collection-graph.json
```

`MB_SESSION` 是管理員登入（`POST /api/session`）之後拿到的工作階段代號；`--sort-keys` 讓每次輸出的鍵順序固定，兩份檔案之間的差異只剩權限本身的變動。實跑時第一份是 133 行，依「群組編號 → 連線編號 → 各項權限」排列；第二份是 19 行，依「群組編號 → collection 編號 → `read` 或 `write`」排列，沒有權限的組合不列出。兩份都只寫編號，群組、連線與 collection 的名稱要另外對照；裡面的 `revision` 每改一次權限加一，比對時從它看得出這段期間有人改過權限。這兩份檔案記下的是權限，存好的查詢放在哪個 collection 不在裡面。

## BI 工具與兩層權限降低與帶進的成本

照成本框架那一篇列的面向與故障面、責任逐一看，BI 工具與這篇的兩層權限在各面向的作用如下：

| 面向           | BI 工具與兩層權限的作用                                                                                                                                                                                                                                                                                                       |
| -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 可見性成本     | 降低：營運與客服自己打開存好的查詢、或用圖形介面組查詢，從想知道到知道不再等工程師；看一次的時間短了，看的次數跟著增加，退款比例這類異常發現得早                                                                                                                                                                              |
| 知識成本       | 帶進：管 BI 工具的人要懂兩層權限的分工、群組取最寬的規則、連線池與 `SET` 的作用範圍，以及開源版哪些設定不生效；營運要學怎麼用圖形介面組查詢                                                                                                                                                                                   |
| 重複與遺忘成本 | 降低：工程師為不同的人重複寫的同一條取數查詢，存一次之後不再重寫。帶進：BI 工具是另一個要更新的服務；每一群讀者一組資料庫帳號與一條連線，密碼要輪換、新表要授權；加密金鑰要跟應用程式資料庫的備份分開保管；collection 裡的查詢讀哪一條連線要定期核對                                                                          |
| 等待成本       | 帶進：BI 的查詢跟應用程式用同一個資料庫時，執行很久的報表查詢佔著 CPU 與磁碟讀取，應用程式的請求跟著變慢；逾時、從資料庫端取消與唯讀副本各自縮短或移走這段等待                                                                                                                                                                |
| 資源成本       | 帶進：Metabase 是 Java 程式，實跑的容器在跑過幾十筆查詢之後佔 1.59 GiB 記憶體；JVM 的堆積上限沒有設定時依機器的記憶體決定（這次的 OrbStack 虛擬機配了 15.66 GiB，上限是 4.2 GB），佔用量要在自己的主機上用 `docker stats` 量。應用程式資料庫另佔一個資料庫；BI 查詢用掉的 CPU 與磁碟讀取，連到唯讀副本時移到副本              |
| 財務成本       | 帶進：開源版自架時是主機與應用程式資料庫的費用。impersonation、Row and column security、下載權限與 serialization 在付費版，價格依方案與使用者數而定，以 Metabase 的價格頁為準                                                                                                                                                 |
| 協作成本       | 帶進：權限與 collection 的設定只在介面上，交接時接手的人要逐頁讀介面才知道現況；定期把兩份權限設定存成檔案之後，交接與比對改讀檔案                                                                                                                                                                                            |
| 故障面與責任   | 帶進新的失效方式與外洩路徑：BI 工具停機時營運看不到資料；應用程式資料庫存著連線密碼，開了快取時還存著查詢結果，它與它的備份成為另一個要保護的位置；開源版裡看得到結果就下載得到，存錯 collection 的查詢讓另一群人讀到不該讀的資料。資料庫角色的授權、BI 工具的群組與 collection、應用程式資料庫的加密金鑰，各要有一個負責的人 |

## 延伸閱讀：資料庫裡的權限設計、列級安全性、應用程式帳號的授權與成本框架

BI 角色讀得到的範圍怎麼在資料庫裡切出來，寫在 1.21 的〈個資分離、受控檢視表與唯附寫稽核的衝突化解〉：個資拆進獨立的表、分析角色只授權只投影非個資欄位的檢視表，以及檢視表加上 `security_barrier` 的條件；之後新增的表怎麼自動授權給這些角色，寫在同一篇的〈角色層的預設權限與資源逾時護欄〉。依租戶或使用者在資料庫裡過濾列的做法在 [PostgreSQL Security / RLS / Audit Logging](/backend/01-database/vendors/postgresql/security-rls-audit-logging/)；BI 工具用同一組帳號連線時，所有人在資料庫裡是同一個角色，列級安全性要依使用者不同，得靠付費版的 impersonation 或依讀者群分連線。應用程式與客服帳號的授權範圍、以及用系統目錄查詢列出每個角色能對哪些表做什麼，在 [PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限](/backend/01-database/vendors/postgresql/verify-ai-written-schema-and-sql/) 的〈權限：應用程式的連線帳號、客服帳號的授權範圍與之後新增的表〉，BI 帳號的授權可以用同一組查詢核對。圖形介面降低可見性成本、同時讓設定離開版本控制的整體取捨，在成本框架那一篇的〈圖形介面：降低可見性成本〉。
