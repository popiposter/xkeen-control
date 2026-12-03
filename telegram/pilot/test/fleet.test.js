import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { validatePairings } from "../configure.js";
import { fleetKeyboard, fleetStore, routerSummary } from "../tgcloud/lib/fleet.js";
import { sendMaintenanceNotice } from "../tgcloud/lib/maintenanceNotice.js";
import { confirmApply, previewApply } from "../tgcloud/lib/apply.js";
import { requestQuality } from "../tgcloud/lib/quality.js";
import { requestRefresh } from "../tgcloud/lib/refresh.js";

const now = 1_800_000_000;
const epoch = "0123456789abcdef0123456789abcdef";
const home = { routerId: "home-test", agentBotId: 103, alias: "Дом" };
const remote = { routerId: "remote-test", agentBotId: 104, alias: "Дача" };

function message(pair, overrides = {}, delivered = now, sequence = 42) {
  const snapshot = {
    routerId: pair.routerId, observedAt: delivered, xrayRunning: true, observatory: true,
    poolState: "resolved", pool: [{ state: "up", rttMs: 42 }, { state: "unobserved" }], selected: 1,
    ...overrides
  };
  return {
    date: delivered, message_id: sequence, chat: { id: pair.agentBotId, type: "private" },
    from: { id: pair.agentBotId, is_bot: true }, text: "xkeen-fleet-v1:" + JSON.stringify(snapshot)
  };
}

function fixture(t, withApply = false) {
  const sqlite = new DatabaseSync(":memory:");
  t.after(() => sqlite.close());
  let databaseTime = now;
  sqlite.function("unixepoch", () => databaseTime);
  sqlite.exec(`CREATE TABLE fleet_snapshot (slot INTEGER PRIMARY KEY,
    router_id TEXT NOT NULL, agent_id INTEGER NOT NULL, observed_at INTEGER NOT NULL,
    received_at INTEGER NOT NULL, message_id INTEGER NOT NULL, body TEXT NOT NULL)`);
  sqlite.exec(`CREATE TABLE fleet_maintenance_notice (pairing TEXT PRIMARY KEY, event_at INTEGER NOT NULL)`);
  sqlite.exec(`CREATE TABLE fleet_request (slot INTEGER PRIMARY KEY,
    router_id TEXT NOT NULL, agent_id INTEGER NOT NULL, issued_at INTEGER NOT NULL,
    epoch TEXT NOT NULL DEFAULT '', state TEXT NOT NULL)`);
  sqlite.exec(`CREATE TABLE fleet_refresh_request (slot INTEGER PRIMARY KEY,
    router_id TEXT NOT NULL, agent_id INTEGER NOT NULL, issued_at INTEGER NOT NULL,
    epoch TEXT NOT NULL, state TEXT NOT NULL)`);
  if (withApply) sqlite.exec(`CREATE TABLE fleet_apply_request (slot INTEGER PRIMARY KEY,
    router_id TEXT NOT NULL, agent_id INTEGER NOT NULL, owner_id INTEGER NOT NULL,
    ranked_at INTEGER NOT NULL, epoch TEXT NOT NULL, ref TEXT NOT NULL, token TEXT NOT NULL,
    expires_at INTEGER NOT NULL, issued_at INTEGER NOT NULL, state TEXT NOT NULL)`);
  const db = {
    run(sql, params) { return { rowsAffected: sqlite.prepare(sql).run(params).changes }; },
    all(sql, params) {
      const statement = sqlite.prepare(sql);
      return params ? statement.all(params) : statement.all();
    }
  };
  return { db, fleet: fleetStore(db, [home, remote], 42), setDatabaseTime: at => { databaseTime = at; } };
}

