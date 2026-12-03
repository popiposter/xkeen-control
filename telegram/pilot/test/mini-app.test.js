import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { runInNewContext } from "node:vm";
import { test } from "node:test";

const source = await readFile(new URL("../mini-app/pilot.js", import.meta.url), "utf8");

function openApp(webApp, localStorage, search = "") {
  function container() {
    return {
      value: "",
      children: [],
      dataset: {},
      style: { setProperty() {} },
      setAttribute(name, value) { this[name] = value; },
      addEventListener(event, handler) { this[event] = handler; },
      focus() { this.focused = true; },
      append(...children) { if (!this.children.length) this.value = children[0].value; this.children.push(...children); },
      replaceChildren() { this.children = []; this.value = ""; }
    };
  }
  const elements = {
    status: { textContent: "" },
    timestamp: { hidden: true },
    "page-title": { textContent: "Роутеры" },
    "router-context": { hidden: false },
    "router-timestamp": {},
    "alerts-empty": {},
    "alerts-target-note": { hidden: true },
    "alerts-list": container(),
    "alerts-unread": { dataset: {} },
    "alerts-stale": { hidden: true },
    fleet: { hidden: true },
    "pilot-title": { hidden: false },
    router: container(),
    connection: { dataset: {} },
    xray: {},
    "pool-summary": {},
    "pool-health": container(),
    "pool-metric": {},
    pool: container(),
    quality: { hidden: true },
    "quality-empty": { hidden: true },
    "quality-status": {},
    "quality-results": container(),
    "quality-recommendation": { hidden: true },
    "start-quality": {
      disabled: true,
      addEventListener(event, handler) { this[event] = handler; }
    },
    "quality-confirm": {
      addEventListener(event, handler) { this[event] = handler; },
      showModal() { this.open = true; }
    },
    "confirm-title": {},
    "preview-apply": { addEventListener(event, handler) { this[event] = handler; } },
    "apply-status": { dataset: {} },
    "apply-confirm": {
      addEventListener(event, handler) { this[event] = handler; },
      showModal() { this.open = true; }
    },
    "apply-title": {},
    "confirm-apply": {},
    "apply-preview-status": {},
    "apply-preview-pools": {},
    "apply-before": container(),
    "apply-before-title": {},
    "apply-after": container(),
    "apply-after-title": {},
    subscriptions: { hidden: true },
    "subscriptions-empty": { hidden: true },
    "subscriptions-status": {},
    "subscriptions-result": container(),
    "start-subscriptions": {
      disabled: true,
      addEventListener(event, handler) { this[event] = handler; }
    },
    "subscriptions-confirm": {
      addEventListener(event, handler) { this[event] = handler; },
      showModal() { this.open = true; }
    },
    "subscriptions-confirm-title": {},
    refresh: {
      disabled: true,
      addEventListener(event, handler) { this[event] = handler; }
    }
  };
  for (const id of ["overview", "quality", "subscriptions", "alerts"]) {
    elements[`tab-${id}`] = container();
    elements[`section-${id}`] = { hidden: id !== "overview" };
  }
  const timers = new Map();
  let nextTimer = 1;
  runInNewContext(source, {
    window: { Telegram: webApp && { WebApp: webApp }, localStorage, location: { search }, scrollTo() {} },
    document: { documentElement: { dataset: {} }, getElementById: id => elements[id], createElement: container },
    URLSearchParams,
    setTimeout(handler) {
      const id = nextTimer++;
      timers.set(id, handler);
      return id;
    },
    clearTimeout(id) { timers.delete(id); }
  });
  return { ...elements, timers };
}

test("standalone page requires an authenticated Telegram launch", () => {
  const { status, refresh } = openApp(undefined);
  assert.match(status.textContent, /из личного меню/);
  assert.equal(refresh.disabled, true);
});

