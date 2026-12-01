import { integer, table, text } from "sdk/db";

export const pilotProbe = table("pilot_probe", {
  slot: integer("slot").primaryKey(),
  agentId: integer("agent_id").notNull(),
  menuId: integer("menu_id").notNull(),
  probeId: text("probe_id").notNull(),
  startedAt: integer("started_at").notNull(),
  expiresAt: integer("expires_at").notNull(),
  state: text("state").notNull(),
  answeredAt: integer("answered_at")
});
