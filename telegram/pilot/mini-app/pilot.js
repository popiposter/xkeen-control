const webApp = window.Telegram?.WebApp;
const status = document.getElementById("status");
const time = document.getElementById("timestamp");
const refresh = document.getElementById("refresh");
const fleet = document.getElementById("fleet");
const pilotTitle = document.getElementById("pilot-title");
const pageTitle = document.getElementById("page-title");
const routerContext = document.getElementById("router-context");
const routerTime = document.getElementById("router-timestamp");
const tabs = [
  ["overview", "Роутеры"],
  ["quality", "Замеры"],
  ["subscriptions", "Подписки"],
  ["alerts", "Оповещения"]
].map(([id, title]) => ({
  id, title,
  button: document.getElementById(`tab-${id}`),
  panel: document.getElementById(`section-${id}`)
}));
const qualityPanel = document.getElementById("quality");
const qualityEmpty = document.getElementById("quality-empty");
const qualityStatus = document.getElementById("quality-status");
const qualityResults = document.getElementById("quality-results");
const recommendation = document.getElementById("quality-recommendation");
const startQuality = document.getElementById("start-quality");
const confirmation = document.getElementById("quality-confirm");
const previewApplyButton = document.getElementById("preview-apply");
const applyStatus = document.getElementById("apply-status");
const applyDialog = document.getElementById("apply-confirm");
const applyConfirmButton = document.getElementById("confirm-apply");
const applyPreviewStatus = document.getElementById("apply-preview-status");
const applyPools = document.getElementById("apply-preview-pools");
const subscriptionsPanel = document.getElementById("subscriptions");
const subscriptionsEmpty = document.getElementById("subscriptions-empty");
const subscriptionsStatus = document.getElementById("subscriptions-status");
const subscriptionsResult = document.getElementById("subscriptions-result");
const startSubscriptions = document.getElementById("start-subscriptions");
const subscriptionsConfirm = document.getElementById("subscriptions-confirm");
const alertsTab = document.getElementById("tab-alerts");
const alertsEmpty = document.getElementById("alerts-empty");
const alertsList = document.getElementById("alerts-list");
const alertsUnread = document.getElementById("alerts-unread");
const alertsStale = document.getElementById("alerts-stale");
const alertsTargetNote = document.getElementById("alerts-target-note");
const alertsReadKey = "xkeen-pilot-alerts-read-v1";
const countries = typeof Intl.DisplayNames === "function" ? new Intl.DisplayNames(["ru"], { type: "region", fallback: "none" }) : null;
let currentRequest;
let autoRefreshBlocked = false;
let routers = [];
let targetRouter;
let subscriptionTarget;
let sending = false;
let dispatchNotice;
let subscriptionNotice;
let dispatchRequest;
let applyPreview;
let applyExpiry;
let applyNotice;
let seenAlerts = loadSeenAlerts();
let unreadAlerts = 0;
const openAlerts = new Set();
let renderedAlerts;
const requestedAlert = new URLSearchParams(window.location?.search).get("alert");
let pendingAlert = /^[a-z0-9][a-z0-9-]{2,23}\/[1-9]\d{0,11}$/.test(requestedAlert ?? "")
  ? requestedAlert.replace("/", "/maintenance/") : null;
let activeTab = tabs[0];
let subscriptionEditor;
let subscriptionEditorSelection = 0;

const labels = {
  idle: "Чтобы начать, нажмите «Проверить связь» в личном чате с ботом.",
  waiting: "Ожидаем ответ агента. Обновите статус через несколько секунд.",
  expired: "Ответ не подтверждён в отведённое время. Проверьте, запущен ли агент.",
  unknown: "Telegram не подтвердил отправку. Обновите статус, чтобы проверить, дошёл ли ответ.",
  verified: "Ответ агента получен. Связь между ботами подтверждена в обе стороны."
};

function nodeElement(tag, className, value) {
  const element = document.createElement(tag);
  element.className = className;
  if (value !== undefined) element.textContent = value;
  return element;
}

function nodeCountry(code) {
  return code && (countries?.of(code) ?? code);
}

function loadSeenAlerts() {
  try {
    const keys = JSON.parse(window.localStorage.getItem(alertsReadKey));
    if (Array.isArray(keys)) return new Set(keys.slice(0, 64).filter(key => typeof key === "string" && key.length <= 64));
  } catch {
    // The Mini App can run with storage disabled.
  }
  return new Set();
}

