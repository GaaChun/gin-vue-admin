import './date-shortcuts.css'

// Use Shanghai's calendar day independently of the browser timezone.
export function shortcutRange(preset) {
  const parts = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date())
  const part = (name) => Number(parts.find((item) => item.type === name).value)
  const year = part('year'); const month = part('month') - 1; const day = part('day')
  let start = new Date(Date.UTC(year, month, day))
  let end = new Date(start)
  if (preset === 'yesterday') { start.setUTCDate(day - 1); end = new Date(start) }
  if (preset === 'thisYear' || preset === 'lastYear') {
    const target = year - (preset === 'lastYear' ? 1 : 0)
    start = new Date(Date.UTC(target, 0, 1)); end = new Date(Date.UTC(target, 11, 31))
  }
  if (preset === 'thisWeek' || preset === 'lastWeek') {
    const monday = day - (start.getUTCDay() + 6) % 7 - (preset === 'lastWeek' ? 7 : 0)
    start = new Date(Date.UTC(year, month, monday)); end = new Date(Date.UTC(year, month, monday + 6))
  }
  if (['thisMonth', 'lastMonth', 'previousMonth'].includes(preset)) {
    const target = month - (preset === 'lastMonth' ? 1 : preset === 'previousMonth' ? 2 : 0)
    start = new Date(Date.UTC(year, target, 1)); end = new Date(Date.UTC(year, target + 1, 0))
  }
  return [start, end].map((date) => new Date(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate()))
}

export const dateShortcuts = [
  ['今天', 'today'], ['昨天', 'yesterday'], ['今年', 'thisYear'], ['去年', 'lastYear'],
  ['上周', 'lastWeek'], ['本周', 'thisWeek'], ['本月', 'thisMonth'], ['上月', 'lastMonth'], ['前月', 'previousMonth']
].map(([text, preset]) => ({ text, value: () => shortcutRange(preset) }))

export function previousAndCurrentMonth() {
  const now = new Date()
  return [new Date(now.getFullYear(), now.getMonth() - 1, 1), new Date(now.getFullYear(), now.getMonth(), 1)]
}
