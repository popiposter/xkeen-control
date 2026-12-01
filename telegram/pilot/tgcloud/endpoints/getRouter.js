import { api, db, EndpointError } from "sdk";
import config from "../lib/config.local.js";
import { authorizeApp, operatorBotMatches } from "../lib/operator.js";
import { pilotStore } from "../lib/store.js";

export default async function getRouter(input, ctx) {
  const now = Math.floor(Date.now() / 1000);
  if (!authorizeApp(ctx, config.operatorUserId, now)) {
    throw new EndpointError("Откройте Mini App заново из личного меню пилотного бота.", { code: "ACCESS_DENIED" });
  }
  if (input?.checkBinding === true) {
    if (!operatorBotMatches(await api.getMe(), config)) {
      throw new EndpointError("Операторский бот не совпадает с конфигурацией или не включён Bot-to-Bot Mode.", { code: "BINDING_MISMATCH" });
    }
    return { bound: true };
  }
  return pilotStore(db).latest(config.agentBotId, now);
}
