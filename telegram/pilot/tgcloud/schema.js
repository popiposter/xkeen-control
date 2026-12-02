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

export const fleetSnapshot = table("fleet_snapshot", {
  slot: integer("slot").primaryKey(),
  routerId: text("router_id").notNull(),
  agentId: integer("agent_id").notNull(),
  observedAt: integer("observed_at").notNull(),
  receivedAt: integer("received_at").notNull(),
  messageId: integer("message_id").notNull(),
  body: text("body").notNull()
});

export const fleetRequest = table("fleet_request", {
  slot: integer("slot").primaryKey(),
  routerId: text("router_id").notNull(),
  agentId: integer("agent_id").notNull(),
  issuedAt: integer("issued_at").notNull(),
  epoch: text("epoch").notNull().default(""),
  state: text("state").notNull()
});

export const fleetRefreshRequest = table("fleet_refresh_request", {
  slot: integer("slot").primaryKey(),
  routerId: text("router_id").notNull(),
  agentId: integer("agent_id").notNull(),
  issuedAt: integer("issued_at").notNull(),
  epoch: text("epoch").notNull(),
  state: text("state").notNull()
});

export const fleetApplyRequest = table("fleet_apply_request", {
  slot: integer("slot").primaryKey(),
  routerId: text("router_id").notNull(),
  agentId: integer("agent_id").notNull(),
  ownerId: integer("owner_id").notNull(),
  rankedAt: integer("ranked_at").notNull(),
  epoch: text("epoch").notNull(),
  ref: text("ref").notNull(),
  token: text("token").notNull(),
  expiresAt: integer("expires_at").notNull(),
  issuedAt: integer("issued_at").notNull(),
  state: text("state").notNull()
});
