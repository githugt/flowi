// @vitest-environment happy-dom
import { flushSync } from 'svelte'
import { describe, expect, test } from 'vitest'
import { holdingReceived, keepResponse, missingResponse } from '$lib/app/received'
import { sameData } from '$lib/app/same'

interface View {
  node: string
  response: { code: number; bodyJson: { items: { id: string }[] } } | null
}

const view = (code: number, id: string): View => ({ node: 'r:1', response: { code, bodyJson: { items: [{ id }] } } })

describe('a response held in the app state', () => {
  test('is kept as the plain data that arrived', () => {
    // Before: every object in it was wrapped in a reactive proxy.
    // Arrange
    const arrived = view(200, 'a')
    const requests = $state<Record<string, View>>({})

    // Act
    requests['r:1'] = holdingReceived(arrived)

    // Assert
    expect(requests['r:1'].response).toBe(arrived.response)
    expect(requests['r:1'].response!.bodyJson.items[0]).toBe(arrived.response!.bodyJson.items[0])
  })

  test('still wakes what reads it when the next one replaces it', () => {
    // Arrange
    const requests = $state<Record<string, View>>({ 'r:1': holdingReceived(view(200, 'a')) })
    const seen: number[] = []
    const stop = $effect.root(() => {
      $effect(() => void seen.push(requests['r:1'].response!.code))
    })
    flushSync()

    // Act
    requests['r:1'] = holdingReceived(view(404, 'b'))
    flushSync()
    stop()

    // Assert
    expect(seen).toEqual([200, 404])
  })

  test('compares and copies as it did', () => {
    // Arrange
    const held = holdingReceived(view(200, 'a'))

    // Assert
    expect(sameData(held, view(200, 'a'))).toBe(true)
    expect(JSON.parse(JSON.stringify(held))).toEqual(view(200, 'a'))
  })

  test('leaves a view without a response alone', () => {
    expect(holdingReceived<View>({ node: 'r:1', response: null }).response).toBeNull()
  })
})

describe('an update that leaves out a response sent before', () => {
  // Before: every update carried the whole response, nine times in one send.
  const held = { response: { rev: 4 } }

  test('is given the one held', () => {
    const next = keepResponse<{ response?: { rev: number }; responseKept?: number }>({ responseKept: 4 }, held)

    expect(next.response).toBe(held.response)
    expect(missingResponse(next)).toBe(false)
  })

  test('has to be asked for when the window never got it', () => {
    const next = keepResponse<{ response?: { rev: number }; responseKept?: number }>({ responseKept: 5 }, held)

    expect(next.response).toBe(held.response)
    expect(missingResponse(next)).toBe(true)
    expect(missingResponse(keepResponse<{ response?: { rev: number }; responseKept?: number }>({ responseKept: 5 }, undefined))).toBe(true)
  })

  test('is not confused with one that carries a response, or has none', () => {
    const carrying = keepResponse<{ response?: { rev: number } }>({ response: { rev: 6 } }, held)
    const none = keepResponse<{ response?: { rev: number } }>({}, held)

    expect(carrying.response?.rev).toBe(6)
    expect(none.response).toBeUndefined()
    expect([missingResponse(carrying), missingResponse(none), missingResponse(undefined)]).toEqual([false, false, false])
  })
})
