import { randomBytes } from "node:crypto";
import { writeFile } from "node:fs/promises";
import { pathToFileURL } from "node:url";
import { setTimeout as delay } from "node:timers/promises";
import { readConfig } from "./configure.js";
import { agentReply, privateMessage, validBotIdentity, validId } from "./tgcloud/lib/protocol.js";

class ProviderError extends Error {
  constructor(code, retrySeconds = 0) {
    super(code);
    this.retrySeconds = retrySeconds;
  }
}

function telegram(token) {
  if (!/^\d{1,16}:[a-zA-Z0-9_-]{20,128}$/.test(token ?? "")) {
    throw new ProviderError("token-format");
  }

  return async (method, body, timeout = 8_000) => {
    let response;
    let payload;
    try {
      response = await fetch("https://api.telegram.org/bot" + token + "/" + method, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
        redirect: "error",
        signal: AbortSignal.timeout(timeout)
      });
      const text = await response.text();
      if (text.length > 256 * 1024) throw new Error();
      payload = JSON.parse(text);
    } catch {
      throw new ProviderError("transport");
    }
    if (!response.ok || payload?.ok !== true) {
      const seconds = payload?.parameters?.retry_after;
      if (response.status === 429 && Number.isInteger(seconds) && seconds > 0) {
        throw new ProviderError("rate-limit", seconds);
      }
      throw new ProviderError("bot-api-" + response.status);
    }
    return payload.result;
  };
}

async function findMessage(call, match, ready, duration) {
  const allowed_updates = ["message"];
  const backlog = await call("getUpdates", { offset: -1, timeout: 0, limit: 1, allowed_updates });
  let offset = backlog.length && validId(backlog[0].update_id) ? backlog[0].update_id + 1 : 0;
  const deadline = Date.now() + duration;
  ready();
  while (Date.now() < deadline) {
    const remaining = deadline - Date.now();
    let updates;
    try {
      updates = await call("getUpdates", {
        offset, limit: 8, timeout: Math.max(0, Math.min(15, Math.floor(remaining / 1000))), allowed_updates
      }, Math.min(24_000, remaining + 100));
    } catch (error) {
      if (error.retrySeconds && error.retrySeconds * 1000 < deadline - Date.now()) {
        await delay(error.retrySeconds * 1000);
        continue;
      }
      throw error;
    }

    for (const update of updates) {
      if (!validId(update.update_id) || update.update_id < offset) continue;
      offset = update.update_id + 1;
      const result = match(update.message, Math.floor(Date.now() / 1000));
      if (result !== null) return { result, offset };
    }
  }
  throw new ProviderError("timed-out");
}

export async function agentIdentity(call) {
  const me = await call("getMe", {});
  if (!validBotIdentity(me)) throw new ProviderError("agent-identity");

  const webhook = await call("getWebhookInfo", {});
  if (typeof webhook?.url !== "string") throw new ProviderError("agent-webhook-status");
  if (webhook.url !== "") throw new ProviderError("agent-webhook-active");
  return me;
}

async function identify(call, me) {
  const code = "/pair_" + randomBytes(6).toString("hex");
  const { result } = await findMessage(call, (message, now) => {
    const id = message?.from?.id;
    return privateMessage(message, id, false, now) && message.text === code ? id : null;
  }, () => {
    console.log("Откройте личный чат @" + me.username + " и отправьте ровно эту строку:");
    console.log(code);
  }, 120_000);
  return result;
}

async function prepare(call, me) {
  const botToken = process.env.XKEEN_PILOT_OPERATOR_BOT_TOKEN;
  const cloudToken = process.env.TGCLOUD_TOKEN;
  const match = /^(app[1-9]\d*):\S+$/.exec(cloudToken ?? "");
  if (!match) throw new ProviderError("serverless-token-format");
  const operator = await telegram(botToken)("getMe", {});
  if (!validBotIdentity(operator) || operator.id === me.id) {
    throw new ProviderError("operator-identity");
  }

  const operatorUserId = await identify(call, me);
  const config = {
    operatorUserId,
    operatorBotId: operator.id,
    operatorUsername: "@" + operator.username,
    agentBotId: me.id,
    agentUsername: "@" + me.username,
    appUrl: "https://" + match[1] + ".tgcloud.ai/"
  };
  await writeFile(new URL("./pilot.config.json", import.meta.url), JSON.stringify(config, null, 2) + "\n");
  console.log("Пара тестовых ботов и оператор сохранены в локальной конфигурации.");
}

async function runAgent(call, config) {
  const { result, offset } = await findMessage(call, (message, now) => agentReply(message, config.operatorBotId, now), () => {
    console.log("Агент слушает 120 секунд. В личном чате " + config.operatorUsername +
      " отправьте /start и нажмите «Проверить связь».");
  }, 120_000);

  // Advance the offset before the single outbound send. Ignore later queued input.
  await call("getUpdates", { offset, limit: 1, timeout: 0, allowed_updates: ["message"] });
  const sent = await call("sendMessage", { chat_id: config.operatorUsername, text: result });
  if (sent.chat?.type !== "private" || sent.chat.id !== config.operatorBotId) {
    throw new ProviderError("operator-identity");
  }
  console.log("Telegram принял ответ агента. Откройте Mini App и проверьте итоговый статус.");
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const call = telegram(process.env.XKEEN_PILOT_AGENT_TOKEN);
    const me = await agentIdentity(call);
    if (process.argv[2] === "--prepare") {
      await prepare(call, me);
    } else {
      const config = await readConfig();
      if (me.id !== config.agentBotId || "@" + me.username.toLowerCase() !== config.agentUsername.toLowerCase()) {
        throw new ProviderError("agent-identity");
      }
      if (process.argv[2] === "--check") {
        console.log("Сохранённая привязка тестового агента подтверждена.");
      } else {
        await runAgent(call, config);
      }
    }
  } catch (error) {
    const code = error instanceof ProviderError ? error.message : "local-config";
    console.error("Пилот остановлен. Код: " + code);
    process.exitCode = 1;
  }
}
