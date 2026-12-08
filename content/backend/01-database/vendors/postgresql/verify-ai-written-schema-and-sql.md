---
title: "PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限"
date: 2026-12-08
draft: true
description: "AI 產出的 PostgreSQL schema、migration 與報表查詢裡，在開發資料上跑出正確結果、要等金額累加、時區不同、資料量長大或權限被用到時才出錯的寫法：金額存成 double precision 或 money、時間存成 timestamp 而報表照連線的 TimeZone 切日期、外鍵欄位沒有索引與報表條件包了轉型、應用程式帳號是表的擁有者而客服帳號只對既有的表授權；各自在 PostgreSQL 17 實跑的輸出、出事時排查要懂的概念、在既有資料庫找出同類寫法的系統目錄查詢，以及可以不讀懂就用的產出與這些檢查降低和帶進的成本"
weight: 49
tags: ["backend", "database", "postgresql", "schema-design", "cost", "ai-assisted-ops"]
---

這篇整理 PostgreSQL 的 schema、migration 與報表查詢由 AI 產出之後，負責它們的工程師要自己讀懂、不能只看測試通過的寫法：金額欄位存成 `double precision` 或 `money` 時的累加誤差與地區設定，以及改用 `numeric` 之後仍要決定的捨入位置；時間欄位存成 `timestamp` 或 `timestamptz` 時，報表的一天從幾點起算；外鍵（foreign key）欄位與報表條件用不用得上索引，以及 migration 裡建索引時擋住的寫入；應用程式與客服帳號能對表做哪些動作，以及之後新增的表授權給了誰。每一類寫出它在什麼條件下出錯、出事時排查要懂的概念，以及在既有資料庫上一次找出同類寫法的系統目錄（system catalog）查詢；最後寫哪些產出可以不讀懂就用，以及這些檢查降低與帶進的成本。文中的輸出都在 macOS 上用 Homebrew 安裝的 PostgreSQL 17.12 實跑。

各類寫法的完整設定另有專篇，本篇寫到時連過去：索引方法的選擇與過多索引的代價在 [PostgreSQL Index Selection：B-tree / GIN / GiST / BRIN / Hash 對應 workload 的決策樹](/backend/01-database/vendors/postgresql/index-selection/)，不擋寫入的建索引與改表在 [PostgreSQL Online Schema Change：先用 ALTER 內建特性、不能解才 pg_repack / pg-osc](/backend/01-database/vendors/postgresql/online-schema-change/)，角色、`GRANT` 的授權單位與最小權限在 [SQL.16 SQL 的權限模型：角色、GRANT 的授權單位與最小權限](/backend/01-database/sql/privilege-model/)，遷移帳號與應用程式帳號分開之後的預設權限（default privileges）設定在 [1.21 資安、權限與合規決定的資料表設計](/backend/01-database/security-and-compliance-schema-decisions/)，列級安全性（Row-Level Security）與稽核在 [PostgreSQL Security / RLS / Audit Logging](/backend/01-database/vendors/postgresql/security-rls-audit-logging/)。查詢邏輯本身的對錯（JOIN 的條件、NULL、分組）用測試資料跑一次就看得出來，追問需求與盤點邊界情形的做法在 [SQL.0 一段查詢從需求到上線的決定：追問需求、設定判斷標準、選寫法、補前提、量代價、對邊界與交付](/backend/01-database/sql/decisions-from-requirement-to-shipping/)。

## 開發資料上看不出錯的寫法：AI 產出裡要自己讀懂的範圍

AI 縮短的是知識成本裡「知道要寫什麼」的那一段：工程師描述需求，AI 產出 `CREATE TABLE`、migration 檔與報表查詢的初稿。這一段與 AI 帶進的成本，寫在 [技術的成本面向與降低手段：知識、重複與遺忘、可見性、等待、資源、財務、協作成本與故障面，以及 AI、腳本、圖形介面、程式結構與流程、計費方式在各時點的作用](/devops/cost-dimensions/cost-dimensions-framework/) 的〈AI：降低「知道要寫什麼」的知識成本〉。需求描述沒寫出金額要精確到小數第幾位、報表的一天從幾點起算、資料會長到多少筆、哪個帳號可以刪表時，AI 只能照公開範例裡常見的寫法補上這些約束；補上的寫法符不符合這個服務的條件，要懂 PostgreSQL 的人讀過才判斷得了。