function alertCopy(event) {
  if (event.kind === "release") return { title: `Доступно обновление панели ${event.version}` };
  if (event.kind === "recovery") return {
    title: "Пул восстановлен",
    detail: event.state === "provisional" ? "Активен временный пул до следующего замера." : "Недоступный узел исключён из пула.",
    attention: event.state === "provisional"
  };
  const attention = event.state === "attention";
  const details = [];
  if (event.subscriptionsFailed) details.push(`Ошибки подписок · ${event.subscriptionsFailed}`);
  if (event.valid) details.push(`Успешные замеры · ${event.valid}`);
  return {
    title: attention ? "Ночное обслуживание с замечаниями" : "Ночное обслуживание завершено",
    detail: details.join(" · "),
    attention
  };
}

function reportDetails(event) {
  const report = event.report;
  const details = nodeElement("div", "alert-details");
  if (!report) {
    const text = alertCopy(event).detail;
    details.append(nodeElement("p", "alert-detail", text || (event.kind === "maintenance"
      ? "Для этого события доступен только общий итог." : event.kind === "release"
        ? "Обновление можно проверить в панели роутера." : "")));
    return details;
  }
  const geodata = {
    completed: "Обновлены", failed: "Ошибка обновления", refused: "Роутер занят",
    skipped: "Пропущено", unavailable: "Недоступны", canceled: "Отменено", disabled: "Выключено"
  };
  const decisions = {
    "already-best": "Текущий пул уже лучший", recommendation: "Готова рекомендация",
    "best-pool": "Выбран лучший пул", "pool-unchanged": "Пул без изменений",
    "observatory-repair": "Пул сохранён, проверки ограничены его узлами",
    "insufficient-valid-results": "Пул сохранён, мало успешных замеров"
  };
  const applied = {
    applied: "Применено и проверено", "no-op": "Перезапуск не потребовался",
    "not-applied": "Без применения", "inspection-required": "Нужна проверка в панели"
  };
  const data = nodeElement("dl", "alert-facts");
  const add = (title, value) => data.append(nodeElement("dt", "", title), nodeElement("dd", "", value));
  if (report.startedAt) add("Начало", new Date(report.startedAt * 1000).toLocaleString("ru-RU", {
    dateStyle: "short", timeStyle: "short"
  }));
  add("Подписки", report.subscriptionsOff ? "Обновление выключено" :
    `Проверено ${report.subscriptions} · изменено ${report.subscriptionsUpdated} · ошибок ${event.subscriptionsFailed ?? 0}`);
  if (report.review === "ran") {
    add("Доступность", `Ответили ${report.answered} из ${report.eligible}`);
    add("Скорость", `Успешных замеров ${event.valid ?? 0} из ${report.speedTested}`);
  } else add("Замеры", report.review === "disabled" ? "Выключены" : "Не проводились");
  add("Решение по пулу", [decisions[report.decision] ?? "Результат неизвестен", applied[report.applied]].filter(Boolean).join(" · "));
  add("Геоданные", geodata[report.geodata] ?? "Результат неизвестен");
  details.append(data);
  if (report.pool.length) {
    const pool = nodeElement("ol", "alert-pool");
    const rate = value => (value / 1000).toLocaleString("ru-RU", { maximumFractionDigits: 2 }) + " Мбит/с";
    for (const [index, node] of report.pool.entries()) {
      const row = nodeElement("li", "alert-pool-node");
      row.append(nodeElement("span", "node-name", node.name || `Узел ${index + 1}`));
      const metrics = [nodeCountry(node.countryCode), node.rttMs && `${node.rttMs} мс`,
        node.downKbps && `↓ ${rate(node.downKbps)}`, node.upKbps && `↑ ${rate(node.upKbps)}`].filter(Boolean);
      if (metrics.length) row.append(nodeElement("span", "node-meta", metrics.join(" · ")));
      pool.append(row);
    }
    details.append(nodeElement("h3", "", "Активный пул"), pool);
  }
  return details;
}

function showUnread(entries) {
  if (entries) unreadAlerts = entries.filter(entry => !seenAlerts.has(entry.key)).length;
  alertsUnread.hidden = unreadAlerts === 0;
  alertsUnread.dataset.stale = String(autoRefreshBlocked);
  alertsUnread.textContent = String(unreadAlerts);
  alertsTab.setAttribute("aria-label", ["Оповещения", unreadAlerts ? `новых ${unreadAlerts}` : "",
    autoRefreshBlocked ? "данные устарели" : ""].filter(Boolean).join(" · "));
}

