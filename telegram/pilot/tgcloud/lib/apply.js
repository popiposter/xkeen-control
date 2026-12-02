import { validId } from "./protocol.js";
import { applyInProgress, validQualityEpoch } from "./quality.js";

const confirmationTTL = 120;
const outcomeTTL = 13 * 60;
const terminal = ["applied", "refused", "failed", "inspection-required"];

export function validApplyOffer(value, snapshot) {
  if (!value || Object.keys(value).length !== 2 || !validQualityEpoch(value.ref) ||
      snapshot.poolState !== "resolved" || !Array.isArray(snapshot.pool) || snapshot.pool.length < 1 ||
      snapshot.quality?.state !== "completed" || !Array.isArray(snapshot.quality?.candidates) ||
      !Array.isArray(value.retained) || value.retained.length < 2 ||
      value.retained.length > 6 || value.retained.length !== snapshot.quality.candidates.length) return false;
  const kept = value.retained.filter(Boolean);
  return value.retained.every(index => Number.isInteger(index) && index >= 0 && index <= snapshot.pool.length) &&
    new Set(kept).size === kept.length;
}

export function validApply(value, observedAt) {
  return !!value && Object.keys(value).length === 2 && validId(value.issuedAt) && value.issuedAt <= observedAt + 5 &&
    ["accepted", "unknown", ...terminal].includes(value.state);
}

export function projectedApply(snapshot, request, now) {
  if (!request?.issued_at) return undefined;
  if (terminal.includes(request.state)) return { issuedAt: request.issued_at, state: request.state };
  if (snapshot.qualityEpoch !== request.epoch) return { issuedAt: request.issued_at, state: "unknown" };
  if (snapshot.apply?.issuedAt === request.issued_at &&
      (snapshot.apply.state !== "accepted" || now - request.issued_at <= outcomeTTL)) return snapshot.apply;
  return { issuedAt: request.issued_at, state: request.state !== "unknown" && now - request.issued_at <= confirmationTTL
    ? "requested" : "unknown" };
}

export async function listApplyRequests(db, owner) {
  if (!validId(owner)) return [];
  // The receiver and endpoints can be live before the additive migration.
  // An old sender still needs to see any persisted outcome after that migration.
  const [table] = await db.all("SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'fleet_apply_request'");
  if (!table) return [];
  return db.all(
    `SELECT slot, router_id, agent_id, ranked_at, epoch, issued_at, state FROM fleet_apply_request
     WHERE slot BETWEEN 1 AND 8 AND owner_id = :owner`,
    { ":owner": owner }
  );
}

export async function retainApplyResult(db, slot, pair, snapshot) {
  if (!terminal.includes(snapshot.apply?.state)) return;
  await db.run(
    `UPDATE fleet_apply_request SET state = :state
     WHERE slot = :slot AND router_id = :router AND agent_id = :agent
       AND issued_at = :issued AND epoch = :epoch AND state IN ('claimed', 'sent', 'unknown')`,
    { ":state": snapshot.apply.state, ":slot": slot, ":router": pair.routerId, ":agent": pair.agentBotId,
      ":issued": snapshot.apply.issuedAt, ":epoch": snapshot.qualityEpoch }
  );
}

function eligible(router) {
  return router?.connection === "online" && router.xrayRunning && router.qualityEnabled &&
    router.quality?.state === "completed" && validApplyOffer(router.applyOffer, router) &&
    !applyInProgress(router.apply) && !["requested", "queued", "running"].includes(router.refresh?.state);
}

function paramsFor(pair, slot, router, owner) {
  return { ":slot": slot + 1, ":router": pair.routerId, ":agent": pair.agentBotId, ":owner": owner,
    ":epoch": router.qualityEpoch, ":ranked": router.quality.issuedAt, ":ref": router.applyOffer.ref };
}

function previewNode(node, kept) {
  return { name: node.name ?? "", countryCode: node.countryCode ?? "", kept };
}

