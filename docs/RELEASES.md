# Releases and panel updates

## Current release

Signed stable [v0.4.38](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.38)
was published on 2026-12-18 from commit
`35425550cd9cea9738189533fe0c8d0bc2ba6891`, tree
`215d72081b026ae30006f71ebee20038ab4682a0`, source epoch `1797597895`.
[PR #281](https://github.com/popiposter/xkeen-control/pull/281) added
XKeen 2.2 authorization, policy readback and fresh setup changes.
[PR #282](https://github.com/popiposter/xkeen-control/pull/282) recorded
the qualification scope. Local FULL on the exact release commit passed,
including 130 Chromium tests and both platform builds.

Protected [run #50299477349](https://github.com/popiposter/xkeen-control/actions/runs/50299477349)
passed build and publication. Independent downloads of all ten public files
passed pinned-key signature checks for both manifests, both artifact inventories,
source, epoch and compatibility checks, and all nine SHA256SUMS entries.
The MIPS binary reported the expected stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,908,448 | `78aca1b630cf201e34054b295bf521309241fa3b16e40bd711ef3ac9bf3e3438` |
| linux/mipsle soft-float | 19,464,383 | `e8efc90e3fbcdb599e57654a382e0d1562bdc959ac707d44b1e023a23880914c` |

[Hardware qualification](https://github.com/popiposter/xkeen-control/issues/283)
is paused before installation. No firmware or router software was upgraded
during release verification.

## Historical stable 0.4.37

Signed stable [v0.4.37](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.37)
was published on 2026-12-03 Moscow time from source
`b5fc5da0c8b29b0bb5745a1df0b55945a356b462`, tree
`131d52e551e5d66932701331d5b57aedca493ca2`, source epoch `1796287279`.
[PR #278](https://github.com/popiposter/xkeen-control/pull/278) passed
independent review and exact local FULL at
`eef3375c4933ebe9b504b72c0be49f8e14e993da`, whose tree matches the release
source. All 55 Telegram fixtures and 129 Chromium tests passed.

Protected [run #47068823510](https://github.com/popiposter/xkeen-control/actions/runs/47068823510)
passed hosted qualification and signed publication. Ten fresh public
downloads matched both pinned-key signatures, both signed asset inventories
and all nine checksums. The published MIPS soft-float binary reported the
exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,842,912 | `f52497ccbec783e8f52987a7806f5532dff725f55f3005757e70f68fb6b3baec` |
| linux/mipsle soft-float | 19,464,383 | `361de39e3e8f30b4fefecf641220dd82720096ed233c4ad09844baed1cd604f6` |

The Mini App expands nightly reports and tracks unread entries individually.
The pilot bot can send one opt-in private notice per fresh report with a
button that opens the matching entry. Cloud rollout, signed router
installation and live delivery are tracked in
[#255](https://github.com/popiposter/xkeen-control/issues/255).

## Historical stable 0.4.36

Signed stable [v0.4.36](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.36)
was published on 2026-12-03 Moscow time from source
`86bc6a0fc7bcf5d3cbf9ffb9fc2f174181f1fdba`, tree
`3260749ce2852dbe73b93fa1673cf2a549994818`, source epoch `1796247727`.
[PR #275](https://github.com/popiposter/xkeen-control/pull/275) adds the
Mini App subscription editor. [PR #276](https://github.com/popiposter/xkeen-control/pull/276)
corrects confirmation clock handling. Exact local FULL passed on that PR's
independently reviewed HEAD `212e51ae321a8fa87189bd6eb059b0e8a30df490`,
whose tree matches the release source. All 51 Telegram tests passed.

The initial protected [run #46975642835](https://github.com/popiposter/xkeen-control/actions/runs/46975642835)
stopped before signing on a confirmation timing fixture. A fresh confirmation
timestamp and a bounded relay/router clock allowance corrected the issue.
Protected [run #46977267336](https://github.com/popiposter/xkeen-control/actions/runs/46977267336)
passed both hosted qualification and signed publication. Ten fresh public
downloads passed both pinned-key signatures, both signed asset inventories and
all nine checksums. The ARM64 and MIPS soft-float executables were verified.
The published MIPS binary reported the exact stable release source under
emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,842,912 | `286a5465e8e0031a73b0af7e235fdcb90d747de119926219ef4dc00e6abd0a80` |
| linux/mipsle soft-float | 19,464,383 | `cd55570a872e50554f72e712ab583a79cdd412f159c002b0aa18a572850e3c71` |

The serverless handlers and five verified browser assets are deployed. The
additive migration changed only the editor table. The authenticated Mini App
showed both installed senders online with subscription refresh available. The
editor supports add and edit with a bound router key, preview and separate
confirmation. KN1811 reached verified installation, opted in and returned
one authenticated preview. Live subscription writes remain open in
[#255](https://github.com/popiposter/xkeen-control/issues/255#issuecomment-7360923343).

## Historical stable 0.4.35

Signed stable [v0.4.35](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.35)
was published on 2026-12-02 from source
`231218ee709b9165bddd338c133cc58e9e7a5569`, tree
`e0755576784e0d616063fb7b4b37436a1ca3baab`, source epoch `1796232829`.
Independent review and exact local FULL passed for the Mini App feature
[PR #271](https://github.com/popiposter/xkeen-control/pull/271) and test-only
[PR #272](https://github.com/popiposter/xkeen-control/pull/272). The released
tree equals the tree tested at `a5b7f092dc2d1a02035bec5f128f93c1211cab02`.

The first hosted [run #46933307984](https://github.com/popiposter/xkeen-control/actions/runs/46933307984)
stopped at a timeout in the updater's filesystem sync test before signing.
The corrected fixture runs the real probe on verified tmpfs. The subsequent
protected [run #46933801565](https://github.com/popiposter/xkeen-control/actions/runs/46933801565)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Static ARM64 and MIPS soft-float checks passed. The published MIPS
binary reported the exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,777,376 | `329548c0083a147faa5c6035cd056ca6f5a243057d1de70e9aff2527d7264aab` |
| linux/mipsle soft-float | 19,333,311 | `93c1d9e8fa8a01e13caad28fe046444205d1589fef709354e0c3f05fa571c3a5` |

The compatible Telegram receiver and Mini App are live after an additive
database migration. Served assets matched the reviewed files, and both
v0.4.34 senders continued reporting. The new action previews the current and
recommended pools for the selected router, then consumes a short-lived
confirmation for that recommendation. KN1811 reached verified installation
and opted in for a bounded measurement and real before/after preview. Pool
application was not confirmed. [Fleet acceptance #255](https://github.com/popiposter/xkeen-control/issues/255).

## Historical stable 0.4.34

Signed stable [v0.4.34](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.34)
was published on 2026-12-02 from independently reviewed
[PR #268](https://github.com/popiposter/xkeen-control/pull/268) and exact merged
source `d844a4e908bf9951d788ad67d978303b7317ac16`, tree
`5c51267b24034043a497a99abe0e659412d6a567`, source epoch `1796228271`.
Local FULL passed on exact reviewed HEAD
`6c0c7cce93d0b7558b3f5acf68a2cf58dc38cade`, which has the same tree.

Protected [run #46924247479](https://github.com/popiposter/xkeen-control/actions/runs/46924247479)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Static ARM64 and MIPS soft-float checks passed. The published MIPS
binary reported the exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,711,840 | `f3206031cf3595e608b5eb32a455cd1786c690da2eb8e8e39b9ff98b407537f0` |
| linux/mipsle soft-float | 19,267,775 | `7fc39beb76234e84545bf86128e30a6a7f3c68a21c700a06436e5d504934e832` |

The compatible Telegram receiver and Mini App are live after an additive
database migration. Served assets matched the reviewed files, and both
v0.4.33 senders continued reporting. KN1811 and KN1810 then reached
`installed-verified` on v0.4.34 with their signed binaries and retained
v0.4.33. Both preserved the Xray process, native configuration, node registry
and direct chat-notification settings. Both opted in to subscription refresh.

One confirmed Mini App run on KN1811 checked three subscriptions. All three
were unchanged, with zero errors. The result matched the router's durable
receipt, and the registry and Xray configuration and process matched the
pre-run baseline. Changes to Xray configuration require panel review and
application. [Fleet acceptance #255](https://github.com/popiposter/xkeen-control/issues/255).

## Historical stable 0.4.33

Signed stable [v0.4.33](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.33)
was published on 2026-12-02 from independently reviewed
[PR #265](https://github.com/popiposter/xkeen-control/pull/265) and exact merged
source `167d492dc0c1ce9c867def3c145fcdae30367291`, tree
`bd056acfda831c18edbf8e7410963e42a989319f`, source epoch `1796224371`.
Local FULL passed on exact reviewed HEAD
`c7b2a0b2d75574ba529c527115974f8efd8b46fb`, which has the same tree.

Protected [run #46912179768](https://github.com/popiposter/xkeen-control/actions/runs/46912179768)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Static ARM64 and MIPS soft-float checks passed. The published MIPS
binary reported the exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,711,840 | `eae32080b4671435d9be25d0032ff6966c1c2f664d6456d32484e0d516b27b93` |
| linux/mipsle soft-float | 19,267,775 | `0be3fb7aa3aca68dc58d7076b03f2bd7713b48f0fc611b42b7f2aa29473070df` |

The compatible Telegram receiver and Mini App were deployed first. Served
assets matched the reviewed files. KN1811 and KN1810 reached
`installed-verified` with the signed ARM64 and MIPS binaries, respectively.
Both retained their previous release. Xray process identities, native files and
node registries matched their pre-update baselines. Both routers enabled
`allowAlerts` and continued reporting to the authenticated Mini App. The
separate chat-notification settings matched the baselines. Receipt of a
natural live event remains open in [#255](https://github.com/popiposter/xkeen-control/issues/255).

## Historical stable 0.4.32

Signed stable [v0.4.32](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.32)
was published on 2026-12-02 from independently reviewed
[PR #262](https://github.com/popiposter/xkeen-control/pull/262) and exact merged
source `fb1d1debc8b55c753b18d56583591f6e476c4b58`, tree
`3444b0c440f94ff2c969f106f97545d7bb7011e1`, source epoch `1796212260`.
Local FULL passed on exact reviewed HEAD
`1636cc7f64e448a911408587d2ba0038b29bffb8`, which has the same tree.

Protected [run #46875508529](https://github.com/popiposter/xkeen-control/actions/runs/46875508529)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Static ARM64 and MIPS soft-float checks passed. The published MIPS
binary reported the exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,711,840 | `0af1057b0b677d3259c391ce49e07d430f8ba77e9ed7db6447fb2fe4674e19e5` |
| linux/mipsle soft-float | 19,267,775 | `c6c5c39e2bcdb92a591b92b6b7e5af9f811eef359def53a3fdaf59d4faade048` |

The compatible Telegram receiver and Mini App were deployed first. Served
assets matched the reviewed files. KN1810 and KN1811 reached
`installed-verified` with the signed MIPS and ARM64 binaries, respectively.
Both retained their previous release. Their Xray processes, native configuration,
node registries and fleet authority matched their pre-update snapshots. After
installation the authenticated Mini App showed fresh read-only snapshots and
six available pool nodes on each router. The named ranking is covered with
synthetic results. A live named result remains open in
[#255](https://github.com/popiposter/xkeen-control/issues/255).

## Historical stable 0.4.31

Signed stable [v0.4.31](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.31)
was published on 2026-12-01 from independently reviewed
[PR #260](https://github.com/popiposter/xkeen-control/pull/260) and exact merged
source `33db9bc196bccb290baab1301b8f6162a6d726da`, tree
`b24113c09a756b73dc6493ba4e3f554d8d43610e`, source epoch `1796130407`.
Local FULL passed on the reviewed PR HEAD
`637be39365095cfd08c8906e6fd3d46fa0cc5852`, which has the same tree.

Protected [run #46653330561](https://github.com/popiposter/xkeen-control/actions/runs/46653330561)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Static ARM64 and MIPS soft-float checks passed. The published MIPS
binary reported the exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,711,840 | `3de0b03e48d1033089d5d2531e1f1731f12b740ab9c3594107eb087d62c97e6c` |
| linux/mipsle soft-float | 19,267,775 | `e6554fdeeb706cdbb3a2486809fc750936be40ce5a71ef3d7afdae04c3402b60` |

The operator's Telegram project received the compatible snapshot handler and
Mini App before the router update. Served assets match the reviewed files, and
the authenticated Mini App displayed real pre-upgrade KN1811 health and latency.
KN1811 reached `installed-verified` with the published ARM64 hash. The running
Xray process, native configuration, node registry and fleet authority matched
the pre-update snapshot. In a fresh read-only snapshot, the authenticated Mini
App showed names, countries and latency for all six available nodes and
highlighted the node selected by Xray. [#255](https://github.com/popiposter/xkeen-control/issues/255)
tracks the second physical router and the separately bounded measure-only run.

## Historical stable 0.4.30

Signed stable [v0.4.30](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.30)
was published on 2026-12-01 from independently reviewed
[PR #258](https://github.com/popiposter/xkeen-control/pull/258) and exact merged
source `7f5e4559ce3af86a3cafd410e8e826c2b13eb4cf`, tree
`c6b2f06d3df8bf3a65f0aca9de8ba56f3c5cd5bd`, source epoch `1796127589`.
Local FULL passed on the reviewed PR HEAD
`a25c261451807ddbf4514aa2113e8e6d882ac10a`, which has the same tree.

Protected [run #46645096908](https://github.com/popiposter/xkeen-control/actions/runs/46645096908)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Static ARM64 and MIPS soft-float checks passed. The published MIPS
binary reported the exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,711,840 | `e27a9538f0e6a542b9a984e70321fd75b3140de56f045279a276ce8c5b1eaba8` |
| linux/mipsle soft-float | 19,267,775 | `bf1e4b43357d4348ef5635dd563f06940cbdcf5125795c7baed3af7f899e84de` |

On 2026-12-01, KN1811 reached `installed-verified` with the published ARM64
hash. The running Xray process, native configuration, node registry and fleet
authority matched the pre-update snapshot. The fleet agent established the
runtime Bot API rule and delivered two fresh read-only snapshots. The
authenticated Mini App showed KN1811 online with Xray running and all six pool
nodes available. [#255](https://github.com/popiposter/xkeen-control/issues/255)
tracks the second physical router and the separately bounded measure-only run.

## Historical stable 0.4.29

Signed stable [v0.4.29](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.29)
was published on 2026-12-01 from independently reviewed
[PR #256](https://github.com/popiposter/xkeen-control/pull/256) and exact merged
source `8776f212e7c26454828da0c3ba5281f372f1d617`, tree
`800e63e0264d85b0a1ae96db059f7f0ae79a37d0`, source epoch `1796124303`.
Local FULL passed on the reviewed PR HEAD
`e46710c5c2f8a8efb0df78d81f1f0bf93b7fa4b9`, which has the same tree.

Protected [run #46636322151](https://github.com/popiposter/xkeen-control/actions/runs/46636322151)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Static ARM64 and MIPS soft-float checks passed. The published MIPS
binary reported the exact stable version and source under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,711,840 | `f798ee9f155a2bd1fd04c4d8b9317a4fea7061f4f47e8d0d463ea831ac4ea8f3` |
| linux/mipsle soft-float | 19,267,775 | `0bf8c2abc7c6306a9ab876d8bfad480d08fe3e8ffc95ea71131d93ab214dd4e5` |

On 2026-12-01, KN1811 reached `installed-verified` with the published ARM64
hash. The running Xray process, native configuration and private node registry
matched the pre-update snapshot. The Telegram Mini App opened with the KN1811
pairing and showed that it was awaiting the first snapshot. Telegram Bot API
requests from the router timed out on both the direct path and the existing
local Xray proxy. [#255](https://github.com/popiposter/xkeen-control/issues/255)
tracks two-router monitoring and the separately bounded measure-only test.

## Historical stable 0.4.28

Signed stable [v0.4.28](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.28)
was published on 2026-11-28 from independently reviewed
[PR #253](https://github.com/popiposter/xkeen-control/pull/253) and exact merged
source `bb2b9ca8a7f3b0900c080511f8585af3bc85552f`, tree
`5b0214d9f00f1a8ccaedfaa97f746e6787213f96`, source epoch `1795859866`.
Local FULL passed on the reviewed PR HEAD
`3af26d6510bd29cc7898ea372c818e638f4b977b`, which has the same tree.

Protected [run #46132895359](https://github.com/popiposter/xkeen-control/actions/runs/46132895359)
passed hosted qualification and signed publication. Ten fresh public downloads
passed both pinned-key signatures, both signed asset inventories and all nine
checksums. Both manifests match the released source and platform tuple.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `bdbe0ed18418135c5542585930876c2496858b90487c7c900a1e668c83a9707d` |
| linux/mipsle soft-float | 19,202,239 | `1c46972b71d6d68600793d20092a67a46c135e982f21ffea820447b034ee26be` |

[#252](https://github.com/popiposter/xkeen-control/issues/252) gives validated
standard FinalMask precedence in dual-format profiles. On 2026-11-29 the
KN1811 panel reached `installed-verified` with the published ARM64 hash.
The approved refresh saved the second fallback and validated the full native
candidate. A repeat preview found no changes. Routing and Observatory files
were preserved. The four remaining observed pool members, panel health, LAN
DNS and HTTPS were verified. MIPS hardware installation was not exercised.

## Historical stable 0.4.27

Signed [v0.4.27](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.27)
added support for legacy-only fragment links in
[#250](https://github.com/popiposter/xkeen-control/issues/250). Protected
[run #46131879535](https://github.com/popiposter/xkeen-control/actions/runs/46131879535)
published exact source `b3b93b504182ca0601edc2590a45ee8a596b938c`.
Both pinned signatures and the public asset checksums were verified.
The version was not installed on KN1811 after read-only parsing found the
remaining dual-format rejection.

## Historical stable 0.4.26

Signed stable [v0.4.26](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.26)
was published on 2026-11-28 from independently reviewed
[PR #248](https://github.com/popiposter/xkeen-control/pull/248) and exact merged
source `f223bc26ea1cb874d781e11783fd7fd0d2c0853a`, tree
`3eff1200ad116cf1187a593bd4131756dc7e3df9`, source epoch `1795857497`.
Local FULL passed on the reviewed PR HEAD
`8abac83507cb8b454db8584bc70970ecd8a503f6`, which has the same tree.

Protected [run #46129858274](https://github.com/popiposter/xkeen-control/actions/runs/46129858274)
passed hosted qualification and signed publication. Ten fresh unauthenticated
downloads passed both pinned-key signatures, the two signed asset inventories
and all nine checksums. The manifests agree on source, version, channel and
source epoch.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `0baad4d6f7d68f3108f9a2e16933f8c06fa2efd0a73f004ed885b6619ef52b86` |
| linux/mipsle soft-float | 19,202,239 | `c388d6aff5608b235b194a6ddb7233ba8f84cde463b28bc3b07b2d78c966b022` |

[#247](https://github.com/popiposter/xkeen-control/issues/247) adds an optional
private fallback URL for manual and automatic subscription refreshes. Signed
installation on KN1811 was verified. The first fallback was saved on this
version with zero node changes. The second was completed on v0.4.28.

## Historical stable 0.4.24

Signed stable [v0.4.24](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.24),
published 2026-11-16 from independently reviewed [PR #237](https://github.com/popiposter/xkeen-control/pull/237)
and exact merged source `e721a1f9abfa7cb027f1a60dedd4c1151ec495de`, tree
`6777c47f91efbe90d94151558a0dc6d4e381552f`, source epoch `1794810936`.

Protected [run #43817905073](https://github.com/popiposter/xkeen-control/actions/runs/43817905073)
passed hosted FULL and signed publication. Fresh unauthenticated downloads
verified exactly ten assets, both pinned-key signatures/manifests, all nine
checksums, equal platform identity and static ARM64/MIPS soft-float binaries.
The independently reviewed PR HEAD `7f14b1fed2e4429d1ceca1b36b037b3e1394a0e6`
has the same tree as the merged source; local exact-HEAD FULL passed.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `734683e3a8a76d9027fc4d3caa35737667657d56e4b30a88d31b99935fc811ec` |
| linux/mipsle soft-float | 19,136,703 | `054640de570f8cfaf928185ad0fc4663554bd73c45b20cd69bea941eeeb2b30f` |

[#235](https://github.com/popiposter/xkeen-control/issues/235) distributes
the measured shortlist, repeat tests and selected pool across subscription
sources. Signed v0.4.24 installation on KN1811 reached `installed-verified`
with the public ARM64 binary hash, healthy panel/Xray/API and unchanged native
routing, Observatory, generated outbounds and private registry hashes
([bounded evidence](https://github.com/popiposter/xkeen-control/issues/238#issuecomment-6909606957)).
The first live source-diverse nightly review is pending. Standby/return behavior
remains [#236](https://github.com/popiposter/xkeen-control/issues/236).

## Historical stable 0.4.12

Signed stable [v0.4.12](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.12), published 2026-10-10T01:23:27Z, from reviewed PR [#196](https://github.com/popiposter/xkeen-control/pull/196) and exact merged source `0079e13e41693a544d4d0fd18365687f91aa5ea6`, tree `574e13de160a4fb2b1170e6b9b5c2c84960c48d7`, source epoch 1791594962.

Protected [run38012559950](https://github.com/popiposter/xkeen-control/actions/runs/38012559950) passed hosted FULL and publication. Independent unauthenticated download verification passed for exactly ten assets, both source-pinned signatures/manifests, hashes/sizes, static ARM64/MIPS soft-float identity and the published MIPS version under emulation. The local `gh run watch` connection ended with an API EOF after publication; direct hosted job readback and independent public verification both passed. No workflow retry occurred.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `cfa92c6aafbc2736661ee6ad298b514c4706ea404ee55bf19d0365ac9989677d` |
| linux/mipsle soft-float | 19,267,775 | `17a39b25eea5fa9fd4061f536ec8873372f16679ead5500cfe8b7d621b416b70` |

[#195](https://github.com/popiposter/xkeen-control/issues/195) checks every member of an existing 2–6-node pool against fresh native evidence before reserving a scheduled review or transferring traffic. Missing, stale or ineligible evidence defers the review with a distinct status and normal retry, avoiding another costly review that cannot safely apply. The final pool decision and automatic Apply policy remain unchanged. Independent exact-HEAD review, local FULL and a disposable synthetic MIPS admission fixture on KN1810 passed before release. The first live signed0.4.11 review had attempted 18/18 selected nodes, obtained 16 valid samples and transferred 37.8 MiB, then correctly retained the five-node pool because incumbents lacked comparable evidence. That review proves bounded live measurement, **not** automatic Apply. Signed0.4.12 installation on KN1810 is independently verified by the exact public binary hash/source, `installed-verified` receipt, healthy panel and preserved Xray/configuration hashes; the next natural automatic review and Apply remain separate acceptance.

## Previous stable 0.4.11

Signed stable [v0.4.11](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.11), published 2026-10-10T00:09:07Z, from independently reviewed source `42404d7a3c29f45e2ab8726936f98632a08f0337`, tree `110f32a01921906f22b953a1752d8be2f44d070f`, source epoch 1791590438.

Protected [run38007239482](https://github.com/popiposter/xkeen-control/actions/runs/38007239482) passed hosted FULL and publication. Independent public verification passed for exactly ten assets, both pinned signatures/manifests, hashes/sizes, static ARM64/MIPS soft-float identity and the published MIPS version under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `bf284b8421f2f606792f8b68407e078c94a518de301613a6ad3aa74b7134b4ef` |
| linux/mipsle soft-float | 19,267,775 | `fa1ed8298e5e909eee56748dc0d4da220e41ed81e38a48a7452a525587d6f30b` |

[PR192](https://github.com/popiposter/xkeen-control/pull/192) delivers [#191](https://github.com/popiposter/xkeen-control/issues/191): when more than 18 nodes meet the native RTT criterion, an automatic MIPS review samples an 18-node subset with a durable rotating share, shows deferred nodes separately and avoids a native restart for unchanged or insufficiently improved pools. Independent exact-source review and local FULL passed. The pure synthetic planner fixture also passed on KN1810 in a guarded pre-release MIPS test binary; it used no live node/config/Apply path. Signed0.4.11 installation on KN1810 passed exact public MIPS SHA/source, panel health and Xray/native-hash preservation readback. Its later live review and retained-pool outcome are recorded under the current release above; automatic Apply remains unproven.

## Previous stable 0.4.10

Signed stable [v0.4.10](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.10), published 2026-10-09T23:08:58Z, from independently reviewed source `2f91286af6738a101daa5b0de1b90deb378bc649`, tree `46d2537955d486ec076904c37bb519e09430bcb2`, source epoch 1791586859.

Protected [run38002356078](https://github.com/popiposter/xkeen-control/actions/runs/38002356078) passed hosted FULL and publication. Fresh unauthenticated downloads verified exactly ten assets, both source-pinned signatures/manifests, hashes/sizes, static ELF/MIPS soft-float identity and the published MIPS version under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `880ee2b15f90566c8e38e330e2d5f84c0d5589108be4ca8e6c58498ec8e92e00` |
| linux/mipsle soft-float | 19,202,239 | `e7cc6820e856ed9035339c26844fd0b0633e47b90be4a3e5a8baefdbfdde4603` |

[PR189](https://github.com/popiposter/xkeen-control/pull/189) delivers [#188](https://github.com/popiposter/xkeen-control/issues/188): bounded sequential MIPS speed comparisons of fresh eligible nodes and automatic application of a complete, sufficiently valid pool. Exact-HEAD local FULL and independent review passed. A separate disposable MIPS test binary ran the synthetic sweep fixtures on KN1810 before release; that proved algorithm execution, not a live sweep. The signed0.4.10 panel is installed on KN1810 with matching binary/source/receipt, healthy panel and preserved Xray/native configuration. Live automatic sweep and Apply acceptance are pending separate observation.

## Previous stable 0.4.9

Signed stable [v0.4.9](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.9), published 2026-10-09T21:28:51Z, from independently reviewed source `771df6c35e303fa8842fb5c76503db62e1eec238`, tree `2190d50526fba595fc0f926d261fc407738fe778`, source epoch 1791580884.

Protected [run37993030915](https://github.com/popiposter/xkeen-control/actions/runs/37993030915) passed hosted FULL and publication. Fresh unauthenticated downloads verified exactly ten assets, both pinned signatures/manifests, sizes/hashes, static ELF identity, MIPS soft-float and emulated version. Earlier run37991358440 failed before checkout because Docker Hub rate-limited the job image; it did not publish a tag or assets and was not replayed. [PR186](https://github.com/popiposter/xkeen-control/pull/186) pins the official Node image through the public ECR mirror; exact source review and local FULL bind `c3600cc8fdf8c8c2accb6df9bb2c9f60ea1cad82`, whose tree matches the released merge.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,580,768 | `60f6b6b451e610009800ce1def4c94ea15de9c00e11025114a3419c02527b88d` |
| linux/mipsle soft-float | 19,071,167 | `f30de1e938541927f31903355b78080f550b1de518745f2a969d2ce0840365ae` |

[PR184](https://github.com/popiposter/xkeen-control/pull/184) fixes the MIPS manual speed test when the kernel omits `pswpout`, preserving fail-closed CPU/memory/swap pressure checks. Exact source review, local FULL and pre-release MIPS hardware telemetry admission passed. Signed0.4.9 installation on KN1810 is independently verified (`installed-verified`, matching binary/source and preserved Xray configuration). One bounded 4 MiB manual test completed all seven stages in 9.602 s without an error; Xray/API remained healthy and cron was restored. This establishes the tested node/path, not all-node throughput or fresh-install acceptance.

The release also includes [PR182](https://github.com/popiposter/xkeen-control/pull/182): fresh setup now uses compact selective routing and ordinary Keenetic DNS without a mosdns install. Existing router DNS retirement is a separate operator action and is not performed by a panel update.

## Previous stable 0.4.8

Signed stable [v0.4.8](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.8), published 2026-10-09T14:40:11Z, from independently reviewed source `6796dbc3e4b914ba89a29ef9019cff9cb1a7f7c3`, tree `95870ad4fb5dadf07df7f3ac0a97708986002a40`, source epoch 1791556209.

Protected [run37945046129](https://github.com/popiposter/xkeen-control/actions/runs/37945046129) passed exact-source hosted FULL and publication. Independent unauthenticated downloads verified all ten assets, both pinned signatures/manifests, hashes/sizes, static ABI and published MIPS soft-float startup under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `0e4805d06e496019f9868690aa00da8fe4c184f906307a9020a6004e12e059ea` |
| linux/mipsle soft-float | 19,202,239 | `99679eaa7892131d42c57ba3f051a463f928212681c8a9f3238b8f3d2fb9ee26` |

[PR177](https://github.com/popiposter/xkeen-control/pull/177) delivers [#176](https://github.com/popiposter/xkeen-control/issues/176): bounded in-process ListRule readiness without extra Xray processes, bounded transport establishment and truthful durable failure classes. Exact source review and local FULL bind `39637508529c03fea609eb2ec08b21705dfbc172`; the released merge tree matches. Later documentation changes do not alter released source.

Signed0.4.8 installation and a new controlled subscription transaction remain **NOTRUN**. Signed0.4.7 installation and its separately verified recovery settlement passed, but a later automatic subscription transaction retained a new previous-branch readiness failure. The source repair and publication do not establish its cause or settle that attempt. Controlled resource/client acceptance remains separate; no failed operation may be replayed.

## Previous stable 0.4.7

Signed stable [v0.4.7](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.7), published 2026-10-09T13:32:11Z, from independently reviewed source `2a92e949031850906eb22ca869fcb14a804b7fd4`, tree `534a5c06ca7bb29fd058a9d5a358ce3c1b4db2b2`, source epoch 1791552177.

Protected [run37936693765](https://github.com/popiposter/xkeen-control/actions/runs/37936693765) passed hosted FULL and publication. Independent unauthenticated downloads verified all ten assets, both pinned signatures/manifests, hashes/sizes, static ABI and published MIPS soft-float startup under emulation.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `fe71f42fcbaea5325bccaad08abe235436da21a33199b52cf9bc50daf6abc472` |
| linux/mipsle soft-float | 19,202,239 | `a67cbf996e7d194c46e09a165a7a221498fb3fdca36bd4e9b72a677ba3b7bef5` |

[PR172](https://github.com/popiposter/xkeen-control/pull/172) delivers #171 branch-specific node transaction proof and durable recovery outcomes. [PR174](https://github.com/popiposter/xkeen-control/pull/174) fixes two asynchronous qualification fixtures without changing production scheduling. Exact source review and local FULL bind `849c0a5b3a75f37a0a96dbe6d957ce69242d3916`; the released merge tree matches. Earlier run37934676894 failed before packaging/publication and remains failed. Later documentation changes do not alter released source.

Signed0.4.7 installation and separately authorized recovery settlement subsequently passed [hardware readback](https://github.com/popiposter/xkeen-control/issues/171#issuecomment-6082322961). A later automatic subscription transaction retained a new previous-branch readiness failure. Old completion evidence cannot settle that marker. Controlled resource/client acceptance remains pending; no failed operation may be replayed.

## Previous stable 0.4.6

Signed stable [v0.4.6](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.6), published 2026-10-09T11:33:07Z, from independently reviewed source `9d1c516cb3744ba7cb4fa4e4585f6e795e51d72e`, tree `762b6bfd56894ab11cce2eedad40edba3c1f4e3f`, source epoch 1791545029.

Protected [run37923703720](https://github.com/popiposter/xkeen-control/actions/runs/37923703720) completed hosted FULL and signing/publication. Independent unauthenticated downloads verified exactly ten assets, both pinned signatures/manifests, all sizes/hashes, nine SHA256SUMS entries, static ABI and published MIPS soft-float startup under qemu.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,646,304 | `59d17e402b54d8ac6aa900f585a529e2b49fc9ad7e25076bf6cb30dc63781f5d` |
| linux/mipsle soft-float | 19,136,703 | `a18701d11107e71d63a31d11e89f56d5a99af5dbe8f3c1693efab5c83780320c` |

[PR169](https://github.com/popiposter/xkeen-control/pull/169) delivers [#168](https://github.com/popiposter/xkeen-control/issues/168): explicit [verify-existing settlement](NODE-RECOVERY.md) without another lifecycle command, durable completion fencing and sanitized failure stages. Independent review/local FULL bind `f09e26614677001c1f232fdeb361d2d757088808`; the released merge tree is identical. Later documentation commits do not change the immutable release source.

Signed0.4.6 installation and its original verify-existing settlement subsequently passed [hardware readback](https://github.com/popiposter/xkeen-control/issues/168#issuecomment-6080313195). A later automatic subscription transaction has a different unresolved marker. Resource/client acceptance remains separate.

## Previous stable 0.4.5

Signed stable [v0.4.5](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.5), published 2026-10-09T10:33:06Z, from independently reviewed source `5cc498f79d337fb723f5ac90fd21f6dcce3f0eeb`, tree `8dd2b8365aec76d3d32a0808a5468bf505cf20d0`, source epoch 1791541537.

Protected [run37917684760](https://github.com/popiposter/xkeen-control/actions/runs/37917684760) completed exact-source hosted FULL and signing/publication. Fresh unauthenticated downloads verified exactly ten public assets with the source-built verifier: pinned Ed25519 key, both signatures/manifests, sizes/hashes, nine SHA256SUMS entries, static ELF/soft-float and the published MIPS version under qemu.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,515,232 | `900dd6f02d3af440f784078b0ed8dde4911675fffa73239b688ca8effff4f69f` |
| linux/mipsle soft-float | 19,136,703 | `fffe6620d38fced79081657feca6d99e8f728ddf5560488d6ef49d25c9161f53` |

[PR166](https://github.com/popiposter/xkeen-control/pull/166) delivers [#165](https://github.com/popiposter/xkeen-control/issues/165): direct flock descriptor checks and the fixed read-only `self-update inspect-capabilities` command. Independent source review and local FULL bind `6c406f1aef8d9c931f24261d1f178feaf35da243`; the released merge tree is identical. Frozen-source review and protected hosted FULL separately bind the released merge SHA. Later documentation commits do not change that source.

Subsequent signed0.4.5 hardware capability checks and installation passed; node recovery failed and retained activation-intent. Controlled resource comparison and independent client/failure acceptance remain incomplete. The failed 0.4.3 update and 0.4.4 preflight refusal remain separate historical evidence below. Publication does not settle an interrupted operation or authorize replay; follow [maintenance delivery and inspection](OPERATIONS.md#durable-update-outcomes-162).

## Installation

Package targets:`linux/arm64` and `linux/mipsle` soft-float with confirmed Entware `mipsel-3.4`/`mipsel-3.4_kn`. For an existing stock XKeen/Xray with Entware, install only the panel. Existing KN1810 preparation and hardware limits are described in [MIPS Keenetic](MIPS-KEENETIC.md):

```sh
xkeen_installer=$(curl -fsSL https://github.com/popiposter/xkeen-control/releases/download/v0.4.24/install.sh) && sh -c "$xkeen_installer"
```

For a genuinely new supported Ultra KN1811/5.01.C.6.0-1, one private IPv4 bridge/one WAN and no host/custom DNS exceptions, use the explicit guided mode:

```sh
xkeen_installer=$(curl -fsSL https://github.com/popiposter/xkeen-control/releases/download/v0.4.24/install.sh) && sh -c "$xkeen_installer" -- --setup
```

It privately imports the source, prepares stock2.1 native components, the panel and compact selective routing with ordinary Keenetic DNS, then assigns HOME last. [Fresh prerequisites, ordering and interrupted setup](FRESH-KEENETIC.md) govern this restricted route; it never patches native code or reinstalls existing components. Other firmware/model/topology support remains unavailable.

Initial panel password is printed once; existing authority is preserved by panel-only installation. Its default listener is loopback8787; guided setup chooses the exact discovered trusted HOME address. No WAN/wildcard listener. See [quick start](QUICKSTART-RU.md).

Existing managed panel updates use the installed binary's pinned-signature self-update path. Installed marker, helper/layout, resources, lifecycle quiescence and exact candidate checks remain mandatory. No supported migration contract from historical appliance generations; no repair by copying individual secret/runtime files.

## Distribution trust

The published ARM64 releases through0.4.0 have exactly:

```text
xkeen-control-linux-arm64
S99xkeen-control
xkeen-control-updater
install.sh
release-manifest.json
release-manifest.sig
SHA256SUMS
```

Published0.4.1 from Issue150/PR151 retains all those names and the
ARM64 schema1 manifest, adding exactly `xkeen-control-linux-mipsle`,
`release-manifest-mipsle.json`, `release-manifest-mipsle.sig` (ten public files).
Each platform has its own signed four-artifact manifest; init/installer/updater
are shared. Both signatures, exact assets and equal version/channel/source/epoch/
compatibility are verified before publication. Existing ARM64 clients retain
their manifest URLs and artifact contract; new MIPS clients use the fixed
suffixed URLs and refuse ARM64 manifests/assets. Global SHA256SUMS covers nine
payload/manifest/signature files. Bootstrap downloads/verifies only its current
platform's six files while validating the complete checksum-name set.
Published0.4.0 remains ARM64-only and immutable. MIPS0.4.1 is panel-only; guided fresh setup capability is not expanded.

Only protected manual Release publishes: explicit version/channel/current-reviewed-main SHA, full read-only build gate, deterministic handoff, source-pinned public-key match, protected signing, verified draft re-download and final main recheck. Signing keys/router credentials never enter build qualification. Actions artifacts/raw main are not install authority. Panel Ed25519 trust does not imply signing of upstream native XKeen/component updates.

Independent host verification builds `cmd/xkeen-release` from exact released source, runs verify-pinned-key, then verify and verify-assets for each published architecture, and `sha256sum -c SHA256SUMS` on fresh downloads of the exact public set. For a dual-platform release this means ten downloads, both signatures/four-artifact manifests, equal source/version/channel/epoch/compatibility and linux/arm64 plus linux/mipsle identity. Bound retrieval to10minutes/128MiB. Historical ARM64 releases through0.4.0 require their seven files. Never bypass signature or manually repair failed publication.

## History

### Stable 0.4.4 publication and preflight refusal

Signed stable [v0.4.4](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.4), published 2026-10-09T09:41:53Z, from independently reviewed source `27daa9abdfec946e150a2bb934f96ddd7aec3125`, tree `ee178ad47d3bb9da3ebf978971063c36c695ce98`, source epoch 1791538428.

Protected [run37912340620](https://github.com/popiposter/xkeen-control/actions/runs/37912340620) completed exact-source hosted FULL and signing/publication. Fresh unauthenticated downloads verified exactly ten public assets with the source-built verifier: pinned Ed25519 key, both signatures/manifests, sizes/hashes, nine SHA256SUMS entries, static ELF/soft-float and the published MIPS version under qemu.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,515,232 | `051208a443148f32339feb230afa62ef20106636072112bd858549d571d17008` |
| linux/mipsle soft-float | 19,071,167 | `1521f54d68fea16c8ffdb95c1f9d0f93a85b3e85ae3ad18075ff592afad09490` |

[PR163](https://github.com/popiposter/xkeen-control/pull/163) delivers [#162](https://github.com/popiposter/xkeen-control/issues/162): durable update receipts, bounded readiness, checked file commits/rollback and verified RAM maintenance delivery for older helpers. Independent source review and local FULL bind `93cd2b617a2b8886d5be015e25feb69d5fe5593a`; the released merge tree is identical. Frozen-source review and protected hosted FULL separately bind the released merge SHA. Later documentation commits do not change that source.

One 0.4.4 KN1810 maintenance attempt refused before reservation, helper launch or payload placement: firmware `/bin/sh -c` dropped the positional arguments used by the Go flock probe. Direct flock and script-file forwarding passed independent diagnosis. Installed signed 0.4.2 and native configuration/runtime remained unchanged; prior panel/cron services were restored. This is a failed preflight, not successful installation, and must not be replayed. #165 addresses the narrow Go probe dependency; no native code or helper/init patches.


### Stable 0.4.3 publication and failed installation

Signed stable [v0.4.3](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.3), published 2026-10-09T08:14:04Z, from independently reviewed source `a98f090b2611f90a450458476383c62defafe966`, tree `1d4ec798795a2dea1db4e03fd0420cf20170da5f`, source epoch 1791533192.

Protected [run37903102185](https://github.com/popiposter/xkeen-control/actions/runs/37903102185) completed exact-source hosted FULL and signing/publication. Fresh unauthenticated downloads verified exactly ten public assets using a verifier built from the released source: pinned Ed25519 key, both signatures/manifests, asset identity/compatibility/size/hash and all nine SHA256SUMS entries. Static ELF/soft-float and published MIPS version startup under qemu passed.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,515,232 | `341f77bed61ab75d9635d00bd0b5daa34cd0c5d61027a11c20eb6017b7f5c501` |
| linux/mipsle soft-float | 19,005,631 | `b100eabd1c87c9e14a6ba9c57e2d8c8ec932b3572ed0bc7f155de49748a53e35` |

[PR159](https://github.com/popiposter/xkeen-control/pull/159) delivers hardware-derived diagnostic budgets, resource pressure cancellation, native benchmark conflict reporting and preservation of native routing criteria. [PR160](https://github.com/popiposter/xkeen-control/pull/160) adds explicit offline recovery of coherent interrupted node transactions, with existing process-lock exclusion and durable no-replay fencing. Both received independent source review and local FULL. Final PR160 qualification binds `16900459f250339a352d9480370ada36e366a4f2`; the merged release tree is identical. Frozen-source review and protected hosted FULL separately bind the released merge SHA. Later documentation commits do not change the immutable release source.

One authorized KN1810 update attempt reached the signed 0.4.3 candidate and then the existing helper rolled back to signed 0.4.2. Installation acceptance **FAILED**; the terminal cause is unknown because the old helper did not retain a durable outcome. Fresh readback confirmed the restored binary and preserved native/configuration state. A transient candidate version is not installation proof. [#162](https://github.com/popiposter/xkeen-control/issues/162) addresses durable outcomes and bounded readiness; do not replay the old update command.

Actual node recovery, controlled resource comparison and independent client/DNS/failure acceptance remain pending. Issues [#157](https://github.com/popiposter/xkeen-control/issues/157) and [#158](https://github.com/popiposter/xkeen-control/issues/158) remain open for hardware acceptance. Publication/emulation does not establish router success.

### Stable 0.4.2 publication record

Signed stable [v0.4.2](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.2), published2026-10-09T06:18:10Z, from independently reviewed source `48c0f11e127edb6c7463c003f235467938ffa958`, tree `5c5e06c19bf956fa757e249f4fe92eaf36657ff1`, source epoch1791525924.

Protected [run37891859918](https://github.com/popiposter/xkeen-control/actions/runs/37891859918) completed exact-source hosted FULL and signing/publication. Fresh unauthenticated download verified the exact ten public assets with a verifier built from the released source: pinned Ed25519 key, both signatures/manifests, complete identity/compatibility/assets and all nine SHA256SUMS entries. Static ELF/soft-float and published MIPS version startup under qemu passed.

| Binary | Bytes | SHA256 |
| --- | ---: | --- |
| linux/arm64 | 16,449,696 | `92910693cc103a17501c36dc3316fa0e2bd8d6732d63daebce452a58991f7eb7` |
| linux/mipsle soft-float | 19,005,631 | `4d21b277b681ad47c262f3c103ca44eb8d09b7d0a5d5924ac60d7a60d0e483fa` |

[PR155](https://github.com/popiposter/xkeen-control/pull/155) adds MIPS120s full validation,125s configured preparation,375s node transactions and narrow150s UI waits. Bootstrap checks stat metadata and jq regex capabilities before placement. Independent source review and local FULL (11 Node tests,108 browser tests, Go/vet/race/helpers/embed/audit0 and both builds/emulation) bind `59bd1798a8bf1c322af059ddbff4a0f2767101ea`; the merged/released tree is identical. Frozen merged-source review and protected hosted FULL separately bind48c0f11. Later documentation commits are not the release source.

Public verification/emulation does not establish signed0.4.2 hardware installation, native validation/Apply, or independent LAN/IPv6/failure acceptance; these remain NOTRUN. Published0.4.1 from `68d7ed356980897fc921001375b24cf2af10b90c` remains immutable; its original [publication evidence](https://github.com/popiposter/xkeen-control/issues/4#issuecomment-6069426076) is separate.


### Earlier releases

Stable v0.3.0:source `8140c9cda51ca9bf703d3a7965f4595f2c69445a`, protected run37239198359 and independent public verification passed. Stable0.3.1 added optional LAN DNS synchronization and build/test fixes: source `6e62d620630f5994b00acb2dfb60cbd690b44bcd`, protected run37427370603 and independent public verification PASS. Stable0.4.0 adds the restricted guided fresh installer. Legacy v0.2.0/D.1 qualification remains historical; [prior detailed release record](archive/RELEASES-before-0.3.1-cleanup.md) retains its separate appliance contract. Immutable released sources never become later documentation HEADs.

Stable [v0.4.0](https://github.com/popiposter/xkeen-control/releases/tag/v0.4.0) was published2026-10-08T20:16:53Z from source `2cda1d36712fa4b4dcf80ef9966358b45323c2d8`, tree `bb978a8e40d78e62a27003636a7626f722b1ba21`, epoch1791490118. Protected [run37837549187](https://github.com/popiposter/xkeen-control/actions/runs/37837549187) completed hosted FULL/signing/publication; independent source-built verification of seven assets passed. ARM64 binary16,384,160bytes SHA256 `6459c41ae72d0f163439a668eddbf8b10569655979a226e29616e04734ae501e`. [Immutable0.4.0 evidence](https://github.com/popiposter/xkeen-control/issues/4#issuecomment-6068324258). Local FULL separately binds PR147 HEAD `bd5d290772e788091c4847c02442e6ca1a308d46`; its tree equals that released tree. Hardware installation/fresh/LAN/IPv6/failure acceptance was not claimed by that publication.
