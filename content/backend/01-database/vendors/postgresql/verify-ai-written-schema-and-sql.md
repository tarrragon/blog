---
title: "PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限"
date: 2026-12-08
description: "AI 產出的 PostgreSQL schema、migration 與報表查詢裡，在開發資料上跑出正確結果、要等金額累加、時區不同、資料量長大或權限被用到時才出錯的寫法：金額存成 double precision 或 money 與改用 numeric 時的捨入位置、時間存成 timestamp 而寫入時照連線的 TimeZone 存成當地時刻、報表再用 ::date 取日期，以及轉成 timestamptz 時用哪條連線的時區換算既有的值、執行時鎖住整張表、外鍵欄位沒有索引、報表條件包了轉型與 migration 裡建索引擋住寫入、應用程式帳號是表或資料庫的擁有者而客服帳號只對既有的表授權；PostgreSQL 17 實跑的輸出與文件出處、出事時排查要懂的概念、在既有資料庫找出同類寫法的系統目錄查詢，以及哪些產出的理解可以延後、讀懂這些寫法與跑系統目錄查詢降低和帶進的成本"
weight: 49
tags: ["backend", "database", "postgresql", "schema", "schema-design", "cost", "ai-assisted-ops"]
---

這篇整理 PostgreSQL 的 schema（本篇指表的結構定義：有哪些表、每一欄的型別與約束）、migration（依序套用、改變資料庫結構的版本化腳本）與報表查詢由 AI 產出之後，負責它們的工程師要自己讀懂、不能只看測試通過的寫法：金額欄位存成 `double precision` 或 `money` 時的累加誤差與地區設定，以及改用 `numeric` 之後仍要決定的捨入位置；時間欄位存成 `timestamp` 或 `timestamptz` 時，報表的一天從幾點起算，以及把 `timestamp` 轉成 `timestamptz` 的 migration 用哪條連線的時區換算既有的值、執行時鎖住整張表；外鍵（foreign key）欄位與報表條件是否用得上索引，以及 migration 裡建索引時擋住的寫入；應用程式與客服帳號能對表做哪些動作，以及之後新增的表授權給了誰。每一類寫出它在什麼條件下出錯、出事時排查要懂的概念，以及在既有資料庫上一次找出同類寫法的系統目錄（system catalog）查詢：系統目錄是 PostgreSQL 記錄表、欄位、索引、約束、角色與權限定義的內建表（`pg_index`、`pg_roles` 這類以 `pg_` 開頭的表），`information_schema` 是建在它上面、照 SQL 標準命名的視圖，本篇兩種都用。最後寫哪些產出的理解可以延後到出錯之後，以及讀懂這些寫法、跑系統目錄查詢降低與帶進的成本。文中的輸出都在 macOS 上用 Homebrew 安裝的 PostgreSQL 17.12、以 `initdb` 產生的預設設定實跑。

各類寫法的完整設定另有專篇，本篇寫到時連過去：索引方法的選擇與過多索引的代價在 [PostgreSQL Index Selection：B-tree / GIN / GiST / BRIN / Hash 對應 workload 的決策樹](/backend/01-database/vendors/postgresql/index-selection/)，不擋寫入的建索引與改表在 [PostgreSQL Online Schema Change：先用 ALTER 內建特性、不能解才 pg_repack / pg-osc](/backend/01-database/vendors/postgresql/online-schema-change/)，角色、`GRANT` 的授權單位與最小權限在 [SQL.16 SQL 的權限模型：角色、GRANT 的授權單位與最小權限](/backend/01-database/sql/privilege-model/)，執行 migration 的帳號與應用程式帳號分開之後的預設權限（default privileges）設定在 [1.21 資安、權限與合規決定的資料表設計](/backend/01-database/security-and-compliance-schema-decisions/)，列級安全性（Row-Level Security）與稽核在 [PostgreSQL Security / RLS / Audit Logging](/backend/01-database/vendors/postgresql/security-rls-audit-logging/)。查詢邏輯本身的對錯（JOIN 的條件、NULL、分組），在測試資料含有 NULL 的列與一對多的列時跑一次就看得出來，追問需求與盤點邊界情形的做法在 [SQL.0 一段查詢從需求到上線的決定：追問需求、設定判斷標準、選寫法、補前提、量代價、對邊界與交付](/backend/01-database/sql/decisions-from-requirement-to-shipping/)。

## 開發資料上看不出錯的寫法：AI 產出裡要自己讀懂的範圍

知識成本是工程師要懂一項技術、才寫得出與讀得懂它的設定所花的時間，AI 縮短的是其中「知道要寫什麼」的那一段：工程師描述需求，AI 產出 `CREATE TABLE`、migration 檔與報表查詢的初稿。這一段與 AI 帶進的成本，寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈AI：降低「知道要寫什麼」的知識成本〉。需求描述沒寫出金額要精確到小數第幾位、報表的一天從幾點起算、資料會長到多少筆、哪個帳號可以刪表時，這些約束由 AI 自己選一種能跑的寫法補上；補上的寫法是否符合這個服務的條件，要懂 PostgreSQL 的人讀過才判斷得了。

AI 產出裡的錯誤分成兩種：一種在開發資料上跑一次就露出來，一種在某個條件成立之後才出現。開發資料含有 NULL 的列與一對多的列時，查詢的 JOIN 條件寫錯、沒算到 NULL 的列，跑一次報表的數字就跟手算的不同，測試抓得到。照下表的寫法寫成的 schema 與查詢，在開發資料上跑出正確的結果：出錯的條件（連線的時區或 `lc_monetary` 不同、資料量長大、多支程式各自捨入、之後的 migration 新增表、應用程式的連線送出 DDL）不在開發資料裡，單筆金額的浮點誤差在輸出時又被捨入遮住，所以測試全部通過。本篇處理的是後一種（開發資料上跑對、條件成立之後才出錯）裡的下表那幾種寫法；同屬後一種而本篇不處理的，還有並行寫入（先查再插而沒有唯一約束）、排序規則（collation）在不同作業系統上的差異、`serial` 主鍵的整數溢位：

| 寫法                                                                            | 出錯的條件                                                                                                                                                | 出事時看到的現象                                                            |
| ------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| 金額存成 `double precision`                                                     | 金額加總、相減或比較相等                                                                                                                                  | 加總不捨入時帶著 `.000000000135` 這類尾數；全額退款的訂單被對帳判成還有餘額 |
| 金額存成 `money`                                                                | 在 `lc_monetary` 不同的連線讀取、轉型別或還原                                                                                                             | 另一條連線讀出的金額大小變了                                                |
| 金額存成 `numeric` 而沒宣告小數位數，或查詢在錯的一步 `round`                   | 分攤、除法，或兩支程式各自捨入                                                                                                                            | 分攤後的各筆加總跟總額差一分錢                                              |
| 時間存成 `timestamp`，或報表在 `timestamptz` 上用 `::date` 而沒寫時區           | 存下的時刻所屬的時區，或報表連線的 `TimeZone`，跟報表要的時區不同                                                                                         | 每日營收把台灣時間凌晨 0 點到 8 點的訂單算到前一天                          |
| 把 `timestamp` 轉成 `timestamptz`、或改金額型別的 migration                     | 執行轉換的連線 `TimeZone` 或 `lc_monetary` 跟寫入時不同；在正式資料量上執行                                                                               | 既有訂單的時間點整批偏移一個時差；轉換期間這張表的讀寫都停住                |
| 外鍵欄位沒有索引；報表條件把欄位包在轉型裡                                      | 資料量長大                                                                                                                                                | 刪一個顧客要整張掃過訂單表；報表查詢隨資料量變慢                            |
| migration 建索引沒加 `CONCURRENTLY`                                             | 在正式資料量上建索引                                                                                                                                      | 建索引的期間，下單的 `INSERT` 都在等                                        |
| 應用程式用表或資料庫的擁有者（owner）連線；客服帳號只對執行授權當下已有的表授權 | 應用程式的連線送出 DDL（ORM 啟動時自動同步 schema、沿用應用程式帳號的修資料腳本、整合測試的清理步驟連到正式資料庫）或 SQL 被注入；之後的 migration 新增表 | 一條錯誤的 SQL 刪掉整張表；客服帳號讀新表時收到 `permission denied`         |

下面各節逐列展開，各節用的是同一份訂單服務的 schema。

這幾類寫法沒讀懂就上線，留下的是 [Comprehension Debt（理解債）](/backend/knowledge-cards/comprehension-debt/)：平常運作時看不出差別，出事時排查的人要在報表對不上、服務變慢或資料被刪的當下補學型別、時區、索引與權限的概念，導入時省下的理解時間在出事時以排查時間付回來。這些寫法的錯誤還會寫進資料：浮點數的誤差與錯位的時刻跟著每一筆新訂單存下來，修正時除了改 schema，還要判斷既有的每一筆資料是在什麼條件下寫入的。所以讀懂的時間在導入時（AI 產出的 schema、migration 與查詢合進專案、開始存正式資料之前）付最划算，那時資料還少、還沒有使用者在用；下面每一節都附了系統目錄查詢，在既有的資料庫上跑一次，就列出欄位型別、資料庫與角色層的時區設定、缺索引的外鍵、擁有者與授權裡的同類寫法。從系統目錄裡查不到的，依要去讀的來源分成：

