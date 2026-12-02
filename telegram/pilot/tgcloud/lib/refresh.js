import { validId } from "./protocol.js";
import { applyInProgress, dispatchFleetRequest, validQualityEpoch } from "./quality.js";

const counts = ["total", "changed", "unchanged", "deferred", "review", "failed"];
const states = ["queued", "running", "completed", "refused", "unknown"];

export function validRefresh(value, observedAt) {
  if (!value || typeof value !== "object" || Object.keys(value).length !== 8 ||
      !["issuedAt", "state", ...counts].every(key => Object.hasOwn(value, key)) ||
      !validId(value.issuedAt) || value.issuedAt > observedAt + 5 || !states.includes(value.state) ||
      !counts.every(key => Number.isInteger(value[key]) && value[key] >= 0 && value[key] <= 32)) return false;
  const settled = counts.slice(1).reduce((sum, key) => sum + value[key], 0);
  return settled <= value.total && (value.state !== "completed" || settled === value.total) &&
    (!["queued", "refused"].includes(value.state) || value.total === 0);
}

export function projectedRefresh(snapshot, request, now) {
  if (!validQualityEpoch(snapshot.refreshEpoch) || !request) return undefined;
  if (request.epoch !== snapshot.refreshEpoch) return { issuedAt: request.issued_at, state: "unknown" };
  if (snapshot.refresh?.issuedAt === request.issued_at) return snapshot.refresh;
  return {
    issuedAt: request.issued_at,
    state: request.state !== "unknown" && now - request.issued_at <= 120 ? "requested" : "unknown"
  };
}

export async function requestRefresh(db, api, pairings, view, routerId, now) {
  const slot = pairings.findIndex(pair => pair.routerId === routerId);
  const router = view.find(item => item.routerId === routerId);
  if (slot < 0 || !validQualityEpoch(router?.refreshEpoch) || router.connection !== "online" || !router.xrayRunning) {
    return { state: "unavailable" };
  }
  if (applyInProgress(router.apply) || ["requested", "queued", "running"].includes(router.refresh?.state) ||
      ["requested", "rtt", "speed"].includes(router.quality?.state)) return { state: "busy" };
  return dispatchFleetRequest(db, api, pairings[slot], slot, router.refreshEpoch, now, "refresh");
}
