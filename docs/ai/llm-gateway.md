# 调用 NextMoe LLM 网关

> 读者：infra 里要调用大模型的服务和脚本的作者。
> 网关本身（供应商、模型、路由、场景、访问密钥、后台、部署）在独立仓库 `KunMoe/nextmoe-ai-geteway`，以它的 `docs/llm-gateway.md` 为准。
> 状态基线：2026-12-10，网关从 ai 服务拆出，带走 `kun_ai` 里的 `llm_*` 表，改用自己的库 `ai_gateway`。

## 1. 一句话

infra 不持有任何供应商 key，也不做模型路由。所有大模型调用都走网关的 OpenAI 兼容 `/v1`，每个调用方用自己的访问密钥，只能用密钥允许的场景。

| 环境 | 地址 |
| --- | --- |
| 生产 | `http://ai-gateway:9288/v1`（dokploy-network 上的别名，网关是独立的 Dokploy 项目） |
| 开发 | `http://127.0.0.1:9288/v1`（在网关仓库里 `go run ./cmd/gateway`） |

## 2. 调用方

| 调用方 | 访问密钥 | 场景 | 配置在哪 |
| --- | --- | --- | --- |
| catalog（混合搜索 embedding、攻略草稿） | `catalog` | `catalog.*` | compose `KUN_LLM_GATEWAY_URL` + config store catalog 作用域 `KUN_LLM_GATEWAY_KEY` |
| ai 审核 | `ai-moderation` | `ai.moderation.llm`、`ai.moderation.omni` | compose + config store ai 作用域 |
| agent | `agent` | `agent.*`、`catalog.embed` | `docker-compose.agent.yml` + config store agent 作用域 |
| 宿主机 cron 与批处理 CLI | `cron` | 各 cron 的场景 | 宿主机 `/root/env-llm-key.env`、`/root/intromt-nightly/llm.env` |
| 论坛话题分类与摘要 | `forum-topic` | `forum.topic-classify`、`forum.topic-summary` | 论坛自己的 config store：`KUN_AI_BASE_URL`、`KUN_AI_TOKEN` |

Go 代码统一用 `pkg/llmclient`：`llmclient.New(cfg.LLM.GatewayURL, cfg.LLM.GatewayKey)`，然后 `Start(ctx)`。它每 30 秒读一次 `/v1/models`，用来判断场景是否可用（`Ready`）、取场景的主模型（`Model`）。首次读取成功之前，每 2 秒重试一次。CLI 用 `config.LLMBaseURL()` / `config.LLMToken()`。

## 3. 新增调用方

1. 在网关后台建一个只允许所需场景的访问密钥。场景不存在就先建场景。
2. 把密钥存进调用方的 config store（infra 后台 `/settings/env`），不要写进 compose 或代码。
3. 调用方的 compose 里写 `KUN_LLM_GATEWAY_URL: http://ai-gateway:9288/v1`。

## 4. 拆分记录

- `kun_ai` 的 `llm_*` 表在切换当天复制到 `ai_gateway`，id 和访问密钥哈希都不变，所以调用方的密钥照常可用。
- infra 删除了 `internal/platform/llm`、`cmd/llm-config`、后台的「LLM 网关配置」页，以及 `ai.llm_manage` 权限。`cmd/migrate ai` 不再创建或修改 `llm_*` 表。
- `kun_ai` 里留下的 `llm_*` 表在新服务用自己的数据稳定运行后手工删除，删除前会单独确认。