- **查詢與 migration 檔**：報表條件是否把欄位包在轉型裡、查詢在哪一步 `round`、建索引是否加了 `CONCURRENTLY`、改型別的 migration 什麼時候執行。報表條件寫在 view 或函式裡時，`pg_views`、`pg_proc` 查得到它的定義。
- **應用程式與 migration 工具自己的連線**：driver 送出的 `TimeZone` 與 `lc_monetary`、應用程式實際用哪個帳號連線。
- **應用程式送值的慣例**：送進 `timestamp` 欄位的值是否帶時差、不帶時差時代表哪個時區，寫在 ORM 或 driver 的設定裡。

## 一段訂單服務的需求與照它寫成的 schema

本篇的例子是一個小型訂單服務，需求描述如下：

> 建顧客表與訂單表，訂單記下顧客、金額與下單時間。每天早上出前一天的營收報表。客服用自己的帳號查訂單，不能改。

下面的 schema 與報表查詢照這段描述寫成，是本篇為了逐類示範而寫的一份，不是某個 AI 工具的原樣輸出；後面各節把它稱為起點 schema。需求沒寫出的約束，在這份 schema 裡各是一種能跑的寫法：金額用 `double precision`，下單時間用 `timestamp` 並以 `now()` 當預設值，報表用 `::date` 取日期，客服帳號的讀取權限用 `GRANT SELECT ON ALL TABLES` 授予。資料庫建立時指定 `OWNER shop_app`，migration 也用 `shop_app` 執行，所以資料庫與表的擁有者都是 `shop_app`；應用程式同樣用 `shop_app` 連線：

```sql
-- 以 superuser（postgres）建立帳號與資料庫；兩個密碼是示範用的值
CREATE ROLE shop_app LOGIN PASSWORD 'app-pass';
CREATE ROLE support LOGIN PASSWORD 'support-pass';
CREATE DATABASE shop OWNER shop_app;

-- migration 0001：以 shop_app 連進 shop 執行
CREATE TABLE customers (
  id   bigserial PRIMARY KEY,
  name text NOT NULL
);
CREATE TABLE orders (
  id          bigserial PRIMARY KEY,
  customer_id bigint NOT NULL REFERENCES customers (id),
  amount      double precision NOT NULL,
  created_at  timestamp NOT NULL DEFAULT now()
);
CREATE INDEX orders_created_at_idx ON orders (created_at);
GRANT SELECT ON ALL TABLES IN SCHEMA public TO support;

-- 每日營收報表：排程每天早上把前一天的日期填進條件
SELECT created_at::date AS day, count(*) AS orders, sum(amount) AS revenue
FROM orders
WHERE created_at::date = '2026-12-08'
GROUP BY 1;
```

開發環境的資料庫建在台北時區的筆電上，`SHOW timezone` 印出 `Asia/Taipei`。測試寫入台灣時間 12 月 8 日 07:30 與 13:00 的兩筆訂單；時間字串帶著 `+08`，先用 `::timestamptz` 轉成時間點，寫進 `timestamp` 欄位時，PostgreSQL 再照連線的 `TimeZone` 換成當地時刻存下，存下的值跟 `now()` 在那兩個時刻寫入的值相同。沒有轉型的字面值直接寫進 `timestamp` 時，`+08` 會被忽略，只存下日期與時刻（〈8.5.1.3〉）：

```sql
INSERT INTO customers (name) VALUES ('王小明');
INSERT INTO orders (customer_id, amount, created_at)
VALUES (1, 19.99, '2026-12-08 07:30:00+08'::timestamptz),
       (1, 19.99, '2026-12-08 13:00:00+08'::timestamptz);
```

報表查詢回傳 12 月 8 日兩筆、合計 39.98，跟手算的相同：

```text
    day     | orders | revenue
------------+--------+---------
 2026-12-08 |      2 |   39.98
(1 row)
```

正式環境的資料庫建在系統時區是 UTC 的主機上，`SHOW timezone` 印出 `UTC`（這次實驗用 `ALTER DATABASE shop SET timezone = 'UTC'` 模擬，`TimeZone` 的值怎麼決定寫在〈時間欄位的型別〉那一節）。寫入同樣兩筆訂單之後，同一條報表查詢在正式環境回傳 12 月 8 日只有一筆：

```text
    day     | orders | revenue
------------+--------+---------
 2026-12-08 |      1 |   19.99
(1 row)
```

07:30 那一筆被算到 12 月 7 日，成因在〈時間欄位的型別〉那一節。金額、索引與權限這幾類寫法，在這兩筆資料上還看不出錯，本篇在各自那一節另外加上讓它們出錯的資料或操作。

## 金額欄位的型別：double precision 的誤差、money 的地區設定與 numeric 的捨入位置

`double precision` 是二進位浮點數，存的是最接近輸入值的二進位分數。0.1、19.99 這類十進位小數換成二進位是無限循環的小數，存進去的值跟輸入差一點點；PostgreSQL 印出浮點數時，預設取最接近存放值的最短十進位寫法（〈8.1. Numeric Types〉的 8.1.3 Floating-Point Types），所以單獨一筆 `19.99` 印出來仍是 `19.99`，差異要等加總、相減或比較相等時才看得到：

```sql
-- 一千筆 19.99 的訂單加總
SELECT sum(19.99::double precision) FROM generate_series(1, 1000);
-- 付款 0.3，分兩次退款 0.1 與 0.2 之後的餘額
SELECT 0.3::double precision - 0.1 - 0.2 AS balance,
       0.3::double precision - 0.1 - 0.2 = 0 AS settled;
```

```text
        sum
--------------------
 19990.000000000135
(1 row)

         balance         | settled
-------------------------+---------
 -2.7755575615628914e-17 | f
(1 row)
```

報表把加總四捨五入到小數兩位時，`19990.000000000135` 印成 `19990.00`，看起來沒有錯；對帳程式用 `balance = 0` 判斷訂單是否結清時，這筆已經全額退款的訂單被判成還有 `-2.7755575615628914e-17` 的餘額。排查的人認得這個值是浮點數的表示誤差（representation error），就知道要查的是欄位的型別，退款紀錄的金額都對。PostgreSQL 的文件在浮點數那一節寫明，需要精確儲存與計算的值，例如金額，改用 `numeric`（同一份文件的 8.1.3）。

`numeric` 是十進位的數，加、減、乘的結果是精確的（〈8.1. Numeric Types〉的 8.1.2 Arbitrary Precision Numbers）。上面那條餘額查詢改成 `numeric` 之後，`balance` 是 `0.0`、`settled` 是 `t`。改用 `numeric` 之後表示誤差不再出現，捨入仍然會發生，發生在欄位宣告的小數位數與查詢裡的 `round` 這兩處：

```sql
SELECT 19.999::numeric(12,2) AS rounded_on_insert,
       0.005::numeric(12,2)  AS tie,
       100::numeric(12,2) / 3 AS split_in_three;
```

```text
 rounded_on_insert | tie  |   split_in_three
-------------------+------+---------------------
             20.00 | 0.01 | 33.3333333333333333
(1 row)
```

宣告成 `numeric(12,2)` 的欄位（12 是含小數在內的總位數，2 是小數位數，最大存到 9,999,999,999.99），存入小數超過兩位的值時，PostgreSQL 把它捨入到兩位再存，不報錯；捨入時剛好一半的值往遠離零的方向進位（`0.005` 變成 `0.01`），跟 `double precision` 在多數機器上進位到偶數的規則不同（8.1.2）。所以費率或單價有三位小數時，存進 `numeric(12,2)` 的值已經被捨入過，單價 0.125 存成 0.13，乘上一千件就多出 5 元。兩種進位規則並存時也會差一分：應用程式先算好金額再寫入、而應用程式的捨入規則是進位到偶數時，同一個 x.xx5 在應用程式與資料庫兩邊捨入出的值差一分，逐筆對帳時才看得到（從兩邊的捨入規則推論）。除法結果的小數位數由 PostgreSQL 決定，100 元分三份是 `33.3333333333333333`，捨入到分之後三份合計 99.99 元；分期付款、多人分攤、平台與商家分潤都會遇到這一分錢。剩下的那一分錢記在哪一份，是需求要寫明的商業規則，AI 產出的查詢在哪一步 `round`，就決定了那一分錢算進哪一筆。

`money` 型別存的是固定小數位數的金額，小數位數與輸出格式由 `lc_monetary` 決定（〈8.2. Monetary Types〉）。日圓沒有小數，同一個值在日文的地區設定（locale）下轉成 `money` 時就被捨入：

```sql
-- locale 名稱依作業系統而定，`locale -a` 列得出這台機器裝了哪些
SET lc_monetary = 'en_US.UTF-8';
SELECT 1234.5::money;
SET lc_monetary = 'ja_JP.UTF-8';
SELECT 1234.5::money;
```

```text
   money
-----------
 $1,234.50
(1 row)

 money
--------
 ¥1,235
(1 row)
```

`lc_monetary` 是連線可以自己 `SET` 的參數，而 `money` 欄位存的是一個整數，單位是寫入當下 `lc_monetary` 的最小貨幣單位；讀出時，PostgreSQL 照讀取那條連線的 `lc_monetary` 決定這個整數有幾位小數。所以在 `en_US` 的連線存進去的 1234.50，在 `ja_JP` 的連線讀出來是另一個金額：

```sql
-- 在另一個實驗用的資料庫執行，不建在 shop 裡
SET lc_monetary = 'en_US.UTF-8';
CREATE TABLE m2 (amount money);
INSERT INTO m2 VALUES (1234.5);
SELECT amount FROM m2;
SET lc_monetary = 'ja_JP.UTF-8';
SELECT amount, amount::numeric AS stored FROM m2;
```

