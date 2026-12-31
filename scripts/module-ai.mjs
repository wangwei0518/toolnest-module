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
const actions = {
  receipt:{
    history: ["receipt.history.read","read","L1","receipt",[]],
    draft_get: ["receipt.drafts.read","read","L1","receipt",["draft_id"]],
    export_png: ["receipt.export","write","L3","receipt",["draft_id"]],
    download: ["receipt.export.read","read","L1","receipt",["export_id"]],
  },
  wallpaper:{
    export_part: ["wallpaper.export.read","read","L1","wallpaper",["wallpaper_id"]],
    batch_crop: ["wallpaper.batch.crop","write","L3","wallpaper",[]],
  },
  transfer:{
    files: ["transfer.files.read","read","L1","transfer",["transfer_id"]],
    download: ["transfer.download.read","read","L1","transfer",["transfer_id","file_id"]],
    merge: ["transfer.drafts.merge","write","L3","transfer",[]],
    revoke: ["transfer.revoke","write","L4","transfer",["transfer_id"]],
    text: ["transfer.text.create","write","L3","transfer",[]],
  },
  anime:{
    detail: ["anime.details.read","read","L1","shared",["item_id"]],
    season: ["anime.seasons.read","read","L1","shared",[]],
    season_stats: ["anime.statistics.read","read","L1","shared",[]],
    refresh: ["anime.catalog.refresh","write","L4","shared",[]],
    refresh_long: ["anime.long.refresh","write","L4","shared",[]],
    notification_preview: ["anime.notifications.read","read","L1","shared",[]],
    notification_update: ["anime.notifications.write","write","L4","shared",[]],
  },
  subvoyage:{
    compare_companies: ["subvoyage.analytics.read","read","L1","company",["company_ids"]],
    missing_days: ["subvoyage.gaps.read","read","L1","company",["company_id"]],
    item_contribution: ["subvoyage.items.read","read","L1","company",["company_id"]],
    notification_preview: ["subvoyage.notifications.read","read","L1","shared",[]],
    notification_update: ["subvoyage.notifications.write","write","L4","shared",[]],
  },
  python:{
    project_get: ["python.projects.read","read","L1","project",["project_id"]],
    scripts: ["python.scripts.read","read","L1","project",["project_id"]],
    version_diff: ["python.versions.read","read","L1","project",["project_id"]],
    environment: ["python.environment.read","read","L1","project",["project_id"]],
    schedules: ["python.schedules.read","read","L1","project",["project_id"]],
    persistent: ["python.persistent.read","read","L1","project",["project_id"]],
    execution_logs: ["python.logs.read","read","L1","execution",["project_id","task_id","execution_id"]],
    execution_stop: ["python.executions.stop","write","L4","execution",["project_id","task_id","execution_id"]],
    schedule_create: ["python.schedules.create","write","L4","project",["project_id"]],
    persistent_start: ["python.persistent.start","write","L4","project",["project_id","task_id"]],
    persistent_stop: ["python.persistent.stop","write","L4","project",["project_id","task_id"]],
    package_upload: ["python.packages.upload","upload","L4","project",["project_id"]],
    rollback: ["python.versions.rollback","write","L4","project",["project_id"]],
    check: ["python.projects.check","write","L4","project",["project_id"]],
  },
  workflow: {
    attach: ["workflow.attachments.create","upload","L3","ticket_node",["project_id","ticket_id","node_id","field_id"]],
    project_create: ["workflow.projects.create","write","L3","shared",[]],
    project_get: ["workflow.projects.read","read","L1","project",["project_id"]],
    project_update: ["workflow.projects.write","write","L3","project",["project_id"]],
    project_analytics: ["workflow.analytics.read","read","L1","project",["project_id"]],
    milestones: ["workflow.milestones.read","read","L1","project",["project_id"]],
    milestone_create: ["workflow.milestones.create","write","L3","project",["project_id"]],
    milestone_update: ["workflow.milestones.write","write","L3","project",["project_id"]],
    ticket_form: ["workflow.forms.read","read","L1","ticket_node",["project_id","ticket_id","node_id"]],
    node_save: ["workflow.forms.write","write","L3","ticket_node",["project_id","ticket_id","node_id"]],
    node_complete: ["workflow.nodes.complete","write","L4","ticket_node",["project_id","ticket_id","node_id"]],
    node_block: ["workflow.nodes.block","write","L3","ticket_node",["project_id","ticket_id","node_id"]],
    node_rollback: ["workflow.nodes.rollback","write","L4","ticket_node",["project_id","ticket_id","node_id"]],
    ticket_cancel: ["workflow.tickets.cancel","write","L4","ticket",["project_id","ticket_id"]],
    ticket_reopen: ["workflow.tickets.reopen","write","L3","ticket",["project_id","ticket_id"]],
    ticket_update: ["workflow.tickets.write","write","L3","ticket",["project_id","ticket_id"]],
    ticket_bulk_priority: ["workflow.tickets.bulk","write","L4","project",["project_id"]],
    flow_create: ["workflow.flows.create","write","L3","shared",[]],
    flow_versions: ["workflow.versions.read","read","L1","flow",["flow_id"]],
    flow_compare: ["workflow.versions.read","read","L1","flow",["flow_id"]],
    flow_draft: ["workflow.versions.create","write","L3","flow",["flow_id"]],
    flow_simulate: ["workflow.versions.read","read","L1","flow",["flow_id"]],
    flow_publish: ["workflow.versions.publish","write","L4","flow",["flow_id"]],
    automation_list: ["workflow.automations.read","read","L1","project",["project_id"]],
    automation_disable: ["workflow.automations.disable","write","L4","project",["project_id"]],
  },
}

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
  const v2 = ai?.schema_version === 2
  check((v2 || ai?.schema_version === 1) && ai.min_host_ai_api === ai.schema_version && ai.tools === 'ai/tools.json' &&
    Object.keys(ai).length === (rules ? 5 : 4) && Array.isArray(ai.skills) && ai.skills.length <= (v2 ? 24 : 8), 'manifest')
  let total = 0
  const files = new Map()
  const read = name => {
    let file = dir
    for (const part of name.split('/')) {
      file = path.join(file, part)
      check(!lstatSync(file).isSymbolicLink(), name)
    }
    const stat = lstatSync(file)
    total += stat.size
    check(stat.isFile() && stat.size > 0 && stat.size <= (v2 && name === ai.tools ? 262144 : 65536) && total <= 4194304 && !files.has(name), name)
    const data = readFileSync(file)
    files.set(name, data)
    return new TextDecoder('utf-8', { fatal: true }).decode(data)
  }
  const tools = JSON.parse(read(ai.tools))
  check(Array.isArray(tools) && tools.length && tools.length <= (v2 ? 96 : 32), 'tools')
  const names = new Set()
  const official = Object.hasOwn(namespaces,manifest.id)
  const [alias, scope] = official ? namespaces[manifest.id] : [manifest.id.replaceAll('-', '_'), manifest.id + '.read']
  check(official || !Object.values(namespaces).some(([reserved])=>reserved===alias),'reserved namespace')
  for (const t of tools) {
    if (v2 && t.contract_version === 2) {
      const policy = actions[alias]?.[t.name]
      if (official && Array.isArray(policy)) {
        const [permission, effect, risk, resource, keys] = policy
        const write = effect !== 'read'
        const ops = write ? ['plan','execute','receipt'] : ['read']
        check(!names.has(t.name) && t.scope === permission && t.effect === effect && t.handler === t.name + '_v2' &&
          t.resource_type === resource && JSON.stringify(t.resource_keys) === JSON.stringify(keys) &&
          JSON.stringify(t.operations) === JSON.stringify(ops) && t.risk_floor === risk && t.idempotent === true &&
          t.input_schema === 'ai/schemas/' + t.name + '.input.v2.json' &&
          t.output_schema === 'ai/schemas/' + t.name + '.output.v2.json' &&
          Object.keys(t).length === 13 && typeof t.description === 'string' && t.description.trim() && Buffer.byteLength(t.description)<=512,'action')
        const input = JSON.parse(read(t.input_schema))
        schema(input)
        for (const key of write ? [...keys,'idempotency_key'] : keys) {
          check(input.required.includes(key) && (key==='company_ids'?input.properties[key]?.items?.minLength>=1:input.properties[key]?.minLength >= 1),key)
        }
        schema(JSON.parse(read(t.output_schema)))
        names.add(t.name)
        continue
      }
      if (!official && t.name === 'items_page') {
        check(!names.has(t.name) && t.scope === scope && t.effect === 'read' && t.handler === 'items_page_v2' &&
          t.resource_type === 'item' && JSON.stringify(t.resource_keys) === '["resource_id"]' &&
          JSON.stringify(t.operations) === '["read"]' && t.risk_floor === 'L1' && t.idempotent === true &&
          t.input_schema === 'ai/schemas/items_page.input.v2.json' && t.output_schema === 'ai/schemas/items_page.output.v2.json' &&
          Object.keys(t).length === 13 && typeof t.description === 'string' && t.description.trim() && Buffer.byteLength(t.description)<=512,'items_page')
        const input = JSON.parse(read(t.input_schema))
        schema(input)
        check(input.required.includes('resource_id') && input.properties.resource_id?.minLength >= 1,'resource_id')
        schema(JSON.parse(read(t.output_schema)))
        names.add(t.name)
        continue
      }
      const uploadScope = {transfer:'transfer.drafts.create',wallpaper:'wallpaper.create'}[alias]
      check(official && uploadScope && t.scope === uploadScope && t.name === 'upload' && !names.has(t.name) &&
        t.handler === 'upload_v2' && t.effect === 'upload' && ['L2','L3','L4'].includes(t.risk_floor) &&
        t.idempotent === true && Object.keys(t).length === 13 && t.resource_type === (alias === 'transfer' ? 'draft' : 'wallpaper') &&
        JSON.stringify(t.resource_keys) === '[]' && JSON.stringify(t.operations) === '["plan","execute","receipt"]' &&
        typeof t.description === 'string' && t.description.trim() && Buffer.byteLength(t.description) <= 512 &&
        t.input_schema === 'ai/schemas/upload.input.v2.json' && t.output_schema === 'ai/schemas/upload.output.v2.json','upload')
      const input = JSON.parse(read(t.input_schema))
      schema(input)
      check(input.required.includes('idempotency_key') && input.properties.idempotency_key.type === 'string' &&
        input.properties.idempotency_key.minLength >= 1,'idempotency')
      schema(JSON.parse(read(t.output_schema)))
      names.add(t.name)
      continue
    }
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
      name, module_id: manifest.id, skill_version: manifest.version, min_host_ai_api: ai.min_host_ai_api,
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
