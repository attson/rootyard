export const ROOTYARD_LOCAL_STORAGE_KEYS = [
  'rootyard.theme',
  'rootyard.settings.language',
  'projectList.viewMode',
  'projectList.cardFields',
  'fileBrowser.prefs',
  'fileBrowser.lineNumbers',
  'fileBrowser.treeCollapsed',
  'environmentPool.columnWidths',
  'environments.repositoryView',
]

export function clearRootyardLocalStorage(storage = globalThis.localStorage) {
  for (const key of ROOTYARD_LOCAL_STORAGE_KEYS) storage.removeItem(key)
}

export async function performFactoryReset(reset, storage = globalThis.localStorage, quit = () => {}) {
	await reset()
	clearRootyardLocalStorage(storage)
	quit()
}
