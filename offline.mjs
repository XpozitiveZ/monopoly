// Generate a versioned cache from this build only. Never cache HTTP API responses.
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { createHash } from 'node:crypto'

const files = readdirSync('dist', { recursive: true, withFileTypes: true })
  .filter(entry => entry.isFile())
  .map(entry => entry.parentPath.slice(4) + '/' + entry.name)
  .filter(path => path === '/index.html' || /^\/(assets|board)\//.test(path))
  .sort()
const hash = createHash('sha256')
for (const path of files) hash.update(path).update(readFileSync('dist' + path))
const version = hash.digest('hex').slice(0, 16)
writeFileSync('dist/sw.js', `
const name = 'monopoly-shell-${version}'
const files = ${JSON.stringify(files)}
self.addEventListener('install', event => {
  event.waitUntil(caches.open(name).then(cache => cache.addAll(files)))
})
self.addEventListener('activate', event => {
  event.waitUntil((async () => {
    for (const key of await caches.keys()) {
      if (key.startsWith('monopoly-shell-') && key !== name) await caches.delete(key)
    }
    await self.clients.claim()
  })())
})
self.addEventListener('fetch', event => {
  const req = event.request
  const url = new URL(req.url)
  if (req.method !== 'GET' || url.origin !== self.location.origin) return
  if (req.mode === 'navigate' && url.pathname.startsWith('/game/')) {
    event.respondWith(fetch(req).catch(() => caches.match('/index.html', { cacheName: name })))
  } else if (files.includes(url.pathname) && req.mode !== 'navigate') {
    event.respondWith(caches.match(url.pathname, { cacheName: name }).then(hit => hit || fetch(req)))
  }
})
`)
