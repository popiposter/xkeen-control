import { sealSubscriptionDraft } from "./subscription-envelope.js";

const prefix = "xkeen-subscription-pin-v1/";
const encoder = new TextEncoder();
const terminal = ["noop", "saved", "failed", "refused", "expired", "inspection-required", "not-delivered", "reconciled"];
const statuses = {
  noop: "Подписка уже соответствует введённым данным.",
  saved: "Роутер сохранил и проверил подписку.",
  failed: "Роутер не завершил операцию. Проверьте её состояние перед повторной попыткой.",
  refused: "Роутер отклонил запрос. Проверьте связь и начните с нового предпросмотра.",
  expired: "Предпросмотр устарел. Начните новый запрос.",
  "not-delivered": "Роутер не получил подтверждение. Для сохранения нужен новый предпросмотр.",
  reconciled: "Состояние роутера проверено. Можно создать новый предпросмотр.",
  "inspection-required": "Роутер не подтвердил состояние. Проверьте его перед повторной попыткой.",
  accepted: "Роутер сохраняет подписку.",
  requested: "Запрос отправлен. Ожидаем ответ роутера.",
  unknown: "Доставка не подтверждена. Проверяем ответ роутера."
};

function readPublicKey(value) {
  const body = value.trim().replace(/^-----BEGIN PUBLIC KEY-----\s*/, "").replace(/\s*-----END PUBLIC KEY-----$/, "").replace(/\s/g, "");
  if (!/^[A-Za-z0-9+/]{300,404}={0,2}$/.test(body)) return null;
  try { return Uint8Array.from(atob(body), character => character.charCodeAt(0)); } catch { return null; }
}

async function keyFingerprint(key) {
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", key));
  return Array.from(digest, byte => byte.toString(16).padStart(2, "0")).join("");
}

function readEnrollment(routerId) {
  try { return readPublicKey(localStorage.getItem(prefix + routerId) ?? ""); } catch { return null; }
}

