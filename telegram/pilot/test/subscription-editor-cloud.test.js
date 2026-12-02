import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import {
  subscriptionEditorReportPrefix, subscriptionEditorStore, validSubscriptionEditorInput
} from "../tgcloud/lib/subscriptionEditor.js";

const now = 1_800_000_000;
const owner = 42;
const home = { routerId: "home-test", agentBotId: 103 };
const away = { routerId: "away-test", agentBotId: 104 };
const epoch = "a".repeat(32);
const fingerprint = "b".repeat(64);
const requestId = "1".repeat(32);
const secondId = "2".repeat(32);
const ref = "c".repeat(32);
const prefix = "xkeen-subscription-editor-v1:";
const header = "eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0";

function envelope(bytes = 16) {
  return [header, "A".repeat(342), "A".repeat(16), Buffer.alloc(bytes).toString("base64url"), "A".repeat(22)].join(".");
}

function message(pair, when, messageId, fields = {}) {
  const report = { routerId: pair.routerId, observedAt: when, epoch, fingerprint, subscriptions: [], ...fields };
  return { date: when, message_id: messageId, chat: { id: pair.agentBotId, type: "private" },
    from: { id: pair.agentBotId, is_bot: true }, text: subscriptionEditorReportPrefix + JSON.stringify(report) };
}

function fixture(t, migrated = true) {
  const sqlite = new DatabaseSync(":memory:");
  t.after(() => sqlite.close());
  if (migrated) sqlite.exec(`CREATE TABLE fleet_subscription_editor (
    slot INTEGER PRIMARY KEY, router_id TEXT NOT NULL, agent_id INTEGER NOT NULL, owner_id INTEGER NOT NULL,
    observed_at INTEGER NOT NULL, received_at INTEGER NOT NULL, message_id INTEGER NOT NULL,
    epoch TEXT NOT NULL, fingerprint TEXT NOT NULL, inventory TEXT NOT NULL, seen TEXT NOT NULL DEFAULT '[]',
    request_id TEXT, request_expires_at INTEGER, confirm_issued_at INTEGER, phase TEXT, result TEXT
    ${migrated === "legacy" ? "" : ", sequence INTEGER NOT NULL DEFAULT 0, request_epoch TEXT, request_fingerprint TEXT"})`);
  const db = {
    run(sql, params) {
      const statement = sqlite.prepare(sql);
      if (statement.columns().length) {
        const rows = statement.all(params);
        return { rows, rowsAffected: rows.length };
      }
      return { rows: [], rowsAffected: statement.run(params).changes };
    },
    all(sql, params) { return params ? sqlite.prepare(sql).all(params) : sqlite.prepare(sql).all(); }
  };
  const sends = [];
  const api = { async sendMessage(request) {
    sends.push(request);
    return { chat: { id: request.chat_id, type: "private" } };
  } };
  return { db, sends, api, store: subscriptionEditorStore(db, [home, away], owner) };
}

function preview(overrides = {}) {
  return { routerId: home.routerId, action: "preview", requestId, epoch, expiresAt: now + 180,
    envelope: envelope(), ...overrides };
}

function confirmation(overrides = {}) {
  return { routerId: home.routerId, action: "confirm", requestId, epoch, expiresAt: now + 120,
    ref, acceptMissing: true, ...overrides };
}

function result(fields = {}) {
  return { requestId, state: "preview", ref, expiresAt: now + 120,
    added: 2, updated: 3, removed: 1, runtimeChanged: true, ...fields };
}

function status(pair = home) { return { routerId: pair.routerId, action: "status" }; }

