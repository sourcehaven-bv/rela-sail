// Write the licences of the npm packages bundled in the web client to
// dist/THIRD_PARTY_NOTICES.txt. Run by `npm run build`, in the web directory.
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const list = execFileSync('npm', ['ls', '--omit=dev', '--all', '--parseable'],
  { encoding: 'utf8', shell: process.platform === 'win32' })
const out = []
for (const dir of [...new Set(list.trim().split(/\r?\n/).slice(1))].sort()) {
  if (!existsSync(dir)) continue // optional package for another platform
  const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  const files = readdirSync(dir).filter((f) => /^(licen[sc]e|copying|notice)/i.test(f))
  const text = files.map((f) => readFileSync(join(dir, f), 'utf8').trim()).join('\n\n')
  if (!text && !pkg.license) throw new Error(`${pkg.name}: no licence found`)
  out.push(`=== ${pkg.name} ${pkg.version} (${pkg.license ?? 'see text'})\n\n${text}\n`)
}
if (!out.length) throw new Error('no packages found')
writeFileSync('dist/THIRD_PARTY_NOTICES.txt', out.join('\n'))
