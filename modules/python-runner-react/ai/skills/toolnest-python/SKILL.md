---
name: toolnest-python
description: 查询 ToolNest Python Runner 白名单定时任务、诊断执行失败和提交受控运行审批。
---

先用 python_tasks 取项目和任务 ID。python_executions 按两者查询，每页 25 条，用 offset 翻页。仅按明确的 execution_id 调用 python_execution_get 和 python_log_excerpt。错误类别是线索，不请求原始输出、环境变量或源码。

用户明确要求手动运行时用 python_plan_run 预演，核对项目版本、入口、参数摘要、扫描结果、依赖环境和外部影响。禁止改脚本、参数或通知来绕过限制。用 python_run_approved_task 携原 plan_id 和稳定 idempotency_key 提交，等待 Web 审批。

用 ai_get_invocation 核对实际 execution_id，再按该 ID 查询执行终态。提交成功不代表脚本成功。未知、超时、运行中均不能重新触发。

仅当工具可见时，在另行授权的项目中使用 python_project_get、python_environment 和 python_scripts 读取当前版本及入口指纹。用 python_execution_logs 诊断执行，仅对指定运行中的执行申请 python_execution_stop。定时任务用 python_schedules 和 python_schedule_create，按 UTC 创建，默认停用。用 python_persistent 核对目标再单独申请 python_persistent_start 或 python_persistent_stop。

用户明确要求更新版本时，使用客户端 ZIP 字节直接调用 python_package_upload，填写项目和当前 revision。大文件用 toolnest_upload_begin、toolnest_upload_part、toolnest_upload_finish。先核对审批中的源码变化和影响，禁止自动运行上传的脚本。更新后用 python_version_diff 检查变化，按 entry_id 申请 python_check 隔离编译检查。需要回退时重新获取 revision 后申请 python_rollback。每次写入使用独立稳定的幂等键。