export async function previewApply(db, pair, slot, router, owner, ref, now) {
  if (!eligible(router) || router.applyOffer.ref !== ref) return { state: "unavailable" };
  const [{ token }] = await db.all("SELECT lower(hex(randomblob(16))) AS token");
  const expiresAt = now + confirmationTTL;
  const params = { ...paramsFor(pair, slot, router, owner), ":token": token, ":expires": expiresAt };
  const { rowsAffected } = await db.run(
    `INSERT INTO fleet_apply_request (slot, router_id, agent_id, owner_id, epoch, ranked_at, ref, token, expires_at, issued_at, state)
     VALUES (:slot, :router, :agent, :owner, :epoch, :ranked, :ref, :token, :expires, 0, 'preview')
     ON CONFLICT(slot) DO UPDATE SET router_id = excluded.router_id, agent_id = excluded.agent_id,
       owner_id = excluded.owner_id, epoch = excluded.epoch, ranked_at = excluded.ranked_at,
       ref = excluded.ref, token = excluded.token, expires_at = excluded.expires_at, issued_at = 0, state = 'preview'
     WHERE fleet_apply_request.issued_at = 0
       OR fleet_apply_request.router_id <> excluded.router_id OR fleet_apply_request.agent_id <> excluded.agent_id
       OR fleet_apply_request.epoch <> excluded.epoch OR fleet_apply_request.ranked_at <> excluded.ranked_at`,
    params
  );
  if (rowsAffected !== 1) return { state: "unavailable" };
  const kept = router.applyOffer.retained;
  return { state: "preview", routerId: pair.routerId, alias: pair.alias, token, expiresAt,
    before: router.pool.map((node, i) => previewNode(node, kept.includes(i + 1))),
    after: router.quality.candidates.map((node, i) => previewNode(node, kept[i] !== 0)) };
}

export async function confirmApply(db, api, pair, slot, router, owner, token, now) {
  if (!eligible(router)) return { state: "unavailable" };
  const params = { ...paramsFor(pair, slot, router, owner), ":token": token, ":now": now };
  // The pending token and current snapshots are checked in the same statement.
  // An old browser, a newer ranked run or a different pair cannot claim it.
  const { rowsAffected } = await db.run(
    `UPDATE fleet_apply_request SET state = 'claimed', issued_at = :now, token = ''
     WHERE slot = :slot AND router_id = :router AND agent_id = :agent AND owner_id = :owner
       AND epoch = :epoch AND ranked_at = :ranked AND ref = :ref AND token = :token
       AND issued_at = 0 AND state = 'preview' AND expires_at > :now
       AND EXISTS (SELECT 1 FROM fleet_snapshot WHERE slot = :slot AND router_id = :router AND agent_id = :agent
         AND observed_at >= :now - 120 AND received_at >= :now - 180
         AND json_extract(body, '$.qualityEpoch') = :epoch AND json_extract(body, '$.applyOffer.ref') = :ref)
       AND EXISTS (SELECT 1 FROM fleet_request WHERE slot = :slot AND router_id = :router AND agent_id = :agent
         AND epoch = :epoch AND issued_at = :ranked)`,
    params
  );
  if (rowsAffected !== 1) return { state: "unavailable" };
  let state = "sent";
  try {
    const sent = await api.sendMessage({ chat_id: pair.agentBotId, text: "xkeen-pool-apply-v1:" +
      JSON.stringify({ routerId: pair.routerId, issuedAt: now, epoch: router.qualityEpoch, ref: router.applyOffer.ref }) });
    if (sent.chat?.type !== "private" || sent.chat.id !== pair.agentBotId) state = "unknown";
  } catch {
    state = "unknown";
  }
  await db.run(
    `UPDATE fleet_apply_request SET state = :state WHERE slot = :slot AND router_id = :router AND agent_id = :agent
       AND issued_at = :now AND epoch = :epoch AND state = 'claimed'`,
    { ":state": state, ":slot": slot + 1, ":router": pair.routerId, ":agent": pair.agentBotId,
      ":now": now, ":epoch": router.qualityEpoch }
  );
  return { state: state === "sent" ? "requested" : state, issuedAt: now };
}
