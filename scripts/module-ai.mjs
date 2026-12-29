import { createHash } from 'node:crypto'
import { lstatSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'

const writes={
 receipt:['receipt_plan_draft','receipt_create_draft'],
 python:['python_plan_run','python_run_approved_task'],
 anime:['anime_plan_marks','anime_apply_marks'],
 transfer:['transfer_prepare','transfer_submit_prepare','transfer_plan_publish','transfer_publish'],
 wallpaper:['wallpaper_create','wallpaper_crop','wallpaper_submit'],
}
const namespaces = {
 'receipt-printer':['receipt','receipt.read'],
 'python-runner':['python','python.read'],
  'anime-calendar-react':['anime','anime.read'],
  'temporary-transfer':['transfer','transfer.read'],
  'xiaomi-rear-wallpaper':['wallpaper','wallpaper.read'],
  'workflow-tickets-react': ['workflow', 'workflow.tickets.read'],
  'ff14-subvoyage-income': ['subvoyage', 'subvoyage.read'],
}
export const officialModuleIds = Object.freeze(Object.keys(namespaces))

function check(ok, field) {
  if (!ok) throw new Error('Invalid module AI contract: ' + field)
}
function schema(node, depth = 0) {
  check(node && typeof node === 'object' && !Array.isArray(node) && depth <= 8, 'schema depth')
  const types = Array.isArray(node.type) ? node.type : [node.type]
  check(types.length && types.every(t => ['object','array','integer','number','string','boolean','null'].includes(t)), 'schema type')
  for (const [key, value] of Object.entries(node)) {
    if (key === 'properties') {
      check(value && typeof value === 'object' && !Array.isArray(value), key)
      for (const [field, def] of Object.entries(value)) {
        check(/^[a-z][a-z0-9_]{0,63}$/.test(field), field)
        schema(def, depth + 1)
      }
    } else if (key === 'items') schema(value, depth + 1)
    else if (key === 'additionalProperties') check(value === false, key)
    else if (key === 'required') check(Array.isArray(value) && new Set(value).size === value.length && value.every(k => typeof k === 'string' && Object.hasOwn(node.properties ?? {}, k)), key)
    else if (key !== 'type') check(['minLength','maxLength','minimum','maximum'].includes(key) && Number.isSafeInteger(value) && value >= 0, key)
  }
  if (!depth) check(node.type === 'object' && node.properties && node.additionalProperties === false && Array.isArray(node.required), 'object')
}

// Return only checked bytes. Never recursively copy a source directory.
export function moduleAI(dir, manifest, stage, verify) {
  const ai = manifest.ai
  if (ai === undefined) {
    verify?.(new Map())
    return []
  }
  const rules = manifest.id === 'workflow-tickets-react' && ai?.workflow_rules === 1
  check(ai?.schema_version === 1 && ai.min_host_ai_api === 1 && ai.tools === 'ai/tools.json' &&
    Object.keys(ai).length === (rules ? 5 : 4) && Array.isArray(ai.skills) && ai.skills.length <= 8, 'manifest')
  const files = new Map()
  const read = name => {
    let file = dir
    for (const part of name.split('/')) {
      file = path.join(file, part)
      check(!lstatSync(file).isSymbolicLink(), name)
    }
    const stat = lstatSync(file)
    check(stat.isFile() && stat.size > 0 && stat.size <= 65536 && !files.has(name), name)
    const data = readFileSync(file)
    files.set(name, data)
    return new TextDecoder('utf-8', { fatal: true }).decode(data)
  }
  const tools = JSON.parse(read(ai.tools))
  check(Array.isArray(tools) && tools.length && tools.length <= 32, 'tools')
  const names = new Set()
  const official = Object.hasOwn(namespaces,manifest.id)
  const [alias, scope] = official ? namespaces[manifest.id] : [manifest.id.replaceAll('-', '_'), manifest.id + '.read']
  check(official || !Object.values(namespaces).some(([reserved])=>reserved===alias),'reserved namespace')
  for (const t of tools) {
    check(typeof t.name === 'string' && /^[a-z][a-z0-9_]{0,39}$/.test(t.name) && !names.has(t.name) && Object.keys(t).length === 8 &&
      t.contract_version === 1 && t.handler === t.name + '_v1' && t.scope === scope &&
      Array.isArray(t.effects) && t.effects.length === 1 && t.effects[0] === 'sensitive_read' &&
      typeof t.description === 'string' && t.description.trim() && Buffer.byteLength(t.description) <= 512 &&
      t.output_schema === 'ai/schemas/' + t.name + '.v1.json', 'tool')
    names.add(t.name)
    schema(t.input_schema)
    schema(JSON.parse(read(t.output_schema)))
  }
  const skills = ai.skills.map(folder => {
    check(typeof folder === 'string' && /^ai\/skills\/[a-z][a-z0-9-]{0,63}$/.test(folder), 'skill path')
    const name = path.basename(folder)
    const file = folder + '/SKILL.md'
    const body = read(file).replaceAll('\r\n','\n')
    const prefix = '---\nname: ' + name + '\ndescription: '
    const end = body.indexOf('\n---\n')
    const description = body.slice(prefix.length, end)
    check(body.startsWith(prefix) && end > prefix.length && description.trim() && !description.includes('\n') &&
      Buffer.byteLength(description) <= 4096 && body.slice(end + 5).trim(), 'skill metadata')
    return {
      name, module_id: manifest.id, skill_version: manifest.version, min_host_ai_api: 1,
      language: 'zh-CN', source: file, sha256: createHash('sha256').update(files.get(file)).digest('hex'),
      contracts: rules && name === 'toolnest-ticket-create'
        ? {workflow_plan_create:1,workflow_create_ticket:1,ai_get_invocation:1}
        : rules && name === 'toolnest-workflow-design'
        ? Object.fromEntries(['get','plan_draft','save_draft','plan_publish','publish','invocation'].map(k => ['workflow_' + k, 1]))
        : Object.fromEntries([...tools.map(t => [alias + '_' + t.name, t.contract_version]),
          ...(writes[alias] ? [...writes[alias],'ai_get_invocation'].map(k=>[k,1]) : [])]),
    }
  })
  function inspect(folder) {
    for (const entry of readdirSync(path.join(dir, folder), { withFileTypes: true })) {
      const name = folder + '/' + entry.name
      check(!entry.isSymbolicLink(), name)
      if (entry.isDirectory()) {
        check([...files.keys()].some(f => f.startsWith(name + '/')), name)
        inspect(name)
      } else check(files.has(name), name)
    }
  }
  inspect('ai')
  verify?.(files)
  if (stage) for (const [name, data] of files) {
    mkdirSync(path.dirname(path.join(stage, name)), { recursive: true })
    writeFileSync(path.join(stage, name), data)
  }
  return skills
}
