import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { moduleAI, officialModuleIds } from './module-ai.mjs'

const output = process.argv[2] ?? 'skill-index.json'
const modules = new Set()
const names = new Set()
const skills = []
for (const dir of readdirSync('modules').sort()) {
  const root = path.join('modules', dir)
  const file = path.join(root, 'manifest.json')
  if (!existsSync(file)) continue
  const manifest = JSON.parse(readFileSync(file, 'utf8'))
  if (!officialModuleIds.includes(manifest.id)) continue
  const expected = manifest.id === 'python-runner' ? 'python-runner-react' : manifest.id
  if (expected !== dir || modules.has(manifest.id)) throw Error('Invalid official module path: '+dir)
  const checked = moduleAI(root, manifest)
  if (!checked.length) throw Error('Missing Skill: '+dir)
  modules.add(manifest.id)
  for (const skill of checked) {
    if (names.has(skill.name)) throw new Error('Duplicate Skill name: ' + skill.name)
    names.add(skill.name)
    skills.push({ ...skill, source: ['modules', dir, skill.source].join('/') })
  }
}
if (modules.size !== officialModuleIds.length) throw Error('Incomplete official Skill index')
const index = { schema_version: 1, skills }
writeFileSync(output, JSON.stringify(index, null, 2) + '\n')
console.log('Indexed ' + skills.length + ' module Skills')
