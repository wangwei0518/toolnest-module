import { createHash } from 'node:crypto'
import { lstatSync, readFileSync } from 'node:fs'
import { isDeepStrictEqual } from 'node:util'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { moduleAI } from './module-ai.mjs'

// Static review of an unpacked module. Never import module code or run its scripts.
function inspect(dir) {
  const file = path.join(dir, 'manifest.json')
  const stat = lstatSync(file)
  if (!lstatSync(dir).isDirectory() || !stat.isFile() || stat.size > 65536) throw Error('Invalid manifest')
  const manifest = JSON.parse(readFileSync(file,'utf8'))
  if (!/^[a-z][a-z0-9-]*$/.test(manifest.id) || !/^\d+\.\d+\.\d+$/.test(manifest.version)) throw Error('Invalid module identity')
  const tools = {}
  const digest = createHash('sha256')
  digest.update(JSON.stringify(manifest))
  const skills = moduleAI(dir, manifest, undefined, files => {
    for (const key of [...files.keys()].sort()) digest.update(JSON.stringify([key,createHash('sha256').update(files.get(key)).digest('hex')]))
    if (!files.size) return
    for (const tool of JSON.parse(files.get('ai/tools.json'))) {
      tools[tool.name] = {...tool, input_schema:tool.contract_version === 2 ? JSON.parse(files.get(tool.input_schema)) : tool.input_schema, output_schema: JSON.parse(files.get(tool.output_schema))}
    }
  })
  const { id, version, runtime, permissions, capabilities, author } = manifest
  return {id, version, author, runtime, permissions, capabilities, host_ai_api:manifest.ai?.min_host_ai_api ?? 1, tools, skills, declaration_sha256:digest.digest('hex')}
}
export function review(dir, previous) {
  const current = inspect(dir)
  const incompatible = []
  const changes = []
  if (previous) {
    const before = inspect(previous)
    if (before.id !== current.id) throw Error('Module ID changed')
    for (const [name, old] of Object.entries(before.tools)) {
      const next = current.tools[name]
      if (!Object.hasOwn(current.tools,name)) incompatible.push('工具移除 '+name)
      else if (!isDeepStrictEqual({...old, description:next.description}, next)) incompatible.push('工具契约变化 '+name)
      else if (old.description !== next.description) changes.push('工具说明变化 '+name)
    }
    for (const name of Object.keys(current.tools)) if (!Object.hasOwn(before.tools,name)) changes.push('新增工具 '+name)
    for (const old of before.skills) {
      const next = current.skills.find(s=>s.name===old.name)
      if (!next || !isDeepStrictEqual(old.contracts,next.contracts)) incompatible.push('技能依赖变化 '+old.name)
      else if (next.sha256 !== old.sha256) changes.push('技能内容变化 '+old.name)
    }
    for (const s of current.skills) if (!before.skills.some(old=>s.name===old.name)) changes.push('新增技能 '+s.name)
    for (const key of ['author','runtime','permissions','capabilities']) {
      if (!isDeepStrictEqual(before[key],current[key])) changes.push('声明变化 '+key)
    }
    if (before.version === current.version && before.declaration_sha256 !== current.declaration_sha256) incompatible.push('同版本声明变化')
  }
  return {host_ai_api:1, automatic_approval:false, baseline_compared:Boolean(previous), changes, incompatible, ...current}
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const result = review(process.argv[2], process.argv[3])
  console.log(JSON.stringify(result,null,2))
  if (result.incompatible.length) process.exitCode = 2
}
