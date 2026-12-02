import { validRouterId } from "./fleet.js";
import { fresh, privateMessage, stripUnsafeNodeIdentity, utf8Length, validId } from "./protocol.js";

const commandPrefix = "xkeen-subscription-editor-v1:";
export const subscriptionEditorReportPrefix = "xkeen-subscription-editor-report-v1:";
const protectedHeader = "eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0";
const reportLimit = 3584;
const fragmentLimit = 3400;
const envelopeLimit = 6656;
const previewTTL = 180;
const settlementTTL = 13 * 60;
const seenLimit = 8;
const nodeCountLimit = 256;
const previewOutcomes = ["preview", "noop", "failed", "refused"];
const confirmOutcomes = ["accepted", "saved", "failed", "inspection-required", "refused"];

function exact(value, fields) {
  return value !== null && typeof value === "object" && !Array.isArray(value) &&
    Object.keys(value).length === fields.length && fields.every(field => Object.hasOwn(value, field));
}

function hex32(value) {
  return typeof value === "string" && value.length === 32 && /^[0-9a-f]{32}$/.test(value);
}

function absoluteExpiry(value, now) {
  return validId(value) && value > now && value <= now + previewTTL;
}

function base64url(value) {
  if (!value || /[^A-Za-z0-9_-]/.test(value)) return false;
  const tail = value.at(-1);
  switch (value.length % 4) {
    case 0: return true;
    case 2: return "AQgw".includes(tail);
    case 3: return "AEIMQUYcgkosw048".includes(tail);
    default: return false;
  }
}

function validEnvelope(value) {
  if (typeof value !== "string" || value.length > envelopeLimit) return false;
  const fields = value.split(".");
  if (fields.length !== 5) return false;
  const [header, key, iv, ciphertext, tag] = fields;
  return header === protectedHeader && key.length === 342 && iv.length === 16 &&
    ciphertext.length <= 6144 && tag.length === 22 && fields.slice(1).every(base64url);
}

export function validSubscriptionEditorInput(input, now) {
  if (!validRouterId(input?.routerId)) return false;
  const root = ["routerId", "action"];
  if (input.action === "status") return exact(input, root);
  if (!hex32(input.requestId)) return false;
  root.push("requestId");
  if (input.action === "cancel") return exact(input, root);
  if (!hex32(input.epoch) || !absoluteExpiry(input.expiresAt, now)) return false;
  root.push("epoch", "expiresAt");
  if (input.action === "preview") return exact(input, [...root, "envelope"]) && validEnvelope(input.envelope);
  return input.action === "confirm" && exact(input, [...root, "ref", "acceptMissing"]) &&
    hex32(input.ref) && typeof input.acceptMissing === "boolean";
}

function validResult(value, observedAt) {
  if (!hex32(value?.requestId)) return false;
  const fields = ["requestId", "state"];
  if (value.state !== "preview") {
    return exact(value, fields) && (previewOutcomes.includes(value.state) || confirmOutcomes.includes(value.state));
  }
  const counts = ["added", "updated", "removed"];
  return exact(value, [...fields, "ref", "expiresAt", ...counts, "runtimeChanged"]) &&
    hex32(value.ref) && validId(value.expiresAt) && value.expiresAt <= observedAt + previewTTL &&
    counts.every(field => Number.isInteger(value[field]) && value[field] >= 0 && value[field] <= nodeCountLimit) &&
    typeof value.runtimeChanged === "boolean";
}

