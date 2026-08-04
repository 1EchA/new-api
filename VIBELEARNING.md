# VibeLearning New API Fork

This repository is a VibeLearning-maintained fork of
[`QuantumNous/new-api`](https://github.com/QuantumNous/new-api).

Current branch:

- Repository: `1EchA/new-api`
- Branch: `vibelearning-rc10`
- Base lineage: upstream New API rc10-era code
- Purpose: preserve and review the production customizations used by the
  VibeLearning API gateway

This document describes the fork scope only. It intentionally does not include
production secrets, host addresses, database credentials, API keys, private
tokens, or customer data.

For the repeatable official-update procedure, conflict hot spots, and release
checks, see [Upstream Merge Guide](./docs/UPSTREAM_MERGE.md).

## What This Fork Adds

### VibeLearning Console And Wallet

- Adds VibeLearning-specific wallet and top-up UI adjustments.
- Extends invitation and affiliate reward presentation.
- Adds transfer-related UI and API support used by the current operations flow.
- Keeps the customized console behavior separate from the upstream default
  expectations where possible.

### Check-In / VIP Benefit Support

- Extends check-in related settings and controller behavior.
- Adds configurable check-in behavior for customer benefit workflows.
- Adds corresponding system settings UI entry points.

### Dynamic Billing Expression Support

- Extends pricing logic for tiered and expression-based billing.
- Adds frontend pricing breakdown display for dynamic pricing.
- Preserves token category handling used by VibeLearning model pricing.
- Includes tests around expression pricing behavior.

### Image And Async Task Relay

- Adds image proxy and image task controllers.
- Adds image delivery service and cleanup logic.
- Adds async task relay support for image/video-style providers.
- Adds OpenAPI docs for supported provider task formats.

### Provider And Channel Compatibility

- Adds VibeLearning channel/API type compatibility for selected providers.
- Adds xAI/Grok task adaptor support for video/image style task flows.
- Adds Omni task adaptor support.
- Adds Codex relay compatibility fixes used by the production gateway.
- Adds request validation and HTTP service handling needed by these adapters.
- Adds dedicated Seedance and per-request video task adaptors with provider
  identifier and media URL redaction.
- Normalizes the current self-managed Grok video pool contract while preserving
  the public New API task interface.

### Relay Reliability And Compatibility

- Makes outbound request bodies independently replayable for transport and
  channel retries.
- Excludes channels already attempted by the same request and preserves the
  original upstream error when no alternate channel remains.
- Applies channel parameter overrides to Claude passthrough requests without
  discarding unknown request fields.

### Frontend Pricing And Channel UI

- Updates both classic and default web frontends for VibeLearning pricing data.
- Adds provider/channel type labels used by the custom channel setup.
- Adds dynamic price display components and helpers.
- Keeps the authenticated user quota synchronized so wallet totals do not
  remain stale after server-side changes.

## Important Operational Notes

- Do not store production credentials in this repository.
- Do not commit `.env`, database dumps, private keys, user exports, or logs that
  contain tokens.
- Treat this fork as application source only. Runtime topology, live compose
  files, and migration runbooks belong in the separate operations repository.
- This branch is not a clean upstream branch. Always compare against upstream
  before rebasing or upgrading New API.
- When changing billing, check-in, transfer, or provider adaptor code, run the
  related Go tests before deployment.

## Suggested Review Areas Before Deployment

- Billing expression evaluation and quota deduction.
- Stream and task relay behavior for long-running image/video requests.
- Channel routing and retry behavior.
- Console wallet, invitation, and transfer flows.
- Compatibility with the current production database schema.

## Useful Local Checks

```bash
go test ./relay/helper ./setting/billing_setting ./relay/channel/task/xai ./controller
```

Frontend checks depend on the selected UI package:

```bash
cd web/default
pnpm install
pnpm lint
pnpm build
```

Run only the checks relevant to the files changed in a given patch.