function showAlerts() {
  const entries = routers.flatMap(router => (router.alerts ?? []).map(event => ({
    event, alias: router.alias, key: `${router.routerId}/${event.kind}/${event.version ?? event.at}`
  }))).sort((a, b) => b.event.at - a.event.at);
  showUnread(entries);
  const signature = JSON.stringify(entries);
  if (signature === renderedAlerts && !pendingAlert) return;
  renderedAlerts = signature;
  for (const key of openAlerts) {
    if (!entries.some(entry => entry.key === key)) openAlerts.delete(key);
  }
  alertsEmpty.hidden = entries.length !== 0;
  alertsList.replaceChildren();
  const target = fleet.hidden ? null : pendingAlert;
  if (target) {
    pendingAlert = null;
    alertsTargetNote.hidden = entries.some(entry => entry.key === target);
    showSection(tabs[3], false);
  }
  let destination;
  for (const { event, alias, key } of entries) {
    const { title, attention } = alertCopy(event);
    const row = nodeElement("li", "alert-row");
    if (attention) row.dataset.attention = "true";
    const date = new Date(event.at * 1000).toLocaleString("ru-RU", { dateStyle: "short", timeStyle: "short" });
    const disclosure = nodeElement("details", "alert-disclosure");
    const summary = nodeElement("summary", "alert-summary");
    const marker = nodeElement("span", "alert-new", "Новое");
    marker.hidden = seenAlerts.has(key);
    summary.append(nodeElement("span", "node-name", title), nodeElement("span", "node-meta", `${alias} · ${date}`), marker);
    disclosure.append(summary, reportDetails(event));
    const markRead = () => {
      if (seenAlerts.has(key)) return;
      seenAlerts = new Set([key, ...seenAlerts].slice(0, 64));
      try { window.localStorage.setItem(alertsReadKey, JSON.stringify([...seenAlerts])); } catch {}
      marker.hidden = true;
      showUnread(entries);
    };
    disclosure.addEventListener("toggle", () => {
      if (disclosure.open) {
        openAlerts.add(key);
        markRead();
      } else openAlerts.delete(key);
    });
    if (target === key || openAlerts.has(key)) disclosure.open = true;
    if (target === key) {
      destination = summary;
      openAlerts.add(key);
      markRead();
    }
    row.append(disclosure);
    alertsList.append(row);
  }
  if (destination) {
    destination.focus({ preventScroll: true });
    destination.scrollIntoView?.({ block: "nearest" });
  }
}

function showSection(tab, updateAlerts = true) {
  if (tab === activeTab) return;
  activeTab = tab;
  const alertsOpen = tab.id === "alerts";
  routerContext.hidden = alertsOpen;
  pageTitle.textContent = tab.title;
  for (const section of tabs) {
    const selected = section === tab;
    section.button.setAttribute("aria-selected", String(selected));
    section.button.tabIndex = selected ? 0 : -1;
    section.panel.hidden = !selected;
  }
  if (alertsOpen && updateAlerts) showAlerts();
  syncSubscriptionEditor();
  window.scrollTo(0, 0);
}

function syncSubscriptionEditor() {
  const section = document.getElementById("subscription-editor");
  if (!section) return;
  const editorOpen = !fleet.hidden && activeTab.id === "subscriptions";
  if (!editorOpen && !subscriptionEditor) return;
  const router = editorOpen ? routers.find(item => item.routerId === document.getElementById("router").value) : undefined;
  const selection = ++subscriptionEditorSelection;
  subscriptionEditor ??= import("./subscription-editor.js").then(module => module.createSubscriptionEditor(webApp));
  subscriptionEditor.then(editor => {
    if (selection === subscriptionEditorSelection) editor.choose(router);
  }).catch(() => {
    if (selection === subscriptionEditorSelection && editorOpen) {
      document.getElementById("editor-status").textContent = "Не удалось открыть редактор. Откройте Mini App заново.";
    }
  });
}

