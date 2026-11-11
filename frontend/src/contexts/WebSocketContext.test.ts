import { describe, expect, it } from 'vitest'
import { reconnectDelay } from './WebSocketContext'

describe('reconnectDelay', () => {
  it('uses exponential delays capped at thirty seconds', () => {
    expect(reconnectDelay(0)).toBe(1000)
    expect(reconnectDelay(1)).toBe(2000)
    expect(reconnectDelay(4)).toBe(16000)
    expect(reconnectDelay(5)).toBe(30000)
    expect(reconnectDelay(10)).toBe(30000)
  })
})
