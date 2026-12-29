# {{MODULE_NAME}} React 模块

{{MODULE_DESCRIPTION}}

这是由 `templates/module` 生成的 ToolNest React 模块空白模板。模板只提供运行时接入、最小 Node 健康端点、React ESM 入口和 shadcn/ui 基础组件，不包含具体业务逻辑。

### 可选的 AI 接入

开发者接入流程见模块仓库 `.agents/skills/toolnest-module-ai/SKILL.md`。在仓库根目录运行 `node scripts/package-ai-example.mjs` 可在 tmp 下生成隔离的原生示例包，复用已安装的小票前端依赖。用 `node scripts/review-module-ai.mjs <候选目录> [旧版本目录]` 检查契约变化。示例仅在测试环境安装，不能进入官方技能目录。

默认不声明 AI 能力。ai-example 下的契约仅用于开发，打包时不会自动复制。完成受信任的原生 Go 处理器和授权评审后，把 ai-example/ai 复制到模块根目录，并将 ai-example/manifest.fragment.json 的 ai 字段合入 manifest.json。替换示例 Skill 名称、目录和说明，三处保持一致。

Go 后端参考仓库 sdk/ai 和工单模块 backend-go/ai.go。通过 ai.Register 注册编译期固定的只读 handler，使用 ai.Bind 解码参数，在聚合和分页前按 Reader.IDs 限定可见资源。不得接受外部路径、脚本、用户身份或内部凭据。模板自带的 Node 服务没有 AI 入口。P3 仅对平台已审核的原生模块开放，新增模块还需要 Host 登记命名空间、scope、授权资源和可信包摘要。

### 模块插画与动效

模块在自己的 `manifest.json` 顶层声明 `artwork`。保留原来的 `icon` 图标键，供旧版宿主和没有插画的模块使用。不要在宿主代码中按模块 ID 匹配图形。

```json
{
  "icon": "box",
  "artwork": {
    "illustration": "assets/illustration.svg",
    "motion": "embedded",
    "accent": "iris"
  }
}
```

- `artwork` 整体可选。提供时至少填写 `illustration` 或 `icon`。这里的 `artwork.icon` 是图片路径，与顶层图标键不同。
- 工作台和模块管理优先显示 `illustration`。深色模式优先使用可选的 `illustration_dark`。侧栏、通知、日志和搜索优先使用 `artwork.icon`，未配置时复用插画。图片无法加载时显示通用图形。
- 图片路径相对模块根目录，格式为 `assets/文件名.svg`，文件名仅用英文字母、数字、下划线和短横线。每个文件最多 32 KiB。建议沿用模板的 `viewBox="0 0 136 110"`，小图标也可用正方形。
- 使用带 SVG 命名空间的独立 SVG。允许 svg、g、path、line、rect、circle、ellipse、polygon、polyline、title、desc 和 style，层级最多 32。不要使用脚本、事件属性、外部资源、链接、外来 HTML、XML 声明或 DOCTYPE。
- `motion` 默认 `none`，也可以选 `float`、`tilt`、`pop`、`pulse`。专属动效用 `embedded`，在 SVG 根元素设置 `id="motion"`，将内部动画写在 `@media (prefers-reduced-motion: no-preference)` 内，使用 `#motion:target .part-name` 选择器。参考模板的 `assets/illustration.svg`。默认帧必须完整可读，悬停和键盘聚焦时只播放一次，建议 500ms 内结束。小图标使用静态帧。
- `accent` 控制工作台入口文字的语义颜色，可选 `iris`（默认）、`violet`、`good`、`amber`。不向宿主传入任意 CSS。

打包脚本只复制声明过的文件。发布脚本从相同文件生成目录预览，目录仍使用 schema 2。宿主校验资源并通过模块列表与目录接口的 `artwork` 字段返回 SVG 图片数据地址，模块包清单仍保存相对路径。预览无需执行模块前端。SDK 类型为 `ToolNestModuleArtwork`。

修改资源后与模块版本一起发布。升级旧模块时通过运行时升级接口导入新包，轮询 operation 至终态，检查图标、连续悬停、减少动态效果、暗色及目录预览。只更新平台或前端 dist 不会为旧安装包补齐资产。

## 目录结构

```text
{{MODULE_ID}}/
  manifest.json
  assets/illustration.svg
  README.md
  backend/
    package.json
    tsconfig.json
    src/
      config.ts
      main.ts
  frontend/
    components.json
    package.json
    tsconfig.json
    vite.config.ts
    src/
      api/
      components/
      lib/
      types/
      app.tsx
      index.tsx
      menu.ts
      permissions.ts
      routes.tsx
      styles.css
```

## 开发边界

- 模块源码位于 `modules/{{MODULE_ID}}/`。
- React 模块只能注册一个主菜单入口；更多页面使用模块内部路由和导航。
- 前端通过 `@toolnest/react-module-sdk` 使用宿主能力，不能导入 `frontend-react/src` 的私有路径。
- 后端以独立 Node 进程运行；只通过平台网关提供业务 API。
- 运行数据写入 `TOOLNEST_PLUGIN_DATA_DIR`，不要写入模块源码或发布包。
- 模板没有默认数据库。需要持久化时，再按开发指南增加 PostgreSQL schema、迁移和 repository；不要为了模板示例引入无用数据库依赖。

## 开发和验证

从仓库根目录执行：

```bash
pnpm install
pnpm --dir modules/{{MODULE_ID}}/frontend typecheck
pnpm --dir modules/{{MODULE_ID}}/frontend build
pnpm --dir modules/{{MODULE_ID}}/backend typecheck
pnpm --dir modules/{{MODULE_ID}}/backend build
pnpm ui:check
```

打包和应用：

```bash
pnpm package:react-module --id {{MODULE_ID}}
```

然后在 React 平台的“模块管理”中导入生成的 `.tnmod` 包。开发环境也可以通过运行时模块安装接口导入；不要直接把源码目录映射到生产模块数据目录。

## 下一步

1. 在 `frontend/src/routes.tsx` 增加业务页面路由。
2. 在 `frontend/src/api/` 增加带类型的 API 函数。
3. 在 `backend/src/main.ts` 增加薄路由，并把业务逻辑拆到 service/repository。
4. 需要跨页面能力时再增加权限、通知、Dashboard widget 或数据库迁移。
5. 按 [`docs/modules/runtime/react-module-development-guide.md`](../../docs/modules/runtime/react-module-development-guide.md) 和 [`docs/modules/runtime/react-module-migration-guide.md`](../../docs/modules/runtime/react-module-migration-guide.md) 完成设计、开发和验收。