一份產出要不要自己讀懂，判斷的依據是它的錯誤在開發資料上看不看得出來。查詢把 JOIN 的條件寫錯、漏算 NULL 的列時，開發資料跑一次報表，數字就跟手算的不同，測試抓得到。下表的寫法在開發資料上跑出正確的結果，要等某個條件成立才出錯；那個條件在開發環境裡不成立時，測試全部通過：

| 寫法                                                                    | 出錯的條件                                                            | 出事時看到的現象                                                    |
| ----------------------------------------------------------------------- | --------------------------------------------------------------------- | ------------------------------------------------------------------- |
| 金額存成 `double precision` 或 `money`                                  | 金額加總、相減或比較相等；還原到 `lc_monetary` 不同的資料庫           | 月報加總跟發票差了小數點後幾位；全額退款的訂單被對帳判成還有餘額    |
| 時間存成 `timestamp`，報表用 `::date` 取日期                            | 寫入與報表的連線 `TimeZone` 跟報表要的時區不同                        | 每日營收把台灣時間凌晨 0 點到 8 點的訂單算到前一天                  |
| 外鍵欄位沒有索引；報表條件把欄位包在轉型裡                              | 資料量長大；開發資料少時，planner 本來就選循序掃描（sequential scan） | 刪一個顧客要整張掃過訂單表；報表查詢隨資料量變慢                    |
| 應用程式用表的擁有者（owner）連線；客服帳號只對執行授權當下已有的表授權 | 程式送出錯誤的 SQL 或被注入；之後的 migration 新增表                  | 一條錯誤的 SQL 刪掉整張表；客服帳號讀新表時收到 `permission denied` |

下面各節逐列展開，各節用的是同一份訂單服務的 schema。

這幾類寫法沒讀懂就上線，留下的是 [Comprehension Debt（理解債）](/backend/knowledge-cards/comprehension-debt/)：平常運作時看不出差別，出事時排查的人要在報表對不上、服務變慢或資料被刪的當下補學型別、時區、索引與權限的概念，導入時省下的理解時間在出事時以排查時間付回來。這些寫法的錯誤還會寫進資料：浮點數的誤差與錯位的時刻跟著每一筆新訂單存下來，修正時除了改 schema，還要判斷既有的每一筆資料是在什麼條件下寫入的。所以讀懂的時間在導入時付最划算，那時資料還少、沒有服務在等；下面每一類都附了一條系統目錄查詢，在既有的資料庫上跑一次就列出全部同類寫法。

## 一段訂單服務的需求與照它寫成的 schema

本篇的例子是一個小型訂單服務，需求描述如下：

> 建顧客表與訂單表，訂單記下顧客、金額與下單時間。每天早上出前一天的營收報表。客服用自己的帳號查訂單，不能改。

下面的 schema 與報表查詢照這段描述寫成。需求沒寫出的約束，在這份 schema 裡各是一種能跑的寫法：金額用 `double precision`，下單時間用 `timestamp` 並以 `now()` 當預設值，報表用 `::date` 取日期，客服帳號用 `GRANT SELECT ON ALL TABLES` 授權。應用程式與 migration 都用 `shop_app` 這個帳號連線，所以資料庫與表的擁有者都是 `shop_app`：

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

開發環境的資料庫建在台北時區的筆電上，`SHOW timezone` 印出 `Asia/Taipei`。測試寫入台灣時間 12 月 8 日 07:30 與 13:00 的兩筆訂單；時間字串帶著 `+08`，寫進 `timestamp` 欄位時的換算跟 `now()` 在那兩個時刻執行時相同：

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

