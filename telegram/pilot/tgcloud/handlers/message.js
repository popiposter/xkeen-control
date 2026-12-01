import { api, db } from "sdk";
import config from "../lib/config.local.js";
import { pilotOperator } from "../lib/operator.js";
import { pilotStore } from "../lib/store.js";

export default function handleMessage(message) {
  return pilotOperator(api, pilotStore(db), config).onMessage(message);
}
