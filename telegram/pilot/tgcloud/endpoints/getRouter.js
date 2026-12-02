import { api, db, EndpointError } from "sdk";
import config from "../lib/config.js";
import { fleetStore } from "../lib/fleet.js";
import { authorizeApp, operatorBotMatches } from "../lib/operator.js";
import { pilotStore } from "../lib/store.js";

export default async function getRouter(input, ctx) {
  const now = Math.floor(Date.now() / 1000);
  if (!authorizeApp(ctx, config.operatorUserId, now)) {
    throw new EndpointError("Откройте Mini App заново из личного меню пилотного бота.", { code: "ACCESS_DENIED" });
  }
  if (input?.checkBinding === true) {
    if (!operatorBotMatches(await api.getMe(), config)) {
      throw new EndpointError("Serverless привязан к другому боту. Проверьте токены оператора.", { code: "BINDING_MISMATCH" });
    }
    return { bound: true };
  }
  const fleet = fleetStore(db, config.routers, config.operatorUserId);
  if (config.routers?.length) return { routers: await fleet.list(now) };
  await fleet.pruneAlerts(now);
  return pilotStore(db).latest(config.agentBotId, now);
}
