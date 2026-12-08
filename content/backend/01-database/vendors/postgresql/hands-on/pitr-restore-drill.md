---
title: "PostgreSQL PITR Restore Drill"
date: 2026-05-22
description: "PostgreSQL base backup、WAL archive、target time restore、validation query 與 RPO / RTO evidence 的操作說明"
tags: ["backend", "database", "postgresql", "hands-on", "pitr"]
---

PostgreSQL PITR restore drill 的核心責任是證明 backup 可以還原到指定時間點。這篇承接 [PITR + WAL Archiving](../../pitr-wal-archiving/)，把備份從存在狀態推進到可恢復證據。

本篇整理一次 PITR 還原演練要留的 evidence：base backup 時間、target time、restore duration、validation query 與 RPO / RTO note。實際 restore 命令依 pgBackRest、Barman、cloud snapshot 或 managed service 而變，本篇只給 vendor-neutral 的演練框架。

## Prepare Recovery Point

Prepare recovery point 的核心責任是建立可辨識 transaction。先寫入一筆 marker，記錄時間。

```bash
psql "$DATABASE_URL" <<'SQL'
CREATE TABLE IF NOT EXISTS restore_markers (
  id bigserial PRIMARY KEY,
  marker text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

INSERT INTO restore_markers(marker) VALUES ('before-bad-change');
SELECT id, marker, created_at FROM restore_markers ORDER BY id DESC LIMIT 1;
-- psql 逐句送出、逐句 autocommit：這一句執行時，上一句的 INSERT 已經 commit
SELECT clock_timestamp() AS target_time;
SQL
```

把 `target_time` 記為 target time，保留到 microsecond。`recovery_target_time` 比對的是 transaction 的 commit 時間，而 `created_at` 是 INSERT 執行當下的時間，早於同一個 transaction 的 commit；拿 `created_at` 當 target，recovery 停在 marker 的 commit 之前，還原出來的 `restore_markers` 是空的。截到秒的時間同樣可能落在 marker 的 commit 之前。正式 drill 要用 UTC，並記錄 timezone、operator、backup set 與 WAL archive status。

## Create Bad Change

Create bad change 的核心責任是模擬需要 PITR 的錯誤。

```bash
psql "$DATABASE_URL" <<'SQL'
INSERT INTO restore_markers(marker) VALUES ('bad-change-after-target');
UPDATE accounts SET status = 'closed';
SELECT status, count(*) FROM accounts GROUP BY status;
SQL
```

這一步在 lab 中代表誤操作。Production 事故中，bad change 可能是誤刪、錯誤 batch、壞 migration 或 application bug。

## Restore Workflow

Restore workflow 的核心責任是把 backup tool 的操作轉成固定 evidence。不同工具命令不同，但流程一致：

1. 選定 base backup。
2. 設定 recovery target time。
3. 套用 WAL 到 target time。
4. Promote restored instance。
5. 跑 validation query。
6. 啟動 application smoke test。

Example pseudo-runbook：

```text
restore_target_time = 2026-05-21T10:15:30Z
base_backup = latest backup before target
wal_archive = available through target
restore_path = isolated environment
```

Restore 必須在隔離環境先完成。直接覆蓋 production 會讓 evidence 與 rollback 空間消失。

## Validation Query

Validation query 的核心責任是確認 restore 到正確時間點。

```bash
psql "$RESTORED_DATABASE_URL" <<'SQL'
SELECT marker, created_at
FROM restore_markers
ORDER BY id;

SELECT status, count(*)
FROM accounts
GROUP BY status;
SQL
```

預期結果是存在 `before-bad-change`，且 `bad-change-after-target` 尚未出現。`accounts` 狀態應維持 target time 前的分布。

## RPO / RTO Evidence

RPO / RTO evidence 的核心責任是把 drill 結果轉成服務語言。

| Evidence         | 記錄內容                           |
| ---------------- | ---------------------------------- |
| Backup timestamp | 使用哪份 base backup               |
| Target time      | 要恢復到哪一秒                     |
| WAL availability | target time 前後 WAL 是否完整      |
| Restore duration | 從開始 restore 到 validation 成功  |
| Data gap         | target time 後需補償的 transaction |
| Smoke test       | application 核心 workflow 是否可用 |

PITR 的成功標準是資料與 application 都可用。只讓 PostgreSQL 啟動成功，還不足以交付服務。

## Drill Retrospective

Drill retrospective 的核心責任是把演練缺口轉成下一步。

常見缺口：

1. 找不到正確 base backup。
2. WAL archive 缺段。
3. target time timezone 混亂。
4. Restore 太慢，超過 RTO。
5. Application secret / config 指不到 restored DB。
6. Validation query 缺少 business invariant。

完成本篇後，跨區恢復讀 [Cross-region DR](../../cross-region-dr/)；備份策略讀 [PITR + WAL Archiving](../../pitr-wal-archiving/)；把 marker 的還原驗證寫成每週執行的腳本、並在還原副本上預演大版本升級（業務資料的驗證與 smoke test 仍照本篇做），讀 [PostgreSQL 的還原演練與大版本升級預演寫成排程腳本：在還原副本上驗證 base backup、WAL archive 與 pg_upgrade](../scheduled-restore-and-upgrade-rehearsal/)。