test("nightly details are validated and retained, and one fresh private notice is claimed per router", async t => {
  const { db, fleet, setDatabaseTime } = fixture(t);
  const config = {
    notifyMaintenance: true, operatorUserId: 42, operatorBotId: 102,
    operatorUsername: "@fixture_bot", appUrl: "https://app123.tgcloud.ai/"
  };
  const sends = [];
  const api = {
    getMe: () => ({ id: 102, username: "fixture_bot", is_bot: true }),
    async sendMessage(payload) {
      sends.push(payload);
      throw new Error("ambiguous response");
    }
  };
  const event = { at: now - 60, kind: "maintenance", state: "attention", subscriptionsFailed: 2, valid: 5 };
  const expectedReport = {
    startedAt: now - 180, subscriptions: 4, subscriptionsUpdated: 1, subscriptionsOff: false,
    review: "ran", eligible: 12, answered: 7, speedTested: 6,
    decision: "pool-unchanged", applied: "no-op", geodata: "completed",
    pool: [{ name: "Oslo 2", countryCode: "NO", rttMs: 42, downKbps: 50000 }, {}]
  };
  const report = { s: now - 180, n: 4, u: 1, off: false, r: "ran", e: 12, a: 7, m: 6,
    d: "pool-unchanged", p: "no-op", g: "completed", l: [{ n: "Oslo 2", c: "NO", r: 42, d: 50000 }, { n: "private.example" }] };
  const receive = (pair, alerts, at, seq) => fleet.receive(message(pair, { alerts }, at, seq), at);
  const accepted = await receive(home, [{ ...event, report }], now, 42);
  await sendMaintenanceNotice(db, api, { ...config, notifyMaintenance: false }, accepted, now);
  assert.equal(sends.length, 0);
  await Promise.all([1, 2].map(() => sendMaintenanceNotice(db, api, config, accepted, now)));
  assert.equal(sends.length, 1);
  assert.equal(sends[0].chat_id, 42);
  assert.match(sends[0].text, /^Дом · Ночное обслуживание с замечаниями/);
  assert.equal(sends[0].reply_markup.inline_keyboard[0][0].web_app.url,
    "https://app123.tgcloud.ai/?alert=home-test%2F" + event.at);
  const legacy = await receive(home, [event], now + 31, 43);
  await sendMaintenanceNotice(db, api, config, legacy, now + 31);
  const old = await receive(remote, [{ ...event, at: now - 901 }], now, 42);
  await sendMaintenanceNotice(db, api, config, old, now);
  assert.equal(sends.length, 1);
  const invalidDetail = await receive(remote, [{ ...event, report: { ...report, url: "private data" } }], now + 31, 43);
  await sendMaintenanceNotice(db, api, config, invalidDetail, now + 31);
  assert.equal(sends.length, 2);
  const [first, second] = await fleet.list(now + 31);
  assert.deepEqual(first.alerts[0].report, expectedReport);
  assert.equal(second.alerts[0].report, undefined);
  const reordered = fleetStore(db, [remote, home], 42);
  const sameReport = await reordered.receive(message(home, { alerts: [{ ...event, report }] }, now + 62, 44), now + 62);
  assert.equal(sameReport.pairing.routerId, home.routerId);
  await sendMaintenanceNotice(db, api, config, sameReport, now + 62);
  assert.equal(sends.length, 2);
  const later = now + 900;
  setDatabaseTime(later);
  const next = await reordered.receive(message(home, { alerts: [{ ...event, at: later }] }, later, 45), later);
  await sendMaintenanceNotice(db, api, config, next, later);
  assert.equal(sends.length, 3);
  assert.equal((await db.all("SELECT * FROM fleet_maintenance_notice")).length, 1);
});

test("database expiry prevents a delayed notice from recreating a pruned claim", async t => {
  const { db, fleet, setDatabaseTime } = fixture(t);
  const config = {
    notifyMaintenance: true, operatorUserId: 42, operatorBotId: 102,
    operatorUsername: "@fixture_bot", appUrl: "https://app123.tgcloud.ai/"
  };
  const sends = [];
  const api = {
    getMe: () => ({ id: 102, username: "fixture_bot", is_bot: true }),
    async sendMessage(payload) { sends.push(payload.text); }
  };
  const event = { at: now, kind: "maintenance", state: "completed" };
  const accepted = await fleet.receive(message(home, { alerts: [event] }), now);
  await sendMaintenanceNotice(db, api, config, accepted, now);
  const delayedAt = now + 899;
  setDatabaseTime(delayedAt);
  const started = Promise.withResolvers();
  const resume = Promise.withResolvers();
  const delayedDb = {
    async run(sql, params) {
      if (sql.includes("INSERT INTO fleet_maintenance_notice")) {
        started.resolve();
        await resume.promise;
      }
      return db.run(sql, params);
    }
  };
  const delayed = sendMaintenanceNotice(delayedDb, api, config, accepted, delayedAt);
  await started.promise;
  const freshAt = now + 901;
  setDatabaseTime(freshAt);
  try {
    const newReport = await fleet.receive(message(remote, { alerts: [{ ...event, at: freshAt }] }, freshAt), freshAt);
    await sendMaintenanceNotice(db, api, config, newReport, freshAt);
  } finally {
    resume.resolve();
    await delayed;
  }
  assert.deepEqual(sends, ["Дом · Ночное обслуживание завершено", "Дача · Ночное обслуживание завершено"]);
  assert.equal((await db.all("SELECT * FROM fleet_maintenance_notice")).length, 1);
});