```text
  amount
-----------
 $1,234.50
(1 row)

  amount  | stored
----------+--------
 ¥123,450 | 123450
(1 row)
```

`stored` 欄是存下來的整數 123450：在 `en_US` 下它是 123450 分，也就是 1234.50 元；在 `ja_JP` 下它被讀成 123450 日圓。`lc_monetary` 跟 `TimeZone` 一樣，`initdb` 依它執行環境的 locale 寫進 `postgresql.conf`，資料庫、角色與連線都能另設，所以正常運作的系統也會出現兩條 `lc_monetary` 不同的連線：資料庫搬到 locale 不同的主機、正式環境的備份還原到開發機、報表工具的連線另外設了 locale。文件寫明，把 `pg_dump` 匯出的備份（dump）還原到 `lc_monetary` 不同的資料庫時，`money` 的資料可能載入失敗；兩邊的 `lc_monetary` 相同或等價時，才照原來的金額載入（8.2）。

在既有的資料庫上找出這類欄位，查 `information_schema.columns` 裡型別是浮點數或 `money` 的欄位，以及沒有宣告小數位數的 `numeric`：沒宣告小數位數的 `numeric` 照應用程式送來的位數存，捨入發生在哪裡由應用程式決定。這條查詢只列出 `public` 這個 schema 裡的表：條件裡的 schema 是 [Schema（命名空間義）](/backend/01-database/sql/knowledge-cards/schema-namespace/)，跟開場說的表結構定義是同一個英文詞的另一個意思；表放在其他 schema 時，把 `'public'` 換成那個 schema 的名字。本篇的系統目錄查詢都用 superuser（或擁有全部表的角色）連進要檢查的那個資料庫執行：`information_schema` 的視圖只列出執行查詢的角色有權限的表與授權，用權限少的帳號跑，結果少列而不報錯。這次實驗用一個沒有任何授權的角色跑這條查詢，得到 0 列；用客服帳號查 `role_table_grants` 只看到 2 列，`postgres` 看到 23 列。託管服務多半不給 superuser 角色；拿不到時，改查 `pg_class`、`pg_attribute` 這類 `pg_catalog` 裡的表，它們不依執行查詢的角色過濾。

```sql
-- 以 superuser 連進要檢查的資料庫執行
SELECT table_name, column_name, data_type, numeric_precision, numeric_scale
FROM information_schema.columns
WHERE table_schema = 'public'
  AND (data_type IN ('real', 'double precision', 'money')
       OR (data_type = 'numeric' AND numeric_scale IS NULL))
ORDER BY table_name, column_name;
```

```text
 table_name | column_name |    data_type     | numeric_precision | numeric_scale
------------+-------------+------------------+-------------------+---------------
 orders     | amount      | double precision |                53 |
(1 row)
```

輸出的 `numeric_scale` 欄是空的，代表沒宣告小數位數；`numeric_precision` 欄的 53 是 `double precision` 尾數的二進位位數，判讀用不到。列出的欄位依它存的內容與型別分成幾種情形：

- **存金額或要精確加總的數量、型別是浮點數**：每一次加總與比較都帶著表示誤差，已經存進去的值也帶著它，所以修正除了把型別換成 `numeric`，還包括在轉換的 migration 寫明捨入到幾位，例如 `ALTER TABLE orders ALTER COLUMN amount TYPE numeric(12,2) USING round(amount::numeric, 2)`。服務有多種幣別、各幣別的小數位數不同時（日圓沒有小數，科威特第納爾有三位），固定的 `numeric(12,2)` 與 `round(…, 2)` 會把三位小數幣別的第三位捨掉而且寫回資料，這時照下面沒宣告小數位數那一項的做法處理。用 `bigint` 存最小的貨幣單位（以分計）同樣沒有表示誤差，捨入發生在換算成分的那一步。這些改型別的 migration 執行時都鎖住整張表並改寫它，鎖與替代做法寫在〈時間欄位的型別〉裡改欄位型別時的鎖與改寫那一段。
- **存金額、型別是 `money`**：讀出的金額隨讀取那條連線的 `lc_monetary` 變，換成 `numeric` 之後金額不再依賴連線的設定。轉換本身也照執行 migration 那條連線的 `lc_monetary` 換算存下來的整數：這次實驗在 `ja_JP` 的連線裡，把 `en_US` 寫入的 1234.50 轉成 `numeric(12,2)`，得到 123450.00；在 `en_US` 的連線裡轉換才是 1234.50。所以轉換的 migration 要在 `lc_monetary` 跟寫入時相同的連線裡執行，例如在同一個交易裡先 `SET LOCAL lc_monetary = 'en_US.UTF-8'`。
- **存金額、型別是沒宣告小數位數的 `numeric`，服務只有一種幣別**：每一支寫入的程式各自決定捨入到幾位，同一筆金額經過兩支程式可能存成不同的值；宣告小數位數之後，捨入固定發生在寫入資料庫的那一刻。
- **存金額、型別是沒宣告小數位數的 `numeric`，服務有多種幣別而各幣別的小數位數不同**：不宣告小數位數是為了容納各幣別，捨入到幾位依幣別決定，那個規則寫在應用程式裡，要讀懂的是應用程式的捨入程式碼；欄位的型別在這種情形下是刻意的選擇，不必改。
- **存會乘上金額的比例（稅率、分潤比例、匯率、折扣率）**：照金額處理，用宣告了足夠小數位數的 `numeric`；位數依費率的精度決定（推論）。
- **存量測值，以及不參與金額計算的比例（感測讀數、評分）**：這類數字本身就帶量測誤差，浮點數是合適的型別。

## 時間欄位的型別：timestamp 與 timestamptz、轉換既有的值時用的時區與鎖，以及報表的一天從幾點起算

`timestamp`（全名 `timestamp without time zone`）存的是一個日期與時刻，例如「12 月 7 日 23:30」，不記錄這是哪個時區的時刻；`timestamptz`（`timestamp with time zone`）存的是一個時間點，PostgreSQL 內部以 UTC 存放，輸出時換成連線當下的 `TimeZone` 顯示（〈8.5. Date/Time Types〉的 8.5.1.3 Time Stamps）。兩者互相轉換時，PostgreSQL 把 `timestamp` 的值當成連線 `TimeZone` 的當地時刻（同一節）。

連線的 `TimeZone` 只決定以時間點送進來的值（`now()` 的結果、帶時差的字串轉成 `timestamptz`）存成哪個當地時刻。應用程式送出不帶時差的值時，PostgreSQL 原樣存下，跟連線的 `TimeZone` 無關：這次實驗把 `'2026-12-07 23:30:00'` 分別在台北與 UTC 的連線寫進 `timestamp` 欄位，兩列都存成 23:30。這種值代表哪個時區，是應用程式的慣例（例如 ORM 一律送 UTC 時刻），要讀 ORM 或 driver 的設定才知道；同一欄可能混著兩種來源，沒給值的列由 `DEFAULT now()` 照連線時區填，其餘的列是應用程式送來的時刻。

起點 schema 的 `created_at` 是 `timestamp`，而預設值 `now()` 回傳的是 `timestamptz`，所以寫入時 PostgreSQL 照寫入那條連線的 `TimeZone`，把時間點換成當地時刻再存。正式環境的連線 `TimeZone` 是 UTC，台灣時間 07:30 的訂單存成 12 月 7 日 23:30；之後把連線的 `TimeZone` 改成台北，存下來的值不跟著變：

```sql
SELECT id, created_at FROM orders ORDER BY id;
SET timezone = 'Asia/Taipei';
SELECT id, created_at FROM orders ORDER BY id;
```

```text
 id |     created_at
----+---------------------
  1 | 2026-12-07 23:30:00
  2 | 2026-12-08 05:00:00
(2 rows)

 id |     created_at
----+---------------------
  1 | 2026-12-07 23:30:00
  2 | 2026-12-08 05:00:00
(2 rows)
```

PostgreSQL 算報表的 `created_at::date` 時，取的是存下來的日期部分，所以台灣時間 00:00 到 08:00 之間的訂單，在正式環境都被算到前一天。開發環境的連線 `TimeZone` 是台北，存下來的就是台灣時間，同一條查詢在那裡算得對。

連線的 `TimeZone` 由幾層設定決定，後一層蓋過前一層：

- **內建預設值**：GMT。
- **`postgresql.conf`**：`initdb` 建立資料目錄（data directory）時，把它執行環境的時區（`TZ` 環境變數，沒設時是作業系統的時區設定）寫進這個檔（〈19.11. Client Connection Defaults〉的 `TimeZone`）。
- **資料庫與角色層**：管理者用 `ALTER DATABASE … SET timezone`、`ALTER ROLE … SET timezone` 另設。
- **連線**：連線建立之後，用戶端送 `SET timezone`；用 libpq 的程式也可以用環境變數 `PGTZ` 設定（〈32.15. Environment Variables〉）。

所以同一份 schema，`initdb` 在時區是台北的筆電上執行與在系統時區是 UTC 的主機上執行，連線的 `TimeZone` 就不同，`timestamp` 欄位存下來的時刻也不同。出事時排查的人手上是一欄只有日期與時刻的資料，`timestamp` 的值不帶時區；要判斷某一筆是哪個時區的時刻，得查寫入那段期間應用程式連線的 `TimeZone`，應用程式自己送時刻時還要查它送值的慣例；資料庫搬過主機、應用程式換過連線設定時，不同期間寫入的資料可能是不同時區的時刻。