export function encodeSubscriptionDraft(routerId, userId, epoch, requestId, expiresAt, draft) {
  const fields = ["1", routerId, String(userId), epoch, requestId, String(expiresAt),
    draft.id, draft.name, draft.url, draft.fallbackMode, draft.fallback];
  if (fields.some(value => value.includes("\0")) || encoder.encode(draft.name).length > 128 ||
      [draft.url, draft.fallback].some(url => encoder.encode(url).length > 2048 || url && !/^https:\/\//i.test(url)) ||
      (!draft.id && !draft.url) || (draft.fallbackMode === "replace" && !draft.fallback)) {
    throw new Error("Invalid subscription fields");
  }
  return encoder.encode(fields.join("\0"));
}

export function createSubscriptionEditor(webApp) {
  const field = name => document.getElementById("editor-" + name);
  const status = field("status");
  const enrollment = field("enrollment");
  const publicKey = field("public-key");
  const form = field("form");
  const subscription = field("subscription");
  const name = field("name");
  const source = field("url");
  const fallbackMode = field("fallback-mode");
  const fallback = field("fallback");
  const preview = field("preview");
  const missing = field("missing");
  const save = field("save");
  const abort = field("abort");
  const userId = webApp.initDataUnsafe?.user?.id;
  let router;
  let report;
  let pin;
  let keyAccepted = false;
  let pending;
  let requestState;
  let displayedRows;
  let refreshTimer;
  let epochGeneration = 0;
  let statusRequest = 0;
  let removalPreview;
  let suspendedRouter;

  function notice(message, error = false) {
    status.textContent = message;
    status.dataset.error = String(error);
  }

  function call(input) {
    return new Promise((resolve, reject) => {
      const timeout = setTimeout(() => reject(new Error("response timeout")), 8000);
      webApp.Serverless.call("subscriptionEditor", input, (error, result) => {
        clearTimeout(timeout);
        if (error) reject(new Error(error.parameters?.code === "ACCESS_DENIED" ? "access denied" : "request rejected"));
        else resolve(result);
      });
    });
  }

  function forgetFields() {
    name.value = "";
    source.value = "";
    fallback.value = "";
    fallback.required = false;
    fallbackMode.value = "keep";
    field("fallback-field").hidden = true;
  }

  function selectDraft() {
    forgetFields();
    const row = report?.subscriptions.find(entry => entry.id === subscription.value);
    name.value = row?.name ?? "";
    source.placeholder = row ? "Пустое поле сохранит текущую ссылку" : "";
    source.required = !row;
    fallbackMode.options[2].disabled = !row?.hasFallback;
  }

  function render() {
    const result = pending && report?.result?.requestId === pending.id ? report.result : null;
    const inspection = report?.blocked === true;
    const canEdit = !inspection && router?.connection === "online" && report?.state === "ready" && keyAccepted;
    const canConfirm = canEdit && !pending?.confirming && result?.state === "preview" &&
      result.expiresAt > Math.floor(Date.now() / 1000);
    const removal = canConfirm && result.removed ? `${pending.id}/${result.ref}` : undefined;
    if (removal !== removalPreview) {
      removalPreview = removal;
      missing.checked = false;
    }
    enrollment.hidden = inspection || router?.connection !== "online" || report?.state !== "ready" || keyAccepted;
    form.hidden = !canEdit || Boolean(pending);
    preview.hidden = !canConfirm;
    save.disabled = !canConfirm || Boolean(result.removed) && !missing.checked;
    abort.hidden = !pending || canConfirm || pending.confirming;
    if (canEdit) {
      const rows = JSON.stringify(report.subscriptions);
      if (rows !== displayedRows) {
        const selected = subscription.value;
        const options = [new Option("Новая подписка", ""), ...report.subscriptions.map((row, i) =>
          new Option(row.name || `Подписка ${i + 1}`, row.id))];
        subscription.replaceChildren(...options);
        if (options.some(option => option.value === selected)) subscription.value = selected;
        displayedRows = rows;
        selectDraft();
      }
    }
    if (canConfirm) {
      field("preview-title").textContent = `${pending.label} на «${router.alias}»`;
      field("preview-counts").textContent = `Новые узлы: ${result.added} · изменятся: ${result.updated} · уйдут: ${result.removed}`;
      field("runtime-warning").hidden = !result.runtimeChanged;
      field("missing-label").hidden = !result.removed;
    }
    if (inspection && !pending) {
      notice("Результат сохранения не подтверждён. Перед новой правкой проверьте роутер по независимому каналу управления.", true);
    } else if (result && terminal.includes(result.state)) {
      notice(statuses[result.state], !["saved", "noop", "reconciled"].includes(result.state));
      discardPending();
      requestState = "completed";
      if (canEdit) selectDraft();
      render();
    } else if (pending) {
      const state = result?.state === "preview" && pending.confirming ? "requested" : result?.state;
      if (canConfirm) notice("Проверьте изменения перед сохранением.");
      else if (state && statuses[state]) notice(statuses[state]);
      else if (requestState && statuses[requestState]) notice(statuses[requestState]);
    } else if (!requestState) {
      if (router?.connection !== "online") notice("Для редактирования нужна связь с роутером.", true);
      else if (report?.state !== "ready") notice("Редактирование недоступно для этого роутера.", true);
      else if (!keyAccepted) notice("Для первого запуска вставьте открытый ключ, полученный по доверенному доступу к этому роутеру.");
      else if (statuses[report.result?.state]) notice(`Последняя операция. ${statuses[report.result.state]}`);
      else notice("Ссылки проверяет выбранный роутер. Сохранённые ссылки скрыты.");
    }
  }

  function scheduleRead() {
    clearTimeout(refreshTimer);
    if (pending) refreshTimer = setTimeout(refresh, 8000);
  }

  async function refresh() {
    clearTimeout(refreshTimer);
    if (!router) return;
    const generation = epochGeneration;
    const request = ++statusRequest;
    const isCurrent = () => generation === epochGeneration && request === statusRequest;
    try {
      const answer = await call({ routerId: router.routerId, action: "status" });
      if (!isCurrent()) return;
      const currentReport = answer?.state === "ready" && answer.routerId === router.routerId && Array.isArray(answer.subscriptions)
        || answer?.state === "unavailable" && answer.blocked === true ? answer : undefined;
      const accepted = Boolean(currentReport && pin && await keyFingerprint(pin) === currentReport.fingerprint);
      if (!isCurrent()) return;
      report = currentReport;
      keyAccepted = accepted;
      if (pending && report?.state === "ready" && pending.epoch !== report.epoch) {
        notice("Сеанс роутера изменился. Проверьте результат перед новой попыткой.", true);
        discardPending();
        requestState = "completed";
      } else if (pending && Date.now() >= pending.until) {
        notice("Подтверждённый ответ роутера не получен. Проверьте состояние перед повторной попыткой.", true);
        discardPending();
        requestState = "completed";
      }
      render();
    } catch (error) {
      if (isCurrent()) {
        notice(error.message === "access denied" ? "Откройте Mini App заново из личного меню бота." :
          "Не удалось получить состояние редактора.", true);
        save.disabled = true;
        if (!pending) {
          report = undefined;
          keyAccepted = false;
          enrollment.hidden = true;
          form.hidden = true;
        }
      }
    }
    if (isCurrent()) scheduleRead();
  }

  function discardPending() {
    const request = pending;
    pending = undefined;
    request?.buffer?.fill(0);
    removalPreview = undefined;
    missing.checked = false;
    return request;
  }

  function clearPending() {
    const request = discardPending();
    if (request?.sent && !request.confirming) {
      void call({ routerId: request.routerId, action: "cancel", requestId: request.id }).catch(() => {});
    }
  }

  function choose(next) {
    if (router?.routerId === next?.routerId) {
      router = next;
      if (next) {
        if (next.connection !== "online") {
          forgetFields();
          render();
        }
        void refresh();
      }
      return;
    }
    epochGeneration++;
    clearTimeout(refreshTimer);
    clearPending();
    router = next;
    report = undefined;
    keyAccepted = false;
    requestState = undefined;
    displayedRows = undefined;
    forgetFields();
    publicKey.value = "";
    pin = router ? readEnrollment(router.routerId) : null;
    enrollment.hidden = form.hidden = preview.hidden = abort.hidden = true;
    if (!router) return;
    if (!globalThis.crypto?.subtle || !Number.isSafeInteger(userId) || userId < 1) {
      notice("Для редактора нужен актуальный клиент Telegram с поддержкой шифрования.", true);
      return;
    }
    notice("Загружаем состояние редактора…");
    void refresh();
  }

  field("enroll").addEventListener("click", async () => {
    const current = router;
    const fingerprint = report?.fingerprint;
    const key = readPublicKey(publicKey.value);
    if (!current || !fingerprint || !key || await keyFingerprint(key) !== fingerprint) {
      notice("Ключ не соответствует выбранному роутеру.", true);
      return;
    }
    if (current !== router || report?.fingerprint !== fingerprint) return;
    try { localStorage.setItem(prefix + current.routerId, publicKey.value.trim()); } catch {}
    publicKey.value = "";
    pin = key;
    keyAccepted = true;
    requestState = undefined;
    render();
  });

  field("forget").addEventListener("click", () => {
    if (!router || pending) return;
    try { localStorage.removeItem(prefix + router.routerId); } catch {}
    pin = null;
    keyAccepted = false;
    requestState = undefined;
    forgetFields();
    render();
  });
  subscription.addEventListener("change", selectDraft);
  fallbackMode.addEventListener("change", () => {
    fallback.value = "";
    field("fallback-field").hidden = fallbackMode.value !== "replace";
    fallback.required = fallbackMode.value === "replace";
  });

  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (pending || !router || !report || !pin || !keyAccepted) return;
    const currentPin = pin;
    const fingerprint = report.fingerprint;
    const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, "0")).join("");
    const expiresAt = Math.floor(Date.now() / 1000) + 175;
    const { routerId, alias } = router;
    const { epoch } = report;
    const draftId = subscription.value;
    let bytes;
    try {
      bytes = encodeSubscriptionDraft(routerId, userId, epoch, id, expiresAt, {
        id: draftId, name: name.value.trim(), url: source.value.trim(),
        fallbackMode: fallbackMode.value, fallback: fallback.value.trim()
      });
    } catch {
      notice("Проверьте обязательные HTTPS-ссылки и длину полей.", true);
      return;
    }
    const request = { id, routerId, epoch, buffer: bytes, until: (expiresAt + 95) * 1000,
      label: draftId ? `Редактирование подписки «${subscription.selectedOptions[0].textContent}»` : "Новая подписка" };
    pending = request;
    requestState = undefined;
    forgetFields();
    notice(`Готовим защищённый запрос для «${alias}»…`);
    render();
    try {
      let envelope;
      try {
        envelope = await sealSubscriptionDraft(currentPin, fingerprint, bytes);
      } finally {
        bytes.fill(0);
        request.buffer = undefined;
      }
      if (pending !== request) return;
      if (router?.connection !== "online") {
        discardPending();
        requestState = "completed";
        notice("Роутер вышел из сети до отправки запроса.", true);
        render();
        return;
      }
      request.sent = true;
      const answer = await call({ routerId, action: "preview", requestId: id, epoch, expiresAt, envelope });
      if (pending !== request) return;
      if (!["requested", "unknown"].includes(answer?.state)) {
        discardPending();
        requestState = "completed";
        notice("Редактор занят или запрос устарел. Обновите состояние.", true);
      } else requestState = answer.state;
    } catch {
      if (pending !== request) return;
      if (request.sent) requestState = "unknown";
      else {
        discardPending();
        requestState = "completed";
        notice("Не удалось зашифровать черновик.", true);
      }
    }
    render();
    scheduleRead();
  });

  missing.addEventListener("change", render);
  save.addEventListener("click", async () => {
    const request = pending;
    const result = report?.result;
    if (!request || request.confirming || router?.connection !== "online" || !keyAccepted || save.disabled || result?.state !== "preview" ||
        result.requestId !== request.id || result.expiresAt <= Math.floor(Date.now() / 1000)) return;
    const acceptMissing = Boolean(result.removed) && removalPreview === `${request.id}/${result.ref}` && missing.checked;
    if (result.removed && !acceptMissing) return;
    request.confirming = true;
    request.until = Date.now() + 13 * 60 * 1000;
    requestState = "requested";
    render();
    try {
      const answer = await call({
        routerId: request.routerId, action: "confirm", requestId: request.id, epoch: request.epoch,
        expiresAt: result.expiresAt, ref: result.ref, acceptMissing
      });
      if (pending !== request) return;
      if (["requested", "unknown"].includes(answer?.state)) requestState = answer.state;
      else {
        discardPending();
        requestState = "completed";
        notice("Подтверждение устарело или роутер занят.", true);
      }
    } catch {
      if (pending !== request) return;
      requestState = "unknown";
    }
    render();
    scheduleRead();
  });

  function cancel() {
    const request = pending;
    clearPending();
    clearTimeout(refreshTimer);
    requestState = undefined;
    selectDraft();
    if (request) notice("Предпросмотр отменён.");
    render();
  }
  abort.addEventListener("click", cancel);
  field("cancel").addEventListener("click", cancel);
  window.addEventListener("pagehide", () => {
    suspendedRouter = router;
    router = undefined;
    report = undefined;
    keyAccepted = false;
    epochGeneration++;
    clearTimeout(refreshTimer);
    clearPending();
    forgetFields();
    publicKey.value = "";
    enrollment.hidden = form.hidden = preview.hidden = abort.hidden = true;
  });
  window.addEventListener("pageshow", event => {
    if (event.persisted && suspendedRouter) choose(suspendedRouter);
    suspendedRouter = undefined;
  });
  return { choose };
}