`numeric` 是十進位的數，加、減、乘的結果是精確的（〈8.1. Numeric Types〉的 8.1.2 Arbitrary Precision Numbers）。上面那條餘額查詢改成 `numeric` 之後，`balance` 是 `0.0`、`settled` 是 `t`。`numeric` 去掉的是表示誤差，捨入仍然會發生，發生在欄位宣告的小數位數與查詢裡的 `round` 這兩處：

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

宣告成 `numeric(12,2)` 的欄位，存入小數超過兩位的值時，PostgreSQL 把它捨入到兩位再存，不報錯；捨入時剛好一半的值往遠離零的方向進位（`0.005` 變成 `0.01`），跟 `double precision` 在多數機器上進位到偶數的規則不同（8.1.2）。所以費率或單價有三位小數時，存進 `numeric(12,2)` 的值已經被捨入過。除法結果的小數位數由 PostgreSQL 決定，100 元分三份是 `33.3333333333333333`，捨入到分之後三份合計 99.99 元；剩下的那一分錢記在哪一份，是需求要寫明的商業規則，AI 產出的查詢在哪一步 `round`，就決定了那一分錢落在哪一筆。

`money` 型別存的是固定小數位數的金額，小數位數與輸出格式由 `lc_monetary` 決定（〈8.2. Monetary Types〉）。日圓沒有小數，同一個值在日文地區設定下轉成 `money` 時就被捨入：

```sql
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

`lc_monetary` 是連線可以自己 `SET` 的參數，所以同一份資料在兩條連線裡可以印成不同的格式；文件也寫明，把 dump 還原到 `lc_monetary` 不同的資料庫時，`money` 的資料可能載入失敗，還原之前要先把 `lc_monetary` 設成相同的值（8.2）。

在既有的資料庫上找出這類欄位，查 `information_schema.columns` 裡型別是浮點數或 `money` 的欄位，以及沒有宣告小數位數的 `numeric`：沒宣告小數位數的 `numeric` 照應用程式送來的位數存，捨入發生在哪裡由應用程式決定。本篇的系統目錄查詢只看 `public` 這個命名空間（[Schema（命名空間義）](/backend/01-database/sql/knowledge-cards/schema-namespace/)；本篇其他位置的 schema 指的是表的結構定義）裡的表，表放在其他命名空間時，把條件裡的 `'public'` 換成那個命名空間的名字。

```sql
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

列出的每一個欄位，先判斷它存的是不是金額或要精確加總的數量。是的話，要改的除了型別，還有已經存進去的值：`double precision` 的值帶著表示誤差，轉成 `numeric` 的 migration 要寫明捨入到幾位，例如 `ALTER TABLE orders ALTER COLUMN amount TYPE numeric(12,2) USING round(amount::numeric, 2)`。另一種寫法是用 `bigint` 存最小的貨幣單位（以分計），捨入同樣要在換算成分的那一步寫明。存的是量測值、比例這類本來就容許誤差的數字時，浮點數是合適的型別，留著。

## 時間欄位的型別：timestamp 與 timestamptz，以及報表的一天從幾點起算

`timestamp`（全名 `timestamp without time zone`）存的是一個日期與時刻，例如「12 月 7 日 23:30」，不記錄這是哪個時區的時刻；`timestamptz`（`timestamp with time zone`）存的是一個時間點，PostgreSQL 內部以 UTC 存放，輸出時換成連線當下的 `TimeZone` 顯示（〈8.5. Date/Time Types〉的 8.5.1.3 Time Stamps）。兩者互相轉換時，PostgreSQL 把 `timestamp` 的值當成連線 `TimeZone` 的當地時刻（同一節）。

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

報表的 `created_at::date` 取的是存下來的日期部分，所以台灣時間 00:00 到 08:00 之間的訂單，在正式環境都被算到前一天。開發環境的連線 `TimeZone` 是台北，存下來的就是台灣時間，同一條查詢在那裡算得對。

