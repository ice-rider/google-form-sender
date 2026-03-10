let currentForm = null;
let questionPreferences = [];
let sessionId = null;
let eventSource = null;

function showErrorModal(msg) {
  document.getElementById("errorModalMessage").innerText = msg;
  const modal = new bootstrap.Modal(document.getElementById("errorModal"));
  modal.show();
}

function goToStep1() {
  document
    .querySelectorAll(".step")
    .forEach((s) => s.classList.remove("active"));
  document.getElementById("step1").classList.add("active");
  document.getElementById("formUrl").value = "";
  if (eventSource) {
    eventSource.close();
    eventSource = null;
  }

  document.getElementById("newFormBtn").disabled = true;
}

async function parseForm() {
  const url = document.getElementById("formUrl").value.trim();
  if (!url) {
    showErrorModal("Введите URL формы");
    return;
  }

  const parseBtn = document.getElementById("parseBtn");
  const originalText = parseBtn.innerHTML;
  parseBtn.disabled = true;
  parseBtn.innerHTML =
    '<i class="fas fa-spinner fa-pulse me-2"></i>Загрузка...';
  document.getElementById("parseError").classList.add("hidden");

  try {
    const response = await fetch("/api/parse", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ url }),
    });

    if (!response.ok) {
      const errText = await response.text();
      throw new Error(errText || "Ошибка сервера");
    }

    currentForm = await response.json();

    questionPreferences = currentForm.questions.map((q) => {
      if (q.type === "checkbox") {
        return {
          type: "independent",
          probs: new Array(q.options?.length || 0).fill(0),
        };
      } else {
        const len =
          q.type === "radio" ? q.options.length : q.matrix_options.length;
        return { type: "distribution", probs: new Array(len).fill(0) };
      }
    });

    document.getElementById("formTitle").innerText =
      currentForm.title || "Без названия";
    document.getElementById("formMeta").innerText =
      `Вопросов: ${currentForm.questions.length}`;
    renderQuestions();
    document
      .querySelectorAll(".step")
      .forEach((s) => s.classList.remove("active"));
    document.getElementById("step2").classList.add("active");
  } catch (err) {
    document.getElementById("parseError").innerText = err.message;
    document.getElementById("parseError").classList.remove("hidden");
  } finally {
    parseBtn.disabled = false;
    parseBtn.innerHTML = originalText;
  }
}

function renderQuestions() {
  const container = document.getElementById("questionsContainer");
  container.innerHTML = "";
  currentForm.questions.forEach((q, idx) => {
    const qDiv = document.createElement("div");
    qDiv.className = "question-card";
    qDiv.setAttribute("data-qidx", idx);

    const typeLabel =
      q.type === "radio"
        ? "Один вариант"
        : q.type === "checkbox"
          ? "Несколько вариантов"
          : "Шкала";
    qDiv.innerHTML = `
            <h5>${idx + 1}. ${q.title}</h5>
            <div class="badge bg-info mb-3">${typeLabel}</div>
            <div id="options-${idx}"></div>
            <div id="sum-info-${idx}" class="sum-info"></div>
        `;
    container.appendChild(qDiv);

    const optsDiv = document.getElementById(`options-${idx}`);
    if (q.type === "radio" || q.type === "scale") {
      const items = q.type === "radio" ? q.options : q.matrix_options;
      items.forEach((item, optIdx) => {
        const label = q.type === "radio" ? item[1] : item.title;
        const group = document.createElement("div");
        group.className = "slider-group";
        group.innerHTML = `
                    <label>${optIdx + 1}. ${label}</label>
                    <input type="range" class="form-range" min="0" max="100" value="0" step="1" data-q="${idx}" data-opt="${optIdx}">
                    <input type="number" class="form-control" min="0" max="100" value="0" step="1" data-q="${idx}" data-opt="${optIdx}">
                `;
        optsDiv.appendChild(group);
      });
      attachSliderListeners(idx, "distribution");
    } else if (q.type === "checkbox") {
      q.options.forEach((item, optIdx) => {
        const label = item[1];
        const group = document.createElement("div");
        group.className = "slider-group";
        group.innerHTML = `
                    <label>${optIdx + 1}. ${label}</label>
                    <input type="range" class="form-range" min="0" max="100" value="0" step="1" data-q="${idx}" data-opt="${optIdx}">
                    <input type="number" class="form-control" min="0" max="100" value="0" step="1" data-q="${idx}" data-opt="${optIdx}">
                `;
        optsDiv.appendChild(group);
      });
      attachSliderListeners(idx, "independent");
    }

    updateSumForQuestion(idx);
  });
}

