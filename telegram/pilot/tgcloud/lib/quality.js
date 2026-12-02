import { validId } from "./protocol.js";

const requestTTL = 120;

export function applyInProgress(status) {
  return ["requested", "accepted"].includes(status?.state);
}

export function validQualityEpoch(epoch) {
  return typeof epoch === "string" && epoch.length === 32 && /^[a-f0-9]{32}$/.test(epoch);
}

export function validQuality(value, observedAt) {
  const expected = ["issuedAt", "state", "eligible", "probed", "measured", "candidates"];
  if (value && Object.hasOwn(value, "finishedAt")) {
    if (!["completed", "failed"].includes(value.state) || !validId(value.finishedAt) ||
        value.finishedAt < value.issuedAt - 5 || value.finishedAt > observedAt + 5) return false;
    expected.push("finishedAt");
  }
  if (!value || typeof value !== "object" || Object.keys(value).length !== expected.length ||
      !expected.every(key => Object.hasOwn(value, key)) || !validId(value.issuedAt) ||
      value.issuedAt > observedAt + 5 || !["rtt", "speed", "completed", "failed", "refused", "unknown"].includes(value.state) ||
      ![value.eligible, value.probed, value.measured].every(count => Number.isInteger(count) && count >= 0 && count <= 8192) ||
      value.probed > value.eligible || value.measured > value.probed ||
      !Array.isArray(value.candidates) || value.candidates.length > 6 ||
      (value.state !== "completed" && value.candidates.length > 0)) return false;
  return value.candidates.every(candidate => candidate && typeof candidate === "object" && !Array.isArray(candidate) &&
    Object.entries(candidate).every(([key, metric]) => key === "name" || key === "countryCode" ||
      (Number.isFinite(metric) && metric > 0 &&
      ((key === "rttMs" && Number.isInteger(metric) && metric <= 60_000) ||
       ((key === "downloadMbps" || key === "uploadMbps") && metric <= 100_000)))));
}

export function projectedQuality(snapshot, request, now) {
  if (!snapshot.qualityEnabled || !validQualityEpoch(snapshot.qualityEpoch) || !request) return undefined;
  if (request.epoch !== snapshot.qualityEpoch) return { issuedAt: request.issued_at, state: "unknown" };
  if (snapshot.quality?.issuedAt === request.issued_at) return snapshot.quality;
  return {
    issuedAt: request.issued_at,
    state: request.state !== "unknown" && now - request.issued_at <= requestTTL ? "requested" : "unknown"
  };
}

export async function requestQuality(db, api, pairings, view, routerId, now) {
  const slot = pairings.findIndex(pairing => pairing.routerId === routerId);
  const router = view.find(router => router.routerId === routerId);
  if (slot < 0 || !router?.qualityEnabled || !validQualityEpoch(router.qualityEpoch) ||
      router.connection !== "online" || !router.xrayRunning) {
    return { state: "unavailable" };
  }
  if (applyInProgress(router.apply) || ["requested", "rtt", "speed"].includes(router.quality?.state) ||
      ["requested", "queued", "running"].includes(router.refresh?.state)) return { state: "busy" };
  const pair = pairings[slot];
  return dispatchFleetRequest(db, api, pair, slot, router.qualityEpoch, now, "quality");
}

export async function dispatchFleetRequest(db, api, pair, slot, epoch, now, action) {
  const refresh = action === "refresh";
  const table = refresh ? "fleet_refresh_request" : "fleet_request";
  const prefix = refresh ? "xkeen-subscriptions-v1:" : "xkeen-quality-v1:";
  const routerId = pair.routerId;
  const params = { ":slot": slot + 1, ":router": routerId, ":agent": pair.agentBotId, ":issued": now, ":epoch": epoch };
  const { rowsAffected } = await db.run(
    `INSERT INTO ${table} (slot, router_id, agent_id, issued_at, epoch, state)
     VALUES (:slot, :router, :agent, :issued, :epoch, 'claimed')
     ON CONFLICT(slot) DO UPDATE SET router_id = excluded.router_id, agent_id = excluded.agent_id,
       issued_at = excluded.issued_at, epoch = excluded.epoch, state = 'claimed'
     WHERE ${table}.issued_at <= excluded.issued_at - ${requestTTL}`,
    params
  );
  if (rowsAffected !== 1) return { state: "busy" };

  let state = "sent";
  try {
    const sent = await api.sendMessage({ chat_id: pair.agentBotId,
      text: prefix + JSON.stringify({ routerId, issuedAt: now, epoch }) });
    if (sent.chat?.type !== "private" || sent.chat.id !== pair.agentBotId) state = "unknown";
  } catch {
    state = "unknown";
  }
  await db.run(
    `UPDATE ${table} SET state = :state
     WHERE slot = :slot AND router_id = :router AND agent_id = :agent AND issued_at = :issued AND epoch = :epoch`,
    { ...params, ":state": state }
  );
  return { state: state === "sent" ? "requested" : state, issuedAt: now };
}
