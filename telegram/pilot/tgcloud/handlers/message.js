import { api, db } from "sdk";
import config from "../lib/config.js";
import { fleetStore } from "../lib/fleet.js";
import { sendMaintenanceNotice } from "../lib/maintenanceNotice.js";
import { pilotOperator } from "../lib/operator.js";
import { pilotStore } from "../lib/store.js";
import { subscriptionEditorReportPrefix, subscriptionEditorStore } from "../lib/subscriptionEditor.js";

export default async function handleMessage(message) {
  if (message?.from?.is_bot === true && typeof message.text === "string") {
    const now = Math.floor(Date.now() / 1000);
    if (message.text.startsWith("xkeen-fleet-v1:")) {
      const accepted = await fleetStore(db, config.routers).receive(message, now);
      return sendMaintenanceNotice(db, api, config, accepted, now);
    }
    if (message.text.startsWith(subscriptionEditorReportPrefix)) {
      return subscriptionEditorStore(db, config.routers, config.operatorUserId).receive(message, now);
    }
  }
  return pilotOperator(api, pilotStore(db), config).onMessage(message);
}