把欄位改成 `timestamptz` 時，PostgreSQL 執行 `ALTER COLUMN … TYPE timestamptz`，一樣把既有的值當成執行這條 migration 的連線 `TimeZone` 的當地時刻。同一筆 12 月 7 日 23:30，在 `TimeZone` 是台北的連線裡轉換，被當成台灣時間 23:30，也就是 UTC 15:30；在 `TimeZone` 是 UTC 的連線裡轉換，才是它實際的時間點。PostgreSQL 的 DDL 可以放進交易（Transactional DDL（交易性 DDL）），所以下面把轉換包在交易裡，看完結果就 `ROLLBACK`，欄位回到 `timestamp`；本篇其他把 `ALTER`、`DROP` 包在 `BEGIN … ROLLBACK` 裡的示範也是同一個做法：

```sql
-- 在台北時區的連線裡轉換，轉換後用 UTC 顯示
-- SET LOCAL 只作用到這個交易結束
BEGIN;
SET LOCAL timezone = 'Asia/Taipei';
ALTER TABLE orders ALTER COLUMN created_at TYPE timestamptz;
SET LOCAL timezone = 'UTC';
SELECT id, created_at FROM orders ORDER BY id;
ROLLBACK;

-- 在 UTC 的連線裡轉換，轉換後用台北時區顯示
BEGIN;
SET LOCAL timezone = 'UTC';
ALTER TABLE orders ALTER COLUMN created_at TYPE timestamptz;
SET LOCAL timezone = 'Asia/Taipei';
SELECT id, created_at FROM orders ORDER BY id;
ROLLBACK;
```

```text
 id |       created_at
----+------------------------
  1 | 2026-12-07 15:30:00+00
  2 | 2026-12-07 21:00:00+00
(2 rows)

 id |       created_at
----+------------------------
  1 | 2026-12-08 07:30:00+08
  2 | 2026-12-08 13:00:00+08
(2 rows)
```

所以這條 migration 轉換出的時間點，由執行它的那條連線的 `TimeZone` 決定：migration 連線的 `TimeZone` 等於既有的值寫入時的連線時區時，轉換出來的才是實際的時間點。migration 連線的 `TimeZone` 不一定寫在 migration 工具的設定檔裡：工具沒有另外設定時，連線取的是資料庫與角色層的設定或 `postgresql.conf` 的值，有些 driver 還會在連線時自己送出 `TimeZone`（PostgreSQL 的 JDBC driver 送 JVM 的預設時區，透過 JDBC 連線的 migration 工具都受影響）。要知道轉換實際用的時區，從 migration 工具自己的連線執行一次 `SELECT current_setting('TimeZone')`，把結果印進它的 log；用 psql 另開一條連線讀到的是 psql 那條連線的值。

在 `USING` 子句裡寫明時區，轉換就不依賴連線的 `TimeZone`。下面在 `TimeZone` 是台北的連線裡，用 `USING` 指定既有的值是 UTC 的時刻，轉出來的是實際的時間點：

```sql
BEGIN;
SET LOCAL timezone = 'Asia/Taipei';
ALTER TABLE orders ALTER COLUMN created_at TYPE timestamptz
  USING created_at AT TIME ZONE 'UTC';   -- 'UTC' 換成這些值代表的時區
SELECT id, created_at FROM orders ORDER BY id;
ROLLBACK;
```

```text
 id |       created_at
----+------------------------
  1 | 2026-12-08 07:30:00+08
  2 | 2026-12-08 13:00:00+08
(2 rows)
```

資料庫搬過主機、不同期間寫入的值是不同時區的時刻時，一個時區只讓其中一段期間換算正確，其他期間的值偏移搬遷前後兩個時區的時差；這時 `USING` 依寫入期間各自指定時區（`CASE WHEN created_at < '<搬遷的時刻>' THEN created_at AT TIME ZONE '<舊主機的時區>' ELSE created_at AT TIME ZONE '<新主機的時區>' END`）。同一段期間有幾個寫入者（應用程式、排程、匯入工具）各用不同的時區寫進同一欄時，依時間切段拆不開，要有記錄寫入來源的欄位才回推得了。轉換用錯時區時，每日報表只有接近日界的訂單換了日期，總筆數不變，月總額只在月界前後一個時差內的訂單上有差，所以這種錯誤很少被及時發現；發現時，轉換之後新寫入的值已經是正確的時間點，修正要以轉換的時刻為界，只重新換算轉換之前寫入的那些列，轉換之後寫入的列不必動（從轉換的機制推論）。搬遷或匯入腳本把不帶時差的時間字串寫進 `timestamptz` 欄位時，也照腳本連線的 `TimeZone` 解讀，所以腳本裡同樣要寫明時區（字串帶時差，或用 `AT TIME ZONE`）。

改欄位型別的 migration 還有一個資料量才看得到的代價：`ALTER COLUMN … TYPE` 拿 `ACCESS EXCLUSIVE` 鎖，執行期間這張表的讀寫都停住，多數情形還要改寫整張表並重建索引（〈ALTER TABLE〉）。這次實驗比對表的檔案編號（`pg_class.relfilenode`）：在 `TimeZone` 是 UTC 的連線裡不帶 `USING` 把 `timestamp` 轉成 `timestamptz`，表沒有改寫；在台北時區的連線裡轉、帶 `USING`，或把 `double precision` 轉成 `numeric`，整張表都改寫了。改寫的時間隨列數增加，在正式資料量上就是一段停機；不停機的替代做法是新增一欄、分批回填、再切換，步驟在 Online Schema Change 那一篇。

下面依日期分組與只取一天的查詢，輸出都是在 `TimeZone` 是 UTC 的連線裡把欄位轉成 `timestamptz` 並提交之後跑的：

```sql
ALTER TABLE orders ALTER COLUMN created_at TYPE timestamptz;
```

改成 `timestamptz` 之後，欄位存的是正確的時間點，報表的一天從幾點起算仍由查詢決定：PostgreSQL 算 `created_at::date` 時照連線的 `TimeZone` 切日期，在 UTC 的連線裡，同樣兩筆訂單仍然分在 12 月 7 日與 8 日。報表要依台灣日期切時，查詢裡要寫明時區：

```sql
-- 照連線的 TimeZone（UTC）切日期
SELECT created_at::date AS day, count(*) FROM orders GROUP BY 1 ORDER BY 1;
-- 寫明依台灣時間切日期
SELECT (created_at AT TIME ZONE 'Asia/Taipei')::date AS day, count(*)
FROM orders GROUP BY 1 ORDER BY 1;
```

```text
    day     | count
------------+-------
 2026-12-07 |     1
 2026-12-08 |     1
(2 rows)

    day     | count
------------+-------
 2026-12-08 |     2
(1 row)
```

報表只取一天時，條件寫成帶時區的範圍，兩個邊界是報表時區那一天的 00:00 與隔天的 00:00。台灣沒有夏令時間，所以寫固定的 `+08`；報表時區有夏令時間時，邊界寫成 `'2026-12-08'::timestamp AT TIME ZONE '<時區名>'`，固定的時差會讓半年的日界錯一小時。這個條件裡的 `created_at` 沒有包在函式或轉型裡，起點 schema 建在 `created_at` 上的索引 `orders_created_at_idx` 也用得上：

```sql
SELECT count(*) AS orders, sum(amount) AS revenue
FROM orders
WHERE created_at >= '2026-12-08 00:00:00+08'
  AND created_at <  '2026-12-09 00:00:00+08';
```

```text
 orders | revenue
--------+---------
      2 |   39.98
(1 row)
```

`AT TIME ZONE` 換算與帶 `+08` 的範圍條件，都要在欄位改成 `timestamptz` 之後才照台灣時間切日期。在起點 schema 的 `timestamp` 欄位上、`TimeZone` 是 UTC 的正式環境連線裡，PostgreSQL 算 `AT TIME ZONE 'Asia/Taipei'` 時把存下來的 23:30 與 05:00 當成台灣時間，再照連線的 UTC 切日期，兩筆都算到 12 月 7 日（`2026-12-07 | 2`）；範圍條件字面值裡的 `+08` 在跟 `timestamp` 比較時被忽略（〈8.5.1.3〉），只得到 05:00 那一筆（`orders` 是 1、`revenue` 是 19.99）。

在既有的資料庫上找出這類欄位與設定，查 `timestamp without time zone` 的欄位、資料庫與角色層設了 `TimeZone` 的紀錄，以及目前這條連線的 `TimeZone` 取自哪一層（`pg_settings` 的 `source` 欄：`configuration file` 是 `postgresql.conf`，`database`、`user`、`database user` 是資料庫、角色與兩者合起來那一層，`client`、`session` 是用戶端送的，`default` 是內建預設值）；這幾層的覆蓋順序與各自影響哪些連線，在 [GUC（PostgreSQL 的設定參數）](/backend/knowledge-cards/guc/) 卡。查 `timestamp` 欄位的那一條只列出 `public` 裡的表；`pg_db_role_setting` 列出整個叢集的資料庫與角色層設定，不分 schema。下面的輸出取自起點的 schema，`created_at` 還沒轉換：