test("the bell keeps unopened fleet alerts unread and the router selection intact", () => {
  const saved = new Map();
  const storage = { getItem: key => saved.get(key), setItem: (key, value) => saved.set(key, value) };
  const app = {
    initData: "synthetic",
    ready() {},
    Serverless: {
      call(_name, _input, reply) {
        reply(null, { routers: [
          { routerId: "home-fixture", alias: "Дом", connection: "online",
            alerts: [{ kind: "release", version: "0.4.32", at: 1_800_000_000 }] },
          { routerId: "remote-fixture", alias: "Дача", connection: "online",
            alerts: [{ kind: "maintenance", state: "attention", subscriptionsFailed: 2, at: 1_800_000_060 }] }
        ] });
      }
    }
  };
  const view = openApp(app, storage);
  assert.equal(view["section-overview"].hidden, false);
  assert.equal(view["section-alerts"].hidden, true);
  assert.equal(view["alerts-unread"].textContent, "2");
  view.router.value = "remote-fixture";
  view.router.onchange();
  view["tab-alerts"].click();
  assert.equal(view["section-alerts"].hidden, false);
  assert.equal(view["section-overview"].hidden, true);
  assert.equal(view["router-context"].hidden, true);
  assert.equal(view["tab-alerts"]["aria-selected"], "true");
  assert.equal(view["alerts-unread"].textContent, "2");
  const [first, second] = view["alerts-list"].children.map(row => row.children[0]);
  assert.match(first.children[0].children[0].textContent, /с замечаниями/);
  assert.match(first.children[0].children[1].textContent, /^Дача/);
  assert.match(first.children[1].children[0].textContent, /Ошибки подписок · 2/);
  assert.match(second.children[0].children[0].textContent, /0\.4\.32/);
  first.open = true;
  first.toggle();
  assert.equal(view["alerts-unread"].textContent, "1");
  let handled = false;
  view["tab-alerts"].keydown({ key: "ArrowRight", preventDefault() { handled = true; } });
  assert.equal(handled, true);
  assert.equal(view["tab-overview"].focused, true);
  assert.equal(view["tab-overview"].tabIndex, 0);
  assert.equal(view["router-context"].hidden, false);
  view.refresh.click();
  assert.equal(view.router.value, "remote-fixture");
  assert.equal(openApp(app, storage)["alerts-unread"].textContent, "1");
});

test("notification opens one matching report, and activation finds new fleet alerts", () => {
  const at = 1_800_000_060;
  const maintenance = { kind: "maintenance", state: "completed", at, report: {
    subscriptions: 3, subscriptionsOff: false, subscriptionsUpdated: 1, eligible: 12, answered: 10,
    speedTested: 6, geodata: "completed", review: "ran", decision: "pool-unchanged", applied: "no-op",
    pool: [{ name: "Oslo 2", countryCode: "NO", rttMs: 42, downKbps: 50123 }]
  } };
  const routers = [
    { routerId: "home-fixture", alias: "Дом", connection: "online", alerts: [maintenance] },
    { routerId: "remote-fixture", alias: "Дача", connection: "online", alerts: [maintenance] }
  ];
  const listeners = {};
  const app = {
    initData: "synthetic", ready() {},
    onEvent(event, handler) { listeners[event] = handler; },
    Serverless: { call(_name, _input, reply) { reply(null, { routers }); } }
  };
  const view = openApp(app, undefined, "?alert=remote-fixture%2F" + at);
  const [home, remote] = view["alerts-list"].children.map(row => row.children[0]);
  assert.equal(view["section-alerts"].hidden, false);
  assert.equal(view["alerts-unread"].textContent, "1");
  assert.equal(home.open, undefined);
  assert.equal(remote.open, true);
  assert.equal(remote.children[0].focused, true);
  assert.match(remote.children[1].children[2].children[0].children[0].textContent, /Oslo 2/);
  routers[0].alerts.push({ kind: "release", version: "0.5.0", at: at + 1 });
  listeners.activated();
  assert.equal(view["alerts-unread"].textContent, "2");
  assert.equal(view["alerts-list"].children[2].children[0].open, true);
  const expired = openApp(app, undefined, "?alert=remote-fixture%2F" + (at - 1));
  assert.equal(expired["alerts-target-note"].hidden, false);
  assert.equal(expired["alerts-unread"].textContent, "3");
});

