export function containerParentPath(path) {
  const clean = path.replace(/\/+$/, '')
  return clean.slice(0, clean.lastIndexOf('/')) || '/'
}

export function nativeFileError(error) {
  return typeof error === 'string' ? error : error?.message || ''
}

export function createDirectoryNavigator(list, state) {
  let generation = 0
  let disposed = false
  return {
    async load(path) {
      if (disposed) return false
      const request = ++generation
      state.loading = true
      state.error = ''
      try {
        if (!path.startsWith('/') || path.includes('\0') || path.split('/').includes('..')) {
          throw new Error('invalid_container_path')
        }
        const clean = path.replace(/\/+/g, '/').replace(/\/$/, '') || '/'
        const entries = await list(clean)
        if (disposed || request !== generation) return false
        state.path = clean
        state.entries = entries || []
        return true
      } catch (error) {
        if (!disposed && request === generation) state.error = nativeFileError(error) || 'file_operation_failed'
        return false
      } finally {
        if (!disposed && request === generation) state.loading = false
      }
    },
    dispose() { disposed = true; generation++ },
  }
}

// The editor needs byte I/O and metadata only. Container actions never enter the project
// clipboard, local filesystem watchers, OS trash, or local project path APIs.
export function createContainerEditorBridge(api, containerId) {
  let pendingSnapshot = null
  return {
    async fileMeta(path) {
      const snapshot = await api.ReadContainerFile(containerId, path, 2 * 1024 * 1024)
      pendingSnapshot = { path, snapshot }
      return { ...snapshot, isDir: false }
    },
    async readBytes(path, maxBytes) {
      if (pendingSnapshot?.path === path) {
        const snapshot = pendingSnapshot.snapshot
        pendingSnapshot = null
        return snapshot
      }
      return api.ReadContainerFile(containerId, path, maxBytes)
    },
    async writeBytes(path, bytes, _modTime, _createIfMissing, expectedVersion) {
      const result = await api.WriteContainerFile(containerId, path, Array.from(bytes), expectedVersion)
      return { modTime: result.modTime, version: result.version }
    },
    onDirChanged() { return () => {} },
  }
}
