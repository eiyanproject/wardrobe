# Wardrobe

Design, sizing, roadmap and build plan live in the vault, not here:
`Documents\AI Things\Homelab project\Wardrobe`.

- Go and Node run in Docker: `scripts/check.sh [go|web|e2e]`.
- To look for bugs: `GET /api/v1/debug/summary`, `/api/v1/debug/errors`, and
  `/api/v1/debug/errors/{request_id}`. They only read.
- Endpoints `/healthz`, `/readyz`, `/metrics`; metrics start with `wardrobe_`.
  Label with route templates, never ids. Logs are JSON lines on stdout; never
  log item names or notes.
- Limits are measured, not round numbers: photo 500 KB, thumbnail 40 KB, app
  128 MB of memory. Re-measure before raising one.
- No secret values in git; `deploy/.env.example` has the names.
