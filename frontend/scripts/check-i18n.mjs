// Kiểm tra các file dịch đủ khoá như bản gốc tiếng Việt và dùng cùng biến {{...}}.
// Chạy: npm run i18n:check
import { readFileSync, readdirSync } from 'node:fs'

const LOCALES_DIR = new URL('../src/locales/', import.meta.url)
const SOURCE = 'vi'

const load = (lng) => JSON.parse(readFileSync(new URL(`${lng}/translation.json`, LOCALES_DIR), 'utf8'))

function flatten(obj, prefix = '') {
  return Object.entries(obj).flatMap(([key, value]) =>
    typeof value === 'object' && value !== null
      ? flatten(value, `${prefix}${key}.`)
      : [[`${prefix}${key}`, String(value)]],
  )
}

const variables = (text) => [...text.matchAll(/{{\s*(\w+)\s*}}/g)].map((m) => m[1]).sort().join(',')

const source = new Map(flatten(load(SOURCE)))
let problems = 0

for (const lng of readdirSync(LOCALES_DIR).filter((d) => d !== SOURCE)) {
  const target = new Map(flatten(load(lng)))
  for (const [key, text] of source) {
    if (!target.has(key)) {
      console.error(`[${lng}] thiếu khoá: ${key}`)
      problems++
    } else if (!target.get(key).trim()) {
      console.error(`[${lng}] khoá rỗng: ${key}`)
      problems++
    } else if (variables(target.get(key)) !== variables(text)) {
      console.error(`[${lng}] biến khác bản gốc ở ${key}: "${target.get(key)}"`)
      problems++
    }
  }
  for (const key of target.keys()) {
    if (!source.has(key)) {
      console.error(`[${lng}] khoá thừa (không có trong ${SOURCE}): ${key}`)
      problems++
    }
  }
}

if (problems > 0) {
  console.error(`\n${problems} lỗi trong file dịch`)
  process.exit(1)
}
console.log(`File dịch hợp lệ: ${source.size} khoá`)
