import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { moduleAI } from './module-ai.mjs'

const output = process.argv[2] ?? 'skill-index.json'
const names = new Set()
const skills = []
for (const dir of readdirSync('modules').sort()) {
  const root = path.join('modules', dir)
  const file = path.join(root, 'manifest.json')
  if (!existsSync(file)) continue
  const manifest = JSON.parse(readFileSync(file, 'utf8'))
  for (const skill of moduleAI(root, manifest)) {
    if (names.has(skill.name)) throw new Error('Duplicate Skill name: ' + skill.name)
    names.add(skill.name)
    skills.push({ ...skill, source: ['modules', dir, skill.source].join('/') })
  }
}
const index = { schema_version: 1, skills }
writeFileSync(output, JSON.stringify(index, null, 2) + '\n')
console.log('Indexed ' + skills.length + ' module Skills')