test("closed editor input validates the fixed JWE shape and exact typed confirmation", () => {
  assert.equal(validSubscriptionEditorInput(preview({ envelope: envelope(4608) }), now), true);
  assert.equal(validSubscriptionEditorInput(confirmation(), now), true);
  assert.equal(validSubscriptionEditorInput(confirmation({ expiresAt: now + 185 }), now), true);
  assert.equal(validSubscriptionEditorInput({ ...status(), action: "cancel", requestId }, now), true);
  for (const invalid of [
    preview({ expiresAt: now + 181 }), preview({ expiresAt: now }), preview({ requestId: requestId + "\n" }),
    preview({ envelope: envelope(4609) }), preview({ envelope: envelope().replace(header, "AA") }),
    preview({ envelope: envelope().slice(0, -1) + "B" }), preview({ envelope: "https://synthetic.invalid/" }),
    { ...preview(), url: "https://synthetic.invalid/" }, confirmation({ acceptMissing: 1 }),
    confirmation({ expiresAt: now + 186 }),
    { ...status(), epoch }, { ...status(), action: "cancel", requestId, epoch }
  ]) assert.equal(validSubscriptionEditorInput(invalid, now), false);
});

test("the relay preserves the exact deadline from a router clock five seconds ahead", async t => {
  const { api, sends, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  assert.equal((await store.request(api, preview(), now)).state, "requested");
  await store.receive(message(home, now + 5, 2, { result: result({ expiresAt: now + 185 }) }), now);
  assert.equal((await store.request(api, confirmation({ expiresAt: now + 184 }), now)).state, "unavailable");
  assert.equal((await store.request(api, confirmation({ expiresAt: now + 185 }), now)).state, "requested");
  assert.equal(sends.length, 2);
  assert.equal(JSON.parse(sends[1].text.slice(prefix.length)).expiresAt, now + 185);
});

test("standalone inventory fails closed before migration and for old, foreign or over-budget reports", async t => {
  for (const migration of [false, "legacy"]) {
    const old = fixture(t, migration);
    await old.store.receive(message(home, now, 1), now);
    assert.deepEqual(await old.store.request(old.api, status(), now), { state: "unavailable" });
    assert.deepEqual(await old.store.request(old.api, preview(), now), { state: "unavailable" });
  }
  const { db, api, store } = fixture(t);
  const safe = ["sub-" + "1".repeat(24), "Резерв", true];
  const hidden = ["legacy_identifier", "vless://synthetic", false];
  const inventory = { subscriptions: [safe, hidden] };
  const wrongSender = message(away, now, 1, { routerId: home.routerId });
  const wrongChat = { ...message(home, now, 1, inventory), chat: { id: away.agentBotId, type: "private" } };
  const bad = [wrongSender, wrongChat, { ...message(home, now, 1), forward_origin: {} },
    message(home, now - 121, 1), message(home, now, 1, { ...inventory, url: "https://synthetic.invalid/" }),
    message(home, now, 1, { subscriptions: [safe, safe] }),
    message(home, now, 1, { subscriptions: [["bad\n", "Sample", true]] }),
    message(home, now, 1, { subscriptions: Array.from({ length: 32 }, (_, i) =>
      [String(i).padStart(64, "0"), "Ф".repeat(24), false]) }),
    message(home, now, 1, { result: { ...result(), debug: "hidden" } }),
    message(home, now, 1, { recovery: { requestId, epoch, sequence: 0, state: "saved" } }),
    message(home, now, 1, { recovery: { requestId, epoch, sequence: 1, state: "refused" } }),
    message(home, now, 1, { receiptChecked: false }), message(home, now, 1, { receiptChecked: 1 })];
  for (const input of bad) await store.receive(input, now);
  assert.equal(db.all("SELECT * FROM fleet_subscription_editor").length, 0);
  await store.receive(message(home, now, 2, inventory), now);
  await store.receive(message(away, now + 1, 1), now + 1);
  await store.receive(message(home, now + 2, 1), now + 2);
  await store.receive(message(home, now - 1, 3), now + 2);
  assert.deepEqual(await store.request(api, status(), now + 2), {
    state: "ready", routerId: home.routerId, epoch, fingerprint, subscriptions: [
      { id: safe[0], name: safe[1], hasFallback: true }, { id: hidden[0], name: "", hasFallback: false }
    ], result: undefined
  });
  assert.deepEqual((await store.request(api, status(away), now + 2)).subscriptions, []);
  assert.deepEqual(await store.request(api, status(), now + 121), { state: "unavailable" });
  assert.deepEqual(await subscriptionEditorStore(db, [home], owner + 1).request(api, status(), now + 2),
    { state: "unavailable" });
  assert.deepEqual(await subscriptionEditorStore(db, [{ ...home, agentBotId: 105 }], owner)
    .request(api, status(), now + 2), { state: "unavailable" });
  const maxInventory = Array.from({ length: 32 }, (_, i) => [String(i).padStart(64, "0"), "", false]);
  await store.receive(message(home, now + 3, 3, { subscriptions: maxInventory }), now + 3);
  assert.equal((await store.request(api, status(), now + 3)).subscriptions.length, 32);
});

test("claims one preview and one exact confirmation, and reconciles ambiguous Bot API delivery", async t => {
  const { api, db, sends, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  await store.receive(message(away, now, 1), now);
  const draft = preview({ envelope: envelope(4608) });
  const attempts = await Promise.all([store.request(api, draft, now), store.request(api, draft, now)]);
  assert.deepEqual(attempts.map(({ state }) => state).sort(), ["requested", "unavailable"]);
  assert.equal(sends.length, 2);
  const decoded = sends.map(({ chat_id, text }) => {
    assert.equal(chat_id, home.agentBotId);
    assert.ok(text.startsWith(prefix) && text.length <= 4096);
    return JSON.parse(text.slice(prefix.length));
  });
  assert.deepEqual(decoded.map(({ payload, ...value }) => value), [1, 2].map(part => ({
    routerId: home.routerId, action: "preview", requestId, issuedAt: now, expiresAt: now + 180, epoch, sequence: 1, part, parts: 2
  })));
  assert.equal(decoded.map(value => value.payload).join(""), draft.envelope);
  assert.equal(decoded[0].payload.length, 3400);
  assert.ok(!JSON.stringify(db.all("SELECT * FROM fleet_subscription_editor")).includes(header));
  await store.receive(message(home, now + 1, 2, { result: result({ requestId: secondId }) }), now + 1);
  assert.equal((await store.request(api, status(), now + 1)).result.state, "requested");
  const summary = result();
  await store.receive(message(home, now + 2, 3, { result: summary }), now + 2);
  assert.deepEqual((await store.request(api, status(), now + 2)).result, summary);
  for (const invalid of [confirmation({ routerId: away.routerId }), confirmation({ requestId: secondId }),
    confirmation({ expiresAt: now + 90 }), confirmation({ ref: "d".repeat(32) }),
    confirmation({ acceptMissing: false }), confirmation({ epoch: "e".repeat(32) })]) {
    assert.deepEqual(await store.request(api, invalid, now + 3), { state: "unavailable" });
  }
  const ambiguous = { async sendMessage(request) { sends.push(request); throw new Error("fixture timeout"); } };
  const confirms = await Promise.all([1, 2].map(() => store.request(ambiguous, confirmation(), now + 3)));
  assert.deepEqual(confirms.map(({ state }) => state).sort(), ["unavailable", "unknown"]);
  assert.equal(sends.length, 3);
  assert.deepEqual(JSON.parse(sends.at(-1).text.slice(prefix.length)), { ...confirmation(), issuedAt: now + 3, sequence: 1 });
  const cancelled = await store.request(api, { ...status(), action: "cancel", requestId }, now + 4);
  assert.deepEqual(cancelled.result, { requestId, state: "unknown" });
  await store.receive(message(home, now + 4, 4, { result: { requestId, state: "accepted" } }), now + 4);
  assert.deepEqual((await store.request(api, status(), now + 4)).result, { requestId, state: "accepted" });
  await store.receive(message(home, now + 5, 5), now + 5);
  assert.deepEqual((await store.request(api, status(), now + 5)).result, { requestId, state: "accepted" });
  await store.receive(message(home, now + 6, 6, { result: { requestId, state: "saved" } }), now + 6);
  await store.receive(message(home, now + 7, 7, { result: { requestId, state: "accepted" } }), now + 7);
  assert.deepEqual((await store.request(api, status(), now + 7)).result, { requestId, state: "saved" });
  assert.deepEqual(await store.request(api, preview(), now + 7), { state: "unavailable" });
  assert.equal((await store.request(api, preview({ requestId: secondId }), now + 7)).state, "requested");
});

test("cancellation stops a later fragment and preserves the replay fence", async t => {
  const { api, sends, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  const cancel = { ...status(), action: "cancel", requestId };
  const delayed = { async sendMessage(input) {
    sends.push(input);
    assert.deepEqual(await store.request(api, cancel, now + 1), { state: "cancelled", requestId });
    return { chat: { id: input.chat_id, type: "private" } };
  } };
  assert.deepEqual(await store.request(delayed, preview({ envelope: envelope(4608) }), now), { state: "unavailable" });
  assert.equal(sends.length, 1);
  assert.deepEqual(await store.request(api, preview(), now + 2), { state: "unavailable" });
  await store.receive(message(home, now + 2, 2, { result: result() }), now + 2);
  assert.equal((await store.request(api, status(), now + 2)).result, undefined);
  assert.equal((await store.request(api, preview({ requestId: secondId }), now + 3)).state, "requested");
  const [command] = sends.slice(-1);
  assert.equal(JSON.parse(command.text.slice(prefix.length)).parts, 1);
});

test("a delayed cancelled fragment carries an older claim sequence even in the same second", async t => {
  const { api, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  const delivered = [];
  const { promise: firstStarted, resolve: startFirst } = Promise.withResolvers();
  const { promise: firstReleased, resolve: releaseFirst } = Promise.withResolvers();
  const delayed = { async sendMessage(input) {
    const command = JSON.parse(input.text.slice(prefix.length));
    if (command.requestId === requestId) {
      startFirst();
      await firstReleased;
    }
    delivered.push(command);
    return api.sendMessage(input);
  } };
  const first = store.request(delayed, preview({ envelope: envelope(4608) }), now);
  await firstStarted;
  try {
    assert.equal((await store.request(api, { ...status(), action: "cancel", requestId }, now)).state, "cancelled");
    assert.equal((await store.request(delayed, preview({ requestId: secondId, envelope: envelope(4608) }), now)).state, "requested");
  } finally {
    releaseFirst();
  }
  assert.deepEqual(await first, { state: "unavailable" });
  assert.deepEqual(delivered.map(({ issuedAt, sequence, part }) => ({ issuedAt, sequence, part })), [
    { issuedAt: now, sequence: 2, part: 1 }, { issuedAt: now, sequence: 2, part: 2 }, { issuedAt: now, sequence: 1, part: 1 }
  ]);
});

test("wrong Bot API chat stops a two-part request, and new router epochs invalidate previews", async t => {
  const { api, sends, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  const displaced = { async sendMessage(input) {
    sends.push(input);
    return { chat: { id: away.agentBotId, type: "private" } };
  } };
  assert.equal((await store.request(displaced, preview({ envelope: envelope(4608) }), now)).state, "unknown");
  assert.equal(sends.length, 1);
  assert.deepEqual(await store.request(api, preview({ requestId: secondId }), now + 1), { state: "unavailable" });
  await store.receive(message(home, now + 2, 2, { result: result() }), now + 2);
  assert.equal((await store.request(api, status(), now + 2)).result.state, "preview");
  const nextEpoch = "e".repeat(32);
  await store.receive(message(home, now + 3, 3, { epoch: nextEpoch, fingerprint: "f".repeat(64) }), now + 3);
  await store.receive(message(home, now + 3, 2, { result: result() }), now + 3);
  assert.deepEqual(await store.request(api, confirmation(), now + 3), { state: "unavailable" });
  const statusAfterRotation = await store.request(api, status(), now + 3);
  assert.equal(statusAfterRotation.epoch, nextEpoch);
  assert.equal(statusAfterRotation.result, undefined);
});

for (const terminal of ["saved", "failed", "inspection-required"]) {
  test(`a restarted router needs an exact durable receipt to report ${terminal}`, async t => {
    const { api, db, sends, store } = fixture(t);
    await store.receive(message(home, now, 1), now);
    assert.equal((await store.request(api, preview(), now)).state, "requested");
    await store.receive(message(home, now + 1, 2, { result: result() }), now + 1);
    assert.equal((await store.request(api, confirmation(), now + 2)).state, "requested");

    const unknown = { requestId, state: "unknown" };
    const restartedAt = now + 13 * 60 + 15;
    const nextEpoch = "e".repeat(32);
    const dbAfterRestart = subscriptionEditorStore(db, [home, away], owner);
    assert.deepEqual(await dbAfterRestart.request(api, status(), restartedAt), { state: "unavailable", result: unknown, blocked: true });
    const report = async (after, id, fields) => dbAfterRestart.receive(message(home, restartedAt + after, id,
      { epoch: nextEpoch, ...fields }), restartedAt + after);
    await report(0, 3, {});
    const expected = { state: "ready", routerId: home.routerId, epoch: nextEpoch, fingerprint, subscriptions: [],
      result: unknown, blocked: true };
    assert.deepEqual(await dbAfterRestart.request(api, status(), restartedAt), expected);

    const recovery = { requestId, epoch, sequence: 1, state: terminal };
    await report(1, 4, { result: { requestId, state: "saved" } });
    await report(2, 5, { recovery: { ...recovery, sequence: 2 } });
    await report(3, 6, { recovery: { ...recovery, epoch: nextEpoch } });
    await report(4, 7, { recovery: { ...recovery, requestId: secondId } });
    await dbAfterRestart.receive(message(away, restartedAt + 5, 1, { routerId: home.routerId, recovery }), restartedAt + 5);
    await report(6, 8, { recovery: { ...recovery, state: "accepted" } });
    await dbAfterRestart.receive(message(home, restartedAt + 6, 2, { result: { requestId, state: "saved" } }), restartedAt + 6);
    assert.deepEqual(await dbAfterRestart.request(api, status(), restartedAt + 6), expected);
    const freshConfirm = confirmation({ epoch: nextEpoch, expiresAt: restartedAt + 120 });
    const freshPreview = preview({ requestId: secondId, epoch: nextEpoch, expiresAt: restartedAt + 120 });
    assert.deepEqual(await dbAfterRestart.request(api, freshConfirm, restartedAt + 6), { state: "unavailable" });
    assert.deepEqual(await dbAfterRestart.request(api, freshPreview, restartedAt + 6), { state: "unavailable" });
    assert.deepEqual(await dbAfterRestart.request(api, { ...status(), action: "cancel", requestId }, restartedAt + 6), expected);
    assert.equal(sends.length, 2);

    await report(7, 9, { recovery });
    const settled = await dbAfterRestart.request(api, status(), restartedAt + 7);
    assert.deepEqual(settled.result, { requestId, state: terminal });
    assert.equal(settled.blocked, terminal === "inspection-required" ? true : undefined);
    assert.equal((await dbAfterRestart.request(api, freshPreview, restartedAt + 7)).state,
      terminal === "inspection-required" ? "unavailable" : "requested");
    if (terminal !== "inspection-required") {
      assert.equal(JSON.parse(sends.at(-1).text.slice(prefix.length)).sequence, 2);
    }
  });
}

test("checked same-key evidence settles only after the actual confirmation deadline and skew", async t => {
  const { api, db, sends, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  assert.equal((await store.request(api, preview(), now)).state, "requested");
  await store.receive(message(home, now + 1, 2, { result: result() }), now + 1);
  const lost = { async sendMessage() { throw new Error("fixture nondelivery"); } };
  assert.equal((await store.request(lost, confirmation(), now + 2)).state, "unknown");
  const [claim] = db.all("SELECT request_fingerprint, request_expires_at FROM fleet_subscription_editor");
  assert.equal(claim.request_fingerprint, fingerprint);
  assert.equal(claim.request_expires_at, confirmation().expiresAt);

  const nextEpoch = "e".repeat(32);
  const afterRestart = subscriptionEditorStore(db, [home, away], owner);
  const fresh = time => preview({ requestId: secondId, epoch: nextEpoch, expiresAt: time + 180 });
  const lastSkewSecond = confirmation().expiresAt + 5;
  await afterRestart.receive(message(home, lastSkewSecond, 3, { epoch: nextEpoch, receiptChecked: true }), lastSkewSecond);
  assert.equal((await afterRestart.request(api, status(), lastSkewSecond)).blocked, true);
  assert.deepEqual(await afterRestart.request(api, fresh(lastSkewSecond), lastSkewSecond), { state: "unavailable" });

  const firstExpiredSecond = lastSkewSecond + 1;
  await afterRestart.receive(message(home, lastSkewSecond, 4, { epoch: nextEpoch, receiptChecked: true }), firstExpiredSecond);
  assert.equal((await afterRestart.request(api, status(), firstExpiredSecond)).blocked, true);
  await afterRestart.receive(message(home, firstExpiredSecond, 5, { epoch: nextEpoch }), firstExpiredSecond);
  assert.equal((await afterRestart.request(api, status(), firstExpiredSecond)).blocked, true);
  await afterRestart.receive(message(home, firstExpiredSecond, 6, { epoch: nextEpoch, receiptChecked: true }), firstExpiredSecond);
  const settled = await afterRestart.request(api, status(), firstExpiredSecond);
  assert.deepEqual(settled.result, { requestId, state: "not-delivered" });
  assert.equal(settled.blocked, undefined);
  assert.equal((await afterRestart.request(api, fresh(firstExpiredSecond), firstExpiredSecond)).state, "requested");
  assert.deepEqual(sends.map(({ text }) => JSON.parse(text.slice(prefix.length)).action), ["preview", "preview"]);
});

test("an older checked durable watermark can prove non-delivery", async t => {
  const { api, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  assert.equal((await store.request(api, preview(), now)).state, "requested");
  assert.equal((await store.request(api, { ...status(), action: "cancel", requestId }, now)).state, "cancelled");
  assert.equal((await store.request(api, preview({ requestId: secondId }), now)).state, "requested");
  await store.receive(message(home, now + 1, 2, { result: result({ requestId: secondId }) }), now + 1);
  assert.equal((await store.request(api, confirmation({ requestId: secondId }), now + 2)).state, "requested");
  const late = confirmation().expiresAt + 6;
  await store.receive(message(home, late, 3, { receiptChecked: true, recovery: { requestId, epoch, sequence: 1, state: "saved" } }), late);
  assert.deepEqual((await store.request(api, status(), late)).result, { requestId: secondId, state: "not-delivered" });
});

for (const reason of ["rotated key", "conflicting equal receipt", "conflicting newer receipt", "previously accepted"]) {
  test(`checked absence cannot settle after ${reason}`, async t => {
    const { api, store } = fixture(t);
    await store.receive(message(home, now, 1), now);
    await store.request(api, preview(), now);
    await store.receive(message(home, now + 1, 2, { result: result() }), now + 1);
    await store.request(api, confirmation(), now + 2);
    const nextEpoch = "e".repeat(32);
    const afterDeadline = confirmation().expiresAt + 6;
    let evidence;
    if (reason === "rotated key") evidence = { fingerprint: "f".repeat(64) };
    else if (reason === "previously accepted") evidence = { recovery: { requestId, epoch, sequence: 1, state: "accepted" } };
    else evidence = { recovery: { requestId: secondId, epoch, sequence: reason.includes("newer") ? 2 : 1, state: "saved" } };
    await store.receive(message(home, afterDeadline, 3, { epoch: nextEpoch, receiptChecked: true, ...evidence }), afterDeadline);
    await store.receive(message(home, afterDeadline + 1, 4, { epoch: "f".repeat(32), receiptChecked: true }), afterDeadline + 1);
    const held = await store.request(api, status(), afterDeadline + 1);
    assert.deepEqual(held.result, { requestId, state: "unknown" });
    assert.equal(held.blocked, true);
    assert.deepEqual(await store.request(api, preview({ requestId: secondId, epoch: held.epoch, expiresAt: afterDeadline + 180 }), afterDeadline + 1),
      { state: "unavailable" });
  });
}

test("exact same-epoch local reconciliation supersedes inspection and stale in-memory acceptance", async t => {
  const { api, sends, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  await store.request(api, preview(), now);
  await store.receive(message(home, now + 1, 2, { result: result() }), now + 1);
  await store.request(api, confirmation(), now + 2);
  const exact = { requestId, epoch, sequence: 1 };
  const accepted = { requestId, state: "accepted" };
  await store.receive(message(home, now + 3, 3, { recovery: { ...exact, state: "inspection-required" } }), now + 3);
  assert.equal((await store.request(api, status(), now + 3)).blocked, true);
  await store.receive(message(home, now + 4, 4, { result: accepted, recovery: { ...exact, sequence: 2, state: "reconciled" } }), now + 4);
  assert.deepEqual((await store.request(api, status(), now + 4)).result, { requestId, state: "inspection-required" });
  await store.receive(message(home, now + 5, 5, { result: accepted, recovery: { ...exact, state: "reconciled" } }), now + 5);
  await store.receive(message(home, now + 6, 6, { result: accepted }), now + 6);
  const settled = await store.request(api, status(), now + 6);
  assert.deepEqual(settled.result, { requestId, state: "reconciled" });
  assert.equal(settled.blocked, undefined);
  assert.equal((await store.request(api, preview({ requestId: secondId }), now + 6)).state, "requested");
  assert.deepEqual(sends.map(({ text }) => JSON.parse(text.slice(prefix.length)).action), ["preview", "confirm", "preview"]);
});

test("the router preview can extend confirmation time without extending the encrypted draft lifetime", async t => {
  const { api, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  assert.equal((await store.request(api, preview(), now)).state, "requested");
  const firstObservation = now + 178;
  const lateReceipt = now + 182;
  const summary = result({ expiresAt: firstObservation + 180 });
  await store.receive(message(home, firstObservation, 2, { result: { ...summary, expiresAt: summary.expiresAt + 1 } }), lateReceipt);
  await store.receive(message(home, firstObservation, 3, { result: summary }), lateReceipt);
  assert.deepEqual((await store.request(api, status(), lateReceipt)).result, summary);
  assert.deepEqual(await store.request(api, preview({ requestId: secondId, expiresAt: lateReceipt + 180 }), lateReceipt),
    { state: "unavailable" });
  assert.equal((await store.request(api, confirmation({ expiresAt: summary.expiresAt }), lateReceipt)).state, "requested");
});

test("a bounded replay ledger prunes expired cancelled claims without losing recent ones", async t => {
  const { api, db, store } = fixture(t);
  await store.receive(message(home, now, 1), now);
  for (let i = 1; i <= 8; i++) {
    const requestId = i.toString(16).repeat(32);
    assert.equal((await store.request(api, preview({ requestId }), now)).state, "requested");
    assert.equal((await store.request(api, { ...status(), action: "cancel", requestId }, now)).state, "cancelled");
  }
  assert.equal((await store.request(api, preview({ requestId: "9".repeat(32) }), now)).state, "unavailable");
  assert.equal(JSON.parse(db.all("SELECT seen FROM fleet_subscription_editor")[0].seen).length, 8);
  const after = now + 180;
  await store.receive(message(home, after, 2), after);
  assert.equal((await store.request(api, preview({ requestId: "9".repeat(32), expiresAt: after + 180 }), after)).state, "requested");
  assert.equal(JSON.parse(db.all("SELECT seen FROM fleet_subscription_editor")[0].seen).length, 1);
});