連線的 `TimeZone` 由幾層設定決定，後一層蓋過前一層：PostgreSQL 內建的預設值是 GMT，`initdb` 建立資料目錄時把它執行那台主機的系統時區寫進 `postgresql.conf`（〈19.11. Client Connection Defaults〉的 `TimeZone`）；管理者可以用 `ALTER DATABASE … SET timezone`、`ALTER ROLE … SET timezone` 替資料庫與角色另設；連線建立之後，用戶端可以送 `SET timezone`，用 libpq 的程式也可以用環境變數 `PGTZ` 設定（〈32.15. Environment Variables〉）。所以同一份 schema，`initdb` 在台北的筆電上執行與在系統時區是 UTC 的主機上執行，連線的 `TimeZone` 就不同，`timestamp` 欄位存下來的時刻也不同。出事時排查的人手上是一欄只有日期與時刻的資料，資料本身沒寫是哪個時區；要判斷某一筆是哪個時區的時刻，得查寫入那段期間應用程式連線的 `TimeZone`，而資料庫搬過主機、應用程式換過連線設定時，不同期間寫入的資料可能是不同時區的時刻。

把欄位改成 `timestamptz` 時，PostgreSQL 執行 `ALTER COLUMN … TYPE timestamptz`，一樣把既有的值當成執行這條 migration 的連線 `TimeZone` 的當地時刻。同一筆 12 月 7 日 23:30，在 `TimeZone` 是台北的連線裡轉換，被當成台灣時間 23:30，也就是 UTC 15:30；在 `TimeZone` 是 UTC 的連線裡轉換，才是它實際的時間點：

```sql
-- 在台北時區的連線裡轉換，轉換後用 UTC 顯示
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

所以這條 migration 執行之前，先查出那些值寫入時的連線時區，再在同一條連線裡 `SET timezone` 成那個時區；migration 工具沒有另外設定時，連線的 `TimeZone` 取的是資料庫與角色層的設定或 `postgresql.conf` 的值。

改成 `timestamptz` 之後，欄位存的是正確的時間點，報表的一天從幾點起算仍由查詢決定：`created_at::date` 照連線的 `TimeZone` 切日期，在 UTC 的連線裡，同樣兩筆訂單仍然分在 12 月 7 日與 8 日。報表要依台灣日期切時，查詢要寫出時區：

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

報表只取一天時，條件寫成帶時區的範圍。這個條件裡的 `created_at` 沒有包在函式或轉型裡，〈索引〉那一節講的索引也用得上：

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

在既有的資料庫上找出這類欄位與設定，查 `timestamp without time zone` 的欄位，以及資料庫與角色層設了 `TimeZone` 的紀錄；伺服器層的值用 `SHOW timezone` 讀：

```sql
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
```

列出的 `timestamp` 欄位，判斷它存的是時間點還是日曆上的時刻：下單、付款、登入這類發生在某一刻的事件是時間點，改成 `timestamptz`，轉換之前先查出寫入時的連線時區；「每天 09:00 開店」這類不屬於任何時區的時刻規則，留著 `timestamp`。設定那一條查詢列出的值，加上 `SHOW timezone` 讀到的伺服器設定，就是應用程式連線時取到的 `TimeZone`；應用程式連線之後自己 `SET timezone` 的值，要讀應用程式的連線設定才看得到。

## 索引：外鍵欄位、報表條件的寫法與 migration 裡建索引時的鎖

外鍵宣告之後，被參照的一方（`customers.id`）是主鍵，本來就有索引；參照的一方（`orders.customer_id`），PostgreSQL 不會自動替它建索引。刪除 `customers` 的一列、或改它的 `id` 時，PostgreSQL 要在 `orders` 找出還參照舊值的列，沒有索引就整張掃過。文件寫了不自動建的理由：不是每個外鍵都需要這個索引，而且索引的建法有很多種選擇（〈5.5. Constraints〉的 5.5.5 Foreign Keys）。父表的列從不刪除、也沒有依顧客查訂單的查詢時，少這個索引就少一份每次寫入 `orders` 時的索引維護（從索引的維護機制推論）。另一個方向的檢查，也就是寫入 `orders` 時到 `customers` 確認顧客存在，以及要不要宣告外鍵的取捨，在 [1.16 Schema 設計決定的查詢代價：可空性、排序鍵唯一性、表寬、一對多的切法、比較規則、外鍵執法，以及從另一張表取值時的複製與引用](/backend/01-database/design-decisions-price-every-query/) 的〈外鍵的宣告與執法〉。

外鍵檢查的成本要在接近正式資料量的表上才看得到。下面產生 1 萬個顧客與 100 萬筆訂單，`customer_id` 只填到 9999，所以顧客 10000 沒有任何訂單，刪除它不會違反外鍵：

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

`Trigger for constraint orders_customer_id_fkey` 那一行是外鍵檢查花的時間：刪除 `customers` 的一列只花了不到 0.1 毫秒，其餘的時間都花在外鍵檢查整張掃過 `orders`。在 `orders (customer_id)` 建索引之後重跑，同一行變成 `time=0.147 calls=1`。這兩個時間是這台機器的量測，換一台機器會不同；外鍵檢查要讀的列數，沒有索引時等於 `orders` 的總列數，所以它的時間隨訂單表長大而增加，一個清除停用帳號的批次刪一萬個顧客，就是一萬次對 `orders` 的循序掃描。

這類寫法在開發資料上看不出來，因為資料少的表 planner 本來就選循序掃描。開發環境的 `orders` 只有幾十筆時，即使 `created_at` 有索引，範圍條件的執行計畫仍是 `Seq Scan`：

```text
                                                                         QUERY PLAN
