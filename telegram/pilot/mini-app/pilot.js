const webApp = window.Telegram?.WebApp;
const status = document.getElementById("status");
const time = document.getElementById("timestamp");
const refresh = document.getElementById("refresh");
const fleet = document.getElementById("fleet");
const pilotTitle = document.getElementById("pilot-title");
const qualityPanel = document.getElementById("quality");
const qualityStatus = document.getElementById("quality-status");
const qualityResults = document.getElementById("quality-results");
const recommendation = document.getElementById("quality-recommendation");
const startQuality = document.getElementById("start-quality");
const confirmation = document.getElementById("quality-confirm");
let currentRequest;
let routers = [];
let targetRouter;
let sending = false;
let dispatchNotice;
let dispatchRequest;

const labels = {
  idle: "Чтобы начать, нажмите «Проверить связь» в личном чате с ботом.",
  waiting: "Ожидаем ответ агента. Обновите статус через несколько секунд.",
  expired: "Ответ не подтверждён в отведённое время. Проверьте, запущен ли агент.",
  unknown: "Telegram не подтвердил отправку. Обновите статус, чтобы проверить, дошёл ли ответ.",
  verified: "Ответ агента получен. Связь между ботами подтверждена в обе стороны."
};

function showQuality(router) {
  qualityPanel.hidden = !router?.qualityEnabled;
  qualityResults.replaceChildren();
  recommendation.hidden = !router?.quality?.candidates?.length;
  startQuality.disabled = true;
  if (qualityPanel.hidden) return;
  const result = router.quality;
  const active = ["requested", "rtt", "speed"].includes(result?.state);
  startQuality.disabled = sending || refresh.disabled || router.connection !== "online" || !router.xrayRunning || active;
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
    const item = document.createElement("li");
    const rtt = candidate.rttMs ? `${candidate.rttMs} мс` : "задержка недоступна";
    const rate = value => value ? `${value} Мбит/с` : "—";
    item.textContent = `#${index + 1} · ${rtt} · загрузка ${rate(candidate.downloadMbps)} · отдача ${rate(candidate.uploadMbps)}`;
    qualityResults.append(item);
  });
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

function showRouter() {
  const choice = document.getElementById("router");
  const router = routers.find(router => router.routerId === choice.value);
  const connection = document.getElementById("connection");
  const xray = document.getElementById("xray");
  const pool = document.getElementById("pool");
  const summary = document.getElementById("pool-summary");
  const state = {
    awaiting: "Первый снимок ещё не получен",
    online: "На связи",
    stale: "Снимок устарел",
    offline: "Нет связи"
  };
  const observed = router?.observedAt;
  connection.textContent = state[router?.connection] ?? "Состояние неизвестно";
  xray.textContent = observed ? (router.xrayRunning ? "Работает" : "Процесс не обнаружен") : "Нет данных";
  if (observed && router.connection !== "online") xray.textContent += " на момент снимка";
  time.hidden = !observed;
  if (observed) time.textContent = "Снимок от " + new Date(observed * 1000).toLocaleString("ru-RU");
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
  pool.replaceChildren();
  const memberStatus = { up: "доступен", down: "недоступен", unobserved: "нет свежей пробы" };
  members.forEach((member, index) => {
    const node = document.createElement("li");
    const number = index + 1;
    node.textContent = `Узел ${number} · ${memberStatus[member.state]}`;
    if (member.rttMs) node.textContent += ` · ${member.rttMs} мс`;
    if (router.selected === number) node.textContent += " · выбран Xray";
    pool.append(node);
  });
  showQuality(router);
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
}

function hideFleet() {
  routers = [];
  fleet.hidden = true;
  pilotTitle.hidden = false;
}

function load() {
  refresh.disabled = true;
  startQuality.disabled = true;
  time.hidden = true;
  status.textContent = "Загружаем результат…";
  if (!sending) dispatchNotice = undefined;
  const timeout = setTimeout(() => {
    hideFleet();
    status.textContent = "Telegram не вернул статус вовремя.";
    refresh.disabled = false;
  }, 8_000);
  currentRequest = timeout;
  webApp.Serverless.call("getRouter", {}, (error, result) => {
    if (!refresh.disabled || timeout !== currentRequest) return;
    clearTimeout(timeout);
    refresh.disabled = false;
    if (error) {
      hideFleet();
      status.textContent = error.parameters?.code === "ACCESS_DENIED"
        ? "Откройте Mini App заново из личного меню пилотного бота."
        : "Не удалось получить статус. Попробуйте обновить.";
      return;
    }
    if (Array.isArray(result?.routers) && result.routers.length) {
      showFleet(result.routers);
      return;
    }
    hideFleet();
    status.textContent = Object.hasOwn(labels, result?.state) ? labels[result.state] : "Статус недоступен.";
    const observedAt = result?.answeredAt ?? result?.startedAt;
    if (Number.isSafeInteger(observedAt) && observedAt > 0) {
      time.textContent = "Запись от " + new Date(observedAt * 1000).toLocaleString("ru-RU");
      time.hidden = false;
    }
  });
}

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
  refresh.addEventListener("click", load);
  load();
}
