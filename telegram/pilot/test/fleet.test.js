import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { validatePairings } from "../configure.js";
import { fleetKeyboard, fleetStore, routerSummary } from "../tgcloud/lib/fleet.js";

const now = 1_800_000_000;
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

function fixture(t) {
  const sqlite = new DatabaseSync(":memory:");
  t.after(() => sqlite.close());
  sqlite.exec(`CREATE TABLE fleet_snapshot (slot INTEGER PRIMARY KEY,
    router_id TEXT NOT NULL, agent_id INTEGER NOT NULL, observed_at INTEGER NOT NULL,
    received_at INTEGER NOT NULL, message_id INTEGER NOT NULL, body TEXT NOT NULL)`);
  const db = {
    run(sql, params) { return sqlite.prepare(sql).run(params); },
    all(sql) { return sqlite.prepare(sql).all(); }
  };
  return { db, fleet: fleetStore(db, [home, remote]) };
}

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

test("configuration binds each alias, router ID and peer once", () => {
  assert.deepEqual(validatePairings([home, remote], 101, 102), [home, remote]);
  assert.throws(() => validatePairings([home, { ...remote, agentBotId: 103 }], 101, 102));
  assert.throws(() => validatePairings([home, { ...remote, routerId: home.routerId }], 101, 102));
  assert.throws(() => validatePairings([{ ...home, alias: "bad.example" }], 101, 102));
});
