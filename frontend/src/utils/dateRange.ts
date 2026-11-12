export function utcDateBoundary(value: string, boundary: 'start' | 'end'): string | undefined {
  if (!value) return undefined
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return undefined
  return boundary === 'start'
    ? `${value}T00:00:00Z`
    : `${value}T23:59:59.999999Z`
}
