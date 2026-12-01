---
goal: Multi-router Telegram control using a Serverless bot and Mini App
version: 1.0
date_created: 2026-12-01
last_updated: 2026-12-01
owner: xkeen-control
status: 'Planned'
tags: [architecture, telegram, native, monitoring]
---

# Introduction

![Status: Planned](https://img.shields.io/badge/status-Planned-blue)

One private operator bot lists paired routers. In chat, inline buttons open a router, show VPN and pool state, refresh a snapshot, or open the Mini App. The Mini App shows live observations, comparison progress, and a review screen for the proposed pool. [Interactive prototype](evidence/telegram-mini-app.html).

On source `5520d9db`, the existing receiver uses `getUpdates` on one router. Its command vocabulary includes status, native actions and subscription refresh. The panel already owns bounded router-path measurements and recommendation Apply. [#134](https://github.com/popiposter/xkeen-control/issues/134#issuecomment-6012423089) proved the basic private status round trip on the development branch tracked by [PR #137](https://github.com/popiposter/xkeen-control/pull/137). Serverless and fleet support are planned in [#255](https://github.com/popiposter/xkeen-control/issues/255).

## 1. Requirements & Constraints

- **REQ-001** — Deploy an independent operator bot to Telegram Serverless. It owns private-chat callback updates, the Mini App build, operator authorization and sanitized snapshots. Each router has its own outbound Bot API worker with a separate agent bot. Direct private bot-to-bot messages carry the typed protocol. Pair by immutable numeric Telegram identities plus a locally assigned opaque router ID. Use the bot username only as the provider's send address, and validate it against the pinned ID during provisioning.
- **REQ-002** — Distinguish Telegram connectivity, Xray process state, active-pool Observatory evidence and independently observed client VPN reachability. Represent unobserved metrics explicitly. Show last seen and sample age, current pool, number of freshly healthy members, and native selection when observed. A missing heartbeat marks transport stale or offline and preserves the timestamp of the last known state. A running process or one successful Observatory probe cannot establish client reachability. MVP reports client reachability as unchecked unless a qualified independent observation exists.
- **REQ-003** — On the selected router, run the existing bounded speed measurement on explicit request. Show candidate coverage, progress, sample timestamp, available RTT/download/upload metrics, and measured recommendation. Label a recommendation as selected from the measured candidates. Preserve missing data as unavailable. Distinguish current, proposed and verified applied pools.
- **REQ-004** — Add a second explicit, time-limited Apply tied to the exact router, operator and measured generation. Show member changes before confirmation. Use `nativequality.Service.Stage` and the existing native config job, pending guards, quota, inspection fence and terminal verification. Recheck manual override and refuse remote Apply when active. Report refused, accepted, verified applied, failed, and inspection required separately.
- **REQ-005** — Expose subscription refresh as its own capability via the existing queue and readback. Consider restart/start/stop only after the router has an independently qualified management transport while Xray and the pool are unavailable. Keep updates and prompts in the private panel.
- **SEC-001** — Authorize the numeric operator on every update and Mini App endpoint. Require private chat for callbacks. Read Mini App identity from platform-verified `ctx.initData`, bind confirms to their origin surface and invalidate them on revocation. Select an opaque server-side callback handle within the Bot API's byte limit. Reject forwarded, edited, anonymous, group, unknown-peer, mismatched-router, malformed, expired or reused inputs.
- **SEC-002** — Ship closed DTOs with router ID, locally configured alias, closed state codes, safe generated node labels, timestamps, bounded counts and bounded numeric metrics. Raw names from subscriptions may contain endpoints. Generate public node aliases from a local mapping. Keep the bot tokens, panel credentials, topology, config, raw probe errors and console data out of payloads and logs. The panel listener remains exact private management only.
- **SEC-003** — Match each response to a pending operation, immutable peer, router and request ID. Use independent periodic snapshot and request-response message types. A worker only answers an admitted typed request. A cloud handler never answers a response with a new request. Deduplicate actions before dispatch with bounded durable receipts. An unknown outcome is resolved through status/readback. Revocation cancels outstanding confirmations and fences subsequent dispatch.
- **CON-001** — Start in opt-in read-only mode. The agent's permitted capability set is local. A bot account is a Telegram trust boundary, so transport metadata proves the pinned peer under Bot API trust and does not provide end-to-end cryptographic identity outside Telegram. Compromise or revocation of the operator bot must be containable at each router.
- **CON-002** — Reuse the Go quality, operation and transport primitives. Use the router's existing resource policy and scheduler. Keep native XKeen and the existing operator bot independent of this integration. Preserve native selection and the one router-owned operation lease.

## 2. Implementation Steps

### Implementation Phase 1

- **GOAL-001** — Qualify the provider and build a read-only vertical slice.

| Task | Description | Completed | Date |
| --- | --- | --- | --- |
| TASK-001 | In a separate test project, deploy a synthetic `tgcloud/handlers/message.js` and `endpoints/getRouter.js`. Verify two-way private messages with a disposable long-poll bot, numeric sender and chat metadata, server-verified Mini App identity from the menu, replay delivery, Bot API rate handling and the existing bot's continued long polling. Record only safe outcomes in #255. | | |
| TASK-002 | After TASK-001 passes, add `internal/notifications/fleet.go` with strict `DecodeFleetMessage` and `FleetSnapshot` DTOs. Wire opt-in agents from `cmd/xkeen-control/main.go` to cached safe observations from the existing runtime and native-quality services, using separate token storage and fixed Bot API transport. For the pilot, cap the registry at eight routers, snapshots at 3 KiB encoded, members at the deployed pool limit, and heartbeat publication at one per router per 60 seconds. Mark a sample stale after 120 seconds and an agent offline after 180 seconds without delivery. Jitter publications across paired agents and back off on 429. | | |
| TASK-003 | After TASK-002 defines the wire contract, add `telegram/tgcloud/schema.js`, `handlers/message.js`, `handlers/callback_query.js`, `endpoints/listRouters.js`, and `endpoints/getRouter.js`. Keep only one latest snapshot per router, separate sender time and receipt time, and reject out-of-order snapshots. Push concrete degradation and recovery changes only, with bounded rate and coalescing. Connect chat buttons and `telegram/mini-app/` to those reads. Open the Mini App via the private menu. Gate unsupported client SDKs back to chat. | | |
| TASK-004 | After TASK-003, run the two-device read-only live acceptance in #255. Confirm switch between ARM64 and MIPS, stale data and transport loss, degraded pool while Telegram is reachable, no cross-device routing, and known freshness in chat/Mini App. Where transport shares the measured data path, report loss of both observations as transport offline. | | |

### Implementation Phase 2

- **GOAL-002** — Start bounded comparisons and apply an explicitly selected recommendation.

| Task | Description | Completed | Date |
| --- | --- | --- | --- |
| TASK-005 | After TASK-004, add `startQuality` and `getQuality` on the cloud and corresponding typed action/read operations in `fleet.go`. Use `nativequality.Service.Start` for measure-only admission. Use router-sourced generation and progress. Observe terminal state independently of the original request. A repeated action ID returns the existing receipt or inspection state. | | |
| TASK-006 | After TASK-005, integrate preview/confirm Apply. Use a one-use 120-second confirmation stored server-side with operator ID, router ID, operation, recommendation generation and an opaque recommendation reference. On the router, map it back to the exact current recommendation digest and check quota/lease/pending config/manual override/inspection state. Factor the existing Stage and native Apply lifecycle out of `internal/httpapi/native_quality.go` only as needed for both entry points. Bind job readback to the submitted operation, verify effective routing and Observatory documents and live Xray state, and surface ambiguous outcomes without replay. | | |
| TASK-007 | After TASK-006, add independently gated subscription refresh via the existing refresher. Qualify changes on ARM64/MIPS under #255's bounded test authorization. Verify rollback by disabling the local fleet worker, revoking the pairing in Serverless and disabling the separate test webhook/App when applicable. | | |

## 3. Alternatives

- **ALT-001** — A public relay can reach an outbound router connector but adds hosted infrastructure. Reassess a relay on an existing private management host if the Telegram-native pilot fails.
- **ALT-002** — Serverless outbound HTTP can call reachable APIs. The panel addresses are private and may overlap across sites, so direct public access is outside the management contract. Serverless Mini App endpoints are inbound calls from an authorized Mini App, so they cannot serve as router push endpoints.
- **ALT-003** — Moving the current bot's token to Serverless would put its updates on the platform webhook. The Bot API makes that delivery mode exclusive with `getUpdates`. Use a separate bot during the pilot and a separate agent token per router.

## 4. Dependencies

- **DEP-001** — Telegram early access for a disposable Serverless project and private bot-to-bot mode enabled on both test peers. Use BotFather and the official CLI with its local protected credentials. Gate production changes on an actual private test round trip, including real launch data from the Mini App.
- **DEP-002** — Existing transport/route behavior and the unresolved source status of PR #137. Check Telegram access on each router individually. Native-only management actions require tested independent access before acceptance.
- **DEP-003** — Native-quality and resource behavior of the deployed generation. [#138](https://github.com/popiposter/xkeen-control/issues/138) detailed measurements are optional follow-up. Use existing metrics when unavailable.

## 5. Files

- **FILE-001** — This plan and [local interactive prototype](evidence/telegram-mini-app.html) describe the first operator surface.
- **FILE-002** — `telegram/tgcloud.jsonc`, `telegram/tgcloud/`, and `telegram/mini-app/` hold the future separate Serverless package. Ignore `.tgcloud/credentials` and local fixture configuration containing secrets. Keep Node tooling off the router.
- **FILE-003** — `internal/notifications/`, `internal/nativequality/`, `internal/httpapi/native_quality.go`, and `cmd/xkeen-control/main.go` contain the current reuse points and future Go integration.
- **FILE-004** — [Telegram control](../docs/TELEGRAM-CONTROL.md) remains the authority for the shipped bot. Update it as each capability ships.

## 6. Testing

- **TEST-001** — Exercise authorized/denied users, invalid Mini App context, callback replay/wrong operator, malformed and stale peer messages, foreign and swapped router identity, unrelated response, dropped/duplicate delivery and independent two-router snapshots. Verify that delayed telemetry cannot revive an offline router with expired data.
- **TEST-002** — Exercise local permission revocation/restart, fixed transport, Xray/pool-vs-Telegram liveness, busy and quota responses, failed probe cleanup, stale result, override, double Apply and partial save/restart. Verify UI changes only after typed receipt/readback.
- **TEST-003** — Run focused synthetic checks, exact clean-HEAD local FULL under [development](../docs/DEVELOPMENT.md), and independent review. Track actual Telegram/ARM64/MIPS and signed release/installation evidence independently in #255. Put no production payloads or credentials into public fixtures.

## 7. Risks & Assumptions

- **RISK-001** — Serverless V8 and Telegram delivery policy are external platform dependencies. Keep a versioned protocol and fail closed on unknown versions. Provider admission, actual private delivery and client compatibility must be established before product rollout.
- **RISK-002** — The existing Telegram route can share the active pool. A failed pool can take down the control channel at the same time. Show last-known data and use independent management for recovery.
- **RISK-003** — Even short reviews can contend with WAN traffic or limited hardware. Show the router's limits, preserve resource and cadence admission, and retain visible busy and unavailable outcomes.
- **ASSUMPTION-001** — One operator and two initial routers. Fine-grained team access and bulk mutations are outside the first implementation.

## 8. Related Specifications / Further Reading

- [#255 Telegram fleet control](https://github.com/popiposter/xkeen-control/issues/255)
- [Telegram Serverless](https://core.telegram.org/bots/serverless)
- [Telegram Mini Apps](https://core.telegram.org/bots/webapps)
- [Bot-to-bot communication](https://core.telegram.org/bots/features#bot-to-bot-communication)
- [Bot API update delivery](https://core.telegram.org/bots/api#getting-updates)
- [Control plane](../docs/CONTROL-PLANE.md)
- [Node lifecycle](../docs/NODE-LIFECYCLE.md)
- [Router resources](../docs/ROUTER-RESOURCES.md)
- [Security](../SECURITY.md)
