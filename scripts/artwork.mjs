import { lstatSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import path from 'node:path'

// Copy only declared assets. The directory preview comes from the same bytes.
export function moduleArtwork(root, manifest, staging) {
  const spec = manifest.artwork
  if (spec == null) return undefined
  const { motion = 'none', accent = 'iris' } = spec
  if (!['embedded', 'none', 'float', 'tilt', 'pop', 'pulse'].includes(motion) ||
      !['iris', 'violet', 'good', 'amber'].includes(accent)) throw Error('无效的 artwork.motion 或 accent')
  const result = { motion, accent }
  const files = new Map()
  for (const field of ['illustration', 'illustration_dark', 'icon']) {
    const file = spec[field]
    if (file === undefined) continue
    if (typeof file !== 'string' || !/^assets\/[\w-]+\.svg$/.test(file)) throw Error('无效的 artwork 文件路径')
    const source = path.join(root, file)
    const info = lstatSync(source)
    if (!lstatSync(path.dirname(source)).isDirectory() || !info.isFile() || info.size > 32768) throw Error('插画必须为不超过 32 KiB 的普通文件')
    const data = readFileSync(source)
    const svg = data.toString('utf8')
    if (!/^\s*<svg\b/i.test(svg) || !/<\/svg>\s*$/i.test(svg) ||
        /<\s*(?:script|foreignObject|image|use|a|iframe)\b|\s(?:on\w+|(?:xlink:)?href)\s*=|url\s*\(|@import|<!/i.test(svg)) throw Error('插画仅支持自包含 SVG')
    files.set(file, data)
    result[field] = 'data:image/svg+xml;base64,' + data.toString('base64')
  }
  if (!result.illustration && !result.icon) throw Error('artwork 缺少 illustration 或 icon')
  if (staging) {
    mkdirSync(path.join(staging, 'assets'), { recursive: true })
    for (const [file, data] of files) writeFileSync(path.join(staging, file), data)
  }
  return result
}
