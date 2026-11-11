// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { apiBaseURL, websocketURL } from './client'

describe('API URL configuration', () => {
  it('uses the relative REST proxy and root WebSocket route by default', () => {
    expect(apiBaseURL).toBe('/api')
    expect(websocketURL()).toBe('ws://localhost:3000/ws/alerts')
  })
})
