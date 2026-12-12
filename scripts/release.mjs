// OneDB 发版脚本：改版本号、按提交生成 CHANGELOG 段、提交并打 tag。
//
//   node scripts/release.mjs patch            # 仅同步版本号
//   node scripts/release.mjs minor --tag      # 改版本 + 写 CHANGELOG + commit + tag
//   node scripts/release.mjs 1.0.0 --tag --push
import { execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync, existsSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const configPath = resolve(root, 'mygo.config.ts')
const pkgPath = resolve(root, 'package.json')
const changelogPath = resolve(root, 'CHANGELOG.md')

const args = process.argv.slice(2)
const flags = new Set(args.filter((a) => a.startsWith('--')))
const target = args.find((a) => !a.startsWith('--'))

function fail(message) {
  console.error(`✖ ${message}`)
  process.exit(1)
}

function run(command, commandArgs = [], options = {}) {
  return execFileSync(command, commandArgs, { cwd: root, encoding: 'utf8', ...options })
}

function git(commandArgs) {
  return run('git', commandArgs)
}

function bumpVersion(current, target) {
  const match = /^(\d+)\.(\d+)\.(\d+)$/.exec(current)
  if (!match) fail(`无法解析当前版本号：${current}`)
  const [major, minor, patch] = match.slice(1).map(Number)

  if (target === 'major') return `${major + 1}.0.0`
  if (target === 'minor') return `${major}.${minor + 1}.0`
  if (target === 'patch') return `${major}.${minor}.${patch + 1}`
  if (/^\d+\.\d+\.\d+$/.test(target ?? '')) return target
  fail('用法：node scripts/release.mjs <major|minor|patch|x.y.z> [--tag] [--push]')
}

if (!target) fail('缺少版本参数：major | minor | patch | x.y.z')

if (flags.has('--tag')) {
  const status = git(['status', '--porcelain']).trim()
  if (status) fail('工作区有未提交改动，请先提交后再发版')
}

const config = readFileSync(configPath, 'utf8')
const versionMatch = /version:\s*'([^']+)'/.exec(config)
if (!versionMatch) fail('mygo.config.ts 中找不到 version 字段')

const current = versionMatch[1]
const next = bumpVersion(current, target)
const pkg = JSON.parse(readFileSync(pkgPath, 'utf8'))

writeFileSync(configPath, config.replace(/(version:\s*')[^']+(')/, `$1${next}$2`), 'utf8')
pkg.version = next
writeFileSync(pkgPath, `${JSON.stringify(pkg, null, 2)}\n`, 'utf8')
console.log(`✔ 版本号 ${current} → ${next}`)

if (!flags.has('--tag')) {
  console.log('（未指定 --tag，仅同步版本号）')
  process.exit(0)
}

// ---- 生成更新说明 ----
let range = 'HEAD'
try {
  const lastTag = git(['describe', '--tags', '--abbrev=0']).trim()
  if (lastTag) range = `${lastTag}..HEAD`
} catch {
  // 仓库还没有任何 tag
}

const subjects = git(['log', '--no-merges', '--pretty=format:%s', range])
  .split('\n')
  .map((line) => line.trim())
  .filter(Boolean)

const groups = { feat: [], fix: [], perf: [], refactor: [], docs: [], other: [] }
for (const subject of subjects) {
  const match = /^(\w+)(\(.+?\))?!?:\s*(.+)$/.exec(subject)
  if (!match) {
    groups.other.push(subject)
    continue
  }
  const [, type, , text] = match
  const bucket = groups[type] ? type : 'other'
  groups[bucket].push(text)
}

const sections = [
  ['feat', '新功能'],
  ['fix', '修复'],
  ['perf', '性能'],
  ['refactor', '重构'],
  ['docs', '文档'],
  ['other', '其他']
].filter(([key]) => groups[key].length > 0)

if (sections.length === 0) fail(`自 ${range} 以来没有可写入更新说明的提交`)

const notes = sections
  .map(([key, title]) => `- **${title}**\n${groups[key].map((item) => `  - ${item}`).join('\n')}`)
  .join('\n')

const changelog = existsSync(changelogPath) ? readFileSync(changelogPath, 'utf8') : '# 更新日志\n'
const lines = changelog.split('\n')

// 一级标题之前的内容作为文件头
const headerLines = []
let cursor = 0
while (cursor < lines.length && !lines[cursor].startsWith('## ')) {
  headerLines.push(lines[cursor])
  cursor++
}

// 按二级标题切分已有段落，便于覆盖同名版本段
const sectionsOf = []
let currentSection = null
for (; cursor < lines.length; cursor++) {
  const line = lines[cursor]
  if (line.startsWith('## ')) {
    if (currentSection) sectionsOf.push(currentSection)
    currentSection = [line]
  } else if (currentSection) {
    currentSection.push(line)
  }
}
if (currentSection) sectionsOf.push(currentSection)

const versionHeading = new RegExp(`^## (\\[)?${next.replace(/\./g, '\\.')}(\\])?(\\s|$)`)
const keptSections = sectionsOf
  .map((section) => section.join('\n').trim())
  .filter((section) => !versionHeading.test(section))

const nextChangelog = [headerLines.join('\n').trim(), `## ${next}\n\n${notes}`, ...keptSections]
  .filter(Boolean)
  .join('\n\n')
writeFileSync(changelogPath, `${nextChangelog.trimEnd()}\n`, 'utf8')
console.log(`✔ 已写入 CHANGELOG.md 的 ## ${next} 段`)

git(['add', 'mygo.config.ts', 'package.json', 'CHANGELOG.md'])
git(['commit', '-m', `chore: release ${next}`])
git(['tag', '-a', `v${next}`, '-m', `v${next}`])
console.log(`✔ 已提交并打标签 v${next}`)

if (flags.has('--push')) {
  const branch = git(['rev-parse', '--abbrev-ref', 'HEAD']).trim()
  git(['push', 'origin', branch])
  git(['push', 'origin', `v${next}`])
  console.log(`✔ 已推送 ${branch} 与 v${next}`)
} else {
  console.log('（未指定 --push，改动仅保留在本地）')
}