---
title: "GUC（PostgreSQL 的設定參數）"
date: 2026-12-08
description: "同一條查詢在開發與正式環境算出不同的日期或金額格式、要查某個設定在這條連線的值取自哪一層，或要決定一個設定該設在伺服器、資料庫、角色還是連線上時，查 PostgreSQL 的設定參數怎麼逐層覆蓋"
weight: 518
tags: ["backend", "database", "postgresql", "configuration", "knowledge-card"]
---

GUC（Grand Unified Configuration）是 PostgreSQL 處理設定參數的子系統（PostgreSQL 17 文件〈Acronyms〉），`TimeZone`、`lc_monetary`、`statement_timeout`、`search_path`、`work_mem` 都是它管的參數。這裡的設定參數指控制伺服器與連線行為的設定值；查詢裡的綁定參數（`$1` 這類佔位）與函式的參數也叫參數，跟 GUC 無關。一條連線執行查詢時看到的參數值，由幾層設定依序覆蓋決定，後面的一層蓋過前面的一層：設定檔 `postgresql.conf`（與寫進同一層的 `ALTER SYSTEM`）、`ALTER DATABASE … SET`、`ALTER ROLE … SET`、`ALTER ROLE … IN DATABASE … SET`、用戶端連線時帶的設定（`PGTZ`、`PGOPTIONS` 這類環境變數與連線字串的 `options`），最後是連線裡執行的 `SET`。應用程式自己的設定怎麼讀取、預設與覆寫，寫在 [Runtime Config](/backend/knowledge-cards/runtime-config/) 卡；GUC 管的是資料庫伺服器上的設定，覆寫的規則由 PostgreSQL 定義。

## 跟其他概念的關係

參數的值依層覆蓋，所以同一條查詢在兩條連線上可以看到不同的值：`TimeZone` 決定 `timestamptz` 顯示成哪個時區的時刻，也決定 `::date` 把一個時刻切在哪一天，報表的一天從幾點起算因此取決於這條連線最後套到的那一層。每一層的作用範圍不同：資料庫層套用到連進那個資料庫的每一條新連線，角色層跟著角色到每一個資料庫，`SET` 只在這一條連線上，`SET LOCAL` 只到這個交易結束。

`ALTER DATABASE` 與 `ALTER ROLE` 設定的值只在新的連線開始時套用（〈19.1. Setting Parameters〉），已經開著的連線不受影響；連線池裡的連線會一直沿用舊值，直到它被關掉重開。反過來，`SET` 的值留在連線上：在 [Transaction Pooling](/backend/knowledge-cards/transaction-pooling/) 下，一個用戶端執行的 `SET` 會留給下一個拿到這條後端連線的用戶端，`SET LOCAL` 則在交易結束時清掉。

不是每個參數都能在每一層設。`pg_settings` 的 `context` 欄記錄一個參數能在什麼時機改：`shared_buffers` 這類參數只在伺服器啟動時讀，不能設在資料庫或角色上；`TimeZone` 這類參數每一層都能設，一般角色也能在自己的連線裡 `SET`。

## 可觀察訊號與例子

開發機的 PostgreSQL 由 `initdb` 依開發機的系統時區寫進 `postgresql.conf`，正式環境另外設成 UTC 時，同一條依 `::date` 分組的每日營收報表在兩邊把同一筆訂單算到不同的日期；開發資料與測試都在同一個時區裡，所以兩邊的結果各自看起來都對（〈TimeZone〉寫明內建預設值是 GMT，通常由 `initdb` 寫進 `postgresql.conf` 的值覆蓋）。這個案例的實跑輸出在 [PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限](/backend/01-database/vendors/postgresql/verify-ai-written-schema-and-sql/)。

查一個參數在目前這條連線的值與它取自哪一層，讀 `pg_settings` 的 `setting` 與 `source` 欄；查資料庫層與角色層設了什麼，讀 `pg_db_role_setting`。2026 年在 PostgreSQL 17 實跑，逐層加上 `TimeZone` 的設定，每加一層就讓同一個角色新開一條連線進同一個資料庫查一次，查到的值與 `source` 依序如下（每一次的結果整理成一列，註解寫那一次加上的那一層）：

```text
 setting          | source
------------------+--------------------
 Asia/Taipei      | configuration file   -- 只有 postgresql.conf
 UTC              | database             -- 加上 ALTER DATABASE shop SET timezone
 Asia/Tokyo       | user                 -- 加上 ALTER ROLE app SET timezone
 Europe/London    | database user        -- 加上 ALTER ROLE app IN DATABASE shop SET timezone
 America/New_York | client               -- 再用 PGTZ 連線（PGOPTIONS 同樣是 client）
 Asia/Kolkata     | session              -- 連線裡執行 SET timezone
```

同一個實驗裡，`SET LOCAL` 的值在交易結束之後回到 `database user` 那一層；在一條已經開著的連線裡執行 `ALTER DATABASE … SET timezone`，那條連線的值不變，新開的連線才拿到新值。

## 判斷條件與後果

一個設定放在哪一層，決定它影響哪些連線。設在伺服器層時，同一台伺服器上的每個資料庫都套用，改了要重新載入設定、某些參數要重新啟動；設在資料庫層時，連進那個資料庫的每個角色都套用，包括執行 migration 與報表的帳號；設在角色層時，只有那個角色套用，同一個資料庫裡的其他帳號看到的是另一個值；用 `SET` 設在連線上時，連線重開就消失，而經過交易模式的連線池時會漏給下一個用戶端。

查詢結果依賴某個參數的值時（依 `::date` 切日、依 `lc_monetary` 顯示金額），結果是否正確取決於執行它的那條連線最後套到哪一層，而這一層在開發、測試與正式環境多半不同。把值寫進查詢本身（`AT TIME ZONE 'Asia/Taipei'`、帶時差的時間範圍），結果就不再依賴連線的設定；改由資料庫或角色層統一設定時，每一個連進來的帳號與工具都要套到同一層，任何一個用戶端另外帶了 `PGTZ` 或執行了 `SET`，它看到的就是另一個值。
