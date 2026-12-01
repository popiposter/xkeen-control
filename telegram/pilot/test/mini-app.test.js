import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { runInNewContext } from "node:vm";
import { test } from "node:test";

const source = await readFile(new URL("../mini-app/pilot.js", import.meta.url), "utf8");

function openApp(webApp) {
  const elements = {
    status: { textContent: "" },
    timestamp: { hidden: true },
    refresh: {
      disabled: true,
      addEventListener(event, handler) { this[event] = handler; }
    }
  };
  const timers = new Map();
  let nextTimer = 1;
  runInNewContext(source, {
    window: { Telegram: webApp && { WebApp: webApp } },
    document: { getElementById: id => elements[id] },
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
