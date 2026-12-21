import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mkdtempSync, readFileSync, existsSync, rmSync, readdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { moduleArtwork } from '../scripts/artwork.mjs'

test('模板和正式模块的包内插画与目录预览一致', t => {
  const dest = mkdtempSync(join(tmpdir(),'tn-artwork-'))
  t.after(() => rmSync(dest,{ recursive:true,force:true }))
  for (const root of ['templates/module', ...readdirSync('modules').map(dir=>join('modules',dir))]) {
    if (!existsSync(join(root,'manifest.json'))) continue
    const manifest = JSON.parse(readFileSync(join(root,'manifest.json'),'utf8'))
    const preview = moduleArtwork(root,manifest,dest)
    if (!preview) continue
    for (const key of ['icon','illustration','illustration_dark']) {
      if (!preview[key]) continue
      const file = manifest.artwork[key]
      assert.deepEqual(readFileSync(join(dest,file)),readFileSync(join(root,file)))
      assert.deepEqual(Buffer.from(preview[key].split(',')[1],'base64'),readFileSync(join(root,file)))
    }
  }
})
test('兼容旧清单并拒绝越界、未知动画和缺失插画', () => {
  assert.equal(moduleArtwork('.',{}),undefined)
  for (const artwork of [{icon:'../icon.svg'},{icon:'assets/no-file.svg'},{motion:'other'},{}]) {
    assert.throws(()=>moduleArtwork('templates/module',{artwork}))
  }
})
