---
name: toolnest-ticket-create
description: 在 ToolNest 按已授权的已发布流程创建无项目工单或项目工单，或根据 Python 失败执行建单并按授权发送站内通知。
---

确认 workflow_id 和项目归属。无项目建单省略 project_id，项目建单填写明确授权的 project_id。两类目标独立授权，不要为满足权限擅自改换归属。普通建单填写标题。故障建单先以 python_execution_get 核对 python_project_id、task_id、execution_id 和失败状态。工单标题由平台生成，不复制日志。仅在用户要求发送共享通知时设置 notify。

用 workflow_plan_create 预览目标版本及自动化影响，不能排除外发时停止。workflow_create_ticket 使用原 plan_id 和固定 idempotency_key 提交，等待 Web 审批。ai_get_invocation 核对 ticket_id、工单编号及通知回执。已建单而通知未完成时只在 Web 补投，不重新建单。未知时仅核对回执。
