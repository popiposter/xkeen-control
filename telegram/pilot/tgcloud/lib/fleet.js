import { fresh, privateMessage, stripUnsafeNodeIdentity, utf8Length, validId } from "./protocol.js";
import { projectedQuality, validQuality, validQualityEpoch } from "./quality.js";
import { projectedRefresh, validRefresh } from "./refresh.js";
import { listApplyRequests, projectedApply, retainApplyResult, validApply, validApplyOffer } from "./apply.js";

const prefix = "xkeen-fleet-v1:";
const fleetLimit = 3584;
const alertLimit = 8;
const alertTTL = 7 * 24 * 60 * 60;
const poolStates = ["unavailable", "resolved", "degraded", "frozen"];

export function validRouterId(value) {
  return typeof value === "string" && value.trim() === value && /^[a-z0-9][a-z0-9-]{2,23}$/.test(value);
}

function exactFields(value, fields) {
  return value !== null && typeof value === "object" && !Array.isArray(value) &&
    Object.keys(value).length === fields.length && fields.every(field => Object.hasOwn(value, field));
}

function projectMaintenanceReport(wire, finishedAt) {
  const counts = ["n", "u", "e", "a", "m"];
  const fields = [...counts, "off", "r", "d", "p", "g", "l"];
  if (Object.hasOwn(wire ?? {}, "s")) {
    if (!validId(wire.s) || wire.s > finishedAt) return null;
    fields.push("s");
  }
  if (!exactFields(wire, fields) || !counts.every(key => Number.isInteger(wire[key]) && wire[key] >= 0 && wire[key] <= 8192) ||
      typeof wire.off !== "boolean" || !["disabled", "ran", "not-run"].includes(wire.r) ||
      !["already-best", "recommendation", "best-pool", "pool-unchanged", "observatory-repair", "insufficient-valid-results", "unknown"].includes(wire.d) ||
      !["applied", "no-op", "not-applied", "inspection-required", "unknown"].includes(wire.p) ||
      !["completed", "failed", "refused", "unknown", "skipped", "unavailable", "canceled", "disabled"].includes(wire.g) ||
      !Array.isArray(wire.l) || wire.l.length > 6) return null;
  const bounds = { r: 60_000, d: 10_000_000, u: 10_000_000 };
  const names = { n: "name", c: "countryCode", r: "rttMs", d: "downKbps", u: "upKbps" };
  const pool = [];
  for (const member of wire.l) {
    if (member === null || typeof member !== "object" || Array.isArray(member)) return null;
    const node = {};
    for (const [key, value] of Object.entries(member)) {
      if (!Object.hasOwn(names, key) || (Object.hasOwn(bounds, key) && (!validId(value) || value > bounds[key]))) return null;
      node[names[key]] = value;
    }
    stripUnsafeNodeIdentity(node);
    pool.push(node);
  }
  return {
    startedAt: wire.s, subscriptionsOff: wire.off, subscriptions: wire.n, subscriptionsUpdated: wire.u,
    review: wire.r, eligible: wire.e, answered: wire.a, speedTested: wire.m,
    decision: wire.d, applied: wire.p, geodata: wire.g, pool
  };
}

function validAlert(event, now) {
  if (!event || !fresh(event.at, now, alertTTL)) return false;
  const keys = ["at", "kind"];
  switch (event.kind) {
    case "release":
      return exactFields(event, [...keys, "version"]) &&
        typeof event.version === "string" && /^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$/.test(event.version);
    case "recovery":
      return exactFields(event, [...keys, "state"]) && ["restored", "provisional"].includes(event.state);
    case "maintenance":
      keys.push("state");
      for (const key of ["subscriptionsFailed", "valid"]) {
        if (!Object.hasOwn(event, key)) continue;
        if (!validId(event[key]) || event[key] > 8192) return false;
        keys.push(key);
      }
      if (Object.hasOwn(event, "report")) keys.push("report");
      return exactFields(event, keys) && ["completed", "attention"].includes(event.state);
    default:
      return false;
  }
}

