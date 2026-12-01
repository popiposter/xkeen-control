import { readFile, writeFile } from "node:fs/promises";
import { pathToFileURL } from "node:url";
import { validId } from "./tgcloud/lib/protocol.js";

const username = /^@[a-z0-9_]{2,29}bot$/i;
const hostedApp = /^https:\/\/app[0-9]+\.tgcloud\.ai\/$/;

export async function readConfig() {
  const config = JSON.parse(await readFile(new URL("./pilot.config.json", import.meta.url), "utf8"));
  const { operatorUserId, operatorBotId, operatorUsername, agentBotId, agentUsername, appUrl } = config;
  const ids = [operatorUserId, operatorBotId, agentBotId];
  if (
    Object.keys(config).length !== 6 || !ids.every(validId) || new Set(ids).size !== ids.length ||
    typeof operatorUsername !== "string" || operatorUsername.trim() !== operatorUsername || !username.test(operatorUsername) ||
    typeof agentUsername !== "string" || agentUsername.trim() !== agentUsername || !username.test(agentUsername) ||
    agentUsername.toLowerCase() === operatorUsername.toLowerCase() ||
    typeof appUrl !== "string" || !hostedApp.test(appUrl) ||
    operatorUsername.startsWith("@example_") || agentUsername.startsWith("@example_")
  ) {
    throw new Error("invalid-pilot-config");
  }
  return { operatorUserId, operatorBotId, operatorUsername, agentBotId, agentUsername, appUrl };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const config = await readConfig();
    await writeFile(new URL("./tgcloud/lib/config.local.js", import.meta.url),
      "export default " + JSON.stringify(config, null, 2) + "\n");
    console.log("Локальная конфигурация пилота готова.");
  } catch {
    console.error("Проверьте pilot.config.json по примеру. В конфигурации допустимы только ID, usernames и URL Mini App.");
    process.exitCode = 1;
  }
}