function updateSumForQuestion(qIdx) {
  const q = currentForm.questions[qIdx];
  if (q.type === "checkbox") return;

  const sliders = document.querySelectorAll(
    `input[type=range][data-q="${qIdx}"]`,
  );
  const total = Array.from(sliders).reduce(
    (acc, s) => acc + (parseInt(s.value) || 0),
    0,
  );
  const infoDiv = document.getElementById(`sum-info-${qIdx}`);
  infoDiv.innerText = `Сумма: ${total}%`;
  if (total === 100) {
    infoDiv.classList.add("ok");
    infoDiv.classList.remove("not-ok");
  } else {
    infoDiv.classList.add("not-ok");
    infoDiv.classList.remove("ok");
  }
}

function attachSliderListeners(qIdx, mode) {
  const sliders = document.querySelectorAll(
    `input[type=range][data-q="${qIdx}"]`,
  );
  const numbers = document.querySelectorAll(
    `input[type=number][data-q="${qIdx}"]`,
  );

  function handleChange(e) {
    const target = e.target;
    const isSlider = target.type === "range";
    const val = parseInt(target.value) || 0;
    const opt = parseInt(target.dataset.opt);

    if (mode === "distribution") {
      const allVals = Array.from(sliders).map((s) => parseInt(s.value) || 0);
      const otherSum = allVals.reduce(
        (sum, v, i) => (i !== opt ? sum + v : sum),
        0,
      );
      const maxAllowed = 100 - otherSum;
      let newVal = Math.min(val, maxAllowed);
      if (newVal < 0) newVal = 0;

      if (target.value != newVal) {
        target.value = newVal;
      }

      if (isSlider) {
        numbers[opt].value = newVal;
      } else {
        sliders[opt].value = newVal;
      }
    } else {
      let newVal = Math.min(100, Math.max(0, val));
      if (target.value != newVal) target.value = newVal;
      if (isSlider) numbers[opt].value = newVal;
      else sliders[opt].value = newVal;
    }

    const probs = Array.from(sliders).map((s) => parseInt(s.value) / 100);
    questionPreferences[qIdx].probs = probs;

    if (mode === "distribution") {
      updateSumForQuestion(qIdx);
    }
  }

  sliders.forEach((s) => s.addEventListener("input", handleChange));
  numbers.forEach((n) => n.addEventListener("change", handleChange));

  const prefs = questionPreferences[qIdx].probs;
  if (prefs.some((v) => v !== 0)) {
    sliders.forEach((s, i) => {
      const val = Math.round(prefs[i] * 100);
      s.value = val;
      numbers[i].value = val;
    });
    if (mode === "distribution") updateSumForQuestion(qIdx);
  }
}

async function startSending() {
  const numSubmissions = parseInt(
    document.getElementById("numSubmissions").value,
  );
  if (numSubmissions < 1) {
    showErrorModal("Количество отправок должно быть больше 0");
    return;
  }

  for (let i = 0; i < currentForm.questions.length; i++) {
    const q = currentForm.questions[i];
    if (q.type !== "checkbox") {
      const total = Math.round(
        questionPreferences[i].probs.reduce((a, b) => a + b, 0) * 100,
      );
      if (total !== 100) {
        showErrorModal(
          `В вопросе ${i + 1} сумма вероятностей должна быть 100% (сейчас ${total}%)`,
        );
        return;
      }
    }
  }

  const payload = {
    url: document.getElementById("formUrl").value.trim(),
    title: currentForm.title,
    questions: currentForm.questions,
    numSubmissions: numSubmissions,
    preferences: questionPreferences.map((p) => ({
      type: p.type,
      probabilities: p.probs,
    })),
  };

  document
    .querySelectorAll(".step")
    .forEach((s) => s.classList.remove("active"));
  document.getElementById("step3").classList.add("active");
  const logArea = document.getElementById("logArea");
  logArea.innerText = "Отправка запроса...";

  try {
    const response = await fetch("/api/submit", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (!response.ok) {
      const err = await response.text();
      throw new Error(err);
    }
    const data = await response.json();
    sessionId = data.sessionId;

    logArea.innerText = "Подключение к каналу событий...\n";
    eventSource = new EventSource(`/api/progress/${sessionId}`);
    eventSource.onmessage = (e) => {
      logArea.innerText += e.data + "\n";
      logArea.scrollTop = logArea.scrollHeight;
    };
    eventSource.addEventListener("done", (e) => {
      const [success, fail] = e.data.split("|");
      logArea.innerText += `\n✅ Завершено! Успешно: ${success}, ошибок: ${fail}\n`;
      eventSource.close();
      document.getElementById("newFormBtn").disabled = false;
    });
    eventSource.onerror = (err) => {
      logArea.innerText += "⚠️ Ошибка соединения\n";
      document.getElementById("newFormBtn").disabled = false;
    };
  } catch (err) {
    logArea.innerText += `❌ Ошибка: ${err.message}\n`;
    document.getElementById("newFormBtn").disabled = false;
  }
}

window.onload = () => {
  goToStep1();
};