function parseSnapshot(message, pairing, now) {
  if (!privateMessage(message, pairing.agentBotId, true, now) || typeof message.text !== "string" ||
      message.text.length > fleetLimit || !message.text.startsWith(prefix)) return null;
  const raw = message.text.slice(prefix.length);
  let value;
  try {
    if (utf8Length(message.text) > fleetLimit) return null;
    value = JSON.parse(raw);
  } catch {
    return null;
  }
  const fields = ["routerId", "observedAt", "xrayRunning", "observatory", "poolState", "pool", "selected"];
  if (Object.hasOwn(value ?? {}, "alerts")) fields.push("alerts");
  if (value?.qualityEnabled === true) fields.push("qualityEnabled");
  if (value?.qualityEnabled === true && validQualityEpoch(value.qualityEpoch)) fields.push("qualityEpoch");
  if (value?.qualityEnabled === true && validQuality(value.quality, value.observedAt)) fields.push("quality");
  if (validQualityEpoch(value?.refreshEpoch)) fields.push("refreshEpoch");
  if (validQualityEpoch(value?.refreshEpoch) && validRefresh(value.refresh, value.observedAt)) fields.push("refresh");
  if (value?.qualityEnabled === true && validQualityEpoch(value.qualityEpoch)) {
    if (validApplyOffer(value.applyOffer, value)) fields.push("applyOffer");
    if (validApply(value.apply, value.observedAt)) fields.push("apply");
  }
  if (!exactFields(value, fields) ||
      value.routerId !== pairing.routerId || !fresh(value.observedAt, now) || value.observedAt > message.date + 5 ||
      typeof value.xrayRunning !== "boolean" || typeof value.observatory !== "boolean" ||
      !poolStates.includes(value.poolState) || !Array.isArray(value.pool) || value.pool.length > 6 ||
      (value.poolState === "unavailable") !== (value.pool.length === 0) ||
      !Number.isInteger(value.selected) || value.selected < 0 || value.selected > value.pool.length) return null;
  // Both runtimes encode the closed DTO without whitespace or arbitrary text.
  // Round-tripping it rejects duplicate keys before optional fields are stripped.
  if (JSON.stringify(value) !== raw) return null;
  for (const member of value.pool) {
    const fields = ["state"];
    for (const key of ["rttMs", "name", "countryCode"]) if (Object.hasOwn(member ?? {}, key)) fields.push(key);
    if (!exactFields(member, fields) ||
        !["up", "down", "unobserved"].includes(member.state) ||
        (!value.observatory && member.state !== "unobserved") ||
        (fields.includes("rttMs") && (member.state !== "up" || !validId(member.rttMs) || member.rttMs > 60_000))) return null;
    stripUnsafeNodeIdentity(member);
  }
  value.quality?.candidates.forEach(stripUnsafeNodeIdentity);
  if (fields.includes("alerts")) {
    if (!Array.isArray(value.alerts) || value.alerts.length > alertLimit) delete value.alerts;
    else {
      const seen = new Set();
      value.alerts = value.alerts.filter(event => {
        if (!validAlert(event, now)) return false;
        const key = event.kind + "/" + (event.version ?? event.at);
        if (seen.has(key)) return false;
        seen.add(key);
        if (Object.hasOwn(event, "report")) {
          const report = projectMaintenanceReport(event.report, event.at);
          if (report) event.report = report;
          else delete event.report;
        }
        return true;
      });
    }
  }
  return value;
}

