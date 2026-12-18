# Roadmap

This is the current sequencing/status authority. Issues contain detailed task contracts; historical milestone logs are [archived](archive/README.md).

## Current state (2026-12-18)

[Issue #280](https://github.com/popiposter/xkeen-control/issues/280) and
[PR #281](https://github.com/popiposter/xkeen-control/pull/281) added XKeen 2.2
authorization and policy checks for KeeneticOS 5.2 in source `efd6ab0`.
Independent review and local FULL passed on `61f38c0` with the same tree,
including 130 Chromium tests and ARM64 and MIPS builds. An isolated run of
the stock dispatcher used simulated firmware to verify initial authorization
and replacement of a rejected token. Signed stable [v0.4.38](RELEASES.md) includes
these changes. Publication and independent download verification passed.
[Installation #283](https://github.com/popiposter/xkeen-control/issues/283)
is paused before deployment. [Hardware checks](OPERATIONS.md#xkeen-22-and-keeneticos-52-280)
for the upgrade and the [ARM64 fresh setup](FRESH-KEENETIC.md) remain open.

### Published release and prior deployment evidence (2026-12-03)

Signed stable [v0.4.37](RELEASES.md) is published from independently reviewed
source `b5fc5da0c8b29b0bb5745a1df0b55945a356b462`. It adds detailed Mini App
nightly reports and opt-in private notices from the pilot bot. Cloud rollout,
signed router installation and live delivery remain open in
[#255](https://github.com/popiposter/xkeen-control/issues/255).
The last verified installations are v0.4.36 on KN1811 and v0.4.34 on KN1810.
KN1811 opted in to direct subscription editing and returned one authenticated
preview. A live subscription write remains open.
Both opted in to subscription refresh and send monitoring snapshots to the
private Mini App. One bounded measurement and real pool preview passed on
KN1811. Pool application awaits separate authorization.
One confirmed run on KN1811
checked three subscriptions. All three were unchanged, with zero errors.
Xray and the node registry were preserved. The shared notification feed is
enabled, and the operator saw nightly summaries from live data. See
[#255](https://github.com/popiposter/xkeen-control/issues/255).
One bounded Mini App measurement on KN1810 tested 18 speed candidates and
returned 17 successful results (45 MiB). The v0.4.32 ranking adds names and
country hints to new results. A live named result on KN1810 remains open in
[#255](https://github.com/popiposter/xkeen-control/issues/255).

### Subscription provider qualification (2026-11-29)

Signed stable [v0.4.28](RELEASES.md) is published from independently reviewed
source `bb2b9ca8a7f3b0900c080511f8585af3bc85552f` and installed-verified on
KN1811. [#247](https://github.com/popiposter/xkeen-control/issues/247) added
a private fallback URL for manual and scheduled subscription refresh.
[#252](https://github.com/popiposter/xkeen-control/issues/252) resolved the
remaining dual-format profile rejection. Both fallbacks are saved on KN1811.
A repeat refresh preview matched the committed registry.

[#236](https://github.com/popiposter/xkeen-control/issues/236) tracks a measured
standby/return design. Current availability recovery can apply a provisional
pool when every active member is down, but a healthy provisional member does
not trigger return to the prior measured pool. The next complete review is the
current return path. The sections below retain their dated milestone context;
they do not supersede this current installation/status readback.

## Node-selection development history (through 2026-10-11)

At the 2026-10-11 milestone, [#199](https://github.com/popiposter/xkeen-control/issues/199) defined one
subscription, targeted-probe, speed-review, pool-Apply and Xray failover algorithm
for ARM64 and MIPS. Only active-pool Observatory concurrency and bounded speed
test breadth vary with hardware. The [target plan](../plan/architecture-node-quality-v1.md)
was a proposal, not delivered behavior or router acceptance. The then-installed
five-member KN1810 pool had not yet been automatically replaced. The
[2026-10-10 audit](../plan/audit-project-2026-10-10.md) folded #194
(subscription churn) and #198 (imported-pool initialization) into this target;
both are closed. Dead code was removed in #202 and FULL was shortened to
about three minutes in #203. Phase 0 removed the never-started `c1`
supervisor/benchmark generation in #204. Phase 1 is in source on `main`: targeted RTT
probing before every review (#205), orphaned selectors as unhealthy members (#206), one
pipeline for manual and automatic reviews (#207) and one automatic policy for both
profiles (#208), with joint 05+07 narrowing of native Observatory to the pool completing
Phase 1 in source. Phase 2 in source: no-healthy-member recovery with a labelled
provisional pool (TASK-005) and "Not monitored", provisional and recovery states in
the UI (TASK-006). Phase 3 fixtures (TASK-007) are in source. TASK-008 step 1 passed on
both router types on 2026-10-11 ([evidence](https://github.com/popiposter/xkeen-control/issues/199#issuecomment-6103079432)):
read-only baseline, the unsigned `main` binary runs `version --json` on both, real Xray
accepts a joint 05+07 candidate (assembled to the new rules) at the same cost as the live
configuration, a zero-match Observatory stays reachable, and with every member of a
six-member isolated pool dead the shipped `noHealthyMember` check turns true once all
have explicit down records, and stays false while any is unknown
([all-down run](https://github.com/popiposter/xkeen-control/issues/199#issuecomment-6103255109)).
Step 2 (natural review, Apply, the recovery attempt itself, VPN/DNS/browser and rollback)
needed a signed build at that milestone.

**Historical release gate:** since #208, `main` has made the ARM64 automatic review
apply verified pools and restart XKeen without operator action. TASK-008 step 1,
including the recovery trigger with every member down, had passed (above). The
broad-07 decision was made: a review that keeps an exact pool by policy also
narrows 07 to it (#218). At this milestone, the first review on each router
was expected to take an adoption path (KN1810 would fill its five-member pool;
KN1811 would replace an orphaned member), which would narrow 07. The then-unsigned KN1811
`dev` panel and KN1810's roughly 29 MiB free in `/tmp` were installation
preflight observations, not current router state.

**TASK-008 step 2 and the nightly window:** 0.4.13–0.4.15 fixed a review/recovery race,
the fresh-install release marker and the RTT probe's maxRTT; the first manual review on
KN1811 then failed the 80% coverage rule with 7 of 10 valid speed results. The operator
chose one nightly maintenance window instead of the daily quota
([plan revision 2026-10-11](../plan/architecture-node-quality-v1.md)): subscriptions,
settle, probe all, speed-test the 18 fastest, apply the best pool, then geodata, with a
Telegram report. Signed 0.4.16 shipped it and ran on KN1811, whose stock XKeen geodata
cron was removed; its first nightly report was pending then. Source after 0.4.16
added persisted operator settings for window time, steps, speed-test breadth,
pool size, recovery and report in Performance (see [NODE-LIFECYCLE](NODE-LIFECYCLE.md)).
That milestone planned a later settings release and KN1810 update once its VPN
became reachable.

## Earlier delivered milestones (through 0.4.12)

**Stable0.4.12 published and independently verified for ARM64 and MIPS soft-float.** Native-shell implementation #121/PR122, guided fresh setup #145/PR147, MIPS panel delivery #150/PR151 and compact fresh routing #181/PR182 are delivered. #183/PR184 fixes MIPS speed telemetry, #185/PR186 pins the protected release image, #188/PR189 adds bounded MIPS automatic pool review, #191/PR192 rotates an 18-node subset, and #195/PR196 defers futile reviews before traffic. [Release evidence](RELEASES.md) binds exact source and public bytes. Signed0.4.12 installation passed on KN1810 with source/hash and native preservation readback. A live 18-node comparison under0.4.11 completed but retained the five-node pool; automatic Apply and fresh setup remain untested.

- Stock XKeen owns installation, components/interception, service and cron; its code stays unmodified.
- Native jobs/private console, Form/Text config editors and shared pending/Apply/Discard/previous restore.
- Subscription/node lifecycle, bounded balanced speed recommendations, native Xray selection/failover.
- Installed geodata category/member search and routing examples.
- Guided fresh setup uses ordinary Keenetic DNS and compact selective routing;
  legacy independent DNS recovery remains an inspected historical operation.
- Encrypted native transfer and restricted optional Telegram control.
- Signed panel self-update, private listener and session persistence.

[#154 MIPS deadlines/prerequisite capabilities](https://github.com/popiposter/xkeen-control/issues/154) is delivered in merged [PR155](https://github.com/popiposter/xkeen-control/pull/155) and signed0.4.2. Independent source/local FULL, frozen-source review, protected hosted FULL and ten public assets/both signatures passed; the release report records exact identities. Signed0.4.2 router adoption/native validation/client acceptance is pending and must not be inferred from publication.

## Guided fresh setup delivered

[#145 guided fresh installation](https://github.com/popiposter/xkeen-control/issues/145)
extends [#143 research](https://github.com/popiposter/xkeen-control/issues/143): one
entrypoint privately requests a subscription/node, prepares compact selective
routing with ordinary Keenetic DNS, then activates the entire discovered HOME
network after readiness.
The [implementation contract](../plan/feature-guided-install-1.md) governs the
source implementation of initial stock bootstrap, private source import, a full
reference generation, typed firmware assignment and interrupted-setup fencing.
The first adapter is restricted to the observed KN1811/5.01.C.6.0-1 CLI family;
unsupported topology/schema stops before provisioning. Stock commands remain
installation/update owners. [PR147](https://github.com/popiposter/xkeen-control/pull/147)
records independent exact-source review and exact FULL evidence separately.
Stable0.4.12 retains the installer/CLI; protected hosted FULL and independent
ten-public-asset/both-signature verification passed. Fresh hardware acceptance remains
[NOTRUN](https://github.com/popiposter/xkeen-control/issues/148). Source delivery
does not certify fresh installation or client/outage behavior.

## DNS simplification delivered for fresh setup

[#181](https://github.com/popiposter/xkeen-control/issues/181) replaces the heavy reference with compact selective routing and ordinary Keenetic DNS. Published0.4.9 changes fresh setup and removes split-DNS creation/synchronization from the UI. Existing installations require separate DNS retirement; manual operator changes on two routers do not establish automatic migration or fresh-install acceptance. [Transition boundaries](SIMPLE-DNS.md).

PR180 remains held: the compact hardware constructor completed in 16.243 s, but that is not serving or retirement acceptance and does not justify releasing a timeout change first.

## MIPS automatic pool review delivered; Apply acceptance pending

[#188](https://github.com/popiposter/xkeen-control/issues/188) closes the source
gap between the three-node constrained manual sample and automatic pool updates
after subscription refresh. Signed0.4.10 contains sequential bounded batches,
complete fresh eligible-node coverage, a rolling traffic quota and at most one
verified native Apply per complete review. Independent review, exact-HEAD FULL,
MIPS synthetic hardware execution, public signature verification and signed
KN1810 installation passed. The synthetic test did not access live nodes. At
0.4.10 publication, a live sweep had not completed; the later 0.4.11 review is
recorded below. Automatic Apply and controlled resource acceptance remain unproven.

The first signed0.4.10 scheduled attempt on KN1810 at 02:24 MSK on
2026-10-10 refused before transfer or Apply because 46 fresh eligible nodes
exceeded its 18-node admission limit. It transferred 0 MiB and did not change
the active configuration. [#191](https://github.com/popiposter/xkeen-control/issues/191)
in [PR192](https://github.com/popiposter/xkeen-control/pull/192) implements a
bounded, rotating 18-of-46 review and material-change gate. Independent source
review, local/hosted FULL, ten public assets and both signatures passed for
signed0.4.11. A pure synthetic MIPS planner fixture ran on KN1810 before release;
it did not read live nodes or apply configuration. Signed0.4.11 installation
passed exact source/hash, panel health and native-preservation checks. The first
live subset review attempted 18/18 selected nodes, obtained 16 valid samples
and transferred 37.8 MiB, then correctly retained the five-node pool without
Apply because incumbents lacked comparable evidence. [#195](https://github.com/popiposter/xkeen-control/issues/195)
in [PR196](https://github.com/popiposter/xkeen-control/pull/196) now defers such
reviews before quota reservation and traffic while preserving the final Apply
gate. Independent review, local/hosted FULL, a disposable synthetic MIPS
fixture, signed0.4.12 publication and KN1810 installation passed. A natural
review under0.4.12 and automatic Apply still need separate readback.

## Remaining acceptance

[#162 durable update outcomes](https://github.com/popiposter/xkeen-control/issues/162)
is delivered in [PR163](https://github.com/popiposter/xkeen-control/pull/163) and
signed 0.4.4: bounded readiness, verified rollback receipts, mutation fencing and
verified RAM delivery for older helpers. Independent source/local FULL,
frozen-source review, protected hosted FULL and exact ten-asset public verification
passed. [Release evidence](RELEASES.md) binds source and both binary hashes;
One 0.4.4 hardware attempt refused before update reservation or payload placement;
the installed 0.4.2 generation remained unchanged and prior services were restored.
The failure is retained and must not be replayed.

[#165 direct capability probes](https://github.com/popiposter/xkeen-control/issues/165)
is delivered in [PR166](https://github.com/popiposter/xkeen-control/pull/166) and
signed 0.4.5. Direct inherited-descriptor checks remove dependence on firmware
shell positional arguments; the fixed read-only `self-update inspect-capabilities`
checks the same capabilities on RAM files while the panel runs. Independent review,
local FULL, protected hosted FULL and public verification passed. Signed0.4.5
hardware capability inspection and installed-tuple/runtime verification passed.

[#168 verify-existing settlement](https://github.com/popiposter/xkeen-control/issues/168)
is delivered in [PR169](https://github.com/popiposter/xkeen-control/pull/169) and
signed0.4.6. It proves retention of the validated generation and a distinct stable
runtime before settling an existing attempt, with zero lifecycle calls and a
durable completion fence. Independent review, local/hosted FULL and public
signature verification passed. Signed0.4.6 installation and the original
settlement passed [hardware readback](https://github.com/popiposter/xkeen-control/issues/168#issuecomment-6080313195).
A later automatic node transaction has a different unresolved marker.
[#171 ordinary transaction proof](https://github.com/popiposter/xkeen-control/issues/171)
is delivered in PR172 and signed0.4.7, with test-only qualification repairs in PR174/#173. Independent source review, local/hosted FULL and public signature verification passed. Signed0.4.7 installation and the separately approved recovery settlement passed [hardware readback](https://github.com/popiposter/xkeen-control/issues/171#issuecomment-6082322961).
A later automatic subscription transaction retained a new previous-branch
readiness failure. [#176](https://github.com/popiposter/xkeen-control/issues/176)
is delivered in [PR177](https://github.com/popiposter/xkeen-control/pull/177)
and signed0.4.8: bounded in-process readiness and truthful failure classification.
Independent review, local/hosted FULL and public verification passed; signed0.4.8
installation and a new subscription transaction remain pending. The Observatory experiment applied,
but its first resource sample overlapped that automatic transaction. Later quiet
measurements are observational, not controlled causal proof; see the
[resource follow-up](https://github.com/popiposter/xkeen-control/issues/157#issuecomment-6082714508).

[#157 router resources](https://github.com/popiposter/xkeen-control/issues/157)
is delivered in [PR159](https://github.com/popiposter/xkeen-control/pull/159): constrained diagnostic budgets, pressure admission,
native schedule conflict reporting and preservation of routing criteria.
[#158 typed node recovery](https://github.com/popiposter/xkeen-control/issues/158)
is delivered in [PR160](https://github.com/popiposter/xkeen-control/pull/160).
Its [offline maintenance path](NODE-RECOVERY.md) reuses the existing process lock
and preserves unknown-operation fencing. Both passed independent source review
and exact local FULL; signed 0.4.3 passed frozen-source review, protected hosted
FULL and independent verification of all ten public assets and both signatures.

Issues #157, #158, #162, #165 and #168 retain their separate hardware evidence. [Resource evidence and limits](ROUTER-RESOURCES.md)
separate short observations from controlled hardware proof. The KN1810 configuration
experiment has completed its prerequisite recovery and one typed config Apply;
publication alone did not establish either result. Historical 0.4.3 and 0.4.5
attempts retain their original failed outcomes. The newer automatic transaction
remains unresolved despite working VPN/API observations. Controlled load
comparison and independent client acceptance remain incomplete. Expanded diagnostics #138 remain
deferred until the resource and hardware gates are satisfied.

[#150 MIPS panel delivery](https://github.com/popiposter/xkeen-control/issues/150)
delivered panel-only source support for existing Ultra KN1810/KeeneticOS5.1.7/
Entware mipsel-3.4 in merged [PR151](https://github.com/popiposter/xkeen-control/pull/151).
Independent source review and clean local FULL passed at `94cd622f852df4621135d47b93efc5fa03976cac`, including static soft-float ELF checks, emulated startup/platform fixtures and real unsigned assembly. The PR151 merge tree is identical. Separately reviewed source `68d7ed356980897fc921001375b24cf2af10b90c` passed protected hosted FULL and signed0.4.1 publication; exact ten files, both signatures and published MIPS emulated version verified. Operator hardware installation/RSS/auth/PTY/native preservation remain NOTRUN. Stable0.4.0 remains ARM64-only; guided fresh setup is not expanded. Existing native config/watchdog are preserved
by panel bootstrap; competing external writers need inspection before Apply.

| Task | Current boundary | Prerequisite |
| --- | --- | --- |
| [#133 LAN routing/DNS/failover](https://github.com/popiposter/xkeen-control/issues/133) | Development/native DNS and a separate stopped-Xray DNS test passed; wider client/failure behavior remains NOTRUN. Signed0.4.0 installation is not claimed. | Independent client path and bounded authorized baseline/rollback |
| [#134 real Telegram](https://github.com/popiposter/xkeen-control/issues/134) | Private status command and reply passed on the development branch. [PR #137](https://github.com/popiposter/xkeen-control/pull/137) remains Draft. | Source review and separately scoped acceptance for other live commands |
| [#135 second-router transfer](https://github.com/popiposter/xkeen-control/issues/135) | Same-router encrypted export/validated Preview/Cancel passed; A→B Stage/Apply NOTRUN | Second supported router |
| [#148 guided fresh setup hardware](https://github.com/popiposter/xkeen-control/issues/148) | Source/release/signature verification PASS; actual fresh provisioning, independent HOME/LAN/IPv6 and failure/interruption acceptance NOTRUN | Explicitly authorized supported fresh destination; do not reset the current router |

No new native admission protocol, panel restart supervisor, component updater or legacy takeover is planned. #80/#81 are superseded rather than retrospectively completed. [#4](https://github.com/popiposter/xkeen-control/issues/4) is the live evidence ledger, not an unfinished component-manager feature. [#1](https://github.com/popiposter/xkeen-control/issues/1) tracks current product direction.

[#255 Telegram fleet control](https://github.com/popiposter/xkeen-control/issues/255)
has shipped a Serverless operator bot and Mini App in v0.4.29. The private
bot-to-bot round trip passed on separate test bots. Two-router read-only
observation and one bounded Mini App measurement passed. The named ranking
ships in v0.4.32. The v0.4.33 notification feed is enabled on both routers.
The v0.4.34 subscription refresh reports each
confirmed run's outcome. It saves registry changes when Xray configuration
stays equivalent and directs changes to Xray to the local panel. Both router
installations and opt-in are verified. The authorized live trial passed on
KN1811. The v0.4.35 pool Apply shows both ordered pools and their member
changes for one selected router. KN1811's real preview is verified. Applying
that preview awaits explicit authorization. The v0.4.36 in-app editor uses
encrypted drafts, router-owned preview and confirmed native transactions.
The coherent-current recovery path verifies interrupted saves without
claiming a historical outcome. KN1811 returned a real editor preview. The
v0.4.37 reports and operator-chat delivery passed source qualification.
The live cutover starts with a compatible cloud deployment and an authorized
installation, then one verified private notice and its linked report.
Existing nightly delivery stays active through verification. See the
[architecture plan](../plan/architecture-telegram-fleet-v1.md).

## How to use plans

[Plan index](../plan/README.md) distinguishes delivered specifications, current command/quality references and historical audits. The native-shell v2 plan is a completed source implementation record; unrun hardware acceptance lives in the tasks above. Do not resume its superseded protocol or old chronological checkpoints.

Future changes start from current main with an issue, a normal checkout/Draft PR, proportional iteration and one final required exact-source gate. Docs-only updates use link/content/diff checks. Merge follows independent review, exact-source qualification and the standing authority in [AGENTS.md](../AGENTS.md); publication/install qualification remain distinct.
