const webApp = window.Telegram?.WebApp;
const status = document.getElementById("status");
const time = document.getElementById("timestamp");
const refresh = document.getElementById("refresh");
const fleet = document.getElementById("fleet");
const pilotTitle = document.getElementById("pilot-title");
let currentRequest;
let routers = [];

const labels = {
  idle: "Чтобы начать, нажмите «Проверить связь» в личном чате с ботом.",
  waiting: "Ожидаем ответ агента. Обновите статус через несколько секунд.",
  expired: "Ответ не подтверждён в отведённое время. Проверьте, запущен ли агент.",
  unknown: "Telegram не подтвердил отправку. Обновите статус, чтобы проверить, дошёл ли ответ.",
  verified: "Ответ агента получен. Связь между ботами подтверждена в обе стороны."
};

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
  time.hidden = true;
  status.textContent = "Загружаем результат…";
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
  refresh.addEventListener("click", load);
  load();
}
