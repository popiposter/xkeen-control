export const probeButton = "pilot:v1:check";
export const probeTTL = 120;
export const futureSkew = 5;

export function validId(id) {
  return Number.isSafeInteger(id) && id > 0 && id < Number.MAX_SAFE_INTEGER;
}

export function validBotIdentity(bot) {
  return validId(bot?.id) && bot.is_bot === true &&
    typeof bot.username === "string" && /^[a-z0-9_]{2,29}bot$/i.test(bot.username);
}

export function fresh(unixSeconds, now, maxAge = probeTTL) {
  return validId(unixSeconds) && unixSeconds <= now + futureSkew && now - unixSeconds <= maxAge;
}

export function privateMessage(message, peerId, fromBot, now) {
  return validId(peerId) && message?.chat?.type === "private" && message.chat.id === peerId &&
    message.from?.id === peerId && message.from.is_bot === fromBot &&
    !message.forward_origin && !message.sender_chat && !message.edit_date &&
    !message.via_bot && !message.is_automatic_forward && fresh(message.date, now);
}

export function probeText(kind, probeId) {
  return "xkeen-pilot-v1:" + kind + ":" + probeId;
}

export function parseProbe(text, expectedKind) {
  if (typeof text !== "string" || text.length > 64) return null;
  const match = /^xkeen-pilot-v1:(ping|pong):([1-9]\d{0,15}-[1-9]\d{0,11})$/.exec(text);
  return match?.[1] === expectedKind && match[0] === text ? match[2] : null;
}

export function agentReply(message, operatorBotId, now) {
  if (!privateMessage(message, operatorBotId, true, now)) return null;
  const probeId = parseProbe(message.text, "ping");
  return probeId ? probeText("pong", probeId) : null;
}