function showPool(members, selected) {
  const list = document.getElementById("pool");
  const health = document.getElementById("pool-health");
  const highestLatency = Math.max(0, ...members.map(member => member.rttMs ?? 0));
  document.getElementById("pool-metric").hidden = !highestLatency;
  list.replaceChildren();
  health.replaceChildren();
  const states = { up: "доступен", down: "недоступен", unobserved: "нет свежей пробы" };

  members.forEach((member, index) => {
    const segment = document.createElement("span");
    segment.dataset.state = member.state;
    health.append(segment);

    const row = nodeElement("li", "node-row");
    const content = nodeElement("div", "node-description");
    const metadata = nodeElement("div", "node-meta");
    const country = nodeCountry(member.countryCode);
    if (country) metadata.append(nodeElement("span", "node-country", country));
    const state = nodeElement("span", "node-state", states[member.state]);
    state.dataset.state = member.state;
    metadata.append(state);
    if (selected === index + 1) {
      row.dataset.selected = "true";
      metadata.append(nodeElement("span", "node-picked", "Выбран Xray"));
    }
    content.append(nodeElement("span", "node-name", member.name || `Узел ${index + 1}`), metadata);
    row.append(content);

    const metric = nodeElement("div", "node-latency");
    if (member.rttMs) {
      metric.append(nodeElement("span", "latency-value", `${member.rttMs} мс`));
      const track = nodeElement("span", "latency-track");
      track.setAttribute("aria-hidden", "true");
      const bar = nodeElement("span", "latency-bar");
      bar.dataset.level = member.rttMs >= 800 ? "high" : member.rttMs >= 350 ? "elevated" : "normal";
      bar.style.setProperty("--length", `${member.rttMs * 100 / highestLatency}%`);
      track.append(bar);
      metric.append(track);
    }
    row.append(metric);
    list.append(row);
  });
}

function showQuality(router) {
  qualityPanel.hidden = !router?.qualityEnabled;
  qualityEmpty.hidden = !qualityPanel.hidden;
  qualityResults.replaceChildren();
  recommendation.hidden = !router?.quality?.candidates?.length;
  startQuality.disabled = true;
  if (qualityPanel.hidden) return;
  const result = router.quality;
  const active = ["requested", "rtt", "speed"].includes(result?.state);
  startQuality.disabled = sending || refresh.disabled || router.connection !== "online" || !router.xrayRunning ||
    active || refreshInProgress(router.refresh) || poolApplyInProgress(router.apply);
  const labels = {
    requested: "Запрос отправлен. Ожидаем ответ роутера.",
    rtt: `Проверка задержки · ${result?.probed} из ${result?.eligible}`,
    speed: `Замер скорости · успешных замеров ${result?.measured}`,
    completed: `Проверено ${result?.probed} из ${result?.eligible} · успешных замеров ${result?.measured}`,
    refused: "Роутер отклонил тест. Проверьте состояние и доступный лимит в панели.",
    failed: "Тест завершился без рекомендации. Подробности доступны в панели.",
    unknown: "Результат запуска неизвестен. Обновите статус перед повторной проверкой."
  };
  qualityStatus.textContent = labels[result?.state] ?? "Тест скорости запускается по запросу.";
  if (result?.finishedAt) {
    qualityStatus.textContent += " · результат замера от " + new Date(result.finishedAt * 1000).toLocaleString("ru-RU");
  } else if (result?.state === "completed") {
    qualityStatus.textContent += " · сохранённый результат без отметки времени";
  }
  if (router.connection !== "online") qualityStatus.textContent += " · данные последнего снимка";
  if (dispatchNotice?.routerId === router.routerId) qualityStatus.textContent = dispatchNotice.message;
  result?.candidates?.forEach((candidate, index) => {
    const item = nodeElement("li", "node-row quality-row");
    const identity = nodeElement("div", "node-description");
    const metadata = nodeElement("div", "node-meta");
    metadata.append(nodeElement("span", "quality-rank", `#${index + 1}`));
    const country = nodeCountry(candidate.countryCode);
    if (country) metadata.append(nodeElement("span", "node-country", country));
    identity.append(nodeElement("span", "node-name", candidate.name || `Узел ${index + 1}`), metadata);

    const metrics = nodeElement("div", "node-meta quality-metrics");
    const rtt = candidate.rttMs ? `${candidate.rttMs} мс` : "задержка недоступна";
    const rate = value => value ? `${value} Мбит/с` : "—";
    metrics.append(nodeElement("span", "quality-rtt", rtt),
      nodeElement("span", "quality-download", `загрузка ${rate(candidate.downloadMbps)}`),
      nodeElement("span", "quality-upload", `отдача ${rate(candidate.uploadMbps)}`));
    item.append(identity, metrics);
    qualityResults.append(item);
  });
}

