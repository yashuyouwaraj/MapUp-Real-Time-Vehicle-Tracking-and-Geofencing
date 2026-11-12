import L from 'leaflet'

const vehicleColors = [
  '#00695c',
  '#1565c0',
  '#8e24aa',
  '#c2410c',
  '#00796b',
  '#3949ab',
  '#6d4c41',
  '#ad1457',
  '#558b2f',
  '#0277bd',
  '#5e35b1',
  '#bf360c',
]

export function vehicleColorForID(id: string) {
  let hash = 2166136261
  for (let index = 0; index < id.length; index += 1) {
    hash = Math.imul(hash ^ id.charCodeAt(index), 16777619)
  }
  return vehicleColors[(hash >>> 0) % vehicleColors.length]
}

export function vehicleStatusClass(status: string) {
  const normalized = status.trim().toLowerCase()
  if (normalized === 'active') return 'active'
  if (normalized === 'inactive') return 'inactive'
  return 'unknown'
}

export function createVehicleShortIDs(ids: readonly string[]) {
  const uniqueIDs = [...new Set(ids)]
  const labels = new Map<string, string>()
  for (const id of uniqueIDs) {
    let length = Math.min(4, id.length)
    while (
      length < id.length &&
      uniqueIDs.some((other) => other !== id && other.slice(-length) === id.slice(-length))
    ) {
      length += 1
    }
    labels.set(id, id.slice(-length))
  }
  return labels
}

export function createVehicleMarkerIcon({
  color,
  label,
  selected,
  status,
  showLabel,
}: {
  color: string
  label: string
  selected: boolean
  status: string
  showLabel: boolean
}) {
  const classes = [
    'vehicle-marker',
    `status-${vehicleStatusClass(status)}`,
    selected ? 'selected' : '',
    showLabel ? 'show-label' : '',
  ].filter(Boolean).join(' ')
  const html = `<span class="vehicle-marker-content" aria-hidden="true" style="--vehicle-color:${color}"><span class="vehicle-marker-symbol"><svg viewBox="0 0 24 24" focusable="false"><path d="M3 6h12v11H3zM15 10h4l3 3v4h-7zM7 17.5a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3Zm11 0a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3Z"/></svg><span class="vehicle-marker-status"></span></span>${showLabel ? `<span class="vehicle-marker-label">${escapeHTML(label)}</span>` : ''}</span>`
  return L.divIcon({
    className: classes,
    html,
    iconSize: showLabel ? [120, 32] : [32, 32],
    iconAnchor: [16, 16],
  })
}

export function createVehicleClusterIcon(count: number) {
  const cached = vehicleClusterIcons.get(count)
  if (cached) return cached
  const icon = L.divIcon({
    className: 'vehicle-cluster-marker',
    html: `<span class="vehicle-cluster-count">${count}</span>`,
    iconSize: [38, 38],
    iconAnchor: [19, 19],
  })
  vehicleClusterIcons.set(count, icon)
  return icon
}

export function clusterProjectedItems<T extends { point: { x: number; y: number } }>(
  items: readonly T[],
  radius: number,
): T[][] {
  if (radius <= 0) return items.map((item) => [item])

  const parents = items.map((_, index) => index)
  const findRoot = (index: number): number => {
    let root = index
    while (parents[root] !== root) root = parents[root]
    while (parents[index] !== index) {
      const parent = parents[index]
      parents[index] = root
      index = parent
    }
    return root
  }
  const join = (first: number, second: number) => {
    const firstRoot = findRoot(first)
    const secondRoot = findRoot(second)
    if (firstRoot !== secondRoot) parents[secondRoot] = firstRoot
  }
  const cells = new Map<string, number[]>()
  const radiusSquared = radius * radius

  for (let index = 0; index < items.length; index += 1) {
    const item = items[index]
    if (!item) continue
    const cellX = Math.floor(item.point.x / radius)
    const cellY = Math.floor(item.point.y / radius)
    for (let offsetX = -1; offsetX <= 1; offsetX += 1) {
      for (let offsetY = -1; offsetY <= 1; offsetY += 1) {
        const nearby = cells.get(`${cellX + offsetX},${cellY + offsetY}`) ?? []
        for (const candidateIndex of nearby) {
          const candidate = items[candidateIndex]
          if (!candidate) continue
          const dx = item.point.x - candidate.point.x
          const dy = item.point.y - candidate.point.y
          if (dx * dx + dy * dy <= radiusSquared) join(index, candidateIndex)
        }
      }
    }
    const key = `${cellX},${cellY}`
    const cell = cells.get(key) ?? []
    cell.push(index)
    cells.set(key, cell)
  }

  const groups = new Map<number, T[]>()
  for (let index = 0; index < items.length; index += 1) {
    const item = items[index]
    if (!item) continue
    const root = findRoot(index)
    const group = groups.get(root) ?? []
    group.push(item)
    groups.set(root, group)
  }
  return [...groups.values()]
}

function escapeHTML(value: string) {
  return value.replace(/[&<>"']/g, (character) => {
    const escaped: Record<string, string> = {
      '&': '&amp;',
      '<': '&lt;',
      '>': '&gt;',
      '"': '&quot;',
      "'": '&#39;',
    }
    return escaped[character] ?? character
  })
}

const vehicleClusterIcons = new Map<number, L.DivIcon>()
