# Modifications to New API

This file documents commercial modifications made to New API
(base version: v1.0.0-rc.51).

## Commercial modifications in this repository

1. **Channel key vault (AES-256-GCM at rest)** (`common/key_vault.go`, `model/channel_key_crypto.go`, `model/channel_plugin_credential.go`, `model/main.go`)
   - Channel upstream API keys are encrypted at rest with AES-256-GCM when `CHANNEL_KEY_SECRET` (or fallback `CRYPTO_SECRET` / `SESSION_SECRET` of sufficient length) is set; ciphertexts carry the `enc:v1:` prefix with random nonces.
   - GORM hooks transparently encrypt on write and decrypt on read, preserving in-memory plaintext for callers; plaintext batch migration runs idempotently at startup.
   - Optimistic locking in `UpdateChannelLocked` compares decrypted snapshots when key encryption is enabled.

2. **Payment & redemption hardening** (`controller/topup.go`, `setting/operation_setting/payment_setting_old.go`, `scripts/commercial-init.py`, `scripts/export-redemptions.py`)
   - Epay async callbacks verify paid money against the local order amount (integer cents comparison) before crediting; mismatched, non-positive or unparsable amounts are rejected (`fail`), while already-succeeded orders remain idempotent.
   - Default custom payment method `custom1` placeholder removed from built-in `PayMethods`.
   - Added standard-library scripts `scripts/commercial-init.py` (idempotent commercial initialization, compliance confirmation, secure defaults such as `SelfUseModeEnabled=false` and `QuotaForNewUser=0`, optional Epay setup) and `scripts/export-redemptions.py` (CSV export with UTF-8 BOM).

3. **Brand customization, compliance footer & onboarding guide** (`common/constants.go`, `web/public/logo.svg`, `web/src/components/layout/components/footer.tsx`, `web/src/features/guide/**`, `web/src/hooks/use-top-nav-links.ts`, `web/src/routes/guide/index.tsx`, `web/src/routeTree.gen.ts`)
   - Default system name set to `cgcode API`, custom `logo.svg` added.
   - Footer preserves the exact upstream attribution sentence (`Frontend design and development by New API contributors.`), the upstream link `https://github.com/QuantumNous/new-api`, and additionally links the modified-version source code `https://github.com/chengpt2025-hub/cgcode-api` and License.
   - Added public `/guide` route and top navigation entry `接入教程` with step-by-step client setup (Cherry Studio, Chatbox, NextChat/LobeChat, Cline/Roo Code, Dify), copyable endpoints and SDK/cURL examples.

4. **Server deployment package, CI/CD & end-to-end smoke tests** (`Dockerfile`, `.dockerignore`, `deploy/server/*`, `.github/workflows/build.yml`, `scripts/e2e_smoke.py`)
   - Multi-stage Docker build and production Docker Compose stack (PostgreSQL 16, Redis 7, Caddy 2 automatic HTTPS reverse proxy, scheduled backups).
   - One-command install script `deploy/server/install.sh` generating random secrets, `backup.sh` with retention pruning, Caddyfile and environment template (`.env.example`, `.env` is git-ignored).
   - GitHub Actions workflow building and testing backend/frontend, running an end-to-end smoke test (`scripts/e2e_smoke.py`), publishing a Docker image to GHCR and building Linux / Windows release archives on tags.
   - End-to-end smoke script covering setup, compliance switch, channel creation, redemption generation and anti-replay, token creation and key retrieval, non-streaming and SSE streaming billing, and zero-quota 403 enforcement.

5. **Commercial documentation** (`README.md`, `docs/commercial/*`)
   - Rewritten README with commercial quick start, compliance notice and architecture overview.
   - Added deployment guide, Epay setup guide, pricing & margin guide and security guide under `docs/commercial/`.

Upstream legal files (`LICENSE`, `NOTICE`, `THIRD-PARTY-LICENSES.md`) and copyright notices remain intact. Frontend design and development by New API contributors.