function poolApplyInProgress(result) {
  return ["requested", "accepted"].includes(result?.state);
}

function showApply(router) {
  const ref = router?.applyOffer?.ref;
  const notice = applyNotice?.routerId === router?.routerId ? applyNotice : undefined;
  const result = router?.apply;
  const activeNotice = notice && (!result || result.issuedAt === notice.previousIssuedAt);
  previewApplyButton.hidden = !ref;
  previewApplyButton.disabled = !ref || sending || refresh.disabled || router.connection !== "online" ||
    !router.xrayRunning || refreshInProgress(router.refresh) || poolApplyInProgress(result) ||
    (notice?.block && ref === notice.ref);
  const labels = {
    requested: "Запрос отправлен. Ожидаем ответ роутера.",
    accepted: "Роутер меняет пул. Обновите статус после перезапуска Xray.",
    applied: "Новый пул применён и проверен.",
    refused: "Роутер отклонил применение. Обновите рейтинг и статус.",
    failed: "Применить пул не удалось. Проверьте состояние в панели.",
    "inspection-required": "Роутер не подтвердил новый пул. Проверьте конфигурацию и журнал в панели.",
    unknown: "Результат применения неизвестен. Проверьте роутер в панели перед новой попыткой."
  };
  applyStatus.textContent = activeNotice ? notice.message : (labels[result?.state] ?? "");
  applyStatus.dataset.state = activeNotice ? notice.state : (result?.state ?? "");
  applyStatus.hidden = !applyStatus.textContent;
}

function renderApplyMembers(id, heading, nodes, after) {
  const list = document.getElementById(id);
  list.replaceChildren();
  document.getElementById(id + "-title").textContent = heading + " · " + nodes.length;
  for (const [index, node] of nodes.entries()) {
    const row = nodeElement("li", "apply-member");
    const detail = nodeElement("div", "apply-member-detail");
    const country = nodeCountry(node.countryCode);
    if (country) detail.append(nodeElement("span", "", country));
    const change = nodeElement("span", "apply-member-change", node.kept ? "Останется" : after ? "Добавится" : "Уйдёт");
    change.dataset.change = node.kept ? "retained" : after ? "added" : "removed";
    detail.append(change);
    row.append(nodeElement("span", "apply-member-name", node.name || `Узел ${index + 1}`), detail);
    list.append(row);
  }
}

function callPoolApply(input, reply) {
  let settled = false;
  const finish = (error, result) => {
    if (settled) return;
    settled = true;
    clearTimeout(timeout);
    reply(error, result);
  };
  const timeout = setTimeout(() => finish(true), 8_000);
  try {
    webApp.Serverless.call("poolApply", input, finish);
  } catch {
    finish(true);
  }
}

function openApplyPreview(router) {
  const preview = { routerId: router.routerId, ref: router.applyOffer.ref };
  applyPreview = preview;
  document.getElementById("apply-title").textContent = `Применить пул на «${router.alias}»?`;
  applyConfirmButton.disabled = true;
  applyPools.hidden = true;
  applyPreviewStatus.textContent = "Получаем изменения пула…";
  applyDialog.returnValue = "";
  applyDialog.showModal();
  callPoolApply(preview, (error, result) => {
    if (applyPreview !== preview || !applyDialog.open) return;
    if (error || result?.state !== "preview" || result.routerId !== preview.routerId ||
        typeof result.token !== "string" || !Number.isSafeInteger(result.expiresAt) ||
        !Array.isArray(result.before) || !Array.isArray(result.after)) {
      applyPreviewStatus.textContent = "Рекомендация недоступна. Закройте окно и обновите статус.";
      return;
    }
    renderApplyMembers("apply-before", "Текущий пул", result.before, false);
    renderApplyMembers("apply-after", "После применения", result.after, true);
    applyPools.hidden = false;
    applyPreviewStatus.textContent = "";
    const expire = () => {
      preview.token = undefined;
      applyConfirmButton.disabled = true;
      applyPreviewStatus.textContent = "Время подтверждения истекло. Откройте предпросмотр заново.";
    };
    const remaining = Math.min(120_000, result.expiresAt * 1000 - Date.now());
    if (remaining <= 0) {
      expire();
      return;
    }
    preview.token = result.token;
    applyConfirmButton.disabled = false;
    applyExpiry = setTimeout(expire, remaining);
  });
}