```sql
-- 以 superuser 連進要檢查的資料庫執行；'public' 換成表所在的 schema
SELECT table_name, column_name, data_type
FROM information_schema.columns
WHERE table_schema = 'public'
  AND data_type = 'timestamp without time zone'
ORDER BY table_name, column_name;

SELECT coalesce(d.datname, '(全部資料庫)') AS database,
       coalesce(r.rolname, '(全部角色)') AS role,
       s.setconfig
FROM pg_db_role_setting s
LEFT JOIN pg_database d ON d.oid = s.setdatabase
LEFT JOIN pg_roles r ON r.oid = s.setrole
WHERE EXISTS (SELECT 1 FROM unnest(s.setconfig) c WHERE c ILIKE 'timezone=%');

SELECT setting, source FROM pg_settings WHERE name = 'TimeZone';
```

```text
 table_name | column_name |          data_type
------------+-------------+-----------------------------
 orders     | created_at  | timestamp without time zone
(1 row)

 database |    role    |   setconfig
----------+------------+----------------
 shop     | (全部角色) | {TimeZone=UTC}
(1 row)

 setting |  source
---------+----------
 UTC     | database
(1 row)
```

列出的 `timestamp` 欄位依它存的內容分成兩種。存下單、付款、登入這類發生在某一刻的事件時，欄位要存的是時間點，而 `timestamp` 只留下一個當地時刻：值由 `now()` 或帶時差的字串填入時，連線的時區一變，同一刻就存成不同的值，值由應用程式不帶時差送來時，代表哪個時區只寫在應用程式的慣例裡；換成 `timestamptz` 之後存的是時間點本身，既有的值換算成哪一刻，由執行轉換的那條連線的時區決定。存「2027 年 3 月 1 日 09:00 在門市當地的預約」這類依當地日曆定義的時刻時，當地的時區規則（例如夏令時間）改了，這個時刻也不該跟著換算，`timestamp` 存的正是這個意思；不帶日期、每天重複的時刻（每天 09:00 開店）是 `time` 型別的用途。設定那一條查詢列出的是資料庫與角色層的值，`pg_settings` 那一條列出的是執行查詢那條連線的 `TimeZone` 與來源；應用程式的連線可能由 driver 或連線設定另外送出 `TimeZone`，這個值要從應用程式自己的資料庫連線執行一次 `SELECT current_setting('TimeZone')` 才讀得到，例如在應用程式啟動時把結果寫進 log。

## 索引：外鍵欄位、報表條件的寫法與 migration 裡建索引時的鎖

外鍵宣告之後，被參照的一方（父表 `customers` 的 `id`）是主鍵（primary key），本來就有索引；參照的一方（子表 `orders` 的 `customer_id`），PostgreSQL 不會自動替它建索引。刪除 `customers` 的一列、或改它的 `id` 時，PostgreSQL 要在 `orders` 找出還參照舊值的列，沒有索引就整張掃過。文件寫了不自動建的理由：不是每個外鍵都需要這個索引，而且索引的建法有很多種選擇（〈5.5. Constraints〉的 5.5.5 Foreign Keys）。父表的列從不刪除、也沒有依顧客查訂單的查詢時，少這個索引就少一份每次寫入 `orders` 時的索引維護（從索引的維護機制推論）。另一個方向的檢查，也就是寫入 `orders` 時到 `customers` 確認顧客存在，以及要不要宣告外鍵的取捨，在 [1.16 Schema 設計決定的查詢代價：可空性、排序鍵唯一性、表寬、一對多的切法、比較規則、外鍵執法，以及從另一張表取值時的複製與引用](/backend/01-database/design-decisions-price-every-query/) 的〈外鍵的宣告與執法〉。

外鍵檢查的成本要在接近正式資料量的表上才看得到。下面另建一個資料庫、套用同一份 schema（不含前面的顧客與訂單），產生 1 萬個顧客（`id` 是 1 到 10000）與 100 萬筆訂單，`customer_id` 只填到 9999，所以顧客 10000 沒有任何訂單，刪除它不會違反外鍵。訂單的 `created_at` 從 2026-01-01 起每 30 秒一筆，排到 12 月中，每天 2880 筆。`ANALYZE` 讓查詢規劃器（planner，站上的卡是 [Query Optimizer（查詢最佳化器）](/backend/01-database/sql/knowledge-cards/query-optimizer/)）拿到新資料的統計值，少了它，planner 照建表時的估計選計畫。`EXPLAIN ANALYZE` 會實際執行後面的 `DELETE`，所以包在交易裡，量完 `ROLLBACK`。執行計畫（planner 為一條查詢選的執行步驟，`EXPLAIN` 印出）的讀法在 [PostgreSQL Query Optimization：EXPLAIN、auto_explain、pg_hint_plan 與 planner 選錯 plan 的 production case](/backend/01-database/vendors/postgresql/query-optimization/) 的〈EXPLAIN、EXPLAIN ANALYZE 與 auto_explain〉：

```sql
INSERT INTO customers (name) SELECT 'c' || g FROM generate_series(1, 10000) g;
INSERT INTO orders (customer_id, amount, created_at)
SELECT 1 + (g % 9999), 19.99, timestamp '2026-01-01' + g * interval '30 seconds'
FROM generate_series(1, 1000000) g;
ANALYZE customers, orders;

BEGIN;
EXPLAIN (ANALYZE, COSTS OFF) DELETE FROM customers WHERE id = 10000;
ROLLBACK;
```

```text
                                          QUERY PLAN
----------------------------------------------------------------------------------------------
 Delete on customers (actual time=0.063..0.066 rows=0 loops=1)
   ->  Index Scan using customers_pkey on customers (actual time=0.009..0.009 rows=1 loops=1)
         Index Cond: (id = 10000)
 Planning Time: 0.195 ms
 Trigger for constraint orders_customer_id_fkey: time=26.619 calls=1
 Execution Time: 26.747 ms
(6 rows)
```

`Trigger for constraint orders_customer_id_fkey` 那一行是外鍵檢查花的時間：刪除 `customers` 的一列只花了不到 0.1 毫秒，其餘的時間都花在外鍵檢查整張掃過 `orders`。在 `orders (customer_id)` 建索引之後重跑，同一行變成 `time=0.147 calls=1`。這兩個時間是這台機器的量測，換一台機器會不同；被刪的顧客沒有訂單時，外鍵檢查要讀的列數在沒有索引時等於 `orders` 的總列數，所以它的時間隨訂單表長大而增加，一個清除停用帳號的批次刪一萬個沒有訂單的顧客，外鍵檢查逐列觸發，就是一萬次對 `orders` 的全表掃描（sequential scan），照這台機器量到的 26.6 毫秒推算是四分多鐘（沒有實跑這個批次），訂單表長大十倍，這段時間也約長十倍。外鍵沒寫 `ON DELETE` 動作時（預設 `NO ACTION`），被刪的顧客還有訂單，檢查找到第一筆就停下並報錯，刪除不會成功；外鍵寫了 `ON DELETE CASCADE` 或 `SET NULL` 時，有訂單的顧客也刪得掉，PostgreSQL 每刪一個顧客都整張掃過子表，找出所有子列逐一刪除或改值（〈5.5.5〉）；子表再被別的表引用時，逐層再掃（從機制推論）。修正是補上 `orders (customer_id)` 的索引，而在正式資料上補索引本身也有代價，寫在本節建索引的鎖那一段。

缺外鍵索引與包了轉型的條件在開發資料上看不出來，因為資料少的表，planner 本來就選全表掃描。開發環境的 `orders` 只有幾十筆時，即使 `created_at` 有索引，範圍條件的執行計畫仍是 `Seq Scan`：

```sql
EXPLAIN SELECT count(*), sum(amount) FROM orders
WHERE created_at >= '2026-12-07' AND created_at < '2026-12-08';
```

```text
                                                                         QUERY PLAN
------------------------------------------------------------------------------------------------------------------------------------------------------------
 Aggregate  (cost=1.48..1.49 rows=1 width=16)
   ->  Seq Scan on orders  (cost=0.00..1.48 rows=1 width=8)
         Filter: ((created_at >= '2026-12-07 00:00:00'::timestamp without time zone) AND (created_at < '2026-12-08 00:00:00'::timestamp without time zone))
(3 rows)
```

執行計畫反映的是 planner 對當下資料量的選擇，所以幾十筆資料上的 `Seq Scan` 不代表索引在正式資料量上用不上；上面用 `generate_series` 產生百萬筆訂單，就是為了讓計畫反映接近正式的資料量。

報表條件的寫法決定索引是否用得上。起點的報表條件是 `created_at::date = '…'`，PostgreSQL 比對的是轉型之後的值，而 `orders_created_at_idx` 排序的是轉型之前的 `created_at`，planner 用不上它；這種把欄位包在函式或轉型裡、因此用不上索引的條件，是 Sargable（可走索引的條件形狀）的反面。在 100 萬筆訂單上，這條查詢的計畫是平行的全表掃描（`Parallel Seq Scan`）。換成〈時間欄位的型別〉那一節的範圍條件，計畫改成 `Index Scan`。同一個 `::date` 條件出現在每次載入頁面都會跑的後台列表或 API 時，每一次請求都付一次全表掃描，跟每天跑一次的報表代價不同：

```sql
EXPLAIN SELECT count(*), sum(amount) FROM orders WHERE created_at::date = '2026-12-07';
EXPLAIN SELECT count(*), sum(amount) FROM orders
WHERE created_at >= '2026-12-07' AND created_at < '2026-12-08';
```

