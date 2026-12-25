// Stands in for the tagger: PUT / sets what it answers from now on,
// { status, delay, body, cutout }. Without cutout no background can be taken away.
import { createServer } from 'node:http'

const nothing = { status: 200, delay: 0, body: { types: [], pattern: { id: '', confidence: 0 } } }
let next = nothing
// 60x80, see-through but for a red block of 40x60 in the middle
const webp = Buffer.from('UklGRjIAAABXRUJQVlA4TCUAAAAvO8ATEA8wIAM8IPMf8FDUthHT3vFnvAjsX0T/JwD1Wmamfla5AA==', 'base64')

createServer(async (req, res) => {
  const parts = []
  for await (const p of req) parts.push(p)
  if (req.method === 'PUT') {
    next = { ...nothing, ...JSON.parse(Buffer.concat(parts).toString()) }
    res.end()
  } else if (req.url === '/healthz') res.end('{}')
  else if (req.url === '/cutout') {
    if (next.cutout) res.writeHead(200, { 'Content-Type': 'image/webp' }).end(webp)
    else res.writeHead(204).end()
  } else {
    const { status, delay, body } = next
    setTimeout(() => res.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify(body)), delay)
  }
}).listen(8098, '127.0.0.1')
