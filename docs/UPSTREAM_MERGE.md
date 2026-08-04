# VibeLearning Upstream Merge Guide

This guide keeps the VibeLearning fork reviewable when integrating a later
official New API release or container-image source revision. It intentionally
contains no production credentials, host inventory, database locations, or
customer data.

## Branch Roles

- `origin` tracks the official `QuantumNous/new-api` repository.
- `fork` tracks the historical VibeLearning source fork.
- `github` tracks the VibeLearning mirror used for maintained source history.
- `vibelearning-rc10` is the current production-compatible baseline.
- Feature and integration work should use a short-lived branch with a
  `codex/` or team-approved prefix.

Do not commit generated binaries, image archives, database files, runtime logs,
`.env` files, test credentials, or customer media. Build output belongs in the
release system, not in Git.

## Customization Map

| Area | Primary paths | Contract to preserve |
| --- | --- | --- |
| Provider task channels | `constant/channel.go`, `common/api_type.go`, `common/endpoint_type.go`, `relay/relay_adaptor.go`, `relay/channel/task/` | Channel IDs remain unique; public task IDs hide provider IDs; provider billing and direct media URLs are redacted. |
| Async task lifecycle | `relay/relay_task.go`, `service/task_polling.go` | Any documented HTTP 2xx submit may create a task; accepted tasks are polled rather than resubmitted; terminal failure follows normal refund behavior. |
| Grok self-managed pool | `relay/channel/task/xai/`, `docs/openapi/grok-xai-video.md` | Public `/v1/videos` remains stable while the adaptor normalizes the current provider create, status, duration, image, and resolution fields. |
| Tiered video billing | `setting/billing_setting/tiered_billing.go`, `web/default/src/features/pricing/` | Validate request tiers before charging; apply the group multiplier exactly once; backend and frontend show the same final price. |
| Replay-safe retries | `common/body_storage.go`, `relay/channel/api_request.go`, `model/ability.go`, `model/channel_cache.go`, `service/channel_select.go`, `service/http_client.go` | Every retry receives a fresh body; previously attempted channels are excluded; the original provider error is preserved when no alternate exists. |
| Claude passthrough overrides | `relay/claude_handler.go`, `relay/common/` | Channel overrides and deletions apply without losing unknown passthrough fields. |
| User quota refresh | `web/default/src/features/auth/`, `web/default/src/features/wallet/`, `web/default/src/routes/_authenticated/` | The authenticated user and wallet views converge on the current server quota without requiring a new login. |

## Recommended Integration Procedure

Use a merge-based integration branch for official updates. It retains the
relationship between official commits and fork-specific commits and makes
future comparisons easier than repeatedly rebasing the production branch.

```bash
git fetch origin --tags
git switch vibelearning-rc10
git switch -c codex/upstream-<release>
git merge --no-ff <official-tag-or-origin-branch>
```

Resolve conflicts by behavior, not by choosing an entire side. In particular,
compare the official channel registry, task interfaces, retry implementation,
and pricing response schema before restoring fork-specific code. Keep provider
adaptors isolated under `relay/channel/task/<provider>` whenever possible.

After verification, merge the integration branch into the maintained
VibeLearning branch with a merge commit. Record the official tag or commit and
the resulting fork commit in the release notes. Build deployable images from
that immutable commit and label the image with its Git SHA.

## Conflict Hot Spots

Review these paths even when Git reports no textual conflict:

1. `constant/channel.go` and channel type maps: official releases may allocate
   IDs that collide with custom providers.
2. `relay/relay_adaptor.go` and `controller/model.go`: task adaptor registration
   and model discovery must move together.
3. `service/task_polling.go`: upstream status handling must retain local-task
   exclusions and provider-response redaction.
4. `setting/billing_setting/tiered_billing.go` and frontend pricing helpers:
   server billing and displayed prices must use the same tier semantics.
5. `service/http_client.go`, `common/body_storage.go`, and channel selection:
   upstream transport changes must retain replay-safe bodies and used-channel
   exclusion.
6. `docs/openapi/relay.json`: generated or hand-edited schema updates must keep
   the public task contract aligned with implementation.

## Verification Gate

Run formatting and whitespace checks first:

```bash
gofmt -w <changed-go-files>
git diff --check
```

Run focused tests for the customized contracts:

```bash
go test ./common ./model ./relay ./relay/channel \
  ./relay/channel/task/seedance ./relay/channel/task/wxart \
  ./relay/channel/task/xai ./service ./setting/billing_setting
go build ./...
```

For default-web changes:

```bash
cd web/default
pnpm typecheck
pnpm build
```

Before production cutover, use an isolated candidate process or container and
exercise only bounded, administrator-owned smoke tests. Validate channel
selection, one successful task lifecycle, billing/refund behavior, and stored
response redaction. Do not use customer tokens and do not run uncontrolled paid
load tests.

## Rollback And Traceability

- Keep the previous known-good image digest and Git SHA available until the new
  version passes production smoke checks.
- Prefer reverting the integration merge or an individual functional commit to
  editing production source in place.
- Apply emergency fixes on a dedicated branch, add a regression test, then
  merge the fix back into the maintained source branch before rebuilding.
- A release is not reproducible unless its source commit, build inputs, and
  validation result are recorded together.