test("apply requires one exact operator and router confirmation and retains the verified outcome", async t => {
  const { db, fleet } = fixture(t, true);
  const ref = "b".repeat(32);
  const rankedAt = now - 100;
  const payload = {
    qualityEnabled: true, qualityEpoch: epoch,
    quality: { issuedAt: rankedAt, finishedAt: now - 1, state: "completed", eligible: 5, probed: 5, measured: 2,
      candidates: [{ name: "Reykjavik", countryCode: "IS" }, { name: "Oslo", countryCode: "NO" }] },
    pool: [{ state: "up", name: "Oslo", countryCode: "NO" }, { state: "up", name: "Paris", countryCode: "FR" }],
    applyOffer: { ref, retained: [0, 1] }
  };
  for (const [index, pair] of [home, remote].entries()) {
    db.run("INSERT INTO fleet_request VALUES (:slot, :router, :agent, :issued, :epoch, 'sent')",
      { ":slot": index + 1, ":router": pair.routerId, ":agent": pair.agentBotId, ":issued": rankedAt, ":epoch": epoch });
    await fleet.receive(message(pair, payload), now);
  }
  const [atHome, away] = await fleet.list(now);
  const owner = 42;
  let sends = [];
  const api = { async sendMessage(request) {
    sends.push(request);
    throw new Error("ambiguous response after send");
  } };
  assert.equal((await previewApply(db, home, 0, atHome, owner, "c".repeat(32), now)).state, "unavailable");
  const preview = await previewApply(db, home, 0, atHome, owner, ref, now);
  assert.equal(preview.alias, home.alias);
  assert.equal(preview.routerId, home.routerId);
  assert.deepEqual(preview.before, [
    { name: "Oslo", countryCode: "NO", kept: true }, { name: "Paris", countryCode: "FR", kept: false }
  ]);
  assert.deepEqual(preview.after, [
    { name: "Reykjavik", countryCode: "IS", kept: false }, { name: "Oslo", countryCode: "NO", kept: true }
  ]);
  assert.equal(sends.length, 0);
  assert.equal((await confirmApply(db, api, remote, 1, away, owner, preview.token, now + 1)).state, "unavailable");
  assert.equal((await confirmApply(db, api, home, 0, atHome, owner + 1, preview.token, now + 1)).state, "unavailable");
  assert.equal((await confirmApply(db, api, home, 0, atHome, owner, preview.token, now + 120)).state, "unavailable");
  const second = await previewApply(db, home, 0, atHome, owner, ref, now + 2);
  assert.notEqual(second.token, preview.token);
  assert.equal((await confirmApply(db, api, home, 0, atHome, owner, preview.token, now + 3)).state, "unavailable");
  const claimedAt = now + 4;
  const responses = await Promise.all([1, 2].map(() => confirmApply(db, api, home, 0, atHome, owner, second.token, claimedAt)));
  assert.deepEqual(responses.map(value => value.state), ["unknown", "unavailable"]);
  assert.deepEqual(sends, [{ chat_id: home.agentBotId, text: "xkeen-pool-apply-v1:" +
    JSON.stringify({ routerId: home.routerId, issuedAt: claimedAt, epoch, ref }) }]);
  assert.equal((await previewApply(db, home, 0, atHome, owner, ref, now + 5)).state, "unavailable");
  assert.equal((await fleet.list(now + 5))[0].apply.state, "unknown");

  await fleet.receive(message(home, { ...payload, apply: { issuedAt: claimedAt - 1, state: "applied" } }, now + 40, 43), now + 40);
  assert.equal((await fleet.list(now + 40))[0].apply.state, "unknown");
  await fleet.receive(message(home, { ...payload, apply: { issuedAt: claimedAt, state: "applied" } }, now + 80, 44), now + 80);
  const [settled, other] = await fleet.list(now + 80);
  assert.deepEqual(settled.apply, { issuedAt: claimedAt, state: "applied" });
  assert.equal(settled.applyOffer, undefined);
  assert.equal(other.apply, undefined);
  assert.equal(db.all("SELECT state FROM fleet_apply_request")[0].state, "applied");

  const ambiguous = await previewApply(db, remote, 1, away, owner, ref, now + 8);
  assert.equal((await confirmApply(db, api, remote, 1, away, owner, ambiguous.token, now + 9)).state, "unknown");
  await fleet.receive(message(home, {}, now + 121, 45), now + 121);
  await fleet.receive(message(remote, {}, now + 121, 45), now + 121);
  const afterOptOut = await fleet.list(now + 121);
  assert.equal(afterOptOut[0].qualityEnabled, false);
  assert.deepEqual(afterOptOut[0].apply, { issuedAt: claimedAt, state: "applied" });
  assert.deepEqual(afterOptOut[1].apply, { issuedAt: now + 9, state: "unknown" });
  assert.equal((await fleetStore(db, [home, remote], owner + 1).list(now + 121))[0].apply, undefined);
  const replacement = { ...home, agentBotId: 105 };
  await fleetStore(db, [replacement, remote]).receive(message(replacement, {}, now + 161, 46), now + 161);
  assert.equal((await fleetStore(db, [replacement, remote], owner).list(now + 161))[0].apply, undefined);
});

