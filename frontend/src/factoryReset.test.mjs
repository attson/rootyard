import assert from 'node:assert/strict'
import test from 'node:test'
import { clearRootyardLocalStorage, performFactoryReset, ROOTYARD_LOCAL_STORAGE_KEYS } from './factoryReset.js'

test('factory reset removes only the exact Rootyard browser keys', () => {
  const values = new Map([...ROOTYARD_LOCAL_STORAGE_KEYS.map((key) => [key, 'owned']), ['other.application', 'keep'], ['rootyard.future', 'keep']])
  const removed = []
  clearRootyardLocalStorage({ removeItem(key) { removed.push(key); values.delete(key) } })
  assert.deepEqual(removed, ROOTYARD_LOCAL_STORAGE_KEYS)
  assert.deepEqual([...values], [['other.application', 'keep'], ['rootyard.future', 'keep']])
})

test('factory reset clears browser data only after backend success and then quits', async () => {
	const events = []
	await performFactoryReset(async () => events.push('backend'), { removeItem(key) { events.push(`remove:${key}`) } }, () => events.push('quit'))
	assert.equal(events[0], 'backend')
	assert.equal(events.at(-1), 'quit')
	const failed = []
	await assert.rejects(() => performFactoryReset(async () => { failed.push('backend'); throw new Error('failed') }, { removeItem() { failed.push('remove') } }, () => failed.push('quit')))
	assert.deepEqual(failed, ['backend'])
})
