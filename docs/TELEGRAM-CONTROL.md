# Telegram control

The panel runs one optional Telegram long-poll receiver alongside outbound
notifications. Bot control is off by default. Configure the bot token and chat
in System → Notifications, then explicitly enable control for one numeric Telegram user
ID. Notifications and control have separate switches. Replacing credentials
disables control. Credentials and the user/chat allowlist stay in the root-only
notification authority and are excluded from portable backups.

The router's own traffic usually bypasses Xray, and the Bot API is often
blocked there. Before every Bot API request the panel makes sure Xray holds one
runtime routing rule, `xkeen-control-notify`: exactly `api.telegram.org` from
the loopback `probe` HTTP inbound to the `bal-proxy` balancer. It then sends
through `127.0.0.1:10808`, so the request leaves through the node pool; TLS is
still verified for api.telegram.org. An Xray restart drops runtime rules. The
next request restores the rule once the probe inbound is available. If an
earlier measurement rule shadows the Telegram rule or the route cannot be
confirmed through the Xray API, the request goes direct. The rule is encoded for
both Xray domain layouts (before and after v26.9's geodata `DomainRule`).

| Command | Behavior |
| --- | --- |
| `/help` | Show the fixed command list. |
| `/status` | Read local engine observations; no native command or tunnel probe. |
| `/start`, `/stop`, `/restart` | Call the corresponding installed XKeen command. |
| `/update_xkeen`, `/update_xray`, `/update_geodata` | Call native `-uk`, `-ux auto`, `-ug`. |
| `/refresh` | Queue enabled subscriptions on the existing bounded refresher. |

Commands take no arguments. Only fresh ordinary messages from the configured
user in the configured chat are accepted (120-second TTL). Forwarded messages,
anonymous senders, bots, edited messages and other command text are ignored.
Startup/credential changes discard queued commands using a nonblocking backlog
read before normal long polling. The [Telegram Bot API](https://core.telegram.org/bots/api#getupdates)
offset then advances in RAM and resets after an idle freshness window, so a new
random update-ID sequence cannot remain hidden by an old offset. One bounded
persistent update ID/message-date watermark is written
**before** dispatch: after a crash a command can be lost, but is not replayed.
A lower sequence is accepted only after every command in the old watermark
window has expired; this handles Telegram's random IDs after a week of silence.
Changing/clearing the allowlist invalidates an in-flight poll.

Native commands use the same panel operation lease and job executor. Saved
pending config changes refuse remote native actions; use the config editor to
apply or discard them first. The subscription refresher retains its existing
pending-config guard. External native CLI/cron remain independent writers.

Replies are closed safe status/acceptance messages. They contain no native output,
config, node credentials, URLs or infrastructure details. Acceptance does not
prove completion or VPN reachability. Inspect the job in the authenticated panel:
local operators may view its private console, answer conditional native update
prompts, interrupt it or inspect an unknown outcome. Telegram cannot answer
prompts or submit arbitrary shell/config input. An unknown job is never replayed.

Qualification uses synthetic provider fixtures, real local native-process fixtures
and mocked browser APIs. Live bot acceptance requires an operator-configured
private token/user/chat; no message is sent merely by visiting settings.

## Mini App subscription refresh

The private fleet Mini App supports a confirmed subscription refresh on one
selected router. Enable it per router with `allowSubscriptionRefresh` in the
protected fleet settings after deploying the compatible Serverless receiver
and installing v0.4.34 or later. The panel checks the pinned fleet identities,
request freshness and its durable receipt before admitting one pass through
enabled subscriptions. The Mini App displays aggregate counts for that run.

A Mini App run can save registry changes when the rendered Xray configuration
stays equivalent. Changes to Xray configuration require review and application
in the panel. The remote action leaves the automatic subscription schedule
unchanged. See the [pilot deployment and rollback guide](../telegram/pilot/README.md#обновление-подписок).

## Mini App subscription editor

The private fleet Mini App can add or edit subscriptions, including an optional
fallback, without opening the panel. This separately opted-in operation uses an
independently enrolled router public key and carries only ciphertext across
Telegram. The panel engine uses its usual fetcher, preview, confirmation and
transaction. Existing source URLs are never returned. A change to generated
outbounds can restart Xray after explicit confirmation. Read
[editor setup and rollback](../telegram/pilot/README.md#добавление-и-редактирование-в-mini-app).

## Mini App pool apply

The private fleet Mini App can preview and apply the latest eligible tracked
speed-test recommendation for one router. Both `allowQualityTest` and
`allowPoolApply` are required on that router. The preview identifies the router,
both ordered pools and membership changes. Confirming consumes a short-lived
token and may briefly interrupt traffic during the native Xray restart.

The router matches the exact recommendation and rechecks local authorisation,
current files and runtime, pending state, manual override and the inspection
fence. The existing editor and native job own the joint routing and Observatory
apply. The Mini App reports success after independent file and runtime readback.
The same paired operator can see the outcome after either capability is disabled.
An uncertain result requires inspection through separate management access.
See the [pilot deployment and rollback guide](../telegram/pilot/README.md#применение-пула-из-рейтинга).