test("malformed pool offer is rejected and an overtaken preview cannot dispatch", async t => {
  const { db, fleet } = fixture(t, true);
  const rank = now - 50;
  db.run("INSERT INTO fleet_request VALUES (1, :router, :agent, :issued, :epoch, 'sent')",
    { ":router": home.routerId, ":agent": home.agentBotId, ":issued": rank, ":epoch": epoch });
  const fields = {
    qualityEnabled: true, qualityEpoch: epoch,
    quality: { issuedAt: rank, state: "completed", eligible: 5, probed: 5, measured: 2, candidates: [{}, {}] },
    applyOffer: { ref: "d".repeat(32), retained: [1, 1] }
  };
  await fleet.receive(message(home, fields), now);
  assert.equal((await fleet.list(now))[0].connection, "awaiting");
  fields.applyOffer.retained = [1, 0];
  await fleet.receive(message(home, fields), now);
  const [shown] = await fleet.list(now);
  const preview = await previewApply(db, home, 0, shown, 42, fields.applyOffer.ref, now);
  db.run("UPDATE fleet_request SET issued_at = :now WHERE slot = 1", { ":now": now + 1 });
  const api = { sendMessage() { assert.fail("stale confirmation dispatched"); } };
  assert.equal((await confirmApply(db, api, home, 0, shown, 42, preview.token, now + 2)).state, "unavailable");
});

test("both pinned routers report independent health and stale or missing transport", async t => {
  const { fleet } = fixture(t);
  assert.deepEqual((await fleet.list(now)).map(router => router.connection), ["awaiting", "awaiting"]);
  await fleet.receive(message(home), now);
  await fleet.receive(message(remote, { poolState: "degraded", pool: [{ state: "down" }], selected: 0 }), now + 60);
  const online = await fleet.list(now + 61);
  assert.equal(online[0].pool[0].rttMs, 42);
  assert.equal(online[1].pool[0].state, "down");
  assert.match(routerSummary(online[1]), /0 доступно из 1/);
  assert.deepEqual((await fleet.list(now + 121)).map(router => router.connection), ["stale", "stale"]);
  assert.deepEqual((await fleet.list(now + 181)).map(router => router.connection), ["offline", "stale"]);
  assert.equal(fleetKeyboard(online)[1][0].callback_data, "fleet:remote-test");
});