export function fleetStore(db, pairings = [], operatorUserId) {
  async function pruneAlerts(now) {
    // Both authenticated reads and valid snapshots prune every slot, including
    // offline and removed peers. Recheck the current rows in the SQL statement.
    await db.run(
      `WITH active AS (
         SELECT CAST(key AS INTEGER) + 1 AS slot,
                json_extract(value, '$.routerId') AS router,
                json_extract(value, '$.agentBotId') AS agent
         FROM json_each(:pairs)
       )
       UPDATE fleet_snapshot AS snapshot
       SET body = CASE WHEN EXISTS (
         SELECT 1 FROM active WHERE slot = snapshot.slot AND router = snapshot.router_id AND agent = snapshot.agent_id
       ) THEN json_set(body, '$.alerts', json((
         SELECT json_group_array(json(value)) FROM json_each(snapshot.body, '$.alerts')
         WHERE json_extract(value, '$.at') >= :alertCutoff
       ))) ELSE json_remove(body, '$.alerts') END
       WHERE snapshot.slot BETWEEN 1 AND 8 AND json_type(body, '$.alerts') = 'array'
         AND (NOT EXISTS (
           SELECT 1 FROM active WHERE slot = snapshot.slot AND router = snapshot.router_id AND agent = snapshot.agent_id
         ) OR EXISTS (
           SELECT 1 FROM json_each(snapshot.body, '$.alerts') WHERE json_extract(value, '$.at') < :alertCutoff
         ))`,
      { ":pairs": JSON.stringify(pairings), ":alertCutoff": now - alertTTL }
    );
  }

  return {
    pruneAlerts,
    async receive(message, now) {
      const slot = pairings.findIndex(pairing => pairing.agentBotId === message?.from?.id);
      if (slot < 0 || !validId(message.message_id)) return;
      const pairing = pairings[slot];
      const snapshot = parseSnapshot(message, pairing, now);
      if (!snapshot) return;

      const { rowsAffected } = await db.run(
        `INSERT INTO fleet_snapshot (slot, router_id, agent_id, observed_at, received_at, message_id, body)
         VALUES (:slot, :router, :agent, :observed, :received, :message, :body)
         ON CONFLICT(slot) DO UPDATE SET router_id = excluded.router_id, agent_id = excluded.agent_id,
           observed_at = excluded.observed_at, received_at = excluded.received_at,
           message_id = excluded.message_id,
           body = CASE WHEN fleet_snapshot.agent_id = excluded.agent_id
                        AND fleet_snapshot.router_id = excluded.router_id
                        AND json_type(fleet_snapshot.body, '$.alerts') = 'array'
             THEN json_set(excluded.body, '$.alerts', json((
               SELECT json_group_array(json(event)) FROM (
                 SELECT COALESCE(MAX(CASE WHEN json_type(raw_event, '$.report') = 'object'
                                          THEN raw_event END), MIN(raw_event)) AS event,
                        MIN(at) AS first_at FROM (
                   SELECT value AS raw_event, json_extract(value, '$.at') AS at
                   FROM json_each(fleet_snapshot.body, '$.alerts')
                   UNION ALL
                   SELECT value AS event, json_extract(value, '$.at') AS at
                   FROM json_each(excluded.body, '$.alerts')
                 ) WHERE at >= :alertCutoff
                 GROUP BY json_extract(raw_event, '$.kind'), COALESCE(json_extract(raw_event, '$.version'), at)
                 ORDER BY first_at DESC, event DESC LIMIT ${alertLimit}
               )
             )))
             ELSE excluded.body END
         WHERE fleet_snapshot.agent_id <> excluded.agent_id OR fleet_snapshot.router_id <> excluded.router_id
           OR (fleet_snapshot.observed_at < excluded.observed_at
             AND fleet_snapshot.message_id < excluded.message_id
             AND fleet_snapshot.received_at <= excluded.received_at - 30)`,
        { ":slot": slot + 1, ":router": pairing.routerId, ":agent": pairing.agentBotId,
          ":observed": snapshot.observedAt, ":received": now, ":message": message.message_id,
          ":body": JSON.stringify(snapshot), ":alertCutoff": now - alertTTL }
      );
      if (rowsAffected === 1 && snapshot.apply) await retainApplyResult(db, slot + 1, pairing, snapshot);
      await pruneAlerts(now);
      if (rowsAffected === 1) return { pairing, alerts: snapshot.alerts ?? [] };
    },

    async list(now) {
      await pruneAlerts(now);
      if (pairings.length === 0) return [];
      const rows = await db.all("SELECT * FROM fleet_snapshot WHERE slot BETWEEN 1 AND 8");
      const requests = rows.some(row => JSON.parse(row.body).qualityEnabled)
        ? await db.all("SELECT * FROM fleet_request WHERE slot BETWEEN 1 AND 8")
        : [];
      const refreshRequests = rows.some(row => validQualityEpoch(JSON.parse(row.body).refreshEpoch))
        ? await db.all("SELECT * FROM fleet_refresh_request WHERE slot BETWEEN 1 AND 8")
        : [];
      const applyRequests = await listApplyRequests(db, operatorUserId);
      return pairings.map((pairing, index) => {
        const row = rows.find(row => row.slot === index + 1 && row.router_id === pairing.routerId &&
          row.agent_id === pairing.agentBotId);
        const detail = { routerId: pairing.routerId, alias: pairing.alias };
        const apply = applyRequests.find(request => request.slot === index + 1 && request.agent_id === pairing.agentBotId &&
          request.router_id === pairing.routerId);
        if (!row) {
          const outcome = projectedApply({}, apply, now);
          return outcome ? { ...detail, connection: "awaiting", apply: outcome } : { ...detail, connection: "awaiting" };
        }
        const age = Math.max(0, now - row.received_at);
        const connection = age > 180 ? "offline" : now - row.observed_at > 120 ? "stale" : "online";
        const snapshot = JSON.parse(row.body);
        if (Array.isArray(snapshot.alerts)) snapshot.alerts = snapshot.alerts.filter(event => validAlert(event, now));
        const request = requests.find(request => request.slot === row.slot && request.agent_id === row.agent_id &&
          request.router_id === row.router_id);
        const refresh = refreshRequests.find(request => request.slot === row.slot && request.agent_id === row.agent_id &&
          request.router_id === row.router_id);
        const quality = projectedQuality(snapshot, request, now);
        const applyOffer = quality?.state === "completed" &&
          !(apply?.issued_at > 0 && apply.epoch === snapshot.qualityEpoch && apply.ranked_at === quality.issuedAt)
          ? snapshot.applyOffer : undefined;
        return { ...snapshot, ...detail, connection, receivedAt: row.received_at,
          qualityEnabled: snapshot.qualityEnabled === true && validQualityEpoch(snapshot.qualityEpoch),
          quality, applyOffer, apply: projectedApply(snapshot, apply, now),
          refresh: projectedRefresh(snapshot, refresh, now) };
      });
    }
  };
}

export function fleetKeyboard(routers) {
  return routers.map(router => [{
    text: router.alias,
    callback_data: "fleet:" + router.routerId
  }]);
}

export function routerSummary(router) {
  if (router.connection === "awaiting") return "Первый снимок ещё не получен.";
  if (router.connection === "offline") return "Роутер не на связи. Последний снимок доступен в Mini App.";
  if (router.connection === "stale") return "Снимок устарел. Последние данные доступны в Mini App.";
  const up = router.pool.filter(member => member.state === "up").length;
  const known = router.pool.filter(member => member.state !== "unobserved").length;
  const pool = known ? `Пул: ${up} доступно из ${router.pool.length}, проверено ${known}.` : "Пул: нет свежих проб.";
  return (router.xrayRunning ? "Xray работает. " : "Процесс Xray не обнаружен. ") + pool + " VPN с клиента не проверялся.";
}