test("expired launch data visibly marks the alert counter stale without clearing the rendered report", () => {
  const listeners = {};
  let expired = false;
  let calls = 0;
  const routers = [{
    routerId: "home-fixture", alias: "Дом", connection: "online",
    alerts: [{ kind: "release", version: "0.5.0", at: 1_800_000_000 }]
  }];
  const app = {
    initData: "synthetic", ready() {},
    onEvent(event, handler) { listeners[event] = handler; },
    Serverless: {
      call(_name, _input, reply) {
        calls++;
        if (expired) reply({ parameters: { code: "ACCESS_DENIED" } });
        else reply(null, { routers });
      }
    }
  };
  const view = openApp(app);
  assert.equal(view["alerts-stale"].hidden, true);
  expired = true;
  listeners.activated();
  assert.equal(view["alerts-stale"].hidden, false);
  assert.equal(view["alerts-unread"].textContent, "1");
  assert.match(view["tab-alerts"]["aria-label"], /устарели/);
  assert.equal(view.fleet.hidden, false);
  listeners.activated();
  assert.equal(calls, 2);
});

test("subscription refresh confirms the chosen router and renders its distinct outcome", () => {
  const requests = [];
  let result;
  const view = openApp({
    initData: "synthetic", ready() {},
    Serverless: {
      call(method, input, reply) {
        if (method === "startRefresh") {
          requests.push(input.routerId);
          result = { state: "requested" };
          reply(null, result);
          return;
        }
        reply(null, { routers: [
          { routerId: "home-fixture", alias: "Дом", connection: "online", xrayRunning: true },
          { routerId: "remote-fixture", alias: "Дача", connection: "online", xrayRunning: true,
            refreshEpoch: "0123456789abcdef0123456789abcdef", refresh: result }
        ] });
      }
    }
  });
  assert.equal(view.subscriptions.hidden, true);
  view["tab-subscriptions"].click();
  view.router.value = "remote-fixture";
  view.router.onchange();
  const action = view["start-subscriptions"];
  const dialog = view["subscriptions-confirm"];
  action.click();
  assert.match(view["subscriptions-confirm-title"].textContent, /«Дача»/);
  dialog.returnValue = "cancel";
  dialog.close();
  assert.deepEqual(requests, []);
  action.click();
  dialog.returnValue = "start";
  dialog.close();
  assert.deepEqual(requests, ["remote-fixture"]);
  assert.equal(action.disabled, true);
  result = { state: "completed", total: 3, changed: 1, unchanged: 1, deferred: 0, review: 1, failed: 0 };
  view.refresh.click();
  assert.equal(view["subscriptions-result"].children[3].children[1].textContent, 1);
  assert.equal(view["subscriptions-result"].children[3].dataset.attention, "true");
  assert.equal(action.disabled, false);
});

