import { readFile, unlink, writeFile } from "node:fs/promises";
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

export async function writeCloudConfig(config, root = new URL("./", import.meta.url)) {
  const moduleSource = "export default " + JSON.stringify(config, null, 2) + "\n";
  const legacyPath = new URL("tgcloud/lib/config.local.js", root);
  const legacy = await readFile(legacyPath, "utf8").catch(error => {
    if (error.code !== "ENOENT") throw error;
    return null;
  });
  if (legacy !== null && legacy !== moduleSource) throw new Error("modified-legacy-config");

  await writeFile(new URL("tgcloud/lib/config.js", root), moduleSource);
  if (legacy !== null) await unlink(legacyPath);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    await writeCloudConfig(await readConfig());
    console.log("Локальная конфигурация пилота готова.");
  } catch (error) {
    console.error(error.message === "modified-legacy-config"
      ? "Старая конфигурация tgcloud/lib/config.local.js отличается от pilot.config.json. Вынесите старый файл из tgcloud и повторите запуск."
      : "Проверьте pilot.config.json по примеру. В конфигурации допустимы только ID, usernames и URL Mini App.");
    process.exitCode = 1;
  }
}