function parseReport(message, pair, now) {
  if (!validId(message.message_id) || !privateMessage(message, pair.agentBotId, true, now) ||
      typeof message.text !== "string" || !message.text.startsWith(subscriptionEditorReportPrefix)) return null;
  if (message.text.length > reportLimit) return null;
  const raw = message.text.slice(subscriptionEditorReportPrefix.length);
  let report;
  try {
    if (utf8Length(message.text) > reportLimit) return null;
    report = JSON.parse(raw);
  } catch {
    return null;
  }
  const fields = ["routerId", "observedAt", "epoch", "fingerprint", "subscriptions"];
  if (Object.hasOwn(report ?? {}, "result")) {
    if (!validResult(report.result, report.observedAt)) return null;
    fields.push("result");
  }
  const json = JSON.stringify(report);
  const goJSON = json.replace(/[<>&\u2028\u2029]/g, character =>
    "\\u" + character.charCodeAt(0).toString(16).padStart(4, "0"));
  if (!exact(report, fields) || (json !== raw && goJSON !== raw) || report.routerId !== pair.routerId ||
      !fresh(report.observedAt, now) || report.observedAt > message.date + 5 || !hex32(report.epoch) ||
      typeof report.fingerprint !== "string" || report.fingerprint.length !== 64 ||
      !/^[0-9a-f]{64}$/.test(report.fingerprint) || !Array.isArray(report.subscriptions) ||
      report.subscriptions.length > 32) return null;
  const ids = new Set();
  for (const row of report.subscriptions) {
    if (!Array.isArray(row) || row.length !== 3) return null;
    const [id, name, hasFallback] = row;
    if (typeof id !== "string" || id.length < 8 || id.length > 64 || !/^[a-z0-9][a-z0-9_-]{7,63}$/.test(id) ||
        ids.has(id) || typeof name !== "string" || typeof hasFallback !== "boolean") return null;
    ids.add(id);
    const identity = { name };
    stripUnsafeNodeIdentity(identity);
    row[1] = identity.name && utf8Length(name) <= 48 ? name : "";
  }
  return report;
}

async function migrated(db) {
  const [table] = await db.all("SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'fleet_subscription_editor'");
  return !!table;
}

function binding(pair, slot, owner) {
  return { ":slot": slot + 1, ":router": pair.routerId, ":agent": pair.agentBotId, ":owner": owner };
}

const bound = "slot = :slot AND router_id = :router AND agent_id = :agent AND owner_id = :owner";
const online = "observed_at >= :now - 120 AND received_at >= :now - 180";

async function receive(db, pair, slot, owner, message, report, now) {
  // The inventory and matching request result advance together. An old bot, owner,
  // epoch or encryption identity cannot settle a new claim in the same slot.
  const same = `editor.router_id = excluded.router_id AND editor.agent_id = excluded.agent_id
    AND editor.owner_id = excluded.owner_id AND editor.epoch = excluded.epoch
    AND editor.fingerprint = excluded.fingerprint`;
  const result = report.result;
  const isPreview = previewOutcomes.includes(result?.state);
  const isConfirm = confirmOutcomes.includes(result?.state);
  await db.run(
    `INSERT INTO fleet_subscription_editor AS editor
       (slot, router_id, agent_id, owner_id, observed_at, received_at, message_id, epoch, fingerprint, inventory)
     VALUES (:slot, :router, :agent, :owner, :observed, :now, :message, :epoch, :fingerprint, :inventory)
     ON CONFLICT(slot) DO UPDATE SET
       router_id = excluded.router_id, agent_id = excluded.agent_id, owner_id = excluded.owner_id,
       observed_at = excluded.observed_at, received_at = excluded.received_at, message_id = excluded.message_id,
       epoch = excluded.epoch, fingerprint = excluded.fingerprint, inventory = excluded.inventory,
       seen = CASE WHEN ${same} THEN editor.seen ELSE '[]' END,
       request_id = CASE WHEN ${same} THEN editor.request_id END,
       request_expires_at = CASE WHEN ${same} THEN editor.request_expires_at END,
       confirm_issued_at = CASE WHEN ${same} THEN editor.confirm_issued_at END,
       phase = CASE WHEN ${same} THEN editor.phase END,
       result = CASE
         WHEN NOT (${same}) THEN NULL
         WHEN editor.request_id = :request AND (
           (:preview = 1 AND editor.phase IN ('preview-claimed', 'preview-sent', 'preview-unknown')
             AND editor.result IS NULL AND :observed <= editor.request_expires_at
             AND (:previewExpiry IS NULL OR :previewExpiry > :now))
           OR (:confirm = 1 AND editor.phase IN ('confirm-claimed', 'confirm-sent', 'confirm-unknown')
             AND (editor.result IS NULL OR json_extract(editor.result, '$.state') = 'accepted')
             AND editor.confirm_issued_at >= :now - ${settlementTTL}
             AND editor.confirm_issued_at <= :observed + 5)
         ) THEN :result
         ELSE editor.result END
     WHERE editor.router_id <> excluded.router_id OR editor.agent_id <> excluded.agent_id
       OR (editor.message_id < excluded.message_id AND editor.observed_at <= excluded.observed_at)`,
    { ...binding(pair, slot, owner), ":now": now, ":observed": report.observedAt, ":message": message.message_id,
      ":epoch": report.epoch, ":fingerprint": report.fingerprint, ":inventory": JSON.stringify(report.subscriptions),
      ":request": result?.requestId ?? null, ":result": result ? JSON.stringify(result) : null,
      ":preview": Number(isPreview), ":previewExpiry": result?.expiresAt ?? null, ":confirm": Number(isConfirm) }
  );
}

