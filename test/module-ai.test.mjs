import assert from 'node:assert/strict'
import { cpSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import test from 'node:test'
import { moduleAI } from '../scripts/module-ai.mjs'

function sandbox(t) {
  const root = mkdtempSync(path.join(tmpdir(), 'toolnest-ai-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  return root
}

test('legacy and opt-in template', t => {
  const dir = sandbox(t)
  assert.deepEqual(moduleAI(dir, {}), [])
  cpSync('templates/module/ai-example', dir, { recursive: true })
  const json = file => JSON.parse(readFileSync(path.join(dir, file), 'utf8').replaceAll('{{MODULE_ID}}', 'demo'))
  const manifest = { id: 'demo', version: '1.0.0', ...json('manifest.fragment.json') }
  const tools = json('ai/tools.json')
  function check(input) {
    writeFileSync(path.join(dir, 'ai/tools.json'), JSON.stringify(input))
    return moduleAI(dir, manifest)
  }
  assert.equal(check(tools)[0].contracts.demo_items, 1)
  for (const patch of [
    { effects: ['write'] }, { handler: 'other' }, { name: 'system.get' },
    { output_schema: '../outside.json' }, { input_schema: { ...tools[0].input_schema, $ref: 'https://invalid.invalid' } },
    { description: 'x'.repeat(513) }, { scope: 'system.read' },
  ]) assert.throws(() => check([{ ...tools[0], ...patch }]))
  assert.throws(() => check([...tools, ...tools]))
  assert.throws(() => check(Array(33).fill(tools[0])))
  check(tools)
  writeFileSync(path.join(dir, 'ai/run.js'), 'unlisted')
  assert.throws(() => moduleAI(dir, manifest))
})

test('approved module files are staged and hashed', t => {
  for (const id of ['workflow-tickets-react', 'ff14-subvoyage-income']) {
    const dir = path.join('modules', id)
    const stage = sandbox(t)
    const manifest = JSON.parse(readFileSync(path.join(dir, 'manifest.json')))
    const skills = moduleAI(dir, manifest, stage)
    assert.equal(skills.length, id === 'workflow-tickets-react' ? 2 : 1)
    assert.deepEqual(moduleAI(stage, manifest), skills)
    assert.throws(() => moduleAI(dir, { ...manifest, ai: { ...manifest.ai, min_host_ai_api: 2 } }))
    assert.throws(() => moduleAI(dir, { ...manifest, ai: { ...manifest.ai, skills: ['../skills'] } }))
    if (process.platform !== 'win32') {
      symlinkSync(dir, path.join(stage, 'ai/alias'))
      assert.throws(() => moduleAI(stage, manifest))
    }
  }
})