function requestPoolApply(router, preview) {
  const { routerId, ref, token } = preview;
  const previousIssuedAt = router.apply?.issuedAt;
  sending = true;
  const notice = (message, state, block = true) => {
    applyNotice = { routerId, ref, message, state, block, previousIssuedAt };
    showRouter();
  };
  notice("Передаём подтверждение роутеру…", "requested");
  callPoolApply({ routerId, token }, (error, result) => {
    sending = false;
    if (error || result?.state === "unknown") {
      notice("Telegram не подтвердил отправку. Обновите статус и проверьте роутер в панели.", "unknown");
    } else if (result?.state === "requested") {
      notice("Запрос передан. Ожидаем ответ роутера.", "requested");
      load();
    } else {
      notice("Подтверждение устарело. Обновите статус и откройте предпросмотр заново.", "refused", false);
    }
  });
}

function refreshInProgress(status) {
  return ["requested", "queued", "running"].includes(status?.state);
}

function showSubscriptions(router) {
  subscriptionsPanel.hidden = !router?.refreshEpoch;
  subscriptionsResult.replaceChildren();
  startSubscriptions.disabled = true;
  if (subscriptionsPanel.hidden) return;
  const result = router.refresh;
  startSubscriptions.disabled = sending || refresh.disabled || router.connection !== "online" || !router.xrayRunning ||
    refreshInProgress(result) || poolApplyInProgress(router.apply) || ["requested", "rtt", "speed"].includes(router.quality?.state);
  const totals = [
    ["changed", "Обновлены"], ["unchanged", "Без изменений"], ["deferred", "Отложены"],
    ["review", "Требуют проверки в панели"], ["failed", "Ошибки"]
  ];
  const checked = totals.reduce((sum, [key]) => sum + (result?.[key] ?? 0), 0);
  const states = {
    requested: "Запрос отправлен. Ожидаем ответ роутера.",
    queued: "Запрос в очереди роутера.",
    running: `Проверено ${checked} из ${result?.total}`,
    completed: result?.total ? `Проверено подписок · ${result.total}` : "Нет включённых подписок.",
    refused: "Роутер не принял запрос. Проверьте его состояние и обновите статус.",
    unknown: "Результат не подтверждён. Перед повтором проверьте подписки в панели."
  };
  subscriptionsStatus.textContent = subscriptionNotice?.routerId === router.routerId
    ? subscriptionNotice.message : (states[result?.state] ?? "Проверка включённых подписок по запросу.");
  if (result?.state === "completed" && result.total > 0) {
    for (const [key, label] of totals) {
      const item = nodeElement("li", "subscription-count");
      if (result[key] && (key === "review" || key === "failed")) item.dataset.attention = "true";
      item.append(nodeElement("span", "", label), nodeElement("strong", "", result[key]));
      subscriptionsResult.append(item);
    }
  }
}

function requestSpeedTest(routerId) {
  sending = true;
  dispatchNotice = { routerId, message: "Передаём запрос роутеру…" };
  showRouter();
  const notice = message => {
    dispatchRequest = undefined;
    sending = false;
    dispatchNotice = { routerId, message };
    showRouter();
  };
  const timeout = setTimeout(() => notice("Telegram не подтвердил запрос. Сверьте статус перед повтором."), 8_000);
  dispatchRequest = timeout;
  webApp.Serverless.call("startQuality", { routerId }, (error, result) => {
    if (dispatchRequest !== timeout) return;
    clearTimeout(timeout);
    if (error || result?.state === "unknown") {
      notice("Запуск не подтверждён. Сверьте статус перед повтором.");
      return;
    }
    if (result?.state !== "requested") {
      notice(result?.state === "busy" ? "Роутер уже проверяется или запрос ещё обрабатывается." : "Запуск недоступен.");
      return;
    }
    notice("Запрос передан. Ожидаем ответ роутера.");
    load();
  });
}

