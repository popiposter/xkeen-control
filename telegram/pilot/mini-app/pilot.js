const webApp = window.Telegram?.WebApp;
const status = document.getElementById("status");
const time = document.getElementById("timestamp");
const refresh = document.getElementById("refresh");
let currentRequest;

const labels = {
  idle: "Чтобы начать, нажмите «Проверить связь» в личном чате с ботом.",
  waiting: "Ожидаем ответ агента. Обновите статус через несколько секунд.",
  expired: "Ответ не подтверждён в отведённое время. Проверьте, запущен ли агент.",
  unknown: "Telegram не подтвердил отправку. Обновите статус, чтобы проверить, дошёл ли ответ.",
  verified: "Ответ агента получен. Связь между ботами подтверждена в обе стороны."
};

function load() {
  refresh.disabled = true;
  time.hidden = true;
  status.textContent = "Загружаем результат…";
  const timeout = setTimeout(() => {
    status.textContent = "Telegram не вернул статус вовремя.";
    refresh.disabled = false;
  }, 8_000);
  currentRequest = timeout;
  webApp.Serverless.call("getRouter", {}, (error, result) => {
    if (!refresh.disabled || timeout !== currentRequest) return;
    clearTimeout(timeout);
    refresh.disabled = false;
    if (error) {
      status.textContent = error.parameters?.code === "ACCESS_DENIED"
        ? "Откройте Mini App заново из личного меню пилотного бота."
        : "Не удалось получить статус. Попробуйте обновить.";
      return;
    }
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
