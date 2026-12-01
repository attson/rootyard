import test from 'node:test'
import assert from 'node:assert/strict'
import * as browser from './skillFileBrowser.js'
import { skillFileTree, visibleSkillFiles, isBinarySkillPath, isBinarySkillContent } from './skillFileBrowser.js'

test('skill inventory becomes a deterministic nested tree with SKILL.md first', () => {
  const tree = skillFileTree(['z.txt', 'refs/deep/b.md', 'refs/a.md', 'SKILL.md', 'assets/icon.png', 'refs/a.md'])
  assert.deepEqual(tree.map((node) => node.path), ['SKILL.md', 'assets', 'refs', 'z.txt'])
  assert.deepEqual(visibleSkillFiles(tree, new Set()).map((node) => [node.path, node.depth]), [
    ['SKILL.md', 0], ['assets', 0], ['refs', 0], ['z.txt', 0],
  ])
  assert.deepEqual(visibleSkillFiles(tree, new Set(['refs', 'refs/deep'])).map((node) => node.path), [
    'SKILL.md', 'assets', 'refs', 'refs/deep', 'refs/deep/b.md', 'refs/a.md', 'z.txt',
  ])
  assert.deepEqual(skillFileTree([]), [])
})

test('media and binary files skip text reads while scripts, SVG and extensionless text remain readable', () => {
  for (const path of ['image.PNG', 'voice.mp3', 'movie.mp4', 'doc.pdf', 'data.sqlite', 'archive.zip', 'font.woff2']) assert.equal(isBinarySkillPath(path), true, path)
  for (const path of ['SKILL.md', 'scripts/run.sh', 'LICENSE', 'assets/icon.svg', 'config.json']) assert.equal(isBinarySkillPath(path), false, path)
  assert.equal(isBinarySkillContent('hello\nworld\t文本'), false)
  assert.equal(isBinarySkillContent(''), false)
  assert.equal(isBinarySkillContent('hello\u0000binary'), true)
  assert.equal(isBinarySkillContent('\u0001\u0002'), true)
  assert.equal(isBinarySkillContent('\ufffd\ufffd'), true)
})

test('Markdown preview renders formatting, hides frontmatter and prevents executable HTML and remote images', () => {
  const rendered = browser.renderSkillMarkdown('---\nname: test\n---\n# Title\n**bold**\n<script>alert(1)</script>\n[x](javascript:alert(1))\n![remote](https://example.com/a.png)')
  assert.match(rendered, /<h1>Title<\/h1>/)
  assert.match(rendered, /<strong>bold<\/strong>/)
  assert.doesNotMatch(rendered, /name: test|<script>|<img|href="javascript:/)
  assert.match(rendered, /&lt;script&gt;/)
})

test('Markdown relative links resolve only to files in the same Skill inventory', () => {
  const files = ['SKILL.md', 'references/read me.md', 'scripts/run.sh']
  assert.equal(browser.skillMarkdownLink('SKILL.md', 'references/read%20me.md#example', files), 'references/read me.md')
  assert.equal(browser.skillMarkdownLink('references/read me.md', '../scripts/run.sh', files), 'scripts/run.sh')
  for (const href of ['../../outside', '../other/SKILL.md', '/SKILL.md', 'https://example.com', 'javascript:alert(1)', 'missing.md']) {
    assert.equal(browser.skillMarkdownLink('SKILL.md', href, files), '', href)
  }
})
