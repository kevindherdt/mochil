import {renderMarkdown} from './markdown-renderer.js?v=1'
import {createVaultAssetResolver} from './vault-assets.js?v=1'
import {splitVaultFrontmatter} from './vault-frontmatter.js?v=1'

const escapeHTML = value => String(value).replace(/[&<>"']/g, character => ({
  '&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;',
})[character])

function imageHTML(image, alt, width = 0) {
  return `<img class="vault-embed-image" src="${escapeHTML(image.url)}" alt="${escapeHTML(alt)}" loading="lazy" decoding="async"${width > 0 ? ` width="${Math.min(width, 4096)}"` : ''}>`
}

/** Preserve code examples; interpret wiki references only in normal inline text. */
export function createVaultMarkdownRenderer(entries, libraryId) {
  const resolve = createVaultAssetResolver(entries, libraryId)
  return (value, pagePath, {writable = false} = {}) => {
    const {properties, body} = splitVaultFrontmatter(value)
    const metadata = properties?.trim()
      ? `<details class="vault-properties"><summary>Properties</summary><pre><code>${escapeHTML(properties)}</code></pre></details>` : ''
    return metadata + renderMarkdown(body, {
    tables: true,
    renderTask(text, offset, renderInline) {
      const task = /^\[([ xX])\]\s+(.*)$/.exec(text)
      if (!task) return null
      const marker = String(value ?? '').length - body.length + offset + 1
      return `<li class="vault-task"><label><input type="checkbox" data-vault-task="${marker}"${task[1] !== ' ' ? ' checked' : ''}${writable ? '' : ' disabled'}><span>${renderInline(task[2])}</span></label></li>`
    },
    renderLink(destination, label) {
      let target
      try { target = decodeURIComponent(destination) } catch { return null }
      if (!target || target.startsWith('/') || /^[a-z][a-z0-9+.-]*:/i.test(target) || /[\\\u0000-\u001f\u007f]/.test(target)) return null
      const path = target.split('#')[0]
      if (path && !/\.(md|markdown)$/i.test(path)) return null
      return `<a href="#vault:${encodeURIComponent(target)}">${label}</a>`
    },
    renderImage(target, alt) {
      // Markdown destinations are URL-encoded; wiki embed paths are literal.
      let decoded
      try { decoded = decodeURIComponent(target) } catch { return null }
      const image = resolve(pagePath, decoded)
      return image ? imageHTML(image, alt) : null
    },
    renderText(text) {
    const token = /(!?)\[\[([^\]|\n]+)(?:\|([^\]\n]+))?\]\]/g
    let result = '', offset = 0
    for (const match of text.matchAll(token)) {
      result += escapeHTML(text.slice(offset, match.index))
      const target = match[2].trim(), label = (match[3] || target).trim()
      const image = match[1] ? resolve(pagePath, target) : null
      if (image) {
        const width = /^\d{1,4}$/.test(match[3] || '') ? Number(match[3]) : 0
        const alt = width ? image.entry.title || target : label
        result += imageHTML(image, alt, width)
      } else {
        result += `<a href="#vault:${encodeURIComponent(target)}">${escapeHTML((match[1] ? 'Attachment: ' : '') + label)}</a>`
      }
      offset = match.index + match[0].length
    }
    return result + escapeHTML(text.slice(offset))
  }})
  }
}