------------------------------------------------------------------------------------------------------------------------------------------------------------
 Aggregate  (cost=1.48..1.49 rows=1 width=16)
   ->  Seq Scan on orders  (cost=0.00..1.48 rows=1 width=8)
         Filter: ((created_at >= '2026-12-07 00:00:00'::timestamp without time zone) AND (created_at < '2026-12-08 00:00:00'::timestamp without time zone))
(3 rows)
```

讀執行計畫判斷索引用不用得上，要在接近正式資料量的資料上讀，例如上面用 `generate_series` 產生的百萬筆訂單。

報表條件的寫法決定索引用不用得上。起點的報表寫 `created_at::date = '…'`，條件比對的是轉型之後的值，而 `orders_created_at_idx` 排序的是轉型之前的 `created_at`，planner 用不上它；在 100 萬筆訂單上，這條查詢的計畫是平行的循序掃描（`Parallel Seq Scan`）。換成〈時間欄位的型別〉那一節的範圍條件，計畫改走索引：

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

migration 補索引的寫法還有一個資料量才看得到的代價：`CREATE INDEX` 不加 `CONCURRENTLY` 時，建索引時拿的鎖擋住這張表的寫入，直到索引建好，讀取照常（〈CREATE INDEX〉）。開發資料上建索引一瞬間就完成；在正式資料上，建索引的期間下單的 `INSERT` 都在等。`CONCURRENTLY` 不擋寫入，代價是要掃兩次表、等所有可能用到這個索引的交易結束，花的時間明顯較長，而且不能在交易區塊（transaction block）裡執行（同一份文件）；migration 工具把每個 migration 包在交易裡執行時，要照那個工具的設定讓這一個 migration 不包交易。在正式環境補索引的步驟與失敗時留下的無效索引，在 Online Schema Change 那一篇。

在既有的資料庫上找出沒有索引的外鍵，查每個外鍵約束是否有一個索引，開頭幾個欄位就是外鍵的欄位：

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

`pg_index.indkey` 依序記著索引的欄位編號，`[0:n-1]` 取出開頭 n 個，`@>` 比對外鍵的欄位都在裡面。外鍵欄位不在開頭的索引，例如 `(created_at, customer_id)`，外鍵檢查依 `customer_id` 找列時用不上，所以不算：這次實驗建了這個索引之後，查詢仍列出 `orders_customer_id_fkey`；改建 `(customer_id)` 之後，這一列就不再出現。列出的外鍵，父表會刪列或改主鍵，或有依這個欄位查子表的查詢時，補上索引；父表只增不刪、也沒有這類查詢時，不補，省下寫入時的索引維護。報表條件有沒有把欄位包在轉型裡，系統目錄查不到，要讀查詢本身；耗時最多的查詢怎麼找、執行計畫怎麼讀，在 [PostgreSQL Query Optimization：EXPLAIN、auto_explain、pg_hint_plan 與 planner 選錯 plan 的 production case](/backend/01-database/vendors/postgresql/query-optimization/)。

## 權限：應用程式的連線帳號、客服帳號的授權範圍與之後新增的表

PostgreSQL 裡表的擁有者能改表的結構、刪掉整張表，這項權利屬於擁有者本身，`GRANT` 與 `REVOKE` 改不了它（〈5.8. Privileges〉）。起點的 migration 用 `shop_app` 執行，表的擁有者就是 `shop_app`；應用程式也用 `shop_app` 連線，所以應用程式的連線能刪表：

```sql
-- 以 shop_app 連線
BEGIN;
DROP TABLE orders;
ROLLBACK;
```

```text
BEGIN
DROP TABLE
ROLLBACK
```

應用程式平常不送 `DROP TABLE`，這項權限要等程式出錯或被注入 SQL 時才被用到，而那時沒有任何一道權限擋住它；整張表被刪掉之後，資料只能從備份還原，還原的做法在 [PostgreSQL PITR + WAL archiving：從 base backup 到 point-in-time recovery 的完整鏈](/backend/01-database/vendors/postgresql/pitr-wal-archiving/)。應用程式用 superuser 連線時範圍更大：superuser 略過登入以外的所有權限檢查（〈21.2. Role Attributes〉）。列級安全性的政策對這兩種連線同樣不生效：superuser 一律略過它，表的擁有者也預設略過，除非那張表設了 `FORCE ROW LEVEL SECURITY`（〈5.9. Row Security Policies〉）。

客服帳號的 `GRANT SELECT ON ALL TABLES IN SCHEMA public` 只授權 `public` 命名空間裡、執行當下已經存在的表。之後的 migration 新增退款表 `refunds`，客服帳號查詢時收到權限錯誤：

```sql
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

