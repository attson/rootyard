import MarkdownIt from 'markdown-it'

const markdown = new MarkdownIt({ html: false, linkify: true }).disable('image')

export function renderSkillMarkdown(content) {
  return markdown.render(content.replace(/^---\r?\n[\s\S]*?\r?\n---(?:\r?\n|$)/, ''))
}

export function skillMarkdownLink(currentPath, href, files) {
  if (!href || /^(?:[a-z][a-z\d+.-]*:|\/|\\)/i.test(href)) return ''
  let relative
  try { relative = decodeURIComponent(href.split(/[?#]/)[0]) } catch { return '' }
  if (!relative || relative.includes('\\')) return ''
  const parts = currentPath.split('/').slice(0, -1)
  for (const part of relative.split('/')) {
    if (part === '..') { if (!parts.length) return ''; parts.pop() }
    else if (part && part !== '.') parts.push(part)
  }
  const path = parts.join('/')
  return files.includes(path) ? path : ''
}

// Build only from the artifact's authoritative inventory; never discover paths in the UI.
export function skillFileTree(files = []) {
  const root = new Map()
  for (const path of files) {
    let siblings = root
    const parts = path.split('/')
    for (let index = 0; index < parts.length; index++) {
      const name = parts[index]
      if (!siblings.has(name)) siblings.set(name, {
        name, path: parts.slice(0, index + 1).join('/'),
        directory: index < parts.length - 1, children: new Map(),
      })
      siblings = siblings.get(name).children
    }
  }
  const sorted = (nodes) => [...nodes.values()].sort((a, b) => {
    if (a.path === 'SKILL.md') return -1
    if (b.path === 'SKILL.md') return 1
    return Number(b.directory) - Number(a.directory) || a.name.localeCompare(b.name)
  }).map((node) => ({ ...node, children: sorted(node.children) }))
  return sorted(root)
}

export function visibleSkillFiles(tree, expanded, depth = 0) {
  return tree.flatMap((node) => [
    { ...node, depth },
    ...(node.directory && expanded.has(node.path) ? visibleSkillFiles(node.children, expanded, depth + 1) : []),
  ])
}

const binaryExtensions = new Set(('png jpg jpeg gif webp avif bmp ico icns tiff tif heic psd ' +
  'mp3 mp4 wav ogg flac m4a aac opus webm mov avi mkv pdf zip gz bz2 xz tar 7z rar ' +
  'woff woff2 ttf otf eot exe dll so dylib wasm bin dat db sqlite sqlite3 pyc class jar ' +
  'doc docx xls xlsx ppt pptx').split(' '))

export function isBinarySkillPath(path) {
  return binaryExtensions.has(path.split('/').at(-1).split('.').at(-1).toLowerCase())
}

export function isBinarySkillContent(content) {
  // The existing string bridge cannot preserve non-UTF8 bytes. Do not display them as source.
  return /[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffd]/.test(content)
}