```text
                                       QUERY PLAN
----------------------------------------------------------------------------------------
 Finalize Aggregate  (cost=14613.64..14613.65 rows=1 width=16)
   ->  Gather  (cost=14613.42..14613.63 rows=2 width=16)
         Workers Planned: 2
         ->  Partial Aggregate  (cost=13613.42..13613.43 rows=1 width=16)
               ->  Parallel Seq Scan on orders  (cost=0.00..13603.00 rows=2083 width=8)
                     Filter: ((created_at)::date = '2026-12-07'::date)
(6 rows)

                                                                           QUERY PLAN
----------------------------------------------------------------------------------------------------------------------------------------------------------------
 Aggregate  (cost=120.82..120.83 rows=1 width=16)
   ->  Index Scan using orders_created_at_idx on orders  (cost=0.42..107.74 rows=2616 width=8)
         Index Cond: ((created_at >= '2026-12-07 00:00:00'::timestamp without time zone) AND (created_at < '2026-12-08 00:00:00'::timestamp without time zone))
(3 rows)
```

這組百萬筆的資料是在 `timestamp` 欄位上產生的，所以範圍條件寫成不帶時區的日期；欄位改成 `timestamptz` 之後，照〈時間欄位的型別〉那一節寫成帶 `+08` 的範圍。

migration 補索引的寫法還有一個資料量才看得到的代價：`CREATE INDEX` 不加 `CONCURRENTLY` 時，建索引時拿的鎖（lock）擋住這張表的寫入，直到索引建好，讀取照常（〈CREATE INDEX〉）。開發資料上建索引一瞬間就完成；在正式資料上，建索引的期間下單的 `INSERT` 都在等，建得越久，等到逾時失敗的下單請求越多。加上 `CONCURRENTLY` 時，PostgreSQL 建索引的期間不擋寫入，代價是要掃兩次表、等所有可能修改或用到這個索引的交易結束，花的時間明顯較長，而且不能在交易區塊（transaction block）裡執行（同一份文件）。有長時間執行的報表交易、或連線池留下沒有結束的交易時，`CREATE INDEX CONCURRENTLY` 停在等待，migration 看起來卡住不動。兩種寫法並列如下，在交易區塊裡執行加了 `CONCURRENTLY` 的那一條時，PostgreSQL 回 `CREATE INDEX CONCURRENTLY cannot run inside a transaction block`：

```sql
-- 擋寫入、不擋讀取，可以放在 migration 的交易裡
CREATE INDEX orders_customer_id_idx ON orders (customer_id);

-- 不擋寫入；不能在交易區塊裡執行，這個 migration 要設成不包交易
CREATE INDEX CONCURRENTLY orders_customer_id_idx ON orders (customer_id);
```

migration 工具預設把每個 migration 包在交易裡執行，PostgreSQL 的 DDL 也跟著交易回滾（Transactional DDL），所以 migration 失敗時整批回滾；`CREATE INDEX CONCURRENTLY` 不能包在交易裡，是這個預設的例外，要照那個工具的設定讓這一個 migration 不包交易（goose、Django 這類工具的寫法與不包交易時部分失敗的實測，在 [1.20 Schema 變更由誰寫出、何時套用：應用程式啟動時依 model 改 schema、從 model 差異產生 migration 檔、宣告目標 schema 與手寫版本化 migration](/backend/01-database/schema-change-management/)）。分割表（partitioned table）上不能直接 `CREATE INDEX CONCURRENTLY`，要在各分割區各自加 `CONCURRENTLY` 建好，再在父表建分割索引（〈CREATE INDEX〉）。不包交易的 migration 裡有兩條以上的語句時，後面那條失敗會留下前面已經做完的改動；只含這一條 `CREATE INDEX CONCURRENTLY` 時，失敗留下的只有一個無效索引。`CONCURRENTLY` 在 PostgreSQL 各種改表做法裡的位置，在 [PostgreSQL Online Schema Change：先用 ALTER 內建特性、不能解才 pg_repack / pg-osc](/backend/01-database/vendors/postgresql/online-schema-change/) 的〈Concurrent index（不擋讀寫）〉；建到一半被中斷、留下的無效索引怎麼找出與清掉，在同一篇的〈CREATE INDEX CONCURRENTLY 失敗清理〉。

在既有的資料庫上找出沒有索引的外鍵，查每個外鍵約束是否有一個索引，開頭幾個欄位就是外鍵的欄位。這條查詢不篩 schema，列出整個資料庫的外鍵：

```sql
SELECT c.conrelid::regclass AS child_table,
       c.conname AS foreign_key,
       array_agg(a.attname ORDER BY k.ord) AS columns
FROM pg_constraint c
CROSS JOIN LATERAL unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord)
JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum
WHERE c.contype = 'f'
  AND NOT EXISTS (
    SELECT 1
    FROM pg_index i
    WHERE i.indrelid = c.conrelid
      AND i.indisvalid
      AND i.indpred IS NULL
      AND (i.indkey::int2[])[0:cardinality(c.conkey) - 1] @> c.conkey
  )
GROUP BY c.conrelid, c.conname
ORDER BY 1, 2;
```

```text
 child_table |       foreign_key       |    columns
-------------+-------------------------+---------------
 orders      | orders_customer_id_fkey | {customer_id}
(1 row)
```

`pg_index.indkey` 依序記著索引的欄位編號，查詢用 `[0:n-1]` 取出開頭 n 個，再用 `@>` 確認外鍵的欄位都在裡面。外鍵欄位不在開頭的索引，例如 `(created_at, customer_id)`，外鍵檢查依 `customer_id` 找列時用不上，所以不算：這次實驗建了這個索引之後，查詢仍列出 `orders_customer_id_fkey`；改建 `(customer_id)` 之後，這一列就不再出現。查詢另外用 `indisvalid` 與 `indpred IS NULL` 把 `CONCURRENTLY` 失敗留下的無效索引與只涵蓋部分列的索引（partial index）排除在外：無效索引 planner 不用；部分索引只在查詢條件符合它的 `WHERE` 時才用得上，外鍵檢查用不上；這次實驗只建 `(customer_id) WHERE amount > 100` 時，查詢仍列出這個外鍵。

列出的外鍵依父表的用法分兩種。父表會刪列或改主鍵、或有依這個欄位查子表的查詢時，沒有索引的外鍵讓每一次刪除都整張掃過子表，時間隨子表的列數增加，上面量到的是 26.6 毫秒對 0.147 毫秒；父表只增不刪、也沒有依這個欄位查子表的查詢時，外鍵檢查與查詢都用不到這個索引，它只帶來每次寫入子表時多一份的維護。報表條件是否把欄位包在轉型裡，屬於〈開發資料上看不出錯的寫法〉末段列的、要讀查詢本身的那幾項；在正式環境自動記下慢查詢執行計畫的 auto_explain，在 Query Optimization 那一篇的〈auto_explain：Production query 自動 capture〉。

## 權限：應用程式的連線帳號、客服帳號的授權範圍與之後新增的表

PostgreSQL 裡表的擁有者能改表的結構、刪掉整張表，這項權利屬於擁有者本身，`GRANT` 與 `REVOKE` 改不了它，擁有者角色的成員也用得到這項權利，沒設繼承的成員要先 `SET ROLE`（〈5.8. Privileges〉；擁有者在權限系統裡的定義見 [Object Owner（資料庫物件的擁有者）](/backend/01-database/sql/knowledge-cards/object-owner/) 卡）。[SQL.16 SQL 的權限模型：角色、GRANT 的授權單位與最小權限](/backend/01-database/sql/privilege-model/) 講的帳號能做的動作，是 `GRANT` 授予的那一組；修改與刪除物件的權利不在那一組裡，屬於擁有者。能刪表的還有 schema 的擁有者：PostgreSQL 15 起，新建的資料庫裡 `public` 這個 schema 預設由 `pg_database_owner` 擁有，也就是由資料庫的擁有者擁有（從舊版升級或還原的資料庫保留原本的擁有者，以本節最後的 `schema_owner` 查詢結果為準），所以應用程式帳號只要是資料庫的擁有者，就算表改由另一個帳號擁有，它仍然刪得掉 `public` 裡的每一張表（〈DROP TABLE〉、〈Predefined Roles〉）；這次實驗把一張表的擁有者換成另一個角色，`shop_app` 照樣 `DROP TABLE` 成功。起點的 migration 用 `shop_app` 執行，表的擁有者就是 `shop_app`；應用程式也用 `shop_app` 連線，所以應用程式的連線能刪表：

```sql
-- 以 shop_app 連線；DROP TABLE 在 ROLLBACK 之前鎖住整張表，
-- 正式資料庫上改用本節最後的系統目錄查詢判斷
BEGIN;
DROP TABLE orders;
ROLLBACK;
```

```text
BEGIN
DROP TABLE
ROLLBACK
```

