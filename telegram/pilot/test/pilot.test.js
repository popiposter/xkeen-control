import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { agentIdentity } from "../agent.js";
import { authorizeApp, operatorBotMatches, pilotOperator } from "../tgcloud/lib/operator.js";
import { agentReply, probeButton, probeText } from "../tgcloud/lib/protocol.js";
import { pilotStore } from "../tgcloud/lib/store.js";

const config = {
  operatorUserId: 101, operatorBotId: 102, agentBotId: 103,
  operatorUsername: "@pilot_operator_bot", agentUsername: "@pilot_agent_bot",
  appUrl: "https://app42.tgcloud.ai/"
};
const baseTime = 1_800_000_000;

function message(id, bot, text, date = baseTime, extra = {}) {
  return { from: { id, is_bot: bot }, chat: { id, type: "private" }, date, text, ...extra };
}

function fixture(t) {
  const sql = new DatabaseSync(":memory:");
  t.after(() => sql.close());
  sql.exec(`CREATE TABLE pilot_probe (
    slot INTEGER PRIMARY KEY, agent_id INTEGER NOT NULL, menu_id INTEGER NOT NULL,
    probe_id TEXT NOT NULL, started_at INTEGER NOT NULL, expires_at INTEGER NOT NULL,
    state TEXT NOT NULL, answered_at INTEGER
  )`);
  const store = pilotStore({
    run(statement, params) {
      return { rowsAffected: sql.prepare(statement).run(params).changes };
    },
    get(statement, params) {
      return sql.prepare(statement).get(params);
    }
  });
  let now = baseTime;
  const sent = [];
  const callbacks = [];
  const menus = [];
  const api = {
    async getMe() {
      return { id: 102, is_bot: true, username: "pilot_operator_bot" };
    },
    async sendMessage(payload) {
      sent.push(payload);
      return { chat: { id: typeof payload.chat_id === "number" ? payload.chat_id : 103, type: "private" } };
    },
    async answerCallbackQuery(payload) { callbacks.push(payload); },
    async setChatMenuButton(payload) { menus.push(payload); }
  };
  const operator = pilotOperator(api, store, config, () => now);
  return { store, operator, api, sent, callbacks, menus, advance(seconds) { now += seconds; } };
}

test("BotFullInfo verifies both bot identities while the agent still requires an empty webhook", async () => {
  const agent = { id: 103, is_bot: true, username: "pilot_agent_bot" };
  const operator = { id: 102, is_bot: true, username: "pilot_operator_bot" };
  assert.equal(await agentIdentity(async method => method === "getMe" ? agent : { url: "" }), agent);
  await assert.rejects(agentIdentity(async method => method === "getMe" ? agent : { url: "https://example.test/" }), {
    message: "agent-webhook-active"
  });
  assert.equal(operatorBotMatches(operator, config), true);
  assert.equal(operatorBotMatches(agent, config), false);
  assert.equal(operatorBotMatches({ ...operator, is_bot: false }, config), false);
});

function callback(id = 77, date = baseTime, userId = 101) {
  return {
    id: "callback-" + id,
    data: probeButton,
    from: { id: userId, is_bot: false },
    message: message(102, true, "menu", date, { chat: { id: 101, type: "private" }, message_id: id })
  };
}

test("private menu, cloud-to-agent probe and correlated agent-to-cloud reply", async t => {
  const { operator, store, sent, menus } = fixture(t);
  await operator.onMessage(message(101, false, "/start"));
  assert.equal(menus[0].menu_button.web_app.url, config.appUrl);
  assert.equal(sent[0].reply_markup.inline_keyboard[0][0].callback_data, probeButton);

  await Promise.all([operator.onCallback(callback()), operator.onCallback(callback())]);
  assert.equal(sent.filter(item => item.chat_id === config.agentUsername).length, 1);
  assert.equal((await store.latest(103, baseTime)).state, "waiting");

  const ping = message(102, true, sent[1].text);
  const reply = agentReply(ping, 102, baseTime);
  assert.equal(reply, probeText("pong", "77-" + baseTime));

  await operator.onMessage(message(999, true, reply));
  await operator.onMessage(message(103, true, probeText("pong", "78-" + baseTime)));
  assert.equal((await store.latest(103, baseTime)).state, "waiting");
  await Promise.all([operator.onMessage(message(103, true, reply)), operator.onMessage(message(103, true, reply))]);
  assert.equal(sent.length, 3);
  assert.deepEqual(await store.latest(103, baseTime), {
    state: "verified", startedAt: baseTime, answeredAt: baseTime
  });
  assert.deepEqual(await store.latest(999, baseTime), { state: "idle" });
});

