import { fresh, parseProbe, privateMessage, probeButton, probeText, probeTTL, validBotIdentity, validId } from "./protocol.js";
import { fleetKeyboard } from "./fleet.js";

export function authorizeApp(ctx, operatorUserId, now) {
  const identity = ctx?.initData;
  const rawAuthDate = identity?.auth_date;
  const authDate = typeof rawAuthDate === "string" && /^[1-9]\d{0,11}$/.test(rawAuthDate)
    ? Number(rawAuthDate)
    : rawAuthDate;
  return identity?.user?.id === operatorUserId && fresh(authDate, now, 600) &&
    (!identity.chat_type || identity.chat_type === "sender" || identity.chat_type === "private") &&
    (!identity.chat || identity.chat.type === "private");
}

export function operatorBotMatches(bot, config) {
  return validBotIdentity(bot) && bot.id === config.operatorBotId &&
    "@" + bot.username.toLowerCase() === config.operatorUsername.toLowerCase();
}

export function pilotOperator(api, store, config, clock = () => Math.floor(Date.now() / 1000)) {
  const { operatorUserId, operatorBotId, agentBotId, agentUsername, appUrl } = config;

  return {
    async onMessage(message) {
      const now = clock();
      if (privateMessage(message, operatorUserId, false, now) && message.text === "/start") {
        if (!operatorBotMatches(await api.getMe(), config)) return;
        const routers = config.routers ?? [];
        await api.setChatMenuButton({
          chat_id: operatorUserId,
          menu_button: { type: "web_app", text: "Пилот XKeen", web_app: { url: appUrl } }
        });
        await api.sendMessage({
          chat_id: operatorUserId,
          text: routers.length
            ? "Выберите роутер для быстрой проверки или откройте Mini App."
            : "Пилот XKeen. Запустите проверку связи с тестовым агентом и откройте Mini App для результата.",
          reply_markup: { inline_keyboard: [
            ...(routers.length ? fleetKeyboard(routers) : [[{ text: "Проверить связь", callback_data: probeButton }]]),
            [{ text: "Открыть Mini App", web_app: { url: appUrl } }]
          ] }
        });
        return;
      }

      if (!privateMessage(message, agentBotId, true, now)) return;
      const probeId = parseProbe(message.text, "pong");
      if (probeId && await store.finish(agentBotId, probeId, now, "verified")) {
        await api.sendMessage({ chat_id: operatorUserId, text: "Тестовый агент ответил. Обмен в обе стороны подтверждён." });
      }
    },

    async onCallback(query) {
      const now = clock();
      const message = query?.message;
      if (query?.data !== probeButton || typeof query.id !== "string" || query.id.length > 128 ||
          query.from?.is_bot !== false || query.from.id !== operatorUserId ||
          message?.chat?.type !== "private" || message.chat.id !== operatorUserId ||
          message.from?.is_bot !== true || message.from.id !== operatorBotId ||
          message.forward_origin || message.sender_chat || !validId(message.message_id)) return;

      const answer = text => api.answerCallbackQuery({ callback_query_id: query.id, text });
      const expiresAt = Math.min(now, message.date) + probeTTL;
      if (!fresh(message.date, now) || expiresAt <= now) {
        await answer("Срок кнопки истёк. Отправьте /start.");
        return;
      }
      const probeId = message.message_id + "-" + message.date;
      if (!await store.claim(agentBotId, message.message_id, probeId, now, expiresAt)) {
        await answer("Проверка уже запущена или кнопка устарела.");
        return;
      }

      // The persisted claim prevents a repeated send if delivery is ambiguous.
      try {
        const sent = await api.sendMessage({ chat_id: agentUsername, text: probeText("ping", probeId) });
        if (sent.chat?.type !== "private" || sent.chat.id !== agentBotId) throw new Error("agent-identity");
      } catch {
        await store.finish(agentBotId, probeId, clock(), "unknown");
        await answer("Отправка не подтверждена. Проверьте статус в Mini App.");
        return;
      }
      await answer("Запрос передан Telegram. Откройте Mini App для результата.");
    }
  };
}
