const workers = document.getElementById("workers");
const template = document.getElementById("worker-template");
const logsContainer = document.getElementById("logs");
const logCount = document.getElementById("log-count");
const logSearch = document.getElementById("log-search");
const logFilter = document.getElementById("log-filter");
const batchForm = document.getElementById("batch-form");
const workerCount = document.getElementById("worker-count");
const startSelected = document.getElementById("start-selected");
const batchMessage = document.getElementById("batch-message");

const workerCards = [];
let selectedCount = workerCount.valueAsNumber;

function createWorker(number) {
  const worker = template.content.firstElementChild.cloneNode(true);
  worker.querySelector("h2").textContent = `Worker ${number}`;

  const status = worker.querySelector(".status");
  const errorText = worker.querySelector(".error");
  const policy = worker.querySelector(".policy");
  const result = worker.querySelector(".result");
  const procCount = worker.querySelector(".proc-count");
  const algorithm = worker.querySelector(".algorithm");
  const jobConfig = worker.querySelector(".job-config");
  const jobInputs = worker.querySelector(".job-inputs");
  const display = worker.querySelector(".schedule-display");
  const jobRows = [];
  let lastSchedule = "";
  const start = worker.querySelector(".start");
  const stop = worker.querySelector(".stop");
  const restart = worker.querySelector(".restart");

  let pending = false;
  let statusRequest = 0;

  function updateJobInputs() {
    if (!procCount.checkValidity() || !Number.isInteger(procCount.valueAsNumber)) return;
    const count = procCount.valueAsNumber;
    for (let i = jobRows.length; i < count; i++) {
      const row = document.createElement("tr");
      const label = document.createElement("th");
      label.scope = "row";
      label.textContent = "P" + (i + 1);
      row.append(label);
      const fields = [["Burst", 30, [5, 2, 3][i % 3]], ["Priority", 10, [2, 3, 1][i % 3]]];
      const inputs = fields.map(([name, max, value]) => {
        const cell = document.createElement("td");
        const input = document.createElement("input");
        input.type = "number";
        input.min = 1;
        input.max = max;
        input.step = 1;
        input.required = true;
        input.value = value;
        input.setAttribute("aria-label", "Process " + (i + 1) + " " + name);
        cell.append(input);
        row.append(cell);
        return input;
      });
      jobRows.push({row, burst: inputs[0], priority: inputs[1]});
      jobInputs.append(row);
    }
    jobRows.forEach((job, i) => { job.row.hidden = i >= count; });
  }

  function renderSchedule(plan) {
    const key = JSON.stringify(plan);
    if (key === lastSchedule) return;
    lastSchedule = key;
    display.hidden = !plan.jobs || plan.jobs.length === 0;
    if (display.hidden) return;
    const names = {fcfs: "FCFS", sjf: "SJF", priority: "Priority"};
    display.querySelector(".schedule-title").textContent = (names[plan.algorithm] || plan.algorithm) + " execution order";
    const queue = display.querySelector(".schedule-queue");
    const gantt = display.querySelector(".gantt");
    queue.replaceChildren();
    gantt.replaceChildren();
    for (const job of plan.jobs) {
      const item = document.createElement("div");
      item.className = "queue-job state-" + job.state.toLowerCase();
      const title = document.createElement("strong");
      title.textContent = "P" + job.id;
      const details = document.createElement("span");
      details.textContent = job.burst + "s · Priority " + job.priority;
      const state = document.createElement("span");
      state.className = "queue-state";
      state.textContent = job.state;
      item.append(title, details, state);
      queue.append(item);
      const block = document.createElement("div");
      block.className = "gantt-block state-" + job.state.toLowerCase();
      block.style.flexBasis = (job.burst * 48) + "px";
      const id = document.createElement("strong");
      id.textContent = "P" + job.id;
      const time = document.createElement("span");
      time.textContent = job.start + "–" + job.end;
      block.append(id, time);
      gantt.append(block);
    }
    display.querySelector(".schedule-metrics").textContent =
      "Planned avg waiting: " + plan.averageWaiting.toFixed(2) + " s  ·  Avg turnaround: " + plan.averageTurnaround.toFixed(2) + " s";
  }

  function updateControls() {
    const idle = status.textContent === "Idle";
    const running = status.textContent === "Demo running";

    start.disabled = pending || !idle;
    stop.disabled = pending || !running;
    restart.disabled = pending || !running;
    policy.disabled = pending || !idle;
    result.disabled = pending || !idle;
    procCount.disabled = pending || !idle;
    algorithm.disabled = pending || !idle;
    jobConfig.hidden = algorithm.value === "parallel";
    jobRows.forEach(job => {
      job.burst.disabled = pending || !idle;
      job.priority.disabled = pending || !idle;
    });

    worker.hidden = number > selectedCount && idle && !pending;
  }

  async function refreshStatus() {
    const request = ++statusRequest;
    let nextStatus;

    try {
      const response = await fetch(`/status?slot=${number}`, {
        cache: "no-store",
      });
      if (!response.ok) throw new Error("Could not read worker status.");
      nextStatus = await response.text();
      const scheduleResponse = await fetch(`/schedule?slot=${number}`, {cache: "no-store"});
      if (scheduleResponse.ok && request === statusRequest) {
        const plan = await scheduleResponse.json();
        if (request === statusRequest) renderSchedule(plan);
      }
    } catch {
      nextStatus = "Server unavailable";
    }

    if (request === statusRequest) {
      status.textContent = nextStatus;
      updateControls();
    }
  }

  async function sendAction(action, body) {
    if (pending) return false;

    pending = true;
    updateControls();
    errorText.textContent = "";

    try {
      const response = await fetch(`/${action}?slot=${number}`, {
        method: "POST",
        body,
      });
      if (!response.ok) throw new Error((await response.text()).trim());
      return true;
    } catch (error) {
      errorText.textContent = error.message;
      return false;
    } finally {
      await refreshStatus();
      pending = false;
      updateControls();
    }
  }

  function startWorker() {
    if (!procCount.reportValidity()) return false;
    const data = new URLSearchParams({
      policy: policy.value,
      result: result.value,
      count: procCount.value,
      algorithm: algorithm.value,
    });
    if (algorithm.value !== "parallel") {
      for (let i = 0; i < procCount.valueAsNumber; i++) {
        const job = jobRows[i];
        if (!job.burst.reportValidity() || !job.priority.reportValidity()) return false;
        data.set("burst" + (i + 1), job.burst.value);
        data.set("priority" + (i + 1), job.priority.value);
      }
    }
    return sendAction("start", data);
  }

  procCount.addEventListener("input", () => { updateJobInputs(); updateControls(); });
  algorithm.addEventListener("change", updateControls);
  updateJobInputs();
  updateControls();

  start.addEventListener("click", startWorker);
  stop.addEventListener("click", () => sendAction("stop"));
  restart.addEventListener("click", () => sendAction("restart"));

  workers.append(worker);

  return {
    start: startWorker,
    refresh: refreshStatus,
    available: () => !pending && status.textContent === "Idle",
    updateControls,
  };
}