test("foreign, forwarded, edited, group, stale and wrong-direction input is refused", async t => {
  const { operator, sent, menus, advance } = fixture(t);
  await operator.onMessage(message(999, false, "/start"));
  await operator.onMessage(message(101, false, "/start", baseTime, { forward_origin: {} }));
  await operator.onCallback(callback(77, baseTime, 999));
  await operator.onCallback({ ...callback(), message: { ...callback().message, chat: { id: 101, type: "group" } } });
  advance(121);
  await operator.onCallback(callback());
  assert.equal(sent.length, 0);
  assert.equal(menus.length, 0);

  const ping = probeText("ping", "77-" + baseTime);
  assert.equal(agentReply(message(102, true, ping + "\n"), 102, baseTime), null);
  assert.equal(agentReply(message(102, true, ping, baseTime, { sender_chat: {} }), 102, baseTime), null);
  assert.equal(agentReply(message(102, true, ping, baseTime, { edit_date: baseTime }), 102, baseTime), null);
  assert.equal(agentReply(message(102, true, ping), 102, baseTime + 121), null);
  assert.equal(agentReply(message(102, true, probeText("pong", "77-" + baseTime)), 102, baseTime), null);
});

test("unconfirmed send is not replayed and a matching late receipt can verify it", async t => {
  const { operator, api, store, advance } = fixture(t);
  const send = api.sendMessage;
  api.sendMessage = async () => { throw new Error("ambiguous test fixture"); };
  await operator.onCallback(callback());
  assert.equal((await store.latest(103, baseTime)).state, "unknown");
  api.sendMessage = send;
  advance(12);
  await operator.onCallback(callback());
  assert.equal((await store.latest(103, baseTime + 12)).state, "unknown");
  await operator.onMessage(message(103, true, probeText("pong", "77-" + baseTime)));
  assert.equal((await store.latest(103, baseTime + 12)).state, "verified");
});

test("overlapping and expired exchange stays bounded to the latest slot", async t => {
  const { operator, store, advance } = fixture(t);
  await operator.onCallback(callback());
  advance(15);
  await operator.onCallback(callback(78, baseTime + 15));
  assert.equal((await store.latest(103, baseTime + 15)).startedAt, baseTime);
  advance(106);
  await operator.onMessage(message(103, true, probeText("pong", "77-" + baseTime), baseTime + 121));
  assert.equal((await store.latest(103, baseTime + 121)).state, "expired");
  await operator.onCallback(callback(79, baseTime + 121));
  assert.equal((await store.latest(103, baseTime + 121)).startedAt, baseTime + 121);
});

test("Mini App reads require the pinned operator and fresh private launch data", () => {
  const initData = { user: { id: 101 }, auth_date: baseTime };
  assert.equal(authorizeApp({ initData }, 101, baseTime), true);
  const stringDate = { ...initData, auth_date: String(baseTime) };
  assert.equal(authorizeApp({ initData: stringDate }, 101, baseTime), true);
  assert.equal(authorizeApp({ initData: stringDate }, 101, baseTime + 601), false);
  assert.equal(authorizeApp({ initData: { ...initData, auth_date: baseTime + "bad" } }, 101, baseTime), false);
  assert.equal(authorizeApp({ initData: { ...initData, chat_type: "group" } }, 101, baseTime), false);
  assert.equal(authorizeApp({ initData }, 103, baseTime), false);
  assert.equal(authorizeApp({ initData }, 101, baseTime + 601), false);
  assert.equal(authorizeApp({ user: initData.user }, 101, baseTime), false);
});
