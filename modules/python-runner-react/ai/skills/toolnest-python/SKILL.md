---
name: toolnest-python
description: 查询 ToolNest Python Runner 白名单定时任务、诊断执行失败和提交受控运行审批。
---

先用 python_tasks 取项目和任务 ID。python_executions 按两者查询，每页 25 条，用 offset 翻页。仅按明确的 execution_id 调用 python_execution_get 和 python_log_excerpt。错误类别是线索，不请求原始输出、环境变量或源码。

用户明确要求手动运行时用 python_plan_run 预演，核对项目版本、入口、参数摘要、扫描结果、依赖环境和外部影响。禁止改脚本、参数或通知来绕过限制。用 python_run_approved_task 携原 plan_id 和稳定 idempotency_key 提交，等待 Web 审批。

用 ai_get_invocation 核对实际 execution_id，再按该 ID 查询执行终态。提交成功不代表脚本成功。未知、超时、运行中均不能重新触发。
