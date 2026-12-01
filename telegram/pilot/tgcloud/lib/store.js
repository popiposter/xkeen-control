export function pilotStore(db) {
  return {
    async claim(agentId, menuId, probeId, now, expiresAt) {
      const { rowsAffected } = await db.run(
        `INSERT INTO pilot_probe (slot, agent_id, menu_id, probe_id, started_at, expires_at, state)
         VALUES (1, :agent, :menu, :probe, :now, :expires, 'waiting')
         ON CONFLICT(slot) DO UPDATE SET
           agent_id = excluded.agent_id, menu_id = excluded.menu_id, probe_id = excluded.probe_id,
           started_at = excluded.started_at, expires_at = excluded.expires_at,
           state = 'waiting', answered_at = NULL
         WHERE pilot_probe.menu_id < excluded.menu_id
           AND pilot_probe.started_at <= excluded.started_at - 10
           AND (pilot_probe.state <> 'waiting' OR pilot_probe.expires_at < excluded.started_at)`,
        { ":agent": agentId, ":menu": menuId, ":probe": probeId, ":now": now, ":expires": expiresAt }
      );
      return rowsAffected === 1;
    },

    async finish(agentId, probeId, now, state) {
      const { rowsAffected } = await db.run(
        `UPDATE pilot_probe
         SET state = :state, answered_at = CASE WHEN :state = 'verified' THEN :now ELSE NULL END
         WHERE slot = 1 AND agent_id = :agent AND probe_id = :probe
           AND expires_at >= :now AND (state = 'waiting' OR (state = 'unknown' AND :state = 'verified'))`,
        { ":agent": agentId, ":probe": probeId, ":now": now, ":state": state }
      );
      return rowsAffected === 1;
    },

    async latest(agentId, now) {
      const row = await db.get(
        `SELECT state, started_at, expires_at, answered_at
         FROM pilot_probe WHERE slot = 1 AND agent_id = :agent`,
        { ":agent": agentId }
      );
      if (!row) return { state: "idle" };
      return {
        state: row.state === "waiting" && row.expires_at < now ? "expired" : row.state,
        startedAt: row.started_at,
        answeredAt: row.answered_at
      };
    }
  };
}
