// Stands in for the tagger: PUT / sets what it answers from now on,
// { status, delay, body }.
import { createServer } from 'node:http'

const nothing = { status: 200, delay: 0, body: { types: [], pattern: { id: '', confidence: 0 } } }
let next = nothing

createServer(async (req, res) => {
  const parts = []
  for await (const p of req) parts.push(p)
  if (req.method === 'PUT') {
    next = { ...nothing, ...JSON.parse(Buffer.concat(parts).toString()) }
    res.end()
  } else if (req.url === '/healthz') res.end('{}')
  else {
    const { status, delay, body } = next
    setTimeout(() => res.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify(body)), delay)
  }
}).listen(8098, '127.0.0.1')
