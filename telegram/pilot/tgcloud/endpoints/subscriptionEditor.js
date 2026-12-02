import { api, db, EndpointError } from "sdk";
import config from "../lib/config.js";
import { authorizeApp } from "../lib/operator.js";
import { subscriptionEditorStore, validSubscriptionEditorInput } from "../lib/subscriptionEditor.js";

export default async function subscriptionEditor(input, ctx) {
  const now = Math.floor(Date.now() / 1000);
  if (!authorizeApp(ctx, config.operatorUserId, now)) {
    throw new EndpointError("Откройте Mini App заново из личного меню пилотного бота.", { code: "ACCESS_DENIED" });
  }
  if (!validSubscriptionEditorInput(input, now)) {
    throw new EndpointError("Команда редактора подписок недействительна или устарела.", { code: "INVALID_SUBSCRIPTION_EDITOR" });
  }
  return subscriptionEditorStore(db, config.routers ?? [], config.operatorUserId).request(api, input, now);
}
