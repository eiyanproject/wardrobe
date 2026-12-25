# Wardrobe

A personal clothes catalogue that suggests what to wear for the time of day,
season, occasion and style. One Go binary with SQLite and photos in one folder.

```bash
scripts/check.sh                 # every check, in Docker
docker compose -f deploy/compose.yaml -f deploy/compose.dev.yaml up --build -d   # http://localhost:8080
```

Settings: copy [deploy/.env.example](deploy/.env.example) to `deploy/.env`, where Compose looks for it. There is no login: keep it on the LAN.

It runs in a small container on Proxmox: [how it is installed, updated and rolled back](https://github.com/eiyanproject/homelab/blob/main/docs/WARDROBE.md).
Every green push to `main` publishes both images to ghcr.io.
