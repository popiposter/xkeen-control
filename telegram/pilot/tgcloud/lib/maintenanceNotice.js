import { operatorBotMatches } from "./operator.js";
import { fresh, validId } from "./protocol.js";

const noticeAge = 15 * 60;

export async function sendMaintenanceNotice(db, api, config, accepted, now) {
  if (!accepted || config.notifyMaintenance !== true || !validId(config.operatorUserId) ||
      typeof config.appUrl !== "string" || !/^https:\/\/app[0-9]+\.tgcloud\.ai\/$/.test(config.appUrl)) return;
  const { pairing, alerts } = accepted;
  const event = alerts.reduce((latest, alert) =>
    alert.kind === "maintenance" && fresh(alert.at, now, noticeAge) && (!latest || alert.at > latest.at)
      ? alert : latest, null);
  if (!event) return;

  // Use database time for both operations. A delayed handler may have passed
  // the JS age check before another delivery pruned its expired claim.
  await db.run("DELETE FROM fleet_maintenance_notice WHERE event_at < unixepoch() - :age", { ":age": noticeAge });
  const { rowsAffected } = await db.run(
    `INSERT INTO fleet_maintenance_notice (pairing, event_at)
     SELECT :pairing, :at WHERE :at >= unixepoch() - :age
     ON CONFLICT(pairing) DO UPDATE SET event_at = excluded.event_at
     WHERE fleet_maintenance_notice.event_at < excluded.event_at`,
    { ":pairing": `${config.operatorUserId}/${pairing.routerId}/${pairing.agentBotId}`, ":at": event.at, ":age": noticeAge }
  );
  if (rowsAffected !== 1) return;

  // The Bot API has no idempotency key. A persisted claim prevents re-sends
  // after ambiguous delivery. The report remains available in the app.
  try {
    if (!operatorBotMatches(await api.getMe(), config)) return;
    const url = config.appUrl + "?alert=" + encodeURIComponent(pairing.routerId + "/" + event.at);
    const result = event.state === "attention" ? "Ночное обслуживание с замечаниями" : "Ночное обслуживание завершено";
    const detail = event.subscriptionsFailed ? `Ошибки подписок: ${event.subscriptionsFailed}` : "";
    const measured = event.valid ? `Успешные замеры: ${event.valid}` : "";
    await api.sendMessage({
      chat_id: config.operatorUserId,
      text: [`${pairing.alias} · ${result}`, detail, measured].filter(Boolean).join("\n"),
      reply_markup: { inline_keyboard: [[{ text: "Открыть отчёт", web_app: { url } }]] }
    });
  } catch {
    // Delivery can be unknown. The authenticated feed is the source of truth.
  }
}
