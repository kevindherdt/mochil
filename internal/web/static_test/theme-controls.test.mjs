import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

test('native select menus inherit explicit theme colors', async () => {
  const css = await readFile(new URL('../static/app.css', import.meta.url), 'utf8')
  assert.match(css, /select (?:option\s*,\s*select optgroup|optgroup\s*,\s*select option)\s*\{\s*background:\s*var\(--surface\);\s*color:\s*var\(--text\)/)
})

test('default web palette shares the softer Android Espresso and Oat surfaces', async () => {
  const css = await readFile(new URL('../static/theme-tokens.css', import.meta.url), 'utf8')
  assert.match(css, /data-palette="bobobooks".*data-theme="dark"/)
  assert.match(css, /--bg:\s*#211d1a/)
  assert.match(css, /--surface:\s*#2a2521/)
  assert.match(css, /data-palette="bobobooks".*data-theme="light"/)
  assert.match(css, /--bg:\s*#f1e8dc/)
  assert.match(css, /--surface:\s*#f8f0e6/)
  assert.match(css, /--accent:\s*#bd5232/)
})

const calmPalettes = ['dusk', 'twilight', 'tide', 'rosewood', 'ember']

function luminance(hex) {
  const [r, g, b] = [1, 3, 5].map(at => parseInt(hex.slice(at, at + 2), 16) / 255)
    .map(value => (value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
const contrast = (a, b) => {
  const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (high + 0.05) / (low + 0.05)
}
function hue(hex) {
  const [r, g, b] = [1, 3, 5].map(at => parseInt(hex.slice(at, at + 2), 16) / 255)
  const max = Math.max(r, g, b), min = Math.min(r, g, b)
  if (max === min) return null
  const d = max - min
  const value = max === r ? ((g - b) / d) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4
  return (value * 60 + 360) % 360
}

test('calm palettes are registered, readable in both brightnesses, and never green', async () => {
  const css = await readFile(new URL('../static/theme-tokens.css', import.meta.url), 'utf8')
  const controller = await readFile(new URL('../static/theme-controller.js', import.meta.url), 'utf8')
  const settings = await readFile(new URL('../static/theme-settings-template.js', import.meta.url), 'utf8')
  for (const palette of calmPalettes) {
    assert.match(controller, new RegExp(`"${palette}"`), `${palette} must be an accepted palette`)
    assert.match(settings, new RegExp(`value="${palette}"`), `${palette} must be offered in Appearance`)
    for (const mode of ['dark', 'light']) {
      const block = css.match(new RegExp(`data-palette="${palette}"\\]\\[data-theme="${mode}"\\]\\s*\\{([^}]*)\\}`))?.[1]
      assert.ok(block, `${palette} ${mode} is missing`)
      const token = name => block.match(new RegExp(`--${name}:\\s*(#[0-9a-fA-F]{6})`))?.[1]
      const [bg, surface, text, muted, accent, ink] = ['bg', 'surface', 'text', 'muted', 'accent', 'accent-ink'].map(token)
      for (const [label, value] of Object.entries({ bg, surface, text, muted, accent, ink })) assert.ok(value, `${palette} ${mode} lacks ${label}`)
      assert.ok(contrast(text, bg) >= 7, `${palette} ${mode} text contrast`)
      assert.ok(contrast(muted, bg) >= 4.5 && contrast(muted, surface) >= 4.5, `${palette} ${mode} secondary text contrast`)
      assert.ok(contrast(accent, bg) >= 4.5, `${palette} ${mode} accent contrast`)
      assert.ok(contrast(ink, accent) >= 4.5, `${palette} ${mode} text on accent contrast`)
      assert.ok(luminance(bg) > 0.015 && luminance(bg) < 0.9, `${palette} ${mode} must not be pure black or white`)
      for (const color of [bg, surface, accent]) {
        const angle = hue(color)
        assert.ok(angle === null || angle < 70 || angle > 170, `${palette} ${mode} uses a green (${color})`)
      }
    }
  }
})

test('every palette the app offers is defined in the shared token file, so pages that load only it (the editor, import) match', async () => {
  const css = await readFile(new URL('../static/theme-tokens.css', import.meta.url), 'utf8')
  const controller = await readFile(new URL('../static/theme-controller.js', import.meta.url), 'utf8')
  const offered = [...controller.match(/const palettes = new Set\(\[([^\]]*)\]/)[1].matchAll(/"([a-z]+)"/g)].map(match => match[1])
  assert.ok(offered.length >= 9)
  for (const palette of offered) {
    for (const mode of ['dark', 'light']) {
      assert.match(css, new RegExp(`data-palette="${palette}"\\]\\[data-theme="${mode}"\\]\\s*\\{[^}]*--bg:`), `${palette} ${mode} is not in theme-tokens.css`)
    }
  }
})
