import assert from "node:assert/strict";
import { test } from "node:test";
import { encodeSubscriptionDraft } from "../mini-app/subscription-editor.js";
import { sealSubscriptionDraft } from "../mini-app/subscription-envelope.js";

const scope = ["router-fixture", 123, "a".repeat(32), "b".repeat(32), 1_800_000_000];
const source = "https://provider.test/sub?token=";
const maxLink = source + "x".repeat(2048 - source.length);

test("direct subscription draft binds both full-size links to one router and editor request", async () => {
  const draft = { id: "", name: "Подписка", url: maxLink, fallbackMode: "replace", fallback: maxLink.replace("provider.test", "backup00.test") };
  const input = encodeSubscriptionDraft(...scope, draft);
  assert.deepEqual(new TextDecoder().decode(input).split("\0"), [
    "1", "router-fixture", "123", scope[2], scope[3], "1800000000",
    "", draft.name, draft.url, draft.fallbackMode, draft.fallback
  ]);
  const key = await crypto.subtle.generateKey({
    name: "RSA-OAEP", modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: "SHA-256"
  }, true, ["encrypt", "decrypt"]);
  const spki = new Uint8Array(await crypto.subtle.exportKey("spki", key.publicKey));
  const pin = Buffer.from(await crypto.subtle.digest("SHA-256", spki)).toString("hex");
  await assert.rejects(sealSubscriptionDraft(spki, "b".repeat(64), input), /did not match/);
  const envelope = await sealSubscriptionDraft(spki, pin, input);
  assert.ok(envelope.length > 3400 && envelope.length <= 6656);
  assert.ok(!envelope.includes("provider.test") && !envelope.includes("backup00.test"));
});

test("a new subscription requires HTTPS and editing preserves an omitted link", () => {
  const edit = { id: "sub-fixture", name: "", url: "", fallbackMode: "clear", fallback: "" };
  const input = encodeSubscriptionDraft(...scope, edit);
  assert.ok(new TextDecoder().decode(input).endsWith("sub-fixture\0\0\0clear\0"));
  for (const override of [{id: ""}, {url: "http://provider.test/sub"}, {url: maxLink+"x"}, {name: "x\0y"}, {fallbackMode:"replace"}]) {
    assert.throws(() => encodeSubscriptionDraft(...scope, {...edit,...override}));
  }
});
