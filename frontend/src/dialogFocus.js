const focusable = 'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

export function activateDialogFocus(element, close) {
  const document = element?.ownerDocument
  if (!document || !element.querySelectorAll) return () => {}
  const previous = document.activeElement
  const controls = () => [...element.querySelectorAll(focusable)].filter((control) => !control.disabled && control.getClientRects().length)
  const focusFirst = () => (controls()[0] || element).focus()
  const onKeydown = (event) => {
    const nested = event.target?.closest?.('[role="dialog"]')
    if (nested && nested !== element) return
    if (event.key === 'Escape') {
      event.preventDefault(); event.stopPropagation(); close()
    } else if (event.key === 'Tab') {
      const items = controls(), current = document.activeElement
      if (!items.length || (event.shiftKey ? current === items[0] || current === element : current === items.at(-1)) || !element.contains(current)) {
        event.preventDefault()
        ;(event.shiftKey ? items.at(-1) || element : items[0] || element).focus()
      }
    }
  }
  const onFocus = (event) => { if (!element.contains(event.target)) focusFirst() }
  element.addEventListener('keydown', onKeydown)
  document.addEventListener?.('focusin', onFocus)
  focusFirst()
  return () => {
    element.removeEventListener('keydown', onKeydown)
    document.removeEventListener?.('focusin', onFocus)
    if (previous?.isConnected) previous.focus()
  }
}