應用程式平常不送 `DROP TABLE`，這項擁有者的權利要等應用程式的連線送出 DDL 時才被用到：ORM 在應用程式啟動時依模型自動同步 schema 的設定（例如 TypeORM 的 `synchronize`、Hibernate 的 `hbm2ddl.auto`）被帶進正式環境、修資料或維運的腳本沿用應用程式的連線字串、整合測試的清理步驟（`TRUNCATE`、`DROP`）讀到正式環境的連線字串，以及 SQL 被注入。那時沒有任何一道權限擋住它；整張表被刪掉之後，資料只能從備份還原，還原的做法在 [PostgreSQL PITR + WAL archiving：從 base backup 到 point-in-time recovery 的完整鏈](/backend/01-database/vendors/postgresql/pitr-wal-archiving/)。應用程式用 superuser 連線時，能執行的動作更多：superuser 略過登入以外的所有權限檢查（〈21.2. Role Attributes〉）。用列級安全性隔離各租戶資料的多租戶服務，政策對這兩種連線預設都不生效：superuser 一律略過它，表的擁有者也預設略過，除非那張表設了 `FORCE ROW LEVEL SECURITY`（〈5.9. Row Security Policies〉）。應用程式用擁有者連線時，政策寫好了，每個租戶仍讀得到全部租戶的資料；開發資料只有一個租戶、測試也用擁有者連線，所以看不出來（從略過的機制推論）。應用程式帳號不是擁有者時還有一條路：表的擁有者建的 view，預設以 view 擁有者的身分套用政策，擁有者又略過政策，所以應用程式經由這種 view 查詢時政策同樣不生效；view 設了 `security_invoker = true`（PostgreSQL 15 起）才照查詢者的身分套用（〈CREATE VIEW〉）。政策怎麼寫、擁有者豁免與 `FORCE` 的設定，在 [PostgreSQL Security / RLS / Audit Logging](/backend/01-database/vendors/postgresql/security-rls-audit-logging/) 的〈Row Level Security〉。

起點 schema 執行 `GRANT SELECT ON ALL TABLES IN SCHEMA public` 時，PostgreSQL 只把 `public` 這個 schema 裡、執行當下已經存在的表授權給客服帳號。之後的 migration 新增退款表 `refunds`，客服帳號查詢時收到權限錯誤。下面的輸出，是 `postgres` 先執行了一條沒寫 `FOR ROLE` 的 `ALTER DEFAULT PRIVILEGES`、想讓之後的表自動授權給客服帳號之後跑出來的；這條設定為什麼沒有作用，寫在輸出之後：

```sql
-- 以 postgres 執行；指令裡沒有 FOR ROLE，只作用在 postgres 之後建立的表
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO support;

-- migration 0002：以 shop_app 執行
CREATE TABLE refunds (
  id         bigserial PRIMARY KEY,
  order_id   bigint NOT NULL REFERENCES orders (id),
  amount     double precision NOT NULL,
  created_at timestamp NOT NULL DEFAULT now()
);

-- 以 support 連線
SELECT count(*) FROM orders;
SELECT count(*) FROM refunds;
```

```text
 count
-------
     2
(1 row)

ERROR:  permission denied for table refunds
```

讓之後新建的表自動授權的設定是 `ALTER DEFAULT PRIVILEGES`，它只作用在指定角色之後建立的物件上，沒寫 `FOR ROLE` 時指的是執行這條指令的角色（〈ALTER DEFAULT PRIVILEGES〉）。上面那條指令裡沒有 `FOR ROLE`，對象是 `postgres` 以後建的表；`refunds` 由 `shop_app` 建立，這條設定不套用在它上面，客服帳號一樣讀不到。測試與應用程式都用擁有者 `shop_app` 連線，它對每張表都有全部權限，所以這個錯誤要等客服實際去查才出現。客服回報的是「新功能的資料查不到」，排查的人要知道授權是逐表的、預設權限只套用在建立表的那個角色上，才找得到原因：migration 用哪個帳號執行。讓 `shop_app` 之後建立的表自動授權，要寫 `FOR ROLE shop_app`；已經建好的 `refunds` 另外授權：

```sql
-- 以 postgres 執行：作用在 shop_app 之後建立的表
ALTER DEFAULT PRIVILEGES FOR ROLE shop_app IN SCHEMA public GRANT SELECT ON TABLES TO support;
-- 已經建好的 refunds 不受預設權限影響，另外授權
GRANT SELECT ON refunds TO support;
```

這次實驗執行這兩條之後，`shop_app` 再建一張表，客服帳號查得到它，也查得到 `refunds`；下一段的各份輸出都取自執行這兩條之前。

在既有的資料庫上看這幾項，查能登入的角色有哪些特權屬性、每張表的擁有者、資料庫與 `public` 的擁有者、每個角色在每張表上被授予的動作，以及之後新建的表會自動授權給哪些角色。角色是整個叢集共用的，`pg_tables` 與 `role_table_grants` 那兩條只列出 `public` 裡的表，`pg_default_acl` 列出整個資料庫的預設權限：

```sql
-- 以 superuser 連進要檢查的資料庫執行
SELECT rolname, rolsuper, rolcreaterole, rolcreatedb, rolbypassrls
FROM pg_roles
WHERE rolcanlogin
ORDER BY rolname;

-- 'shop_app' 換成應用程式實際用來連線的帳號；'public' 換成表所在的 schema
SELECT tablename, tableowner,
       pg_has_role('shop_app', tableowner, 'MEMBER') AS shop_app_acts_as_owner
FROM pg_tables
WHERE schemaname = 'public'
ORDER BY tablename;

SELECT datname, pg_get_userbyid(datdba) AS db_owner
FROM pg_database
WHERE datname = current_database();

SELECT nspname, pg_get_userbyid(nspowner) AS schema_owner
FROM pg_namespace
WHERE nspname = 'public';

-- 'public' 換成表所在的 schema
SELECT grantee, table_name,
       string_agg(privilege_type, ', ' ORDER BY privilege_type) AS privileges
FROM information_schema.role_table_grants
WHERE table_schema = 'public'
GROUP BY grantee, table_name
ORDER BY grantee, table_name;

SELECT pg_get_userbyid(defaclrole) AS creator,
       defaclnamespace::regnamespace AS schema,
       defaclobjtype AS object_type,
       defaclacl
FROM pg_default_acl;
```

```text
 rolname  | rolsuper | rolcreaterole | rolcreatedb | rolbypassrls
----------+----------+---------------+-------------+--------------
 postgres | t        | t             | t           | t
 shop_app | f        | f             | f           | f
 support  | f        | f             | f           | f
(3 rows)

 tablename | tableowner | shop_app_acts_as_owner
-----------+------------+------------------------
 customers | shop_app   | t
 orders    | shop_app   | t
 refunds   | shop_app   | t
(3 rows)

 datname | db_owner
---------+----------
 shop    | shop_app
(1 row)

 nspname |   schema_owner
---------+-------------------
 public  | pg_database_owner
(1 row)

 grantee  | table_name |                          privileges
----------+------------+---------------------------------------------------------------
 shop_app | customers  | DELETE, INSERT, REFERENCES, SELECT, TRIGGER, TRUNCATE, UPDATE
 shop_app | orders     | DELETE, INSERT, REFERENCES, SELECT, TRIGGER, TRUNCATE, UPDATE
 shop_app | refunds    | DELETE, INSERT, REFERENCES, SELECT, TRIGGER, TRUNCATE, UPDATE
 support  | customers  | SELECT
 support  | orders     | SELECT
(5 rows)

 creator  | schema | object_type |      defaclacl
----------+--------+-------------+----------------------
 postgres | public | r           | {support=r/postgres}
(1 row)
```

讀這幾份輸出時，對照應用程式實際用來連線的帳號。那個帳號在 `rolsuper` 是 `t` 的那一列，或 `shop_app_acts_as_owner` 是 `t`（它是擁有者本身或擁有者角色的成員）時，應用程式的連線能改表的結構、刪掉整張表；PostgreSQL 16 起成員資格可以設成既不繼承權利、也不能 `SET ROLE`，這種成員同樣印 `t`，所以 `t` 代表要再查 `pg_auth_members` 的那一列成員資格。它是 `db_owner` 而 `schema_owner` 是 `pg_database_owner`，或 `schema_owner` 就是它自己時，它刪得掉這個 schema 裡的每一張表，改表的結構仍要表的擁有權。`rolbypassrls` 是 `t` 時，列級安全性的政策對它不生效。另外，不論 `rolbypassrls` 是什麼值，它經由表擁有者建的、沒設 `security_invoker` 的 view 查詢時，政策照 view 擁有者的身分套用，擁有者的表沒設 `FORCE ROW LEVEL SECURITY` 時等於不生效；上面的查詢不列 view，要另外讀 `pg_views` 與 view 的設定（`pg_class.reloptions`）。`rolcreaterole`、`rolcreatedb` 是 `t` 時，它能另建角色或資料庫。`pg_roles` 看不到預設角色的成員資格，`pg_write_all_data`、`pg_execute_server_program`（能在資料庫主機上執行程式）這類預設角色要另查 `pg_auth_members`（〈Predefined Roles〉）。`role_table_grants` 裡它在某張表有 `TRUNCATE` 時，一條指令就清空那張表，有 `DELETE` 時，一條不帶 `WHERE` 的 `DELETE` 也刪得掉所有列。客服帳號在 `role_table_grants` 缺了某張表時，那張表是授權那次之後才建立的，或授權時漏了；`pg_default_acl` 每一列是一個角色的預設權限：`object_type` 的 `r` 代表表，`defaclacl` 的 `{support=r/postgres}` 代表 `support` 拿到 `SELECT`（`r`）、授權者是 `postgres`；`creator` 不是執行 migration 的帳號時，migration 之後新建的表不會自動授權。執行 migration 的帳號、應用程式帳號與唯讀帳號分開之後的設定（含 `bigserial` 背後的序列（sequence）的授權與 `FOR ROLE` 的寫法），在 [1.21 資安、權限與合規決定的資料表設計](/backend/01-database/security-and-compliance-schema-decisions/) 的〈角色層的預設權限與資源逾時護欄〉；應用程式帳號只拿需要的動作，依據在 [SQL.16 SQL 的權限模型：角色、GRANT 的授權單位與最小權限](/backend/01-database/sql/privilege-model/) 的〈最小權限：應用程式帳號的授權範圍〉。