test("foreign router identity, hidden fields, malformed and stale offers cannot overwrite", async t => {
  const { db, fleet } = fixture(t);
  await fleet.receive(message(home, { routerId: remote.routerId }), now);
  await fleet.receive(message(home, { endpoint: "fixture.test" }), now);
  await fleet.receive(message(home, { pool: [{ state: "up", rttMs: 42, tag: "fixture-private" }] }), now);
  await fleet.receive(message(home, { observatory: false }), now);
  await fleet.receive({ ...message(home), forward_origin: {} }, now);
  await fleet.receive(message(home, {}, now - 121), now);
  assert.equal(db.all("SELECT * FROM fleet_snapshot").length, 0);

  const initial = message(home);
  await fleet.receive(initial, now);
  await fleet.receive(initial, now + 55);
  await fleet.receive(message(home, {}, now + 55, 41), now + 55);
  await fleet.receive(message(home, { observedAt: now - 1 }, now + 55, 43), now + 55);
  assert.equal((await fleet.list(now + 55))[0].receivedAt, now);
  await fleet.receive(message(home, {}, now + 61, 43), now + 61);
  assert.equal((await fleet.list(now + 61))[0].receivedAt, now + 61);
  const afterRevocation = await fleetStore(db, [remote]).list(now + 62);
  assert.deepEqual(afterRevocation, [{ routerId: remote.routerId, alias: remote.alias, connection: "awaiting" }]);
});

test("the pool stores bounded names and country only from the pinned agent", async t => {
  const { fleet } = fixture(t);
  const unsafe = ["active edge.example", "abcdef1234567890", "Ф".repeat(37), "hidden\u202e text", "vless://fixture", "Berlin 10 Mbit/ſ"];
  for (const [index, name] of unsafe.entries()) {
    const observed = now + index * 61;
    await fleet.receive(message(home, { pool: [{ state: "up", rttMs: 42, name, countryCode: "Europe" }] }, observed, 42 + index), observed);
    const [snapshot] = await fleet.list(observed);
    assert.equal(snapshot.observedAt, observed);
    assert.deepEqual(snapshot.pool, [{ state: "up", rttMs: 42 }]);
  }

  const observed = now + unsafe.length * 61;
  const pool = [{ state: "up", rttMs: 42, name: "🇩🇪 Frankfurt 10 Gbit/s", countryCode: "DE" }, { state: "down", countryCode: "FI" }];
  await fleet.receive(message(home, { pool }, observed, 42 + unsafe.length), observed);
  assert.deepEqual((await fleet.list(observed))[0].pool, pool);
});

test("the fleet alert inbox retains safe events and isolates reassigned pairs", async t => {
  const { db, fleet } = fixture(t);
  const release = { at: now - 60, kind: "release", version: "0.4.32" };
  const bad = [
    { at: now, kind: "release", version: "edge.example" },
    { at: now, kind: "maintenance", state: "attention", debug: "private" },
    { at: now, kind: "maintenance", state: "attention", valid: 20_000 },
    { at: now + 60, kind: "recovery", state: "restored" },
    { at: now, kind: "recovery", state: "unrecognized" }
  ];
  await fleet.receive(message(home, { alerts: [release, release, ...bad] }), now);
  assert.deepEqual((await fleet.list(now))[0].alerts, [release]);

  const recovery = { at: now + 30, kind: "recovery", state: "provisional" };
  await fleet.receive(message(home, { alerts: [{ ...release, at: now + 29 }, recovery] }, now + 61, 43), now + 61);
  await fleet.receive(message(home, {}, now + 122, 44), now + 122);
  assert.deepEqual((await fleet.list(now + 122))[0].alerts, [recovery, release]);
  assert.equal((await fleet.list(now + 122))[1].alerts, undefined);
  assert.deepEqual((await fleet.list(now + 7 * 86400 + 31))[0].alerts, []);
  const [cleaned] = await db.all("SELECT body FROM fleet_snapshot WHERE slot = 1");
  assert.deepEqual(JSON.parse(cleaned.body).alerts, []);

  const newPair = { ...home, agentBotId: 105 };
  const reassigned = fleetStore(db, [newPair, remote]);
  await reassigned.receive(message(newPair, {}, now + 183, 41), now + 183);
  assert.equal((await reassigned.list(now + 183))[0].alerts, undefined);
});

test("traffic from another router prunes dormant events and an empty fleet prunes removed pairs", async t => {
  const { db, fleet } = fixture(t);
  const old = { at: now - 7 * 86400, kind: "recovery", state: "provisional" };
  await fleet.receive(message(home, { alerts: [old] }), now);
  const later = now + 61;
  const recent = { at: later, kind: "maintenance", state: "completed", valid: 17 };
  await fleet.receive(message(remote, { alerts: [recent] }, later), later);
  const readStored = async slot => {
    const [row] = await db.all("SELECT body FROM fleet_snapshot WHERE slot = " + slot);
    return JSON.parse(row.body);
  };
  assert.deepEqual((await readStored(1)).alerts, []);
  assert.deepEqual((await readStored(2)).alerts, [recent]);
  assert.deepEqual(await fleetStore(db, []).list(later), []);
  assert.equal((await readStored(2)).alerts, undefined);
  assert.equal((await readStored(2)).selected, 1);
});

