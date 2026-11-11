import type { Violation } from '../types/api'

export function violationTrend(violations: Pick<Violation, 'timestamp'>[]) {
  const countsByDay = new Map<string, number>()
  for (const { timestamp } of violations) {
    const date = new Date(timestamp)
    if (!Number.isFinite(date.getTime())) continue

    const day = [
      date.getFullYear(),
      String(date.getMonth() + 1).padStart(2, '0'),
      String(date.getDate()).padStart(2, '0'),
    ].join('-')
    countsByDay.set(day, (countsByDay.get(day) ?? 0) + 1)
  }

  const days = Array.from(countsByDay, ([day, count]) => ({ date: day, count }))
    .sort((left, right) => left.date.localeCompare(right.date))
    .slice(-10)
  const spansYears = days.length > 1 && days[0].date.slice(0, 4) !== days[days.length - 1].date.slice(0, 4)

  return days.map(({ date, count }) => {
    const [year, month, day] = date.split('-').map(Number)
    const label = new Date(year, month - 1, day).toLocaleDateString(
      undefined,
      spansYears ? { month: 'short', day: 'numeric', year: '2-digit' } : { month: 'short', day: 'numeric' },
    )
    return { day: label, count }
  })
}