## 理解延後到出錯之後的代價：一次性的唯讀查詢、能整份重建的 schema、排程報表、存正式資料的表、上線的 migration 與帳號權限

前面幾節的寫法要等某個條件成立才出錯，讀懂它們的時間可以在導入時付，也可以延到出錯之後付。延到出錯之後的代價看三件事：這份產出執行一次還是反覆執行；錯誤會不會寫進資料，這由寫法的類別決定，型別與時區那幾類會，修正時要逐筆判斷既有資料，索引那一類不會，修正只是補上索引；以及錯誤是不是一發生就追不回，改型別的 migration 在執行那一刻停住讀寫，過寬的權限在被用到的那一次刪掉表或讀出別人的資料。執行一次還是反覆執行這一件，對應 Comprehension Debt（理解債）卡〈判斷條件與後果〉裡的「影響的範圍」：只影響單次執行、能整份重產生的那一種；錯誤會不會寫進資料、是不是一發生就追不回這兩件，對應同一段「錯誤的後果留在哪裡」裡寫進持久保存的資料與撤不回的後果那兩種情形。依這三件事，常見的產出分成下面幾種：

- **用唯讀帳號跑一次的分析查詢**（執行一次、不寫入）：出錯時只有這一次的結果錯，資料不受影響。拿結果跟已知的總筆數對照，抓得到漏列與重複列（JOIN 與 NULL 那一類），抓不到本篇的幾類寫法：時區錯位只讓訂單被算到別的日期，總筆數不變；浮點數的誤差捨入到兩位之後看不出來。所以下面三個條件都成立時，理解就可以延後：查詢裡沒有依日期分組或篩選，也沒有對金額加總、相減或比較相等；帳號只有讀取權限；結果跟另一個來源的總筆數（來源系統的筆數，或另一條 `count(*)`）對得上。查詢裡有依日期分組、篩選或金額運算時，它用到的正是前面幾節的寫法，延後的代價是這一次的結果錯了而沒人發現。
- **原型或展示用、資料能整份丟掉重建的 schema**（反覆執行、寫進可以丟掉的資料）：型別或時區選錯時，修正的成本是改 migration 再重建一次。這一種延後的期限是開始存正式資料的那一刻：從那時起，錯誤跟著資料存下來，延後的代價就換成下面存正式資料的表那一種。在那之前，本篇各節的系統目錄查詢，以及〈開發資料上看不出錯的寫法〉末段列的、從系統目錄裡查不到的那幾項，都還能在可以丟掉的資料上檢查，修正的成本仍是重建一次。
- **排程反覆執行的唯讀報表**（反覆執行、不寫入）：錯誤在每次執行時重複出現，依報表做決定的人每次拿到的都是錯的數字；修正只要改查詢，既有的資料不必重新判斷。延後的代價是這段期間依錯的數字做的決定，錯的數字被用了多久才發現，決定這份代價有多大。
- **存正式資料的表**（反覆執行、寫進正式資料）：在正式資料上只跑一次的修資料 `UPDATE` 雖然只執行一次，錯誤同樣寫進正式資料，延後的代價跟這一種相同。浮點數的誤差與錯位的時刻從上線起跟著每一筆寫入存下來，修正時要先判斷既有的每一筆資料是在什麼條件下寫入的；表只缺外鍵索引時，修正只是補上索引，不必重判資料。
- **上線的 migration 與應用程式帳號的權限**（一發生就追不回）：改型別的 migration 在執行那一刻停住整張表的讀寫，過寬的權限在被用到的那一次刪掉表或讀出別的租戶的資料；轉換時區或 `lc_monetary` 的 migration 用錯連線設定時，還會把既有的值整批換算錯、再寫回資料，修正要以轉換的時刻為界回推（〈時間欄位的型別〉）。事後讀懂也追不回那次停機與外洩，所以這一種的理解不能延後，要在 migration 上線、帳號設定之前付。

## 讀懂金額、時區、索引與權限的寫法並跑系統目錄查詢時降低與帶進的成本

讀懂這幾類寫法、跑系統目錄查詢，是把用 AI 產出時延後的知識成本在導入時付掉；照 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 列的成本面向與故障面、責任逐一看，讀懂與檢查在各面向的作用如下：

| 面向           | 讀懂與檢查的作用                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 帶進：工程師要懂浮點數與 `numeric` 的捨入、`timestamptz` 與連線的 `TimeZone`、外鍵檢查與索引、表的擁有者與預設權限。學這些的時間在導入時付，不必等到出事時、在服務出錯的狀態下補學                                                                                                                                                                                                                                                                |
| 重複與遺忘成本 | 降低：要看哪幾處原本記在審查者的記憶裡，改成記在兩份檔案：系統目錄查詢的 SQL 檔，以及一份判定過的清單（判定留著的項目，例如存量測值的浮點欄位、父表只增不刪的外鍵）。CI 在臨時資料庫套完 migration 之後重跑欄位型別與外鍵索引的查詢，結果減去清單，剩下的就是這次新出現、還沒判定的項目；以這個差集不為空當失敗條件時，記得要看哪幾處這件事就不靠審查的人。時區設定、角色與預設權限反映的是 CI 自己的設定，要在正式資料庫用有讀取權限的帳號排程跑 |
| 可見性成本     | 降低：型別、時區設定、缺索引的外鍵、擁有者與授權原本要逐份讀 migration 才知道，在正式資料庫跑一次查詢就列出它目前的狀態，連手動改過而沒寫進 migration 的設定（Schema Drift）也列得出來                                                                                                                                                                                                                                                            |
| 等待成本       | 帶進：補索引不加 `CONCURRENTLY` 時，建索引的期間這張表的寫入都在等，等多久隨表的列數增加；加了 `CONCURRENTLY` 不擋寫入，換成建索引本身花的時間較長，還要等進行中的交易結束。改型別的 migration 執行期間讀寫都停住，改寫整張表時停得更久。系統目錄查詢只讀目錄表、不掃業務資料，本身不增加等待                                                                                                                                                     |
| 資源成本       | 帶進：補上的外鍵索引佔硬碟，每次寫入 `orders` 多更新一個索引；過多索引的代價在 [PostgreSQL Index Selection：B-tree / GIN / GiST / BRIN / Hash 對應 workload 的決策樹](/backend/01-database/vendors/postgresql/index-selection/)〈Production 踩雷〉的〈過度 index（write 放大）〉                                                                                                                                                                  |
| 財務成本       | 帶進（託管服務時）：補上的索引佔的儲存空間出現在帳單上；自架而硬碟已經買好時，帳單不變，佔用算在資源成本那一列                                                                                                                                                                                                                                                                                                                                    |
| 協作成本       | 降低：交接時，接手的人跑同一組查詢就看得到這幾類寫法的現況，不必回頭問寫 migration 的人當初怎麼決定                                                                                                                                                                                                                                                                                                                                               |
| 故障面與責任   | 失效方式不變：這些檢查不減少 PostgreSQL 會壞的地方。作用在找出預設值上：`TimeZone` 取自哪一層、外鍵不自動建索引、`GRANT ON ALL TABLES` 只涵蓋既有的表、`money` 依連線的 `lc_monetary` 換算，這幾個預設行為在導入時就被負責的人發現並判定，不到運行之後才出事。權限那一類檢查縮小的是一條錯誤的 SQL 能造成的後果；表被刪掉之後還原不還原得回來，這些檢查管不到，要靠演練過的備份還原                                                               |

## 延伸閱讀：SQLite 的型別對照、PostgreSQL 的還原演練與慢查詢排查、其他技術的成本專篇

資料庫換成 SQLite 時，欄位的型別由宣告推出的型別親和性（type affinity）決定，也沒有 `timestamptz`，金額與時間各自對應到 PostgreSQL 哪個型別、轉換時要驗什麼，寫在 [SQLite to PostgreSQL Migration](/backend/01-database/vendors/sqlite/migrate-to-postgresql/) 的〈Diff Audit〉。定期驗證 PostgreSQL 的備份還原得回來的做法，寫在 [PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](/backend/01-database/vendors/postgresql/hands-on/scheduled-restore-and-upgrade-rehearsal/)：還原演練與升級預演寫成排程腳本，每週輸出一行 OK 或 FAIL，表被刪掉之後還原得回來的證據來自那裡。同一個知識成本換成 Kubernetes 的 manifest 時，在 [Kubernetes 的 manifest 交給 AI 寫時要自己讀懂的部分：資源限制、probe、權限與儲存](/backend/05-deployment-platform/vendors/kubernetes/verify-ai-written-manifests/)：記憶體與 CPU 上限、liveness 與 readiness、ServiceAccount 的綁定、ReadWriteOnce 的 PVC 與 PV 回收政策各自在什麼條件下出錯，以及在既有叢集找出它們的 `kubectl` 查詢。成本框架套在其他技術上的專篇（CI pipeline 的等待、財務與協作，SQLite 的備份與換機，Docker 主機的硬碟累積，單機 Kubernetes 的閒置開銷），列在成本面向那一篇的〈延伸閱讀：框架套在個別技術上的專篇〉。報表查詢隨資料量變慢之後的排查，包括 planner 選錯計畫的情形，在 [PostgreSQL Query Optimization：EXPLAIN、auto_explain、pg_hint_plan 與 planner 選錯 plan 的 production case](/backend/01-database/vendors/postgresql/query-optimization/)。
