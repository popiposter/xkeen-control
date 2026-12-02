import { api, db, EndpointError } from "sdk";
import config from "../lib/config.js";
import { confirmApply, previewApply } from "../lib/apply.js";
import { fleetStore, validRouterId } from "../lib/fleet.js";
import { authorizeApp } from "../lib/operator.js";
import { validQualityEpoch } from "../lib/quality.js";

export default async function poolApply(input, ctx) {
  const now = Math.floor(Date.now() / 1000);
  if (!authorizeApp(ctx, config.operatorUserId, now)) {
    throw new EndpointError("Откройте Mini App заново из личного меню пилотного бота.", { code: "ACCESS_DENIED" });
  }
  if (!input || Object.keys(input).length !== 2 || !validRouterId(input.routerId) ||
      !(validQualityEpoch(input.ref) || validQualityEpoch(input.token))) {
    throw new EndpointError("Откройте предпросмотр пула выбранного роутера.", { code: "INVALID_POOL_APPLY" });
  }
  const pairs = config.routers ?? [];
  const slot = pairs.findIndex(pair => pair.routerId === input.routerId);
  if (slot < 0) return { state: "unavailable" };
  const router = (await fleetStore(db, pairs, config.operatorUserId).list(now)).find(router => router.routerId === input.routerId);
  return input.ref
    ? previewApply(db, pairs[slot], slot, router, config.operatorUserId, input.ref, now)
    : confirmApply(db, api, pairs[slot], slot, router, config.operatorUserId, input.token, now);
}
