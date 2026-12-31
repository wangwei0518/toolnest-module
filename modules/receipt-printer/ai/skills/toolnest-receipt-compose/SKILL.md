---
name: toolnest-receipt-compose
description: 根据店名和商品清单整理 ToolNest 小票、复核人民币合计，在用户要求保存时申请创建个人预览草稿。
---

只整理用户提供的数据。缺少数量、价格或币种时询问，禁止补造交易。使用 version 1、currency CNY、shop 和 items，每项给出 name、整数 quantity、整数分 unit_price_fen。金额多于两位小数、非人民币或不超过 20 行的限制无法满足时先请用户调整。

调用 receipt_validate，核对逐行金额与 total_fen。有差异先说明，标注“未保存、未导出、未打印”。仅在用户要求保存时，用同一内容调用 receipt_plan_draft，展示明细并用 receipt_create_draft 提交原 plan_id 与固定 idempotency_key。等待本人在 Web 审批。用 ai_get_invocation 查询；状态未知只查回执。成功后给出 preview_path，说明仅保存本人草稿。不能触发通知、自动导出或声称已经打印。

用 receipt_history 和 receipt_draft_get 复核个人小票和总金额。申请 receipt_export_png 后，以回执 export_id 调用 receipt_download，按 part 从 0 读取 PNG。投递时让客户端将结果直接上传至文件邮局，不要求用户进入平台中转。