async function current(db, params, now) {
  const [row] = await db.all(
    `SELECT * FROM fleet_subscription_editor WHERE ${bound} AND ${online}`, { ...params, ":now": now }
  );
  return row;
}

function projectedResult(row, now) {
  if (!row.request_id) return undefined;
  const waiting = state => ({ requestId: row.request_id, state });
  const result = row.result ? JSON.parse(row.result) : null;
  if (result?.state === "preview") return result.expiresAt > now ? result : waiting("expired");
  if (result?.state === "accepted" && row.confirm_issued_at < now - settlementTTL) return waiting("unknown");
  if (result) return result;
  if (row.phase?.startsWith("confirm-")) {
    return waiting(row.phase === "confirm-unknown" || row.confirm_issued_at < now - settlementTTL ? "unknown" : "requested");
  }
  if (row.request_expires_at <= now) return waiting("expired");
  return waiting(row.phase === "preview-unknown" ? "unknown" : "requested");
}

function ready(row, now) {
  if (!row) return { state: "unavailable" };
  const subscriptions = JSON.parse(row.inventory).map(([id, name, hasFallback]) => ({ id, name, hasFallback }));
  return { state: "ready", routerId: row.router_id, epoch: row.epoch, fingerprint: row.fingerprint,
    subscriptions, result: projectedResult(row, now) };
}

async function cancel(db, params, requestId, now) {
  const { rowsAffected } = await db.run(
    `UPDATE fleet_subscription_editor SET request_id = NULL, request_expires_at = NULL, phase = NULL, result = NULL
     WHERE ${bound} AND request_id = :request AND phase IN ('preview-claimed', 'preview-sent', 'preview-unknown')
       AND (result IS NULL OR json_extract(result, '$.state') = 'preview')`,
    { ...params, ":request": requestId }
  );
  if (rowsAffected === 1) return { state: "cancelled", requestId };
  return ready(await current(db, params, now), now);
}

async function claimPreview(db, params, input, now) {
  const { rowsAffected } = await db.run(
    `UPDATE fleet_subscription_editor SET request_id = :request, request_expires_at = :expires,
       phase = 'preview-claimed', result = NULL, confirm_issued_at = NULL,
       seen = json_insert((
         SELECT json_group_array(json(value)) FROM json_each(seen) WHERE json_extract(value, '$[1]') > :now
       ), '$[#]', json_array(:request, :expires))
     WHERE ${bound} AND ${online} AND epoch = :epoch
       AND (phase IS NULL OR
         (phase IN ('preview-claimed', 'preview-sent', 'preview-unknown') AND (
           (result IS NULL AND request_expires_at <= :now) OR json_extract(result, '$.state') IN ('noop', 'failed', 'refused')
           OR (json_extract(result, '$.state') = 'preview' AND json_extract(result, '$.expiresAt') <= :now)
         )) OR (phase IN ('confirm-claimed', 'confirm-sent', 'confirm-unknown') AND (
           confirm_issued_at < :now - ${settlementTTL}
           OR json_extract(result, '$.state') IN ('saved', 'failed', 'inspection-required', 'refused')
         )))
       AND NOT EXISTS (SELECT 1 FROM json_each(seen)
         WHERE json_extract(value, '$[0]') = :request AND json_extract(value, '$[1]') > :now)
       AND (SELECT count(*) FROM json_each(seen) WHERE json_extract(value, '$[1]') > :now) < ${seenLimit}`,
    { ...params, ":request": input.requestId, ":epoch": input.epoch, ":expires": input.expiresAt, ":now": now }
  );
  return rowsAffected === 1;
}