test("the cloud keeps at most eight recent events per router", async t => {
  const { fleet } = fixture(t);
  const alerts = Array.from({ length: 8 }, (_unused, i) => ({ at: now - i, kind: "recovery", state: "restored" }));
  await fleet.receive(message(home, { alerts }, now, 42), now);
  const latest = { at: now + 60, kind: "maintenance", state: "completed", valid: 17 };
  await fleet.receive(message(home, { alerts: [latest] }, now + 61, 43), now + 61);
  assert.deepEqual((await fleet.list(now + 61))[0].alerts, [latest, ...alerts.slice(0, 7)]);
  await fleet.receive(message(home, { alerts: Array(9).fill(latest) }, now + 122, 44), now + 122);
  assert.deepEqual((await fleet.list(now + 122))[0].alerts, [latest, ...alerts.slice(0, 7)]);
});

test("configuration binds each alias, router ID and peer once", () => {
  assert.deepEqual(validatePairings([home, remote], 101, 102), [home, remote]);
  assert.throws(() => validatePairings([home, { ...remote, agentBotId: 103 }], 101, 102));
  assert.throws(() => validatePairings([home, { ...remote, routerId: home.routerId }], 101, 102));
  assert.throws(() => validatePairings([{ ...home, alias: "bad.example" }], 101, 102));
});

test("a refresh claim is single-use per pair and the result matches the exact request", async t => {
  const { db, fleet } = fixture(t);
  await fleet.receive(message(home, { refreshEpoch: epoch }), now);
  await fleet.receive(message(remote), now);
  const ready = await fleet.list(now);
  const outbound = [];
  const api = { async sendMessage(payload) {
    outbound.push(payload);
    return { chat: { id: payload.chat_id, type: "private" } };
  } };
  const request = id => requestRefresh(db, api, [home, remote], ready, id, now);
  assert.deepEqual(await request(remote.routerId), { state: "unavailable" });
  const results = await Promise.all([request(home.routerId), request(home.routerId)]);
  assert.deepEqual(results.map(value => value.state).sort(), ["busy", "requested"]);
  assert.equal(outbound.length, 1);
  assert.equal(outbound[0].chat_id, home.agentBotId);
  assert.equal(outbound[0].text, "xkeen-subscriptions-v1:" + JSON.stringify({ routerId: home.routerId, issuedAt: now, epoch }));
  const refresh = { issuedAt: now - 1, state: "completed", total: 3, changed: 1, unchanged: 1, deferred: 0, review: 1, failed: 0 };
  await fleet.receive(message(home, { refreshEpoch: epoch, refresh }, now + 61, 43), now + 61);
  assert.equal((await fleet.list(now + 61))[0].refresh.state, "requested");
  await fleet.receive(message(home, { refreshEpoch: epoch, refresh: { ...refresh, issuedAt: now, changed: 32 } }, now + 92, 44), now + 92);
  assert.equal((await fleet.list(now + 92))[0].observedAt, now + 61);
  await fleet.receive(message(home, { refreshEpoch: epoch, refresh: { ...refresh, issuedAt: now } }, now + 123, 45), now + 123);
  assert.deepEqual((await fleet.list(now + 123))[0].refresh, { ...refresh, issuedAt: now });
  assert.equal((await fleet.list(now + 123))[1].refresh, undefined);
  await fleet.receive(message(home, { refreshEpoch: "b".repeat(32) }, now + 184, 46), now + 184);
  assert.equal((await fleet.list(now + 184))[0].refresh.state, "unknown");
});

