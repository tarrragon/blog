---
title: "GitHub Actions"
date: 2026-05-01
description: "GitHub 原生 CI/CD、PR check、deploy gate"
weight: 1
tags: ["backend", "reliability", "vendor"]
---

GitHub Actions 是 GitHub 原生的 CI/CD 工具、承擔三個責任：PR check workflow（test / lint / coverage）、release 自動化 + environment protection rules、跨 platform matrix testing。設計取捨偏向「跟 GitHub 深度整合 + marketplace action 生態 + OIDC 認證雲端 + self-hosted runner」、是 GitHub-hosted 專案的預設 CI 選擇。

## 本章目標

讀完本章後、你應該能：

1. 寫 workflow（.github/workflows/*.yml）
2. 設計 PR check + matrix testing
3. 用 reusable workflows / composite actions 復用
4. 配置 environment protection + approval gate
5. 用 OIDC + cloud auth（無 long-lived secret）

## 最短路徑：5 分鐘把 GitHub Actions 跑起來

```yaml
# .github/workflows/ci.yml
name: CI
on: [pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm test
```

## 日常操作與決策形狀

### Workflow 設計

子議題：

- on triggers（push / pull_request / schedule / workflow_dispatch / repository_dispatch）
- job / step / action
- Matrix（OS / language version / test split）
- 對應指令範例：`gh workflow run`、`gh run list`

### Cache 策略

子議題：

- actions/cache（語言依賴 / build cache）
- Cache key 設計（hashFiles + version）
- Cache scope（per branch / per repo）
- key 怎麼寫、哪些分支讀得到快取、命中率多高才省時間，以及 Playwright 測試上量到的秒數：[量出 CI job 準備時間各段的佔比，並設定快取與自建映像檔：GitHub Actions 上 Playwright 測試的實測](/devops/ci/hands-on/job-setup-time-measurement/)
- 對應 build speed optimization

### Reusable workflows / composite actions

子議題：

- Reusable workflow：跨 repo 引用整個 workflow
- Composite action：把多 step 包成 action
- 對應 [knowledge cards reusable-action](/backend/knowledge-cards/) (對應 DRY)

## 進階主題（按需閱讀）

### Self-hosted runner

子議題：

- 內網資源 / 特殊硬體（GPU）/ macOS
- Runner group + scaling
- Security：ephemeral runner（每次新建）
- 自架 runner 什麼時候比託管 runner 划算：同時進行的 PR 數、準備時間的佔比、單次建置時間與每月 job 數、既有的 Kubernetes 叢集或機房容量、能投入的維護工時這幾個變數的組合，判法在 [CI pipeline 的成本面向](/devops/cost-dimensions/ci-pipeline-cost-dimensions/) 的〈選 runner 配置時要查的變數〉
- 對應 [07 security](/backend/07-security-data-protection/)

### OIDC + cloud auth

子議題：

- GitHub OIDC provider
- AWS / GCP / Azure 信任 GitHub
- 無 long-lived access key
- 對應 supply chain security

### Environment protection

子議題：

- environment（dev / staging / prod）
- Required reviewers
- Wait timer
- Secrets per-environment
- 對應 [6.8 Release Gate](/backend/06-reliability/release-gate/)

### Workflow security

子議題：

- pull_request vs pull_request_target（後者有 secrets / 危險）
- third-party action pinning（commit SHA）
- GITHUB_TOKEN permissions（最小化）

### Deploy workflow

子議題：

- Deploy on tag / release
- Rolling deploy / blue-green / canary
- Rollback action

## 排錯快速判讀

### Workflow 沒觸發

操作原則：on trigger 配置 / branch filter / paths filter。判讀：Actions tab 看 trigger event。

### Permission denied

操作原則：GITHUB_TOKEN permissions 不夠。判讀：workflow 加 permissions: 區段。

### Cache miss

操作原則：cache key 不穩定 / hashFiles input 變化。另外的成因是分支之間讀不到快取，以及快取超過 7 天沒有被讀取而移除。`hashFiles` 找不到檔案時相反：key 固定不變，每次都顯示命中，還原的卻是舊內容。三者都寫在 [量出 CI job 準備時間各段的佔比，並設定快取與自建映像檔：GitHub Actions 上 Playwright 測試的實測](/devops/ci/hands-on/job-setup-time-measurement/) 設定快取的那一節。

### Secret 沒生效

操作原則：secret name / environment 不對 / pull_request from fork 不能用 secret。

### Self-hosted runner 卡住

操作原則：runner offline / job queue 滿 / runner group 配置不對。

## 何時改走其他服務

| 需求形狀                 | 改走                                                  |
| ------------------------ | ----------------------------------------------------- |
| 進階 cache / parallelism | [CircleCI](/backend/06-reliability/vendors/circleci/) |
| 非 GitHub-hosted         | GitLab CI / Bitbucket Pipelines / CircleCI            |
| Self-hosted enterprise   | Jenkins / Buildkite / Tekton                          |
| 複雜 pipeline DAG        | Tekton / Argo Workflows                               |
| Bazel-native CI          | BuildBuddy / EngFlow                                  |

## 不在本頁內的主題

- 各 Marketplace action 細節
- GitHub Enterprise self-host
- Actions pricing
- 各語言 setup-* action 細節

## 案例回寫

| 案例方向                                                                                                                 | 對應主題                                               |
| ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------ |
| [Google：Error Budget 與 Release Gating](/backend/06-reliability/cases/google/error-budget-policy-and-release-gating/)   | 把 SLO 消耗轉成 release gate / freeze 的 workflow 入口 |
| [Stripe：Idempotency 與零停機遷移](/backend/06-reliability/cases/stripe/idempotency-and-zero-downtime-migration/)        | canary deploy / staged rollout 的 CI 節奏              |
| [Microsoft：變更治理與可靠性門檻](/backend/06-reliability/cases/microsoft/change-management-and-reliability-governance/) | environment protection + approval gate 對應變更分層    |

**待補 GitHub Actions customer case**：大規模 monorepo Actions 採用、OIDC migration、self-hosted runner scaling 案例。

## 下一步路由

- 上游概念：[6.8 Release Gate](/backend/06-reliability/release-gate/)
- 平行 vendor：[CircleCI](/backend/06-reliability/vendors/circleci/)
- 下游能力：[07 security](/backend/07-security-data-protection/)（supply chain）、[5 deployment](/backend/05-deployment-platform/)（deploy gate）