function requestSubscriptionRefresh(routerId) {
  sending = true;
  subscriptionNotice = { routerId, message: "Передаём запрос роутеру…" };
  showRouter();
  const notice = message => {
    dispatchRequest = undefined;
    sending = false;
    subscriptionNotice = { routerId, message };
    showRouter();
  };
  const timeout = setTimeout(() => notice("Telegram не подтвердил запрос. Сверьте статус перед повтором."), 8_000);
  dispatchRequest = timeout;
  webApp.Serverless.call("startRefresh", { routerId }, (error, result) => {
    if (dispatchRequest !== timeout) return;
    clearTimeout(timeout);
    if (error || result?.state === "unknown") {
      notice("Запуск не подтверждён. Сверьте статус перед повтором.");
      return;
    }
    if (result?.state !== "requested") {
      notice(result?.state === "busy" ? "Роутер уже выполняет операцию." : "Обновление подписок недоступно.");
      return;
    }
    notice("Запрос передан. Ожидаем ответ роутера.");
    load();
  });
}

function showRouter() {
  const choice = document.getElementById("router");
  const router = routers.find(router => router.routerId === choice.value);
  const connection = document.getElementById("connection");
  const xray = document.getElementById("xray");
  const summary = document.getElementById("pool-summary");
  const state = {
    awaiting: "Первый снимок ещё не получен",
    online: "На связи",
    stale: "Снимок устарел",
    offline: "Нет связи"
  };
  const observed = router?.observedAt;
  connection.textContent = state[router?.connection] ?? "Состояние неизвестно";
  connection.dataset.state = router?.connection ?? "awaiting";
  xray.textContent = observed ? (router.xrayRunning ? "Работает" : "Процесс не обнаружен") : "Нет данных";
  if (observed && router.connection !== "online") xray.textContent += " на момент снимка";
  routerTime.textContent = observed ? new Date(observed * 1000).toLocaleString("ru-RU") : "Ожидается";
  const members = router?.pool ?? [];
  const healthy = members.filter(member => member.state === "up").length;
  const observedCount = members.filter(member => member.state !== "unobserved").length;
  summary.textContent = "Пул пока недоступен";
  if (members.length) {
    summary.textContent = observedCount
      ? `Доступно ${healthy} из ${members.length} · проверено ${observedCount}`
      : `Узлов в пуле ${members.length} · свежих проб нет`;
  }
  if (router?.poolState === "frozen") summary.textContent += " · снимок на начало проверки";
  if (router?.poolState === "degraded") summary.textContent += " · часть пула недоступна";
  if (observed && router.connection !== "online") summary.textContent += " · последние известные данные";
  showPool(members, router?.selected);
  showQuality(router);
  showApply(router);
  showSubscriptions(router);
  subscriptionsEmpty.hidden = !subscriptionsPanel.hidden;
  syncSubscriptionEditor();
}

function showFleet(results) {
  const choice = document.getElementById("router");
  const selected = choice.value;
  routers = results;
  choice.replaceChildren();
  for (const router of routers) {
    const option = document.createElement("option");
    option.value = router.routerId;
    option.textContent = router.alias;
    choice.append(option);
  }
  if (routers.some(router => router.routerId === selected)) choice.value = selected;
  choice.onchange = showRouter;
  fleet.hidden = false;
  pilotTitle.hidden = true;
  status.textContent = "";
  showRouter();
  showAlerts();
}

function hideFleet() {
  routers = [];
  fleet.hidden = true;
  pilotTitle.hidden = false;
  showSection(tabs[0]);
  showAlerts();
}

