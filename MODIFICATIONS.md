# Modifications to New API (AGPLv3 Section 7(c))

This repository contains modified versions of **New API**.

- Upstream project: https://github.com/QuantumNous/new-api
- Base version: v1.0.0-rc.51 (commit c9c6da2786b6a0912215127e78e28fbc6650c85f)
- License: AGPLv3 plus additional terms in NOTICE.
- Frontend design and development by New API contributors.

## Modifications in this commercial distribution

Modified source code repository (this version): https://github.com/chengpt2025-hub/cgcode-api

See docs/commercial/ and below for all commercial modifications in cgcode API:
- W1 Channel Key Vault: AES-256-GCM encryption at rest for channel API keys (`enc:v1:` prefix, key from CHANNEL_KEY_SECRET -> CRYPTO_SECRET -> SESSION_SECRET, automatic GORM hooks, plaintext migration, CAS update compatibility).
- W2 Payments & Redemption: hardened Epay notify amount/order checks, removed default `custom1` PayMethod, added `scripts/commercial-init.py` and `scripts/export-redemptions.py`, commercial topup tests.
- W3 Brand & Guide UI: SystemName `cgcode API`, footer with AGPLv3 attribution + upstream link + modified source link (`https://github.com/chengpt2025-hub/cgcode-api`), public `/guide` onboarding page and logo.svg.
- W4 Deployment & CI: `deploy/server/` Docker Compose (PostgreSQL 16 + Redis 7 + Caddy HTTPS + 14-day backups), `install.sh`, `backup.sh`, `scripts/e2e_smoke.py`, `.github/workflows/build.yml`, Dockerfile `/licenses/MODIFICATIONS.md` inclusion.
- W5 Documentation: README.md commercial rewrite and `docs/commercial/` guides.