function updateWorkerCount(count) {
  selectedCount = count;

  while (workerCards.length < selectedCount) {
    workerCards.push(createWorker(workerCards.length + 1));
  }

  for (const worker of workerCards) {
    worker.updateControls();
  }

  return workerCards.slice(0, selectedCount);
}

updateWorkerCount(selectedCount);

workerCount.addEventListener("input", () => {
  if (!workerCount.checkValidity()) return;
  updateWorkerCount(workerCount.valueAsNumber);
});

batchForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (startSelected.disabled || !workerCount.reportValidity()) return;

  const count = workerCount.valueAsNumber;
  const selected = updateWorkerCount(count);

  startSelected.disabled = true;
  workerCount.disabled = true;
  batchMessage.textContent = "";

  try {
    await Promise.all(selected.map(worker => worker.refresh()));

    if (selected.some(worker => !worker.available())) {
      batchMessage.textContent =
        `Workers 1 through ${count} must be idle and reachable before starting this group.`;
      return;
    }

    const results = await Promise.all(selected.map(worker => worker.start()));
    const accepted = results.filter(Boolean).length;
    batchMessage.textContent = `Start accepted for ${accepted} of ${count} workers.`;
  } finally {
    workerCount.disabled = false;
    startSelected.disabled = false;
  }
});

let lastLogsResponse = null;
let currentLogLines = [];
const observedLogTimes = new Map();

function classifyLog(message) {
  const lower = message.toLowerCase();

  if (lower.startsWith("schedule ")) return "schedule";
  if (lower.includes("could not") || lower.includes("failed") ||
      lower.includes("error") || lower.includes("timed out") ||
      lower.includes("terminating pid")) return "error";
  if (lower.includes("shutdown") || lower.includes("stopped cleanly") ||
      lower.includes("shut down")) return "shutdown";
  if (lower.includes("restart")) return "restart";
  if (lower.includes("started process")) return "start";
  if (lower.includes("success") || lower.includes("exit code 0")) return "success";
  return "info";
}

