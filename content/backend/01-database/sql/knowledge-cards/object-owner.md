---
title: "Object Owner（資料庫物件的擁有者）"
date: 2026-12-08
description: "應用程式的帳號刪得掉表、列級安全性的政策對某個帳號不生效、新建的表沒有拿到預期的授權，或要稽核一個帳號在 GRANT 之外還有哪些權利時"
weight: 24
tags: ["sql", "privilege", "owner", "postgresql", "knowledge-card"]
---

PostgreSQL 把權限分成兩種來源，Object Owner（資料庫物件的擁有者）是其中不經過授權的那一種。每個資料庫物件（資料庫、schema、表、view、函式、序列）建立時都被指定一個擁有者，通常是執行建立語句的角色；擁有者固有修改與刪除這個物件的權利，也就是對它執行 [DDL 與 DML（定義結構與動資料）](/backend/01-database/sql/knowledge-cards/ddl-dml/) 裡的 `ALTER` 與 `DROP`，這項權利不能單獨 `GRANT` 或 `REVOKE`，擁有者角色的成員也繼承得到（PostgreSQL 17 文件〈5.8. Privileges〉）。其他角色能對這個物件做的事，是擁有者用 `GRANT` 授予的那一組權限（`SELECT`、`INSERT`、`UPDATE`、`DELETE` 這些）。物件的擁有者可以用 `ALTER TABLE … OWNER TO` 這類語句換人，執行的角色要是 superuser，或是目前的擁有者而且能 `SET ROLE` 成新的擁有者（同一節）。

站上另有一張 [Ownership](/backend/knowledge-cards/ownership/) 卡，指把事件、決策與交接的責任固定到某個人或團隊；本卡指資料庫裡一個物件在權限系統上歸哪個角色，兩者名字相近而所指不同。

## 跟其他概念的關係

能刪一張表的角色不只表的擁有者。〈DROP TABLE〉寫明表的擁有者、表所在 [Schema（命名空間義）](/backend/01-database/sql/knowledge-cards/schema-namespace/) 的擁有者與 superuser 都能刪表；PostgreSQL 15 起新建的資料庫，`public` 這個 schema 由 `pg_database_owner` 擁有，也就是由資料庫的擁有者擁有（〈Predefined Roles〉）。所以應用程式的帳號只要是資料庫的擁有者，就算表改由另一個角色擁有，它仍然刪得掉 `public` 裡的表；從舊版升級或還原的資料庫保留原本的 schema 擁有者，以 `pg_namespace.nspowner` 查到的為準。

擁有者與 [Row-Level Security](/backend/knowledge-cards/row-level-security/) 的關係在政策的套用範圍：表的擁有者預設略過那張表的列級安全性政策，除非表設了 `FORCE ROW LEVEL SECURITY`（〈5.9. Row Security Policies〉）；擁有者建的 view 預設以 view 擁有者的身分讀底下的表，所以經由 view 讀資料的帳號也一起略過政策，除非 view 宣告了 `security_invoker`（〈CREATE VIEW〉）。

擁有者也決定新物件的預設授權套用誰的設定：`ALTER DEFAULT PRIVILEGES` 只對指定角色（沒寫 `FOR ROLE` 時是執行這條語句的角色）之後建立的物件生效，建立物件時只看建立者自己的預設權限（〈ALTER DEFAULT PRIVILEGES〉）。授權的整體模型與最小權限在 [SQL.16 SQL 的權限模型：角色、GRANT 的授權單位與最小權限](/backend/01-database/sql/privilege-model/)。

## 可觀察訊號與例子

應用程式與 migration 共用一個帳號時，那個帳號建了每一張表，也就是每一張表的擁有者，應用程式的連線送出 `DROP TABLE` 會成功；平常的程式不送 DDL，所以這項權利要等程式出錯、被注入，或 ORM 在啟動時依模型自動同步 schema 時才被用到。2026 年用 PostgreSQL 17 實跑：應用程式帳號 `shop_app` 是表與資料庫的擁有者時 `DROP TABLE orders` 成功；把那張表的擁有者換成另一個角色之後，`shop_app` 因為是資料庫的擁有者、經由 `pg_database_owner` 擁有 `public`，仍然刪得掉（實跑與查詢在 [PostgreSQL 的 schema 與 SQL 交給 AI 寫時要自己讀懂的部分：金額的型別、時區、索引與權限](/backend/01-database/vendors/postgresql/verify-ai-written-schema-and-sql/) 的〈權限〉）。

查擁有者的位置：`psql` 的 `\dt` 輸出的 `Owner` 欄，以及系統目錄裡的 `pg_tables.tableowner`（表）、`pg_namespace.nspowner`（schema）與 `pg_database.datdba`（資料庫）。`information_schema.role_table_grants` 列的是 `GRANT` 授予的權限，擁有者固有的修改與刪除權利不在裡面。

## 判斷條件與後果

應用程式連線用的帳號是表、schema 或資料庫的擁有者（或擁有者角色的成員）時，這條連線能改表的結構與刪表，而 `REVOKE` 收不回這項權利，因為它不是授予的權限；程式出錯或被注入時，損失的上限是整張表或整個 schema。擁有者另由執行 migration 的帳號擔任、應用程式帳號只拿 `GRANT` 授予的讀寫權限時，應用程式的連線送出 DDL 會被拒絕，損失的上限降到應用程式帳號被授予的那幾種寫入。

稽核一個帳號能做什麼時，只讀 `GRANT` 的紀錄會漏掉擁有者固有的權利：帳號在 `role_table_grants` 裡只列出 `SELECT` 與 `INSERT`，不代表它刪不了表，要另外查它擁有哪些表、schema 與資料庫，以及它是哪些擁有者角色的成員。

靠列級安全性隔開租戶時，應用程式用擁有者連線，或經由擁有者建的 view 讀資料，政策對它預設不生效，每個租戶都讀得到全部租戶的資料；開發與測試多半也用同一個擁有者帳號連線，所以測試看不出來。

換人建表時，新表拿到的授權由建立者的預設權限決定：預設權限設在 migration 帳號上、而某次改由另一個角色建表時，那張表拿不到預期的授權，用到它的帳號在第一次查詢時收到 `permission denied`。