test("start is single-use per pair and only its matching agent result is shown", async t => {
  const { db, fleet } = fixture(t);
  await fleet.receive(message(home, { qualityEnabled: true, qualityEpoch: epoch }), now);
  await fleet.receive(message(remote), now);
  const initial = await fleet.list(now);
  const sent = [];
  const api = { async sendMessage(payload) {
    sent.push(payload);
    return { chat: { id: payload.chat_id, type: "private" } };
  } };
  assert.deepEqual(await requestQuality(db, api, [home, remote], initial, remote.routerId, now), { state: "unavailable" });
  const requests = await Promise.all([
    requestQuality(db, api, [home, remote], initial, home.routerId, now),
    requestQuality(db, api, [home, remote], initial, home.routerId, now)
  ]);
  assert.deepEqual(requests.map(request => request.state).sort(), ["busy", "requested"]);
  assert.equal(sent.length, 1);
  assert.equal(sent[0].chat_id, home.agentBotId);
  assert.equal(sent[0].text, 'xkeen-quality-v1:{"routerId":"home-test","issuedAt":1800000000,"epoch":"' + epoch + '"}');
  assert.equal((await fleet.list(now))[0].quality.state, "requested");

  const result = { issuedAt: now - 1, state: "completed", eligible: 4, probed: 4, measured: 3,
    candidates: [
      { rttMs: 42, downloadMbps: 75.5, uploadMbps: 12, name: "🇩🇪 Frankfurt 10 Gbit/s", countryCode: "DE" },
      { rttMs: 51, name: "edge.example", countryCode: "Europe" },
      { rttMs: 57 }
    ] };
  await fleet.receive(message(home, { qualityEnabled: true, qualityEpoch: epoch, quality: result }, now + 61, 43), now + 61);
  assert.equal((await fleet.list(now + 61))[0].quality.state, "requested");
  await fleet.receive(message(home, { qualityEnabled: true, qualityEpoch: epoch,
    quality: { ...result, issuedAt: now, finishedAt: now + 90 } }, now + 122, 44), now + 122);
  const completed = (await fleet.list(now + 122))[0].quality;
  assert.deepEqual(completed.candidates, [result.candidates[0], { rttMs: 51 }, { rttMs: 57 }]);
  assert.equal(completed.finishedAt, now + 90);
  assert.equal((await fleet.list(now + 122))[1].quality, undefined);
  await fleet.receive(message(home, { qualityEnabled: true, qualityEpoch: "a".repeat(32) }, now + 183, 45), now + 183);
  assert.equal((await fleet.list(now + 183))[0].quality.state, "unknown");
});

test("full pool and ranking fit the wire budget and oversized or unexpected text is rejected", async t => {
  const { db, fleet } = fixture(t);
  const identity = { name: "Ф".repeat(36), countryCode: "FI" };
  const pool = Array.from({ length: 6 }, () => ({ state: "up", rttMs: 60_000, ...identity }));
  const candidates = Array.from({ length: 6 }, () => ({
    rttMs: 60_000, downloadMbps: 99_999.9, uploadMbps: 99_999.9, ...identity
  }));
  const quality = { issuedAt: now - 1, finishedAt: now, state: "completed", eligible: 8192, probed: 8192,
    measured: 8192, candidates };
  const snapshot = { pool, selected: 6, qualityEnabled: true, qualityEpoch: epoch, quality };
  await fleet.receive(message(home, snapshot), now);
  const [stored] = await db.all("SELECT * FROM fleet_snapshot");
  assert.deepEqual(JSON.parse(stored.body).quality.candidates, candidates);

  for (const extra of [{ name: "Ф".repeat(900) }, { tag: "local-only" }]) {
    const invalid = { ...quality, candidates: [{ ...candidates[0], ...extra }, ...candidates.slice(1)] };
    await fleet.receive(message(home, { ...snapshot, quality: invalid }, now + 61, 43), now + 61);
    assert.equal((await fleet.list(now + 61))[0].observedAt, now);
  }
});

test("an ambiguous delivery is exposed without a second send", async t => {
  const { db, fleet } = fixture(t);
  await fleet.receive(message(home, { qualityEnabled: true, qualityEpoch: epoch }), now);
  const view = await fleet.list(now);
  let attempts = 0;
  const api = { async sendMessage() { attempts++; throw new Error("transport"); } };
  assert.deepEqual(await requestQuality(db, api, [home, remote], view, home.routerId, now),
    { state: "unknown", issuedAt: now });
  assert.deepEqual(await requestQuality(db, api, [home, remote], view, home.routerId, now + 1), { state: "busy" });
  assert.equal((await fleet.list(now + 1))[0].quality.state, "unknown");
  assert.equal(attempts, 1);
});
