import { readFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";

const miniApp = new URL("../../telegram/pilot/mini-app/", import.meta.url);
const fixtureOrigin = "https://xkeen-telegram-fixture.test";
const assets = new Map([
  ["/index.html", "text/html"],
  ["/pilot.css", "text/css"],
  ["/pilot.js", "application/javascript"],
  ["/subscription-editor.js", "application/javascript"],
  ["/subscription-envelope.js", "application/javascript"]
]);

const sdkFixture = `
  (() => {
    const routerId = "router-fixture";
    const epoch = "a".repeat(32);
    const ref = "b".repeat(32);
    let result;
    const fixture = window.editorFixture = { requests: [], blocked: false };
    const enrollment = crypto.subtle.generateKey({
      name: "RSA-OAEP", modulusLength: 2048,
      publicExponent: new Uint8Array([1, 0, 1]), hash: "SHA-256"
    }, true, ["encrypt", "decrypt"]).then(async key => {
      const spki = new Uint8Array(await crypto.subtle.exportKey("spki", key.publicKey));
      const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", spki));
      fixture.publicKey = btoa(String.fromCharCode(...spki));
      return [...digest].map(byte => byte.toString(16).padStart(2, "0")).join("");
    });
    window.Telegram = { WebApp: { initData: "synthetic", initDataUnsafe: { user: { id: 123 } },
      colorScheme: "dark", ready() {}, Serverless: {
        async call(method, input, reply) {
          if (method === "getRouter") return reply(null, { routers: [
            { routerId, alias: "Дом", connection: "online", xrayRunning: true }
          ] });
          if (method !== "subscriptionEditor") throw new Error("Unrelated dispatch");
          fixture.requests.push(input);
          const fingerprint = await enrollment;
          if (input.action === "status") {
            if (fixture.blocked) return reply(null, { state: "unavailable", blocked: true,
              result: { requestId: "c".repeat(32), state: "unknown" } });
            return reply(null, { state: "ready", routerId, epoch, fingerprint, result,
              subscriptions: [{ id: "sub-fixture", name: "Провайдер", hasFallback: true }] });
          }
          if (input.action === "preview") {
            result = { requestId: input.requestId, state: "preview", ref,
              expiresAt: Math.floor(Date.now() / 1000) + 120,
              removed: 1, added: 0, updated: 1, runtimeChanged: true };
            return reply(null, { state: "requested" });
          }
          if (input.action === "confirm") {
            if (input.ref !== ref || !input.acceptMissing || input.requestId !== result.requestId) {
              throw new Error("Unexpected confirmation");
            }
            result = { requestId: result.requestId, state: "saved" };
            return reply(null, { state: "requested" });
          }
          if (input.action === "cancel") return reply(null, { state: "cancelled" });
          throw new Error("Unrelated editor action");
        }
      }
    } };
  })();
`;

async function openEditor(page) {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.route(fixtureOrigin + "/**", async route => {
    const path = new URL(route.request().url()).pathname;
    if (path === "/fixture.js") {
      return route.fulfill({ contentType: "application/javascript", body: sdkFixture });
    }
    if (!assets.has(path)) return route.abort();
    let body = await readFile(new URL(path.slice(1), miniApp), "utf8");
    if (path === "/index.html") body = body.replace("https://telegram.org/js/telegram-web-app.js", "/fixture.js");
    return route.fulfill({ contentType: assets.get(path) + "; charset=utf-8", body });
  });
  await page.goto(fixtureOrigin + "/index.html");
  await page.getByRole("tab", { name: "Подписки" }).click();
  const editor = page.locator("#subscription-editor");
  const enrollment = editor.getByRole("textbox", { name: "Проверенный открытый ключ роутера" });
  await expect(enrollment).toBeVisible();
  await enrollment.fill(await page.evaluate(() => window.editorFixture.publicKey));
  await editor.getByRole("button", { name: "Привязать ключ" }).click();
  await editor.getByLabel("Подписка", { exact: true }).selectOption("sub-fixture");
  return editor;
}

async function preview(page, editor) {
  await editor.getByRole("button", { name: "Предпросмотр подписки" }).click();
  await expect(editor.getByRole("status")).toContainText("Запрос отправлен");
  await page.getByRole("button", { name: "Обновить", exact: true }).click();
  const region = editor.locator("#editor-preview");
  await expect(region).toBeVisible();
  return region;
}

test("requires fresh removal consent for each preview", async ({ page }) => {
  const editor = await openEditor(page);
  const first = await preview(page, editor);
  await first.getByRole("checkbox").check();
  await first.getByRole("button", { name: "Сохранить подписку" }).click();
  await page.getByRole("button", { name: "Обновить", exact: true }).click();
  await expect(editor.getByRole("status")).toHaveText("Роутер сохранил и проверил подписку.");

  const second = await preview(page, editor);
  await expect(second.getByRole("checkbox")).not.toBeChecked();
  await expect(second.getByRole("button", { name: "Сохранить подписку" })).toBeDisabled();
});

test("leaving during encryption stops dispatch and an unknown save blocks editing", async ({ page }) => {
  const editor = await openEditor(page);
  await editor.getByLabel("Основная ссылка HTTPS").fill("https://provider.test/synthetic-source");
  await page.evaluate(() => {
    const original = crypto.subtle.wrapKey.bind(crypto.subtle);
    crypto.subtle.wrapKey = (...args) => new Promise(resolve => {
      window.editorFixture.releaseSeal = () => resolve(original(...args).then(value => {
        crypto.subtle.wrapKey = original;
        window.editorFixture.sealReleased = true;
        return value;
      }));
    });
  });
  await editor.getByRole("button", { name: "Предпросмотр подписки" }).click();
  await page.waitForFunction(() => window.editorFixture.releaseSeal !== undefined);
  await page.evaluate(() => {
    window.dispatchEvent(new PageTransitionEvent("pagehide", { persisted: true }));
    window.editorFixture.releaseSeal();
  });
  await page.waitForFunction(() => window.editorFixture.sealReleased === true);
  await expect(editor.getByLabel("Основная ссылка HTTPS")).toHaveValue("");
  await page.evaluate(() => {
    window.editorFixture.blocked = true;
    window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
  });
  await expect(editor.getByRole("status")).toContainText("Результат сохранения не подтверждён");
  await expect(editor.getByRole("button", { name: "Предпросмотр подписки" })).toBeHidden();
  expect(await page.evaluate(() => window.editorFixture.requests.filter(request => request.action === "preview").length)).toBe(0);
});
