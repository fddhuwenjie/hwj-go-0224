# HTTP JSON 接口

除健康检查和列表查询外，写接口需要两个请求头：`X-Actor-ID` 表示操作者标识，`X-Actor-Role` 表示角色。服务拒绝未知 JSON 字段、尾随 JSON 值和超过 1 MiB 的请求体。

## 接口清单

| 方法 | 路径 | 角色 | 用途 |
| --- | --- | --- | --- |
| GET | `/healthz` | 无 | 健康检查 |
| POST | `/policies` | `policy_clerk` | 登记保单摘要 |
| POST | `/claims` | `claimant` | 使用 `request_key` 报案 |
| GET | `/claims/{id}` | 无 | 查询理赔快照和审计事件 |
| GET | `/claims?state=reported&cursor=&limit=20` | 无 | 按编号分页查询 |
| POST | `/claims/{id}/materials` | `claimant`、`adjuster` | 补交一个材料版本 |
| POST | `/claims/{id}/inspection` | `adjuster` | 登记查勘结论 |
| POST | `/claims/{id}/assessment` | `adjuster` | 核定赔付金额 |
| POST | `/claims/{id}/decision` | `approver` | 批准或拒绝 |
| POST | `/claims/{id}/close` | `adjuster`、`approver` | 结案 |

## 示例

```bash
curl -sS -X POST http://127.0.0.1:8080/policies \
  -H 'Content-Type: application/json' \
  -H 'X-Actor-ID: clerk-1' \
  -H 'X-Actor-Role: policy_clerk' \
  -d '{"number":"P-2026-001","holder":"张三","coverage_cents":500000}'
```

错误响应具有稳定结构：

```json
{"error":{"code":"invalid_state","message":"只有完成查勘的理赔可以核定金额"}}
```

常见错误码包括 `invalid_argument`、`forbidden`、`not_found`、`conflict`、`claim_closed`、`invalid_state` 和 `coverage_limit`。
