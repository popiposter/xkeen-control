import { api, db, EndpointError } from "sdk";
import config from "../lib/config.js";
import { fleetStore, validRouterId } from "../lib/fleet.js";
import { authorizeApp } from "../lib/operator.js";
import { requestRefresh } from "../lib/refresh.js";

export default async function startRefresh(input, ctx) {
  const now = Math.floor(Date.now() / 1000);
  if (!authorizeApp(ctx, config.operatorUserId, now)) {
    throw new EndpointError("Откройте Mini App заново из личного меню пилотного бота.", { code: "ACCESS_DENIED" });
  }
  if (!input || Object.keys(input).length !== 1 || !validRouterId(input.routerId)) {
    throw new EndpointError("Выберите роутер для обновления подписок.", { code: "INVALID_ROUTER" });
  }
  const pairs = config.routers ?? [];
  return requestRefresh(db, api, pairs, await fleetStore(db, pairs, config.operatorUserId).list(now), input.routerId, now);
}
