import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, realpathSync,  readFileSync, readdirSync, symlinkSync, writeFileSync } from 'node:fs'
import path from 'node:path'

// Build a disposable, untrusted module outside the catalog and the active runtime.
const id = 'ai-example'
const target = (process.platform === 'win32' ? 'windows' : process.platform) + '/' + (process.arch === 'x64' ? 'amd64' : process.arch)
if (!['windows/amd64','linux/amd64','linux/arm64'].includes(target)) throw new Error('Unsupported target')
mkdirSync('tmp', {recursive:true})
const root = mkdtempSync(path.resolve('tmp/ai-example-'))
const dir = path.join(root, id)
const vars = { MODULE_ID:id, MODULE_VERSION:'0.1.0', MODULE_NAME:'AI 契约示例', MODULE_DESCRIPTION:'隔离测试', MODULE_PERMISSION_PREFIX:'ai.example' }
function render(file) {
  return readFileSync('templates/module/'+file, 'utf8').replace(/\{\{([A-Z_]+)\}\}/g, (_,key)=>vars[key])
}
function copy(source, dest) {
  mkdirSync(dest,{recursive:true})
  for (const entry of readdirSync('templates/module/'+source,{withFileTypes:true})) {
    if (entry.name==='node_modules' || entry.name==='dist') continue
    const file = source+'/'+entry.name
    const out = path.join(dest, entry.name)
    if(entry.isDirectory()) copy(file,out)
    else if(entry.isFile()) writeFileSync(out,render(file))
  }
}
copy('frontend',dir+'/frontend')
copy('assets',dir+'/assets')
copy('ai-example/ai',dir+'/ai')
copy('ai-example/backend-go',dir+'/backend-go')
const deps = 'modules/receipt-printer/frontend/node_modules'
for(const name of ['.bin',...Object.keys({...JSON.parse(render('frontend/package.json')).dependencies,...JSON.parse(render('frontend/package.json')).devDependencies})]){
  const link=dir+'/frontend/node_modules/'+name
  mkdirSync(path.dirname(link),{recursive:true})
  symlinkSync(realpathSync(deps+'/'+name),link,'junction')
}
writeFileSync(dir+'/backend-go/go.mod','module toolnest.local/ai-example\n\ngo 1.27.4\n\nrequire github.com/wangwei0518/toolnest-module/sdk/ai v0.0.0\n\nreplace github.com/wangwei0518/toolnest-module/sdk/ai => ../../../../sdk/ai\n')
const manifest = {...JSON.parse(render('manifest.json')), ...JSON.parse(render('ai-example/manifest.fragment.json'))}
manifest.runtime={kind:'native',transport:'http',startup:'lazy',http_shutdown:true,executables:{[target]:'backend/bin/ai-example-'+target.replace('/','-')+(process.platform==='win32'?'.exe':'')}}
writeFileSync(dir+'/manifest.json', JSON.stringify(manifest,null,2))
execFileSync('go',['test','./...'],{cwd:dir+'/backend-go',stdio:'inherit'})
execFileSync(process.execPath,['scripts/package-module.mjs','--id',id,'--module-dir',path.relative('modules',dir),'--no-version-bump','--target',target],{stdio:'inherit'})
console.log(root)
