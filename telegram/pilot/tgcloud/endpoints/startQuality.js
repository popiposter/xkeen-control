import { api, db, EndpointError } from "sdk";
import config from "../lib/config.js";
import { fleetStore, validRouterId } from "../lib/fleet.js";
import { authorizeApp } from "../lib/operator.js";
import { requestQuality } from "../lib/quality.js";

export default async function startQuality(input, ctx) {
  const now = Math.floor(Date.now() / 1000);
  if (!authorizeApp(ctx, config.operatorUserId, now)) {
    throw new EndpointError("Откройте Mini App заново из личного меню пилотного бота.", { code: "ACCESS_DENIED" });
  }
  if (!input || Object.keys(input).length !== 1 || !validRouterId(input.routerId)) {
    throw new EndpointError("Выберите роутер для проверки.", { code: "INVALID_ROUTER" });
  }
  const pairings = config.routers ?? [];
  const view = await fleetStore(db, pairings, config.operatorUserId).list(now);
  return requestQuality(db, api, pairings, view, input.routerId, now);
}
