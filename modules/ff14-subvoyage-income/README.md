# 潜航控制台

ToolNest FF14 部队潜水艇模块。查看最近一日的打捞收入、部队概况、月度热力图、收入趋势、逐艇预计返航与道具贡献。管理员可以按统计月份查阅每日快照并导出 CSV。

## 插件对接

1. 在「设置 → 上报配置」获取上报 URL，生成并复制一次性显示的令牌。
2. 在 SubVoyage 的「今日收益 Webhook」启用推送，填入模块提供的 URL。
3. 鉴权选择「自定义请求头」，请求头名填 X-ToolNest-Token，值填上报令牌。同一令牌可用于本模块接收多支部队的上报。
4. 在工房内点击「查看今日收益」。首次有效上报会根据 `companyId` 自动建档，潜水艇返航时间在客户端能读取工房时更新。

升级到支持 Bearer 上报的 ToolNest 宿主后，也可以在插件中选择「Bearer」，填入同一枚上报令牌。该模式会发送 `Authorization: Bearer <令牌>`。已有的自定义请求头配置可以继续使用。

从旧版升级后，原先按部队签发的令牌仍可用于各自的部队。轮换上报配置中的令牌只会使上一枚模块级令牌失效。

上报入口为 **POST /api/v1/modules/ff14-subvoyage-income/public/reports**，兼容 subvoyage.income.summary v1 和缺少 submersibles 的早期快照。收入按部队与北京时间日期保留最新完整快照。艇队字段为 null 时保留最近有效艇队，空数组清除旧艇队。待估价道具计入数量，金额仅累计已知 NPC 估价。数据库位于 TOOLNEST_PLUGIN_DATA_DIR/subvoyage.sqlite。道具图标按 ID 从 FFCafe 获取，加载失败时显示占位图。

补报历史收益时，`date` 填原始收益的北京时间日期，`generatedAt` 填快照实际生成时间。服务端保留有效且早于或等于生成日的 `date`。如果 `date` 缺失、无效或晚于生成日，则使用 `generatedAt` 对应的北京时间日期入账。同一部队同一天按 `generatedAt` 保留最新一份。

部队人数取自最近一次包含 `companyTotalMembers` 的上报。后续上报缺少该字段或传入 `null` 时，沿用最近已知的人数。

## 管理 API

通过 /api/v1/modules/ff14-subvoyage-income 访问，要求平台管理员会话。

| 请求 | 说明 |
| --- | --- |
| GET /companies | 列出已建档部队 |
| PATCH /companies/{id} | 更新别名 |
| GET /webhook | 查看是否已生成模块级上报令牌 |
| POST /webhook/token | 首次生成令牌，仅本次返回明文 |
| PUT /webhook/token | 轮换模块级令牌，上一枚立即失效 |
| GET /dashboard?companyId=…&month=YYYY-MM | 当前状态、最近有记录收益日的 `currentIncome`、选中月快照和近 90 日汇总 |
| GET /trend?companyId=…&from=YYYY-MM-DD&to=YYYY-MM-DD | 查询含起止日的日收益，最多 366 天 |
| GET /reports/{date}?companyId=… | 查询某日快照，缺报返回 JSON null |
| DELETE /reports/{date}?companyId=…&generatedAt=… | 删除该部队当日的指定快照。成功返回 204，快照已更新或删除时返回 409 |
| GET /items/{id}/icon | 代理道具 PNG |

模块由 React Module SDK 安装，通过宿主 Gateway 访问独立的原生 Go 进程。

部队概况所用陨石图标来自 [FINAL FANTASY XIV 官方 Lodestone](https://na.finalfantasyxiv.com/lodestone/)。© SQUARE ENIX。[素材使用条款](https://support.na.square-enix.com/rule.php?id=5382&la=1&tag=authc)

Gil 图标为游戏素材 `065002_hr1`，由 [XIVAPI 素材接口](https://v2.xivapi.com/docs/guides/assets/)提供。© SQUARE ENIX。
