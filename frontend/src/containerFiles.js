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

// A validated navigation can seed the next root read without caching later refreshes.
export function createContainerTreeBridge(api, containerId) {
  let snapshot = null
  return {
    identity: `container:${containerId}`,
    browseOnly: true,
    createFile: path => api.CreateContainerFile(containerId, path),
    mkdir: path => api.MkdirContainer(containerId, path),
    rename: (from, to) => api.RenameContainerPath(containerId, from, to),
    remove: (path, recursive) => api.RemoveContainerPath(containerId, path, recursive),
    copyFrom: (sourceId, from, to) => {
      if (sourceId !== `container:${containerId}`) throw new Error('invalid_container_source')
      return api.CopyContainerPath(containerId, from, to)
    },
    moveFrom: (sourceId, from, to) => {
      if (sourceId !== `container:${containerId}`) throw new Error('invalid_container_source')
      return api.MoveContainerPath(containerId, from, to)
    },
    prime(path, entries) { snapshot = { path, entries } },
    async listDir(path) {
      let entries
      if (snapshot?.path === path) {
        entries = snapshot.entries
        snapshot = null
      } else {
        entries = await api.ListContainerFiles(containerId, path)
      }
      return (entries || []).map(entry => ({ ...entry, disabled: !!(entry.isSymlink || entry.isSpecial) }))
    },
  }
}

export function createContainerFileSearch(api, containerId, state) {
  let generation = 0
  let disposed = false
  function clear() {
    generation++
    Object.assign(state, { matches: [], error: '', truncated: false, loading: false })
  }
  return {
    clear,
    async load(root, query) {
      if (disposed) return
      const request = ++generation
      Object.assign(state, { loading: true, error: '', matches: [], truncated: false })
      try {
        const result = await api.SearchContainerFiles(containerId, root, query, 100)
        if (disposed || request !== generation) return
        Object.assign(state, { matches: (result.matches || []).map(entry => ({ ...entry, disabled: !!(entry.isSymlink || entry.isSpecial) })), truncated: !!result.truncated })
      } catch (error) {
        if (!disposed && request === generation) state.error = nativeFileError(error) || 'file_operation_failed'
      } finally {
        if (!disposed && request === generation) state.loading = false
      }
    },
    dispose() { disposed = true; generation++ },
  }
}
