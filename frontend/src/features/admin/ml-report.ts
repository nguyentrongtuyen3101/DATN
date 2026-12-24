import type { TFunction } from 'i18next'

import type { MLStatus, MLWarning } from './types'

type DynamicT = (key: string, options?: Record<string, unknown>) => string

const REPORT_RUNS = 10
const RATIO_PARAMS = new Set(['dirAcc', 'coverage', 'share', 'min', 'max', 'target'])

/**
 * Báo cáo dạng chữ của tab Mô hình AI (đủ 3 loại tài sản) để copy gửi đi thay cho ảnh chụp màn hình.
 * Số giữ nguyên dạng gốc (thời điểm ISO, tỉ lệ 0-1 kèm %) + mã cảnh báo, để người / công cụ đọc lại không mơ hồ.
 */
export function buildMLReport(status: MLStatus, t: TFunction, locale: string): string {
  const tr = t as unknown as DynamicT
  const pct = (v: number | null | undefined) =>
    v == null ? '—' : `${(v * 100).toFixed(1)}% (${v.toFixed(4)})`
  const num = (v: number | null | undefined, digits = 4) => (v == null ? '—' : v.toFixed(digits))
  const local = (iso: string | null | undefined) =>
    iso
      ? `${new Intl.DateTimeFormat(locale, {
          dateStyle: 'short',
          timeStyle: 'short',
          timeZone: 'Asia/Ho_Chi_Minh',
        }).format(new Date(iso))} (${iso})`
      : '—'
  const warningText = (w: MLWarning) => {
    const params: Record<string, string> = { lastAt: '—' }
    for (const [k, v] of Object.entries(w.params)) {
      if (RATIO_PARAMS.has(k) && typeof v === 'number') params[k] = `${(v * 100).toFixed(1)}%`
      else if (k === 'skill' && typeof v === 'number') params[k] = v.toFixed(4)
      else if (k === 'days' && typeof v === 'number') params[k] = v.toFixed(1)
      else params[k] = String(v)
    }
    return tr(`admin.ml.warning.${w.code}`, { ...params, defaultValue: w.code })
  }

  const lines: string[] = [
    `# OrcaVision - ${t('admin.tabs.ml')} - ${local(new Date().toISOString())}`,
  ]
  if (status.serviceError)
    lines.push(`!! ${t('admin.ml.serviceDown', { error: status.serviceError })}`)

  for (const a of status.assets) {
    const m = a.model
    lines.push(
      '',
      `## ${a.asset.toUpperCase()} - ${t(`admin.ml.health.${a.health}`)} [${a.health}]`,
    )
    if (m) {
      const days = (Date.parse(m.dataTo) - Date.parse(m.dataFrom)) / 86_400_000
      lines.push(
        `model: ${m.modelName} | trained: ${local(m.trainedAt)} | horizon: ${m.horizon} x ${m.timeframe}`,
        `data: ${m.rows} rows, ${m.symbols} symbols, ${m.dataFrom} -> ${m.dataTo} (` +
          (m.dataDays > 0 ? `${m.dataDays} days with data in ` : '') +
          `${days.toFixed(1)} days span)`,
        `metrics: dir_acc ${pct(m.dirAcc)} | dir_baseline ${pct(m.dirBaseline)} | skill ${num(m.skill)} | coverage80 ${pct(m.coverage)} | ` +
          `interval_width ${num(m.intervalWidth)} | corr ${num(m.corr, 3)} | test_samples ${m.testSamples}`,
      )
      if (m.folds.length) {
        lines.push(
          'folds: ' +
            m.folds
              .map(
                (f) =>
                  `#${f.fold} dir ${pct(f.dirAcc)} base ${pct(f.dirBaseline)} skill ${num(f.skill)} cov ${pct(f.coverage)} n ${f.samples}`,
              )
              .join(' | '),
        )
      }
      lines.push(
        'top features: ' +
          m.topFeatures.map((f) => `${f.name} ${(f.importance * 100).toFixed(1)}%`).join(', '),
      )
    } else {
      lines.push(`model: ${t('admin.ml.noModel')}`)
    }
    lines.push(
      `predictions: ${a.activity.lastHour} in last hour | last ${local(a.activity.lastPredictionAt)}`,
    )

    lines.push(`warnings (${a.warnings.length}):`)
    if (a.warnings.length === 0) lines.push(`  - ${t('admin.ml.noWarnings')}`)
    for (const w of a.warnings) lines.push(`  - [${w.level}] ${w.code}: ${warningText(w)}`)

    lines.push(`runs (${Math.min(a.runs.length, REPORT_RUNS)}/${a.runs.length}):`)
    if (a.runs.length === 0) lines.push(`  - ${t('admin.ml.runsEmpty')}`)
    for (const r of a.runs.slice(0, REPORT_RUNS)) {
      lines.push(
        `  - ${local(r.finishedAt)} ${r.status} | dir ${pct(r.dirAcc)} | skill ${num(r.skill)} | ` +
          `cov ${pct(r.coverage)} | rows ${r.rows ?? '—'}${r.message ? ` | ${r.message}` : ''}`,
      )
    }
  }
  return lines.join('\n')
}

/** Copy chữ vào clipboard; trình duyệt chặn Clipboard API (trang không an toàn...) thì dùng cách cũ. */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const area = document.createElement('textarea')
    area.value = text
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    const ok = document.execCommand('copy')
    area.remove()
    return ok
  }
}
