import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

test('activating a settings tab aligns it with the start of the scrollable navigation', async () => {
  const source = await readFile(new URL('../static/settings.js', import.meta.url), 'utf8');
  assert.match(source, /button\.scrollIntoView\(\{\s*block:\s*["']nearest["'],\s*inline:\s*["']start["']\s*\}\)/);
});
