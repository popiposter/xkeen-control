import { api, db } from "sdk";
import config from "../lib/config.local.js";
import { pilotOperator } from "../lib/operator.js";
import { pilotStore } from "../lib/store.js";

export default function handleCallback(query) {
  return pilotOperator(api, pilotStore(db), config).onCallback(query);
}
