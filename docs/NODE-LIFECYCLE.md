# Node loading, measurement, selection and failover

Historical native-shell snapshot, checked against source and router on2026-10-04.
For the proposed shared ARM64/MIPS lifecycle, see the
[target architecture](../plan/architecture-node-quality-v1.md) and
[#199](https://github.com/popiposter/xkeen-control/issues/199). This older
description does not establish current installed probe intervals or automatic
Apply behavior.
Panel-managed profiles live in the private registry; stock XKeen remains unmodified.

## Loading and updating

Manual VLESS/REALITY links or an HTTPS subscription are parsed into the registry.
Subscription downloads have15s timeout,1MiB body limit, redirect and public-IP/SSRF
checks. Mixed lists import supported profiles and ignore other protocols. Profiles
are validated/deduplicated; stable source identity matches existing subscription
members, updates their credentials/name, adds new members and removes absent ones.
Other subscriptions and unmanaged native outbounds are preserved.

New WL-name profiles are disabled by default (case-insensitive separate word);
RU/BY/TR country defaults also apply, including manual imports. Defaults affect only
new members: matching profiles retain every saved enabled/disabled choice on refresh,
with a disabled subscription gating its members. Explicitly enabled WL/RU/BY/TR members
are not forcibly disabled by refresh. A removed and later reintroduced identity is
a new member and receives defaults again.

Manual changes use Preview then one Apply against its exact registry baseline;
missing-member removals in a manual refresh require explicit acceptance.
Automatic subscription refresh is sequential: startup5min plus deterministic0..5min
jitter, then6h after completion; registry rescan5min. Busy/preview/drift defers at
5/15/30min; fetch/content/activation failures do not immediately replay an operation.
Scheduler status is RAM-only and starts anew when the panel restarts.

Unchanged content is a no-op, with no restart. Changed content renders only managed
04_outbounds, preserves unrelated native files, validates the complete Xray config,
saves one previous registry/outbounds pair, invokes stock S05xkeen restart on and
verifies readiness, selectors and native API state. A known activation failure
restores the pair and verifies restoration. Unknown lifecycle or failed recovery
keeps the pending marker and blocks panel writers; do not replay Apply blindly.
Panel operations serialize each other; external native CLI/cron are not locked.

2026-10-04 correction: the inventory verifier previously imposed leastPing after
successful native restart. Native leastLoad therefore caused activation and rollback
verification to fail. Strategy compatibility now belongs to full Xray validation;
selector membership and native runtime checks remain. Node update does not change
native strategy, routing, DNS or health settings.

### Fallback URL for subscription refresh

Each subscription can store one optional HTTPS fallback URL in the private node
registry. Manual previews and automatic refreshes fetch the primary URL first.
If fetching fails, they try the fallback once through the same guarded fetcher.
A downloaded response that fails parsing or candidate validation is rejected.
The normal transaction preserves the existing subscription identity and saved
node choices. The subscription editor can retain, replace or remove the fallback.
The Nodes projection shows only whether the fallback is configured. Encrypted
node backups retain it.

## Continuous health checks

The installed core is Xray26.9.30. Its Observatory performs an HTTP request through
each enabled proxy to https://www.google.com/generate_204. This checks actual proxy
reachability and response delay, not ICMP ping or bandwidth. Alive/delay/time/error
observations feed native balancing. Installed enableConcurrency=true and interval30s:
a parallel probe cycle finishes, then waits30s; slow probes increase revisit time.
It is not an exact30s failover guarantee. The panel displays these native results.

## Throughput comparison

The Performance action can start a comparison manually. Subscription refreshes
(including successful no-op refreshes) notify the panel's RAM scheduler; a
failed fetch does not. The standard-router schedule only measures and leaves
Apply to the operator. Issue [#188](https://github.com/popiposter/xkeen-control/issues/188)
adds a constrained-router review that tests fresh eligible nodes in sequential
small batches, then applies one verified native pool only after complete coverage.
The first review waits at least10min after startup, refresh notifications coalesce
for2min, and starts are separated by at least6h. MIPS periodic cadence is12h.
Each constrained batch allows3valid/4attempts,24MiB/90s; a review is limited
to6batches/24attempts/144MiB/30min and two reviews/288MiB per rolling24h.
If eligibility exceeds18 nodes, coverage or 80% validity fails, evidence expires,
or resource/configuration state is uncertain, the running pool is preserved.
Manual Apply still uses the same editor and native restart job from this screen.
Source after #205 (not yet released): the constrained review no longer uses
Observatory for eligibility or incumbent health. It freezes every incumbent
plus a fair rotation of the other enabled nodes, probes each with one targeted
zero-byte RTT request (10s, in chunks of six under the panel lease), and only
then reserves quota and speed-tests the candidates that answered. A candidate
that does not answer within the probe timeout is unhealthy evidence for the pool
decision. The probe is a different measurement from a native Observatory sample
and not comparable with it, so the native maxRTT is not applied to it; Xray keeps
applying maxRTT to its own observations (a 750 ms maxRTT on probe latency
dropped working incumbents on KN1811). Reviews refuse with
probe-route-shadowed when any routing rule lacks an inbound restriction. The
next paragraph describes the released Observatory-based behaviour.
Source after #207 and the shared-automatic PR (unreleased): every review on
both profiles uses one pipeline and policy. Limits come from
`resourcepolicy.Profile.Review()`: up to 12 RTT-probed candidates; ARM64 batches
of six without pause within 288 MiB/8 min, MIPS (and ARM64 with 256 MiB or
less) batches of three with a one-minute pause within 72 MiB/12 min. One
automatic review per rolling 24 hours may apply a verified pool on either
profile; it is due daily and pulled forward only by committed node changes
(not no-op refreshes), never sooner than six hours after any start. The manual
speed test only measures and leaves Apply to the operator. The Observatory RTT
history and its health penalty are no longer used. Applying a pool (automatic or
the manual recommendation) writes 05_routing.json and 07_observatory.json in one
validated save: native Observatory then observes exactly the pool members every
10s, concurrently on the standard profile and sequentially on constrained
profiles (MIPS, and ARM64 with 256 MiB or less or unknown memory). Unchanged members with a
stale 07 are repaired by the same joint Apply. A review that keeps the running exact
pool by policy (no challenger 15% better, an unmeasured incumbent, too few valid
results) also narrows a wider 07 to that pool through the same validated Apply,
keeping 05 byte for byte.
Signed 0.4.16 ([plan revision 2026-10-11](../plan/architecture-node-quality-v1.md)):
the daily quota, the six-hour gap, the rotating subset, the 15% margin and the
80% coverage rule are gone. One nightly maintenance window at 04:00 router time
(configurable in Performance → Nightly maintenance, below) runs in
order: refresh every enabled subscription once; wait for the native API, then one
minute; probe every enabled node with the targeted RTT request; speed-test the
18 fastest that answered (MIPS in batches of three with a one-minute pause,
108 MiB/16 min; ARM64 in batches of six, see the accuracy note below); apply the ranked best
pool (six by default) when the membership differs or 07 is wider than the pool;
finally run the native geodata update (`xkeen -ug`) as a panel job. Fewer valid
results than the pool size never shrink a larger running pool. A step that fails does not skip the later
ones. Subscriptions no longer refresh on their own six-hour cadence while the
window owns them (the Telegram refresh command still works), node changes no
longer pull a review forward, and the manual speed test runs the same pipeline
without applying. Recovery checks (REQ-009) keep their ten-minute cadence but
pause during the window. The stock XKeen geodata cron must be removed on each
router (`geodata-schedule-remove`) once this build is installed, so Xray restarts
only inside the window. The window time follows the Keenetic zone in `/etc/TZ`
(then the system date offset), and the schedule re-reads the clock at least every
ten minutes: it starts only within an hour after the planned time, so an NTP
correction or a zone change re-plans the night instead of restarting Xray in the
day. A manual speed test is refused while the window runs. When Telegram
notifications are enabled, the window ends with one formatted report: step
outcomes, probe and speed-test counts, and the running pool by stored name (never
the host) with RTT and throughput.
Maintenance settings (source after the settings PR, unreleased): the operator
sets the window in Performance → Nightly maintenance instead of constants. The
panel keeps one private file, `/opt/etc/xkeen-control/state/maintenance.json`
(root 0600, at most 1 KiB, unknown fields rejected); a missing or invalid file
means the defaults, and older panels ignore it. Settings: window on/off and its
start time (router zone); the steps refresh subscriptions, review nodes (with
apply automatically or leave a recommendation) and update geodata; how many of the
fastest answering nodes are speed-tested (2–18, default 18; the traffic and time
budgets scale with it); pool size (2–6, default 6; the speed-test count must be at least the pool
size), which also bounds recovery and the shrink guard; availability recovery
on/off; the Telegram report on/off. With auto-apply off the nightly review
leaves a recommendation that stays stageable for 12 hours while the
configuration digest and enabled pool are unchanged. A step that is off does not run and has no
other automatic owner: subscriptions then refresh only on request, and geodata
only by hand or by XKeen's own schedule restored in its console. Saving re-plans
the next window at once; a running window keeps the settings it started with. The
authenticated API is `GET`/`POST /api/v1/performance/maintenance` (session,
Origin and CSRF; POST requires exactly the ten fields).
Test all and apply (source after the operator-review PR, unreleased): Performance
offers the nightly review on demand. After a confirmation it probes every enabled
node, speed-tests the fastest that answered and applies the best pool through the
same verified Apply and inspection fence, even when automatic maintenance is off;
it is refused while the nightly window, another review, an Apply or a recovery
check runs (`POST /api/v1/performance/quality/review`, empty body, session and
CSRF). "Not monitored" in Nodes only means Xray's Observatory watches the pool
members; every speed test and review still probes the other enabled nodes.
Review progress and results (source after the progress PR, unreleased): the
status publishes each probe chunk as it lands (`rttProbed`, `probes` with
latency or no answer per node) and the planned speed batches (`batchTotal`).
Performance shows three stages with a progress bar (latency probe, speed test,
ranking and Apply or recommendation), and Nodes shows the last review's probe
latency for nodes Xray does not monitor and speed for every measured node. The
results stay in RAM until the next review.
After an Apply (review or recovery) the panel waits up to three minutes, re-reading
every five seconds, for Xray to select a member of the new pool before it fences
the outcome for inspection: on MIPS the first read right after the restart often
has no selection yet (KN1810, 0.4.18, test all and apply).
Measurement accuracy (source after the accuracy PR, unreleased): a PC benchmark of
the same 52 nodes on 2026-10-12 (local Xray, the panel's method, then every
answering node with stages up to 32 MiB over two rounds) matched the router's own
pick 5 of 6, but only 3 of 6 against the unbounded reference: the 8 MiB ladder read
fast nodes by connection setup, a single probe request varied two to four times,
and nodes varied by 23% (median) between rounds. Therefore every latency probe now
takes the median of up to three requests (a node failing its first request is not
retried). On the standard profile the ladder is 1/3/8/16/32 MiB down and
1/3/8/16 MiB up with a 3 s early stop (at most 88 MiB and 45 s per node, 300 s per
batch of six); a larger stage that does not finish keeps the complete smaller stages
before it; and the best eight are measured a second time, two valid results combined
by geometric mean. A default ARM64 review is bounded by 26 x 88 MiB and 27 minutes
(typically about 1-1.5 GB); MIPS keeps its ladder and has no second pass.
No-healthy-member recovery (unreleased, REQ-009): every 10 minutes the panel
checks whether native Observatory reports every pool member down, or every
member has vanished from the registry. A member without an Observatory record is
unknown, never an outage. Recovery then probes up to 12 candidates (the members
and a rotating share of the other enabled nodes) with the same targeted RTT
probe, spends no speed-test quota and runs no transfer. If a member answers within
the native maxRTT, it stops; a slower answer does not. Otherwise it applies up to six answering nodes, fastest RTT first, as a
labelled provisional pool with equal anchored costs through the same validated
05+07 Apply and readback; an unknown outcome sets the inspection fence. At most
one recovery Apply runs per hour, so a failing provisional pool cannot become a
restart loop. An active manual override defers recovery. If nothing answers,
the configuration is left intact and proxied destinations keep the block
fallback. The next complete automatic review replaces a provisional pool with its
measured top six and clears the label.
For a provisional pool with at least one positively healthy member, the same
ten-minute recovery tick may start one early complete measured review after an
hour. It requires the existing private receipt to identify the episode and
prove no comparison started after it, all automatic review settings enabled,
a reachable native API/Observatory without override, settled configuration and
resources, and more than two hours until the next nightly window. The review
uses the normal source-diverse shortlist, budgets and joint 05+07 Apply; it
does not restore a stale saved pool. Its existing durable automatic-start intent
prevents another early review for that episode after a restart. Missing or
uncertain receipt and unknown member health leave the ordinary recovery/nightly
path in place.
Unusable selected member (unreleased, #229): native Observatory probes one fixed
URL, so a member whose server passes only that destination stays alive and
selected while every other destination fails. When Observatory reports a healthy
pool, each ten-minute check therefore probes Xray's selected member (no manual
override) with the panel's targeted probe, whose endpoint differs from the
Observatory URL. Only three failures in a row, 5 s apart and with the same
selection each time and with every request routed through the member, make it
unusable. A changed selection (also re-read before Apply, including before a
provisional pool that follows a removal), an unreachable Observatory, a selected
member without a healthy Observatory record, or a probe rule that never installed
is no outage. The Apply holds the runtime lifecycle non-preemptively from the save
through the readback, so it waits for (and never runs beside) a manual node test. The other members
are then probed: those that answer keep their review costs and are applied as the
pool through the same Apply path (an older provisional pool stays provisional); if
none answers, the provisional recovery above runs. Both kinds share one hourly
limit, kept in the review receipt (`recoveryAppliedAt`, dropped only once the
hour has passed) so neither a panel restart nor a review resets it. An applied
recovery sends a Telegram report with report labels only: a stored name that could
carry an address, host, URL, UUID, short ID or token is replaced by the country and
a position, as in the nightly report. An undersized pool (for example an
imported five-member pool) grows to six measured members when the review keeps
every incumbent (`pool-filled`); dropping a healthy member still needs the 15% margin. The Nodes table labels nodes without an
Observatory record "Not monitored" rather than failed.
Eligible nodes need fresh, alive native observations within the configured finite
RTT criterion. Manual tests additionally require RTT no more than twice the
lowest fresh RTT, with a300ms floor. Comparison candidates come from all enabled
managed outbounds, not only the current selected pool. A bounded sample does not
prove the global best among nodes outside the RTT criterion.

Existing bounded diagnostics temporarily target each candidate and clean their
owned temporary diagnostic state; they do not replace the production selection.
Per batch, MIPS measures 1/3 MiB down and 0.5/1.5 MiB up, stopping a direction once a
complete stage lasts at least 1 s; the standard profile measures 1/3/8/16/32 MiB down
and 1/3/8/16 MiB up with a 3 s early stop, at most 88 MiB and 45 s per node and
540 MiB/300 s per batch of six (see the accuracy note above). Each stage has 8 s;
aggregate rates use complete stages of at least 250 ms, and a failed larger stage
keeps the complete smaller ones. Cleanup is included in each wall ceiling. All failed bytes count. Replacements
stop at that ceiling; at least two valid results may form an explicitly partial
recommendation. The action is named Run speed test. Download then upload; do not infer packet loss from
HTTP failures. Unique retained native observations contribute failure-frequency and
median absolute RTT-deviation penalties after sufficient successful observations.

Rank up to six valid measured nodes by RTT * sqrt(cost), matching ordinary native
leastLoad's tradeoff. Costs avoid double RTT weighting:
Q = (down/bestDown)^0.75 * (up/bestUp)^0.25 / healthPenalty;
cost = clamp(1/Q^2,1,100). The selected six receive exact tag costs and become the
balancer selector; other enabled nodes remain loaded and broadly observed for the
next test. Reject prefix collisions with any other outbound. At least two valid
measurements and age<=30min are required. Stage consumes the recommendation,
rejects baseline/inventory drift or unrelated pending changes, saves only
bal-proxy.strategy and selector through the same validated native editor.
Apply recommendation follows with one existing native restart job. HTTP202 is
acceptance; completed plus configurationState applied proves application. Failed
or ambiguous restart leaves ordinary pending config/console for inspection, with
no automatic retry or rollback. Unsaved GUI edits block this action and survive
navigation. The Stage API alone remains save-only.

## Native selection and switching

The recommendation preserves the configured native strategy, expected count and
maxRTT while selecting up to six exact tags and costs; it keeps the existing
fallback and creates no automatic override.
Native Xray excludes dead/noncandidate/too-slow nodes
and orders eligible nodes by its RTT-deviation metric multiplied by sqrt(cost),
with average RTT and health tie-breaks. Ordinary Observatory supplies delay as that
metric; burst HealthPing data, if configured, supplies its deviation. Lowest eligible
candidate handles new connections. This is native weighted choice, not a panel
hysteresis/dwell loop; the never-started C.1 supervisor and its constants were removed (#199 Phase 0).

After a failed probe, future connections use another eligible node. Existing TCP
sessions cannot be migrated; applications reconnect. If all candidates are unusable,
block fallback prevents VPN-only traffic leaking directly. Direct routing rules
remain direct. Recovery probes make nodes eligible again. Native health/selection
continue if the panel stops; subscription refresh and new throughput comparisons do
not. Manual API override can bypass native health selection: remove it to return to
automatic balancing. No automatic override is created by quality recommendations.

Persisted costs do not expire or continuously remeasure speed. New/changed profiles
can make them stale; newly added tags remain outside a restricted active pool until
a fresh recommendation is applied, but are eligible for subsequent speed tests.
Node/subscription verification recognizes the exact weighted quality subset without
requiring all enabled outbounds in the active selector. It still verifies the full
enabled artifact and native API. These limits matter when interpreting best-node UI.

Actual stock-core isolated failure/recovery fixture passed; its2s/loopback timing
is not a production/LAN guarantee. Independent LAN DNS/outage/failover timing is
not yet qualified. Current PC uses Karing and cannot establish that evidence.

Sources for pinned native semantics:
[leastLoad](https://raw.githubusercontent.com/XTLS/Xray-core/v26.9.30/app/router/strategy_leastload.go),
[Observatory](https://raw.githubusercontent.com/XTLS/Xray-core/v26.9.30/app/observatory/observer.go).
Panel sources: internal/nodes/refresher.go, operations.go, transaction.go;
internal/nativequality/service.go; internal/c1/adaptive.go and native_quality.go.


Metadata-only node/subscription commits retain the same intent, drift check and
rollback snapshot. When parsed native outbounds are unchanged, save only the
registry: no Xray validation, outbounds rewrite or service restart. Display names,
subscription labels/URLs/cadence and disabled-profile edits can qualify; actual
runtime changes still require full validation and normal activation.