async function claimConfirm(db, params, input, now) {
  const { rowsAffected } = await db.run(
    `UPDATE fleet_subscription_editor SET phase = 'confirm-claimed', confirm_issued_at = :now, result = NULL
     WHERE ${bound} AND ${online} AND epoch = :epoch AND request_id = :request
       AND phase IN ('preview-claimed', 'preview-sent', 'preview-unknown')
       AND json_extract(result, '$.state') = 'preview' AND json_extract(result, '$.ref') = :ref
       AND json_extract(result, '$.expiresAt') = :expires AND :expires > :now
       AND (:acceptMissing = 1 OR json_extract(result, '$.removed') = 0)`,
    { ...params, ":request": input.requestId, ":epoch": input.epoch, ":expires": input.expiresAt,
      ":ref": input.ref, ":acceptMissing": Number(input.acceptMissing), ":now": now }
  );
  return rowsAffected === 1;
}

function messages(input, now) {
  const { routerId, action, requestId, epoch, expiresAt } = input;
  const common = { routerId, action, requestId, epoch, expiresAt, issuedAt: now };
  if (action === "confirm") return [{ ...common, ref: input.ref, acceptMissing: input.acceptMissing }];
  const payloads = [input.envelope.slice(0, fragmentLimit)];
  if (input.envelope.length > fragmentLimit) payloads.push(input.envelope.slice(fragmentLimit));
  return payloads.map((payload, index) => ({ ...common, part: index + 1, parts: payloads.length, payload }));
}

async function dispatch(db, api, pair, params, input, now) {
  const phase = input.action + "-claimed";
  const scope = { ...params, ":request": input.requestId, ":epoch": input.epoch, ":phase": phase };
  const claimed = `${bound} AND request_id = :request AND epoch = :epoch AND phase = :phase`;
  let outcome = "sent";
  for (const message of messages(input, now)) {
    // Cancel/rotation can stop the unsent remainder. A send in flight may have
    // arrived even if the request times out, so the relay cannot retry it.
    const [row] = await db.all(`SELECT 1 FROM fleet_subscription_editor WHERE ${claimed}`, scope);
    if (!row) return { state: "unavailable" };
    try {
      const sent = await api.sendMessage({ chat_id: pair.agentBotId, text: commandPrefix + JSON.stringify(message) });
      if (sent?.chat?.type === "private" && sent.chat.id === pair.agentBotId) continue;
    } catch {
      // Transport failures expose no response data and do not release the claim.
    }
    outcome = "unknown";
    break;
  }
  const { rowsAffected } = await db.run(
    `UPDATE fleet_subscription_editor SET phase = :next WHERE ${claimed}`,
    { ...scope, ":next": input.action + "-" + outcome }
  );
  return rowsAffected === 1
    ? { state: outcome === "sent" ? "requested" : "unknown", requestId: input.requestId }
    : { state: "unavailable" };
}

export function subscriptionEditorStore(db, pairings = [], owner) {
  return {
    async receive(message, now) {
      const slot = pairings.findIndex(pair => pair.agentBotId === message?.from?.id);
      if (slot < 0 || slot >= 8 || !validId(owner)) return;
      const pair = pairings[slot];
      const report = parseReport(message, pair, now);
      if (report && await migrated(db)) await receive(db, pair, slot, owner, message, report, now);
    },
    async request(api, input, now) {
      if (!validId(owner) || !validSubscriptionEditorInput(input, now)) return { state: "unavailable" };
      const slot = pairings.findIndex(pair => pair.routerId === input.routerId);
      if (slot < 0 || slot >= 8 || !await migrated(db)) return { state: "unavailable" };
      const pair = pairings[slot];
      const params = binding(pair, slot, owner);
      if (input.action === "status") return ready(await current(db, params, now), now);
      if (input.action === "cancel") return cancel(db, params, input.requestId, now);
      const claimed = input.action === "preview"
        ? await claimPreview(db, params, input, now)
        : await claimConfirm(db, params, input, now);
      return claimed ? dispatch(db, api, pair, params, input, now) : { state: "unavailable" };
    }
  };
}