讓之後新建的表自動授權的設定是 `ALTER DEFAULT PRIVILEGES`，它只作用在指定角色之後建立的物件上，沒寫 `FOR ROLE` 時指的是執行這條指令的角色（〈ALTER DEFAULT PRIVILEGES〉）。上面的輸出是在 `postgres` 先執行了 `ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO support` 之後跑出來的：這條設定的對象是 `postgres` 以後建的表，`refunds` 由 `shop_app` 建立，不套用它，客服帳號一樣讀不到。客服回報的是「新功能的資料查不到」，排查的人要知道授權是逐表的、預設權限只看建表的角色，才找得到原因落在 migration 用哪個帳號執行。

在既有的資料庫上看這幾項，查能登入的角色有哪些特權屬性、每張表的擁有者、每個角色在每張表上被授予的動作，以及之後新建的表會自動授權給誰：

```sql
SELECT rolname, rolsuper, rolcreaterole, rolcreatedb, rolbypassrls
FROM pg_roles
WHERE rolcanlogin
ORDER BY rolname;

SELECT tablename, tableowner
FROM pg_tables
WHERE schemaname = 'public'
ORDER BY tablename;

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

 tablename | tableowner
-----------+------------
 customers | shop_app
 orders    | shop_app
 refunds   | shop_app
(3 rows)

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

這幾份輸出對照應用程式實際用來連線的帳號讀。那個帳號在 `rolsuper` 是 `t` 的那一列，或出現在 `tableowner` 欄時，應用程式的連線能刪表；`role_table_grants` 裡客服帳號缺了某張表時，那張表是授權那次之後才建立的，或授權時漏了；`pg_default_acl` 的 `creator` 不是執行 migration 的帳號時，之後新建的表不會自動授權。遷移帳號、應用程式帳號與唯讀帳號分開之後的設定（含序號的授權與 `FOR ROLE` 的寫法），在 1.21 那一篇的〈角色層的預設權限與資源逾時護欄〉；應用程式帳號只拿需要的動作，依據在 SQL.16 那一篇的〈最小權限：應用程式帳號的授權範圍〉。

## 可以不讀懂就用的產出：一次性的查詢與能整份重建的資料

一份 AI 產出的理解時間值不值得在導入時付，看兩件事：它出錯時影響的範圍，以及錯誤會不會寫進資料。理解債卡的判斷條件寫了同樣的區分，下面是它套在 PostgreSQL 上的樣子：

- **用唯讀帳號跑一次的分析查詢**：出錯時只有這一次的結果錯，資料不受影響，錯誤也不會留到下一次。要確認的是帳號只有讀取權限，以及結果跟一個已知的數字對得上（例如總筆數），不必逐行讀懂。
- **原型或展示用、資料能整份丟掉重建的 schema**：型別或時區選錯時，修正的成本是改 migration 再重建一次。這份 schema 開始存正式資料之前，跑一次本篇各節的系統目錄查詢，因為從那時起，錯誤會跟著資料存下來。
- **存正式資料的表、排程反覆執行的報表與上線的 migration**：浮點數的誤差、錯位的時刻與過寬的權限，從上線起跟著每一筆資料與每一條連線累積，修正時要先判斷既有的資料是在什麼條件下寫入的。不讀懂的代價在這一類最高。

## 這些檢查降低與帶進的成本

讀懂這幾類寫法、跑系統目錄查詢，是把用 AI 產出時延後的知識成本在導入時付掉；照綜論的成本面向逐一看，這些檢查在各面向的作用如下：

| 面向           | 這些檢查的作用                                                                                                                                                                   |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 知識成本       | 帶進：工程師要懂浮點數與 `numeric` 的捨入、`timestamptz` 與連線的 `TimeZone`、外鍵檢查與索引、表的擁有者與預設權限。學這些的時間在導入時付，換掉的是出事時在服務出錯的狀態下補學 |
| 重複與遺忘成本 | 降低：系統目錄查詢存成一支 SQL 檔，每次 migration 套用之後在測試資料庫上重跑，列出新的欄位或外鍵時讓 CI 失敗，不靠審查的人每次記得要看哪幾處                                     |
| 可見性成本     | 降低：型別、時區設定、缺索引的外鍵、擁有者與授權原本要逐份讀 migration 才知道，查詢一次列出資料庫目前的狀態，連手動改過而沒寫進 migration 的設定也列得出來                       |
| 等待成本       | 不適用：系統目錄查詢只讀目錄表、不掃業務資料，不增加任何人等系統完成工作的時間；讀懂產出花的時間算在知識成本                                                                     |
| 資源成本       | 帶進：補上的外鍵索引佔硬碟，每次寫入 `orders` 多更新一個索引；過多索引的代價在 Index Selection 那一篇的踩雷段                                                                    |
| 財務成本       | 不適用：檢查本身不產生費用；託管服務上索引增加的儲存費用，跟著資源成本那一列的硬碟用量計算                                                                                       |
| 協作成本       | 降低：交接時，接手的人跑同一組查詢就看得到這幾類寫法的現況，不必回頭問寫 migration 的人當初怎麼決定                                                                              |

## 延伸閱讀：其他資料庫的型別對照與其他成本面向的專篇

資料庫換成 SQLite 時，欄位的型別由宣告推出的型別親和性（type affinity）決定，也沒有 `timestamptz`，金額與時間各自對應到 PostgreSQL 哪個型別、轉換時要驗什麼，寫在 [SQLite to PostgreSQL Migration](/backend/01-database/vendors/sqlite/migrate-to-postgresql/) 的〈Diff Audit〉。成本面向換成重複與遺忘、可見性或資源時，框架套在其他技術上的專篇列在綜論的〈延伸閱讀：框架套在個別技術上的專篇〉。報表查詢隨資料量變慢之後的排查，包括執行計畫的讀法與 planner 選錯計畫的情形，在 Query Optimization 那一篇。