function parseLogLine(line, index) {
  let timestamp;
  let message = line;
  const timeMatch = line.match(/^\[(\d{2}:\d{2}:\d{2})\]\s*(.*)$/);
  if (timeMatch) {
    timestamp = timeMatch[1];
    message = timeMatch[2];
  } else {
    // Older supervisor executables do not include timestamps in /logs.
    // Record when the browser first receives each event as a useful fallback.
    const key = `${index}:${line}`;
    if (!observedLogTimes.has(key)) {
      observedLogTimes.set(key, new Date().toLocaleTimeString([], { hour12: false }));
    }
    timestamp = observedLogTimes.get(key);
  }

  let worker = "";
  let process = "";
  const workerMatch = message.match(/^(Worker \d+)\s*\|\s*(.*)$/);
  if (workerMatch) {
    worker = workerMatch[1];
    message = workerMatch[2];
  }

  const processMatch = message.match(/^(Process \d+)\s*\|\s*(.*)$/);
  if (processMatch) {
    process = processMatch[1];
    message = processMatch[2];
  }

  return {
    original: line,
    timestamp,
    worker,
    process,
    message,
    type: classifyLog(message),
  };
}

function createLogElement(entry) {
  const article = document.createElement("article");
  article.className = `log-entry log-${entry.type}`;

  const time = document.createElement("time");
  time.className = "log-time";
  time.textContent = entry.timestamp;
  article.append(time);

  const content = document.createElement("div");
  content.className = "log-content";

  const meta = document.createElement("div");
  meta.className = "log-meta";

  for (const label of [entry.worker, entry.process]) {
    if (!label) continue;
    const tag = document.createElement("span");
    tag.className = "log-tag";
    tag.textContent = label;
    meta.append(tag);
  }

  const type = document.createElement("span");
  type.className = "log-type";
  type.textContent = entry.type === "error" ? "Error" :
    entry.type === "start" ? "Started" :
    entry.type === "success" ? "Success" :
    entry.type === "restart" ? "Restart" :
    entry.type === "shutdown" ? "Shutdown" :
    entry.type === "schedule" ? "Schedule" : "Event";
  meta.append(type);

  const message = document.createElement("div");
  message.className = "log-message";
  message.textContent = entry.message;

  content.append(meta, message);
  article.append(content);
  return article;
}

function renderLogs() {
  const query = logSearch.value.trim().toLowerCase();
  const filter = logFilter.value;
  const filtered = currentLogLines.filter(entry => {
    const matchesQuery = !query || entry.original.toLowerCase().includes(query);
    const matchesFilter = filter === "all" || entry.type === filter;
    return matchesQuery && matchesFilter;
  });

  logCount.textContent = `${currentLogLines.length} ${currentLogLines.length === 1 ? "event" : "events"}`;
  logsContainer.replaceChildren();

  if (filtered.length === 0) {
    const empty = document.createElement("div");
    empty.className = "logs-empty";
    empty.textContent = currentLogLines.length === 0
      ? "No process events yet. Start a worker to see activity here."
      : "No events match your search or filter.";
    logsContainer.append(empty);
    return;
  }

  // Show the newest event first so the latest activity is immediately visible.
  for (const entry of [...filtered].reverse()) {
    logsContainer.append(createLogElement(entry));
  }
}

logSearch.addEventListener("input", renderLogs);
logFilter.addEventListener("change", renderLogs);

async function refreshLogs() {
  try {
    const response = await fetch("/logs", { cache: "no-store" });
    if (!response.ok) throw new Error("Could not load process logs.");

    const text = await response.text();
    if (text === lastLogsResponse) return;

    lastLogsResponse = text;
    currentLogLines = text
      ? text.split("\n").filter(Boolean).map((line, index) => parseLogLine(line, index))
      : [];
    renderLogs();
  } catch {
    if (lastLogsResponse === null) {
      logsContainer.replaceChildren();
      const empty = document.createElement("div");
      empty.className = "logs-empty";
      empty.textContent = "Process logs unavailable. Check that the supervisor server is running.";
      logsContainer.append(empty);
    }
  }
}

async function poll() {
  await Promise.all([
    ...workerCards.map(worker => worker.refresh()),
    refreshLogs(),
  ]);

  setTimeout(poll, 500);
}

poll();