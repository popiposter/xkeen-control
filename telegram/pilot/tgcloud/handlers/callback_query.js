import { api, db } from "sdk";
import config from "../lib/config.js";
import { fleetStore, routerSummary } from "../lib/fleet.js";
import { pilotOperator } from "../lib/operator.js";
import { pilotStore } from "../lib/store.js";

export default async function handleCallback(query) {
  if (typeof query?.data === "string" && query.data.startsWith("fleet:")) {
    const now = Math.floor(Date.now() / 1000);
    const message = query.message;
    if (query.from?.id !== config.operatorUserId || query.from.is_bot !== false ||
        message?.chat?.type !== "private" || message.chat.id !== config.operatorUserId ||
        message.from?.id !== config.operatorBotId || message.from.is_bot !== true ||
        message.forward_origin || message.sender_chat || typeof query.id !== "string" || query.id.length > 128) return;
    const routers = await fleetStore(db, config.routers).list(now);
    const router = routers.find(router => "fleet:" + router.routerId === query.data);
    return api.answerCallbackQuery({
      callback_query_id: query.id,
      show_alert: true,
      text: router ? routerSummary(router) : "Отправьте /start, чтобы обновить список роутеров."
    });
  }
  return pilotOperator(api, pilotStore(db), config).onCallback(query);
}