test("pool apply previews the named router and dispatches only after matching confirmation", () => {
  const ref = "a".repeat(32);
  const token = "b".repeat(32);
  const calls = [];
  let outcome;
  const view = openApp({
    initData: "synthetic", ready() {},
    Serverless: {
      call(method, input, reply) {
        if (method === "poolApply") {
          calls.push({ ...input });
          if (input.token) {
            outcome = { issuedAt: 123, state: "accepted" };
            reply(null, { issuedAt: 123, state: "requested" });
            return;
          }
          reply(null, { state: "preview", routerId: input.routerId, token, expiresAt: Math.floor(Date.now() / 1000) + 60,
            before: [{ name: "Париж", countryCode: "FR", kept: false }, { name: "Осло", countryCode: "NO", kept: true }],
            after: [{ name: "Берлин", countryCode: "DE", kept: false }, { name: "Осло", countryCode: "NO", kept: true }] });
          return;
        }
        reply(null, { routers: [
          { routerId: "home-fixture", alias: "Дом", connection: "online", xrayRunning: true, qualityEnabled: true },
          { routerId: "remote-fixture", alias: "Дача", connection: "online", xrayRunning: true, qualityEnabled: true,
            applyOffer: outcome ? undefined : { ref }, apply: outcome, quality: { state: "completed", candidates: [] } }
        ] });
      }
    }
  });
  const button = view["preview-apply"];
  const dialog = view["apply-confirm"];
  assert.equal(button.hidden, true);
  view["tab-quality"].click();
  view.router.value = "remote-fixture";
  view.router.onchange();
  button.click();
  assert.match(view["apply-title"].textContent, /«Дача»/);
  assert.equal(view["apply-before-title"].textContent, "Текущий пул · 2");
  assert.equal(view["apply-after-title"].textContent, "После применения · 2");
  assert.equal(view["apply-before"].children[0].children[1].children[1].textContent, "Уйдёт");
  assert.equal(view["apply-after"].children[0].children[1].children[1].textContent, "Добавится");
  assert.equal(view["apply-after"].children[1].children[1].children[1].textContent, "Останется");
  dialog.returnValue = "cancel";
  dialog.close();
  assert.deepEqual(calls, [{ routerId: "remote-fixture", ref }]);

  button.click();
  view.router.value = "home-fixture";
  view.router.onchange();
  dialog.returnValue = "start";
  dialog.close();
  assert.equal(calls.filter(call => call.token).length, 0);

  view.router.value = "remote-fixture";
  view.router.onchange();
  button.click();
  dialog.returnValue = "start";
  dialog.close();
  dialog.close();
  assert.deepEqual(calls.filter(call => call.token), [{ routerId: "remote-fixture", token }]);
  assert.equal(view["start-quality"].disabled, true);
  assert.match(view["apply-status"].textContent, /Роутер меняет пул/);
  outcome.state = "applied";
  view.refresh.click();
  assert.match(view["apply-status"].textContent, /применён и проверен/);
});

test("a router's apply outcome stays visible after measurement is disabled", () => {
  const view = openApp({
    initData: "synthetic", ready() {},
    Serverless: {
      call(_method, _input, reply) {
        reply(null, { routers: [
          { routerId: "home-fixture", alias: "Дом", connection: "online", qualityEnabled: false,
            apply: { issuedAt: 123, state: "inspection-required" } },
          { routerId: "remote-fixture", alias: "Дача", connection: "online", qualityEnabled: false }
        ] });
      }
    }
  });
  assert.equal(view.quality.hidden, true);
  assert.equal(view["apply-status"].hidden, false);
  assert.match(view["apply-status"].textContent, /Проверьте конфигурацию и журнал/);
  view.router.value = "remote-fixture";
  view.router.onchange();
  assert.equal(view["apply-status"].hidden, true);
});

test("Mini App switches between distinct router snapshots", () => {
  const { fleet, router, connection, xray, pool, "router-timestamp": timestamp } = openApp({
    initData: "synthetic",
    ready() {},
    Serverless: {
      call(_name, _input, callback) {
        callback(null, { routers: [
          { routerId: "home-fixture", alias: "Дом", connection: "online", xrayRunning: true,
            observedAt: 1_800_000_000, pool: [{ state: "up", rttMs: 42, name: "Frankfurt #1", countryCode: "DE" }], selected: 1 },
          { routerId: "remote-fixture", alias: "Дача", connection: "offline", xrayRunning: false,
            observedAt: 1_799_999_600, pool: [{ state: "down" }], selected: 0 }
        ] });
      }
    }
  });
  assert.equal(fleet.hidden, false);
  assert.equal(connection.textContent, "На связи");
  const [identity, latency] = pool.children[0].children;
  assert.equal(identity.children[0].textContent, "Frankfurt #1");
  assert.equal(identity.children[1].children[0].textContent, "Германия");
  assert.equal(pool.children[0].dataset.selected, "true");
  assert.match(latency.children[0].textContent, /42 мс/);
  router.value = "remote-fixture";
  router.onchange();
  assert.equal(connection.textContent, "Нет связи");
  assert.match(xray.textContent, /на момент снимка/);
  assert.equal(pool.children[0].children[0].children[0].textContent, "Узел 1");
  assert.match(pool.children[0].children[0].children[1].children[0].textContent, /недоступен/);
  assert.equal(timestamp.textContent, new Date(1_799_999_600 * 1000).toLocaleString("ru-RU"));
});

