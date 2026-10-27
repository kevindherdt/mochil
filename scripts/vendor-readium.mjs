// Bundles the Readium ts-toolkit navigator (BSD-3-Clause) into one ES module
// that the optional Readium reader imports. Run after changing the pinned
// @readium versions in package.json; the output is committed.
import { build } from 'esbuild'
import { cp, mkdir, writeFile } from 'node:fs/promises'

const out = 'internal/web/static/vendor/readium'
await mkdir(out, { recursive: true })
await build({
  stdin: {
    contents: `
      export { EpubNavigator } from '@readium/navigator'
      export { Manifest, Publication, HttpFetcher, Link, Locator } from '@readium/shared'
    `,
    resolveDir: process.cwd(),
  },
  bundle: true, format: 'esm', target: 'es2022', minify: true, legalComments: 'none',
  outfile: `${out}/readium.js`,
  loader: { '.css': 'text' },
})
await cp('node_modules/@readium/navigator/LICENSE', `${out}/LICENSE`)
await writeFile(`${out}/VERSION`, 'navigator 2.14.0, shared 2.8.0\n')
