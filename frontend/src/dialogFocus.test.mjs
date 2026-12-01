import test from 'node:test'
import assert from 'node:assert/strict'
import { activateDialogFocus } from './dialogFocus.js'

// Break: keyboard traversal leaves a modal or closing does not return focus to
// the activating control. The fake models DOM focus, not component internals.
test('modal focus cycles visible controls, closes on Escape, and restores the trigger', () => {
 const doc = { activeElement: null }
 const make = () => ({ isConnected: true, disabled: false, getClientRects: () => [1], focus() { doc.activeElement = this } })
 const trigger = make(), first = make(), last = make()
 const handlers = new Map()
 const element = { ...make(), ownerDocument: doc, querySelectorAll: () => [first,last], contains: (e) => e === first || e === last || e === element, addEventListener: (type, fn) => handlers.set(type,fn), removeEventListener: (type) => handlers.delete(type) }
 trigger.focus(); let closes = 0
 const release = activateDialogFocus(element, () => closes++)
 assert.equal(doc.activeElement, first)
 const key = (key, shiftKey = false) => { let prevented=false; handlers.get('keydown')({key,shiftKey,preventDefault(){prevented=true},stopPropagation(){}}); return prevented }
 last.focus(); assert.equal(key('Tab'),true); assert.equal(doc.activeElement,first)
 first.focus(); assert.equal(key('Tab',true),true); assert.equal(doc.activeElement,last)
 key('Escape'); assert.equal(closes,1)
 release(); assert.equal(doc.activeElement,trigger); assert.equal(handlers.size,0)
})