function load({ background = false } = {}) {
  if (background && (autoRefreshBlocked || refresh.disabled || sending || fleet.hidden)) return;
  refresh.disabled = true;
  if (!background) {
    startQuality.disabled = true;
    startSubscriptions.disabled = true;
    previewApplyButton.disabled = true;
    time.hidden = true;
    status.textContent = "Загружаем результат…";
    if (!sending) {
      dispatchNotice = undefined;
      subscriptionNotice = undefined;
    }
  }
  const timeout = setTimeout(() => {
    refresh.disabled = false;
    if (!background) {
      hideFleet();
      status.textContent = "Telegram не вернул статус вовремя.";
    }
  }, 8_000);
  currentRequest = timeout;
  webApp.Serverless.call("getRouter", {}, (error, result) => {
    if (!refresh.disabled || timeout !== currentRequest) return;
    clearTimeout(timeout);
    refresh.disabled = false;
    if (error) {
      if (background) {
        autoRefreshBlocked = error.parameters?.code === "ACCESS_DENIED";
        if (autoRefreshBlocked) {
          alertsStale.hidden = false;
          showUnread();
        }
        return;
      }
      hideFleet();
      status.textContent = error.parameters?.code === "ACCESS_DENIED"
        ? "Откройте Mini App заново из личного меню пилотного бота."
        : "Не удалось получить статус. Попробуйте обновить.";
      return;
    }
    if (Array.isArray(result?.routers) && result.routers.length) {
      autoRefreshBlocked = false;
      alertsStale.hidden = true;
      showFleet(result.routers);
      return;
    }
    if (background) return;
    hideFleet();
    status.textContent = Object.hasOwn(labels, result?.state) ? labels[result.state] : "Статус недоступен.";
    const observedAt = result?.answeredAt ?? result?.startedAt;
    if (Number.isSafeInteger(observedAt) && observedAt > 0) {
      time.textContent = "Запись от " + new Date(observedAt * 1000).toLocaleString("ru-RU");
      time.hidden = false;
    }
  });
}

function syncTheme() {
  const clientTheme = webApp?.colorScheme;
  document.documentElement.dataset.theme = clientTheme === "dark" || clientTheme === "light"
    ? clientTheme : window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

syncTheme();
webApp?.onEvent?.("themeChanged", syncTheme);

if (!webApp?.initData || typeof webApp.Serverless?.call !== "function") {
  status.textContent = "Откройте приложение из личного меню пилотного бота в актуальном клиенте Telegram.";
} else {
  webApp.ready();
  startQuality.addEventListener("click", () => {
    const router = routers.find(router => router.routerId === document.getElementById("router").value);
    if (!router || startQuality.disabled) return;
    targetRouter = router.routerId;
    document.getElementById("confirm-title").textContent = "Запустить тест на роутере «" + router.alias + "»?";
    confirmation.returnValue = "";
    confirmation.showModal();
  });
  confirmation.addEventListener("close", () => {
    if (confirmation.returnValue === "start" && targetRouter && !sending) requestSpeedTest(targetRouter);
    targetRouter = undefined;
  });
  previewApplyButton.addEventListener("click", () => {
    const router = routers.find(router => router.routerId === document.getElementById("router").value);
    if (router?.applyOffer && !previewApplyButton.disabled) openApplyPreview(router);
  });
  applyDialog.addEventListener("close", () => {
    const preview = applyPreview;
    applyPreview = undefined;
    clearTimeout(applyExpiry);
    if (applyDialog.returnValue !== "start" || !preview?.token || sending) return;
    const router = routers.find(router => router.routerId === document.getElementById("router").value);
    if (router?.routerId === preview.routerId && router.applyOffer?.ref === preview.ref && router.connection === "online") {
      requestPoolApply(router, preview);
    }
  });
  startSubscriptions.addEventListener("click", () => {
    const router = routers.find(router => router.routerId === document.getElementById("router").value);
    if (!router || startSubscriptions.disabled) return;
    subscriptionTarget = router.routerId;
    document.getElementById("subscriptions-confirm-title").textContent = `Обновить подписки на «${router.alias}»?`;
    subscriptionsConfirm.returnValue = "";
    subscriptionsConfirm.showModal();
  });
  subscriptionsConfirm.addEventListener("close", () => {
    if (subscriptionsConfirm.returnValue === "start" && subscriptionTarget && !sending) requestSubscriptionRefresh(subscriptionTarget);
    subscriptionTarget = undefined;
  });
  refresh.addEventListener("click", () => load());
  const refreshAlerts = () => {
    if (!document.hidden && webApp.isActive !== false) load({ background: true });
  };
  webApp.onEvent?.("activated", refreshAlerts);
  window.setInterval?.(refreshAlerts, 60_000);
  tabs.forEach((tab, index) => {
    tab.button.addEventListener("click", () => showSection(tab));
    tab.button.addEventListener("keydown", event => {
      const positions = {
        ArrowLeft: (index + tabs.length - 1) % tabs.length,
        ArrowRight: (index + 1) % tabs.length,
        Home: 0,
        End: tabs.length - 1
      };
      if (!Object.hasOwn(positions, event.key)) return;
      event.preventDefault();
      const next = tabs[positions[event.key]];
      showSection(next);
      next.button.focus({ preventScroll: true });
    });
  });
  load();
}
