import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { runInNewContext } from "node:vm";
import { test } from "node:test";

const source = await readFile(new URL("../mini-app/pilot.js", import.meta.url), "utf8");

function openApp(webApp) {
  function container() {
    return {
      value: "",
      children: [],
      append(child) { if (!this.children.length) this.value = child.value; this.children.push(child); },
      replaceChildren() { this.children = []; this.value = ""; }
    };
  }
  const elements = {
    status: { textContent: "" },
    timestamp: { hidden: true },
    fleet: { hidden: true },
    "pilot-title": { hidden: false },
    router: container(),
    connection: {},
    xray: {},
    "pool-summary": {},
    pool: container(),
    refresh: {
      disabled: true,
      addEventListener(event, handler) { this[event] = handler; }
    }
  };
  const timers = new Map();
  let nextTimer = 1;
  runInNewContext(source, {
    window: { Telegram: webApp && { WebApp: webApp } },
    document: { getElementById: id => elements[id], createElement: () => ({}) },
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

test("Mini App switches between distinct router snapshots", () => {
  const { fleet, router, connection, xray, pool, timestamp } = openApp({
    initData: "synthetic",
    ready() {},
    Serverless: {
      call(_name, _input, callback) {
        callback(null, { routers: [
          { routerId: "home-fixture", alias: "Дом", connection: "online", xrayRunning: true,
            observedAt: 1_800_000_000, pool: [{ state: "up", rttMs: 42 }], selected: 1 },
          { routerId: "remote-fixture", alias: "Дача", connection: "offline", xrayRunning: false,
            observedAt: 1_799_999_600, pool: [{ state: "down" }], selected: 0 }
        ] });
      }
    }
  });
  assert.equal(fleet.hidden, false);
  assert.equal(connection.textContent, "На связи");
  assert.match(pool.children[0].textContent, /42 мс/);
  router.value = "remote-fixture";
  router.onchange();
  assert.equal(connection.textContent, "Нет связи");
  assert.match(xray.textContent, /на момент снимка/);
  assert.match(pool.children[0].textContent, /недоступен/);
  assert.equal(timestamp.hidden, false);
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
