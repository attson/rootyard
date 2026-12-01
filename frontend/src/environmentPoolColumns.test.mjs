import assert from 'node:assert/strict'
import test from 'node:test'
import * as environmentUi from './projectEnvironmentUi.js'

function memoryStorage(initial = {}) {
  const values = new Map(Object.entries(initial))
  return {
    getItem(key) { return values.has(key) ? values.get(key) : null },
    setItem(key, value) { values.set(key, String(value)) },
    value(key) { return values.get(key) },
  }
}

test('pool column widths normalize malformed preferences to stable defaults', () => {
  assert.equal(typeof environmentUi.normalizePoolColumnWidths, 'function')
  assert.deepEqual(environmentUi.normalizePoolColumnWidths(null), {
    configuration: 180,
    value: 360,
    presets: 205,
    directories: 255,
  })
  assert.deepEqual(environmentUi.normalizePoolColumnWidths({
    configuration: -1,
    value: 400,
    presets: 200,
    directories: 400,
  }), {
    configuration: 180,
    value: 360,
    presets: 205,
    directories: 255,
  })
})

test('pool column resize transfers width only between adjacent columns and clamps minimums', () => {
  assert.equal(typeof environmentUi.resizePoolColumns, 'function')
  const initial = { configuration: 180, value: 360, presets: 205, directories: 255 }
  assert.deepEqual(environmentUi.resizePoolColumns(initial, 0, 80, 1000), {
    configuration: 260,
    value: 280,
    presets: 205,
    directories: 255,
  })
  assert.deepEqual(environmentUi.resizePoolColumns(initial, 0, -500, 1000), {
    configuration: 100,
    value: 440,
    presets: 205,
    directories: 255,
  })
})

test('pool column preferences round-trip and tolerate unavailable storage', () => {
  assert.equal(typeof environmentUi.readPoolColumnWidths, 'function')
  assert.equal(typeof environmentUi.writePoolColumnWidths, 'function')
  const storage = memoryStorage()
  const widths = { configuration: 220, value: 320, presets: 180, directories: 280 }
  assert.deepEqual(environmentUi.writePoolColumnWidths(storage, widths), widths)
  assert.deepEqual(environmentUi.readPoolColumnWidths(storage), widths)
  assert.doesNotThrow(() => environmentUi.writePoolColumnWidths({ setItem() { throw new Error('blocked') } }, widths))
  assert.deepEqual(environmentUi.readPoolColumnWidths({ getItem() { throw new Error('blocked') } }), {
    configuration: 180,
    value: 360,
    presets: 205,
    directories: 255,
  })
})

test('pool column storage resolution tolerates a throwing browser storage getter', () => {
  assert.equal(typeof environmentUi.resolveBrowserStorage, 'function')
  const browser = {}
  Object.defineProperty(browser, 'localStorage', {
    get() { throw new Error('opaque origin') },
  })
  assert.equal(environmentUi.resolveBrowserStorage(browser), null)
})
