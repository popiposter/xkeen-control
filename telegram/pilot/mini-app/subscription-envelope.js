// Fixed JWE Compact profile. Pass only an independently enrolled public SPKI.
const header = '{"alg":"RSA-OAEP-256","enc":"A256GCM"}';
const maxPlaintext = 4608;
const encoder = new TextEncoder();

function base64url(bytes) {
  return btoa(String.fromCharCode(...bytes)).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}

export async function sealSubscriptionDraft(spki, fingerprint, plaintext, crypto = globalThis.crypto) {
  if (!(spki instanceof Uint8Array) || spki.length > 300 ||
      typeof fingerprint !== "string" || !/^[0-9a-f]{64}$/.test(fingerprint) ||
      !(plaintext instanceof Uint8Array) || !plaintext.length || plaintext.length > maxPlaintext) {
    throw new Error("Invalid subscription encryption input");
  }
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", spki));
  const actual = Array.from(digest, byte => byte.toString(16).padStart(2, "0")).join("");
  if (actual !== fingerprint) throw new Error("Router encryption key did not match the enrollment");

  const router = await crypto.subtle.importKey("spki", spki, { name: "RSA-OAEP", hash: "SHA-256" }, false, ["wrapKey"]);
  if (router.algorithm.modulusLength !== 2048) throw new Error("Invalid router encryption key");
  const key = await crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, true, ["encrypt"]);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const protectedHeader = base64url(encoder.encode(header));
  const [wrappedKey, sealed] = await Promise.all([
    crypto.subtle.wrapKey("raw", key, router, "RSA-OAEP"),
    crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: encoder.encode(protectedHeader), tagLength: 128 }, key, plaintext)
  ]);
  const bytes = new Uint8Array(sealed);
  return [protectedHeader, base64url(new Uint8Array(wrappedKey)), base64url(iv),
    base64url(bytes.subarray(0, -16)), base64url(bytes.subarray(-16))].join(".");
}
