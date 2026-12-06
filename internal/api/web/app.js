"use strict";
let token = "", selected = "", timer;
const el = id => document.getElementById(id);
const node = (tag, text, cls) => { const n = document.createElement(tag); if (text !== undefined) n.textContent = text; if (cls) n.className = cls; return n; };
const message = text => { el("message").textContent = text || ""; };
async function request(path, method = "GET", data) {
  const headers = {Authorization: "Bearer " + token};
  if (data !== undefined) headers["Content-Type"] = "application/json";
  const response = await fetch("/api" + path, {method, headers, body: data === undefined ? undefined : JSON.stringify(data), cache: "no-store"});
  const body = await response.json();
  if (!response.ok) throw new Error(body.error?.code + ": " + body.error?.message);
  return body;
}
function pair(dl, name, value) { dl.append(node("dt", name), node("dd", String(value))); }
async function refresh() {
  const tasks = await request("/tasks");
  el("tasks").replaceChildren();
  if (!tasks.length) el("tasks").append(node("p", "还没有任务。", "muted"));
  tasks.forEach(t => {
    const b = node("button", undefined, "task");
    b.append(node("strong", t.goal), node("small", t.state), node("small", t.id));
    b.addEventListener("click", () => { selected = t.id; show().catch(e => message(e.message)); });
    el("tasks").append(b);
  });
  if (selected) await show();
}
async function act(name, data) {
  await request("/tasks/" + selected + "/" + name, "POST", data);
  message(""); await refresh();
}
async function show() {
  const d = await request("/tasks/" + selected), t = d.task, target = el("detail");
  target.replaceChildren(node("h2", t.goal), node("span", t.state, "badge"));
  const dl = node("dl"); pair(dl, "任务 ID", t.id); pair(dl, "仓库", t.repository); pair(dl, "工作流", t.workflow_version); pair(dl, "活动额度", t.activities_used + " / " + t.activity_budget); pair(dl, "审批摘要", t.intent_digest); target.append(dl);
  const actions = node("div", undefined, "actions");
  if (t.state === "WAITING_APPROVAL") {
    const b = node("button", "批准这份计划");
    b.addEventListener("click", () => act("approve", {intent_digest:t.intent_digest}).catch(e => message(e.message)));
    actions.append(b);
  }
  if (["WAITING_APPROVAL","READY","RUNNING"].includes(t.state)) {
    const b = node("button", "请求取消", "secondary");
    b.addEventListener("click", () => act("cancel", {}).catch(e => message(e.message))); actions.append(b);
  }
  target.append(actions, node("h3", "执行阶段"));
  const activities = node("ol");
  d.activities.forEach(a => activities.append(node("li", a.capability + " — " + a.phase)));
  target.append(activities, node("h3", "报告与证据"));
  d.artifacts.forEach(a => {
    const b = node("button", "打开 JSON 报告", "secondary");
    b.addEventListener("click", async () => {
      try {
        const data = await request("/artifacts/" + a.id);
        const blob = URL.createObjectURL(new Blob([JSON.stringify(data,null,2)], {type:"application/json"}));
        const link = node("a"); link.href = blob; link.download = "taskos-report-" + a.id + ".json"; link.click(); setTimeout(() => URL.revokeObjectURL(blob),1000);
      } catch(e) { message(e.message); }
    });
    target.append(b, node("p", "SHA-256 " + a.sha256, "muted"));
  });
  if (!d.artifacts.length) target.append(node("p", "尚无已登记报告。", "muted"));
  if (t.state === "NEEDS_RECONCILIATION") target.append(node("p", "存在无可靠结果的已派发操作。M0 不自动重发，需由后续协调工具处理。"));
  target.append(node("h3", "执行事件"));
  const events = node("ol");
  d.events.forEach(e => events.append(node("li", "#" + e.sequence + " " + e.type + " · " + new Date(e.at).toLocaleTimeString())));
  target.append(events);
}
el("connect").addEventListener("submit", async event => {
  event.preventDefault(); token = el("token").value.trim(); el("token").value = "";
  try {
    const system = await request("/system"); el("repository").value = system.default_repository;
    el("login").hidden = true; el("workspace").hidden = false; message(""); await refresh();
    clearInterval(timer); timer = setInterval(() => refresh().catch(e => message(e.message)), 2000);
  } catch(e) { token = ""; message(e.message); }
});
el("create").addEventListener("submit", async event => {
  event.preventDefault();
  try { const t = await request("/tasks","POST",{goal:el("goal").value,repository:el("repository").value,activity_budget:2}); selected=t.id; message(""); await refresh(); } catch(e) { message(e.message); }
});
el("refresh").addEventListener("click", () => refresh().catch(e => message(e.message)));
el("disconnect").addEventListener("click", () => { clearInterval(timer); token=""; selected=""; el("workspace").hidden=true; el("login").hidden=false; el("detail").replaceChildren(); el("tasks").replaceChildren(); message(""); });