test("speed test sends only after naming and confirming the selected router", () => {
  const dispatched = [];
  const { "start-quality": start, "quality-confirm": dialog, "confirm-title": title, "quality-status": status } =
    openApp({
      initData: "synthetic",
      ready() {},
      Serverless: {
        call(name, input, callback) {
          if (name === "startQuality") {
            dispatched.push(input.routerId);
            callback(null, { state: "requested" });
            return;
          }
          callback(null, { routers: [
            { routerId: "home-fixture", alias: "Дом", connection: "online", xrayRunning: true,
              observedAt: 1_800_000_000, qualityEnabled: true,
              quality: dispatched.length ? { state: "requested" } : undefined }
          ] });
        }
      }
    });
  start.click();
  assert.match(title.textContent, /«Дом»/);
  assert.deepEqual(dispatched, []);
  dialog.returnValue = "cancel";
  dialog.close();
  assert.deepEqual(dispatched, []);
  start.click();
  dialog.returnValue = "start";
  dialog.close();
  assert.deepEqual(dispatched, ["home-fixture"]);
  assert.match(status.textContent, /Ожидаем ответ/);
  assert.equal(start.disabled, true);
});

test("speed ranking pairs a country and name with their metrics and keeps older rows readable", () => {
  const { "quality-results": results } = openApp({
    initData: "synthetic",
    ready() {},
    Serverless: {
      call(_name, _input, callback) {
        callback(null, { routers: [{
          routerId: "home-fixture", alias: "Дом", connection: "online", xrayRunning: true, qualityEnabled: true,
          quality: { state: "completed", probed: 4, eligible: 4, measured: 2, candidates: [
            { name: "Frankfurt #1", countryCode: "DE", rttMs: 42, downloadMbps: 75.5, uploadMbps: 12 },
            { rttMs: 57 }
          ] }
        }] });
      }
    }
  });
  const [identity, metrics] = results.children[0].children;
  assert.equal(identity.children[0].textContent, "Frankfurt #1");
  assert.deepEqual(identity.children[1].children.map(node => node.textContent), ["#1", "Германия"]);
  assert.deepEqual(metrics.children.map(node => node.textContent), ["42 мс", "загрузка 75.5 Мбит/с", "отдача 12 Мбит/с"]);
  const [legacy] = results.children[1].children;
  assert.equal(legacy.children[0].textContent, "Узел 2");
  assert.deepEqual(legacy.children[1].children.map(node => node.textContent), ["#2"]);
});

test("Mini App reads the current result and discards a late response", () => {
  const requests = [];
  const { status, timestamp, refresh, timers } = openApp({
    initData: "synthetic",
    ready() {},
    Serverless: {
      call(name, input, callback) {
        assert.equal(name, "getRouter");
        assert.equal(Object.keys(input).length, 0);
        requests.push(callback);
      }
    }
  });
  timers.get(1)();
  assert.match(status.textContent, /вовремя/);
  refresh.click();
  requests[0](null, { state: "verified", answeredAt: 1_800_000_000 });
  assert.match(status.textContent, /Загружаем/);
  requests[1](null, { state: "verified", answeredAt: 1_800_000_000 });
  assert.match(status.textContent, /в обе стороны/);
  assert.equal(timestamp.hidden, false);
  assert.equal(refresh.disabled, false);
});

test("Mini App handles rejection even when SDK responds synchronously", () => {
  const { status, refresh } = openApp({
    initData: "synthetic",
    ready() {},
    Serverless: {
      call(name, input, callback) {
        callback({ parameters: { code: "ACCESS_DENIED" } });
      }
    }
  });
  assert.match(status.textContent, /Откройте Mini App заново/);
  assert.equal(refresh.disabled, false);
});
