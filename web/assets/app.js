/* CessClear — the local interface.
 *
 * Every rule and every sum lives in the Go package behind /api. This page
 * sends what was typed, as typed, and draws the answers; it parses no amount
 * and works out no cess, interest or date, so there is no second copy of the
 * arithmetic to drift from the tested one. It formats paise for display only.
 *
 * Everything is built with createElement and textContent: a name, a bill
 * number or a note goes into the page as text, never as markup. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function val(id) { return byId(id).value; }
  function setVal(id, v) { byId(id).value = v === undefined || v === null ? "" : v; }
  function option(sel, value, label) { var o = el("option", null, label); o.value = value; sel.appendChild(o); return o; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      }, function () { throw new Error("the tool returned " + response.status + " with an unreadable answer"); });
    });
  }
  function q(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      if (params[k] !== undefined && params[k] !== null && params[k] !== "") parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(params[k]));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  // Display only: paise in, grouped rupees out. Amounts stay far below 2^53.
  function money(minor) {
    var neg = minor < 0; if (neg) minor = -minor;
    var whole = Math.floor(minor / 100), paise = minor % 100;
    return (neg ? "-" : "") + "₹" + new Intl.NumberFormat("en-IN").format(whole) + "." + (paise < 10 ? "0" : "") + paise;
  }
  // For putting a stored amount back into an input: digits and a point, which the server's parser reads back exactly.
  function plain(minor) { if (!minor) return ""; var p = minor % 100; return Math.floor(minor / 100) + "." + (p < 10 ? "0" : "") + p; }
  function pct(bp) { return (bp / 100).toFixed(2).replace(/\.?0+$/, "") + "%"; }
  function pctPlain(bp) { return (bp / 100).toFixed(2).replace(/\.?0+$/, ""); }
  function localTime(iso) {
    var d = new Date(iso);
    return isNaN(d) ? iso : d.toLocaleString(undefined, { year: "numeric", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }

  var KIND = { facts: "Facts", estimate: "Self-assessment", bill: "Bill", payment: "Payment", proof: "Deposit proof", stoppage: "Stoppage",
    completion: "Completion", order: "Assessment order", filed: "Filed", worker: "Worker", withdraw: "Withdrawal" };
  var HOW = { paid: "paid by you", deducted: "deducted by client", interest: "interest paid" };
  var DUE = { paid: "Paid", not_due: "Not yet due", overdue: "Overdue", undated: "Not dated" };
  var DUE_TONE = { paid: "green", not_due: "grey", overdue: "red", undated: "amber" };
  var ALERT = { overdue: "Overdue", undated: "Not dated", soon: "Soon", later: "Later", done: "Done" };
  var ALERT_TONE = { overdue: "red", undated: "amber", soon: "amber", later: "grey", done: "green" };
  var LEVEL_TONE = { bad: "red", warn: "amber", info: "grey", ok: "green" };

  /* ---------- state ---------- */

  var state = null;
  var current = null;     // last /api/project payload
  var correcting = null;  // log line being corrected
  var wCorrecting = null; // worker log line being corrected
  var workers = [];

  function asOf() { return val("asof"); }
  function formName(n) { return state ? state.figures["form" + n] || ("Form " + n) : "Form " + n; }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  var showing = "alerts";
  function show(name) {
    showing = name;
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    refresh();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  function refresh() {
    if (showing === "alerts") return drawAlerts();
    if (showing === "project") return loadProject();
    if (showing === "record") return prepareRecord();
    if (showing === "workers") return loadWorkers();
    if (showing === "sheets") return drawSheet();
  }
  byId("asof").addEventListener("change", refresh);
  // A page left open overnight takes "today" again when it comes back.
  window.addEventListener("focus", function () { loadState().then(refresh, fail); });

  function loadState() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("asof").min = s.today;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      var em = s.employer;
      setVal("em-est", em.establishment); setVal("em-name", em.name); setVal("em-address", em.address);
      setVal("em-auth", em.authorised); setVal("em-mobile", em.mobile); setVal("em-email", em.email);
      fillPickers();
      fillFigures(s.figures);
      drawSources();
      drawDraftBanner();
      var fl = byId("fl-form");
      clear(fl);
      s.forms.forEach(function (f) { option(fl, f, formName(f)); });
    });
  }

  function drawDraftBanner() {
    var why = [];
    if (!state.figures.confirmed) why.push("The figures have not been confirmed for your State (Figures tab). Cess cannot be recorded until they are.");
    if (state.stale.length) why.push(state.stale.length + " counted entr" + (state.stale.length === 1 ? "y was" : "ies were") + " worked at other figures than the current ones: " +
      state.stale.map(function (x) { return "#" + x.seq + " (" + x.project + ", " + x.kind + " " + x.ref + ")"; }).join(", ") + ". Correct each to recount.");
    byId("draft-banner").hidden = !why.length;
    byId("draft-text").textContent = why.join(" ");
  }

  function fillPickers() {
    Array.prototype.forEach.call(document.querySelectorAll(".project-select"), function (sel) {
      var keep = sel.value;
      clear(sel);
      option(sel, "", state.projects.length ? "Choose a project" : "No projects yet: add one on the Projects tab");
      state.projects.forEach(function (p) { option(sel, p.id, p.name + (p.site ? " · " + p.site : "")); });
      var known = state.projects.some(function (p) { return p.id === keep; });
      if (known) sel.value = keep; else if (state.projects.length === 1) sel.value = state.projects[0].id;
    });
  }
  function pick(id) { Array.prototype.forEach.call(document.querySelectorAll(".project-select"), function (sel) { sel.value = id; }); }

  function countCard(label, value, tone) {
    var c = el("div", "c" + (tone ? " " + tone : ""));
    c.appendChild(el("div", "n", value));
    c.appendChild(el("div", "l", label));
    return c;
  }

  /* A stacked table: a real table on a wide screen, labelled rows on a phone. */
  function table(cols, rows, extraClass) {
    var wrap = el("div", "tablewrap");
    wrap.tabIndex = 0;
    var t = el("table", "breakdown stack" + (extraClass ? " " + extraClass : ""));
    var thead = el("thead"), tr = el("tr");
    cols.forEach(function (c) { tr.appendChild(el("th", c.num ? "num" : null, c.label)); });
    thead.appendChild(tr); t.appendChild(thead);
    var tb = el("tbody");
    rows.forEach(function (r) {
      var row = el("tr", r._class || null);
      cols.forEach(function (c, i) {
        var td = el("td", c.num ? "num" : null);
        td.setAttribute("data-label", c.label || "Actions");
        var v = r[i];
        if (v instanceof Node) td.appendChild(v); else td.textContent = v === undefined || v === null ? "" : String(v);
        row.appendChild(td);
      });
      tb.appendChild(row);
    });
    t.appendChild(tb);
    wrap.appendChild(t);
    return wrap;
  }

  function flagList(flags) {
    var ul = el("ul", "flags");
    (flags || []).forEach(function (f) { ul.appendChild(el("li", "lv-" + f.level, f.text)); });
    return ul;
  }
  function chip(tone, text) { return el("span", "chip " + tone, text); }

  /* ---------- due dates ---------- */

  function drawAlerts() {
    return api("GET", "/api/alerts" + q({ asOf: asOf() })).then(function (a) {
      var counts = byId("alert-counts"), list = byId("alert-list");
      clear(counts); clear(list);
      if (!state.projects.length && !a.alerts.length) {
        list.appendChild(el("p", "empty", "Nothing is recorded yet. An empty list means nothing has been entered, not that nothing is due. Confirm your figures, then add a project."));
        return;
      }
      var n = { overdue: 0, undated: 0, soon: 0 };
      a.alerts.forEach(function (x) { if (n[x.status] !== undefined && !x.optional) n[x.status]++; });
      var row = el("div", "counts");
      row.appendChild(countCard("Overdue", n.overdue, n.overdue ? "red" : ""));
      row.appendChild(countCard("Not dated", n.undated, n.undated ? "amber" : ""));
      row.appendChild(countCard("Within " + state.figures.alertDays + " days", n.soon, n.soon ? "amber" : ""));
      counts.appendChild(el("p", "k2", "As of " + a.asOf));
      counts.appendChild(row);
      var ul = el("ul", "reasons");
      a.alerts.forEach(function (x) {
        var li = el("li"), head = el("div", "head2");
        var tag = ALERT[x.status];
        if (x.status === "overdue") tag += " " + (-x.days) + "d";
        if (x.status === "soon" || x.status === "later") tag += " in " + x.days + "d";
        head.appendChild(chip(ALERT_TONE[x.status], tag));
        head.appendChild(el("span", "what", x.what));
        if (x.amount) head.appendChild(el("span", "amt", money(x.amount)));
        li.appendChild(head);
        li.appendChild(el("span", "where", x.project + " · " + (x.dueOn ? "due " + x.dueOn : "no date can be worked out yet") + (x.done ? " · " + x.done : "") + (x.optional ? " · only if needed" : "")));
        li.appendChild(el("span", "why2", x.rule));
        ul.appendChild(li);
      });
      list.appendChild(ul);
    }, fail);
  }

  /* ---------- projects ---------- */

  byId("project-pick").addEventListener("change", function () { pick(val("project-pick")); loadProject(); });

  function loadProject() {
    var id = val("project-pick"), body = byId("project-body");
    byId("new-project").open = !state.projects.length;
    if (!id) { clear(body); current = null; body.appendChild(el("p", "empty", state.projects.length ? "Choose a project." : "No projects yet. Add one below.")); return Promise.resolve(); }
    return api("GET", "/api/project" + q({ id: id, asOf: asOf() })).then(function (data) { current = data; drawProject(data); }, fail);
  }

  function drawProject(data) {
    var body = byId("project-body"), p = data.position;
    clear(body);
    var f = p.facts;
    body.appendChild(el("p", "k2", (p.project.site || "no site recorded") + (p.project.client ? " · client " + p.project.client : "") + " · as of " + p.asOf));
    if (p.draft.length) {
      var d = el("div", "draft");
      d.appendChild(el("span", "stamp", "DRAFT "));
      d.appendChild(document.createTextNode(p.draft.join(" ")));
      body.appendChild(d);
    }

    var counts = el("div", "counts");
    counts.appendChild(countCard("Cess owed", money(p.liability)));
    counts.appendChild(countCard("Paid or deducted", money(p.paid)));
    counts.appendChild(countCard(p.balance < 0 ? "Paid in excess" : "Balance", money(Math.abs(p.balance)), p.balance > 0 ? "amber" : ""));
    counts.appendChild(countCard("Interest worked out", p.interestUndated ? money(p.interest - p.interestPaid) + " +" : money(p.interest - p.interestPaid), p.interest - p.interestPaid > 0 || p.interestUndated ? "red" : ""));
    counts.appendChild(countCard("Deducted, no proof", money(p.noProof), p.noProof ? "amber" : ""));
    body.appendChild(counts);
    body.appendChild(el("p", "hint", "Cess owed is worked on " + p.basis + ". Self-assessed: " + money(p.assessed) + ". On recorded bills: " + money(p.billed) + " (work " + money(p.billedBase) + ")." +
      (p.interestUndated ? " The + means some cess has no due date yet, so its interest is not worked out." : "") + (p.interestPaid ? " Interest already paid: " + money(p.interestPaid) + "." : "")));

    var dl = el("dl", "facts");
    function fact(k, v) { var x = el("div"); x.appendChild(el("dt", null, k)); x.appendChild(el("dd", null, v)); dl.appendChild(x); }
    if (f) {
      fact("Commenced", f.commenced || "not recorded");
      fact("Route", f.route === "advance" ? "Paid in advance on a self-assessment (rule 41(2)(a))" : "Deducted from bills by a government or PSU client (rule 41(2)(d))");
      fact("Duration", f.durationMonths ? f.durationMonths + " months" : "not recorded");
      fact("Workers, most on any day", f.maxWorkers || "not entered");
      fact("Nature", f.nature || "not recorded");
    }
    fact("Completed", p.completed || "not recorded");
    if (p.stopped) fact("Stopped or reduced", p.stopped);
    Object.keys(p.filed).forEach(function (k) { fact(formName(k) + " filed", p.filed[k]); });
    body.appendChild(dl);

    if (p.notes.length) body.appendChild(flagList(p.notes));
    if (p.scope.length) {
      body.appendChild(el("h3", "sub", "Is it building or other construction work? (s. 2(6))"));
      body.appendChild(flagList(p.scope));
    }

    body.appendChild(el("h3", "sub", "When the cess falls due, and the interest on it"));
    if (!p.dues.length) body.appendChild(el("p", "empty", "No cess recorded yet: record a self-assessment or a bill."));
    else body.appendChild(table(
      [{ label: "What" }, { label: "Due on" }, { label: "Amount", num: true }, { label: "Paid", num: true }, { label: "Outstanding", num: true }, { label: "Interest", num: true }, { label: "Status" }],
      p.dues.map(function (d) {
        var how = d.portions.filter(function (x) { return x.months; }).map(function (x) { return money(x.amount) + " paid " + x.paidOn + ", " + x.months + " mo late"; });
        if (d.openMonths) how.push(money(d.outstanding) + " open " + d.openMonths + " mo");
        var interest = d.status === "undated" ? "not worked out" : money(d.interest) + (how.length ? " (" + how.join("; ") + " at " + pct(d.interestBP) + "/mo)" : "");
        return [d.label, d.dueOn || "not dated", money(d.amount), money(d.paid), money(d.outstanding), interest, chip(DUE_TONE[d.status], DUE[d.status])];
      })));
    body.appendChild(el("p", "hint", "Payments settle the earliest due first, in date order. Interest is the rate in each entry for every month or part of a month late (rule 42(2)), rounded half up to the paisa. The officer's order decides the real figure."));

    if (p.estimates.length) {
      body.appendChild(el("h3", "sub", "Self-assessments"));
      body.appendChild(table([{ label: "Covers" }, { label: "Cost", num: true }, { label: "Less land", num: true }, { label: "Less compensation", num: true }, { label: "Base", num: true }, { label: "Cess", num: true }, { label: "Engineer" }],
        p.estimates.map(function (e) { return [e.label + " (#" + e.seq + ")", money(e.cost), money(e.land), money(e.compensation), money(e.base), pct(e.cessBP) + " = " + money(e.cess), e.engineer || "none recorded"]; })));
    }
    body.appendChild(el("h3", "sub", "Running bills (" + p.bills.length + ")"));
    if (!p.bills.length) body.appendChild(el("p", "empty", "No bills recorded yet."));
    else body.appendChild(table([{ label: "Bill" }, { label: "Date" }, { label: "Work", num: true }, { label: "Left out", num: true }, { label: "Cess", num: true }, { label: "Deducted", num: true }, { label: "Check" }],
      p.bills.map(function (b) {
        var row = [b.ref + " (#" + b.seq + ")", b.on, money(b.gross), money(b.excluded), pct(b.cessBP) + " = " + money(b.cess), money(b.deducted), b.flags.length ? flagList(b.flags) : el("span", "okmark", "no deduction expected")];
        if (b.flags.some(function (x) { return x.level === "bad" || x.level === "warn"; })) row._class = "flagged";
        return row;
      })));
    body.appendChild(el("h3", "sub", "Payments and deductions (" + p.payments.length + ")"));
    if (!p.payments.length) body.appendChild(el("p", "empty", "No payments recorded yet."));
    else body.appendChild(table([{ label: "Date" }, { label: "Reference" }, { label: "What" }, { label: "Amount", num: true }, { label: "Deposit proof" }],
      p.payments.map(function (x) {
        var proof = x.how !== "deducted" ? "" : x.proofOn ? x.proofRef + " on " + x.proofOn : "none yet; client deposits by " + x.depositBy;
        return [x.on, x.ref + " (#" + x.seq + ")", HOW[x.how] + (x.bill ? " from " + x.bill : ""), money(x.amount), proof];
      })));

    body.appendChild(el("h3", "sub", "History, newest first"));
    body.appendChild(el("p", "hint", "Event date is the date you gave. Recorded is when it was typed in, by this computer's clock."));
    body.appendChild(table([{ label: "#" }, { label: "Entry" }, { label: "Event date" }, { label: "Recorded" }, { label: "Detail" }, { label: "Counted?" }, { label: "" }],
      data.log.map(function (l) {
        var status = l.counted ? (l.staleFigures ? "counted, " + l.staleFigures : "counted") : l.replacedBy ? "replaced by #" + l.replacedBy : l.withdrawnBy ? "withdrawn by #" + l.withdrawnBy : "—";
        var row = ["#" + l.seq, KIND[l.kind] || l.kind, l.on || "", localTime(l.recordedAt), detail(l), status, actions(l)];
        if (!l.counted) row._class = "gone"; else if (l.staleFigures) row._class = "flagged";
        return row;
      }), "ledger"));

    var rn = el("details", "assumptions rename");
    rn.appendChild(el("summary", null, "Rename this project"));
    var grid = el("div", "row3");
    [["rn-name", "Project name", p.project.name], ["rn-site", "Site", p.project.site], ["rn-client", "Client", p.project.client]].forEach(function (x) {
      var fd = el("div", "field"), lb = el("label", null, x[1]), box = el("div", "inp"), inp = el("input");
      lb.htmlFor = x[0]; inp.type = "text"; inp.id = x[0]; inp.value = x[2] || "";
      box.appendChild(inp); fd.appendChild(lb); fd.appendChild(box); grid.appendChild(fd);
    });
    rn.appendChild(grid);
    var go = el("button", "btn ghost", "Save the names");
    go.type = "button";
    go.addEventListener("click", function () {
      api("PUT", "/api/project", { id: p.project.id, name: val("rn-name"), site: val("rn-site"), client: val("rn-client") })
        .then(loadState).then(function () { flash("Names saved. Nothing worked out depends on them.", "ok"); loadProject(); }, fail);
    });
    rn.appendChild(go);
    body.appendChild(rn);
  }

  function detail(l) {
    switch (l.kind) {
      case "facts": var f = l.facts; return "commenced " + (f.commenced || "?") + ", " + (f.route === "advance" ? "advance" : "deducted from bills") + (f.maxWorkers ? ", " + f.maxWorkers + " workers" : "") + (f.ownResidence ? ", own residence" : "") + (f.factoryOrMine ? ", factory or mine" : "");
      case "estimate": return (l.year ? "year " + l.year : "whole project") + ": " + money(l.cost) + " less land " + money(l.land || 0) + " and compensation " + money(l.compensation || 0) + " at " + pct(l.cessBP) + ", due " + l.dueOn;
      case "bill": return l.ref + ": work " + money(l.amount) + (l.excluded ? ", " + money(l.excluded) + " left out" : "") + " at " + pct(l.cessBP);
      case "payment": return money(l.amount) + " " + HOW[l.how] + " · " + l.ref + (l.target ? " · bill #" + l.target : "");
      case "proof": return "deduction #" + l.target + " deposited · " + l.ref;
      case "stoppage": return l.note;
      case "completion": return l.note || "completion recorded";
      case "order": return l.ref + ": " + money(l.amount || 0) + " assessed, pay by " + l.dueOn;
      case "filed": return formName(l.form) + (l.ref ? " · " + l.ref : "");
      case "withdraw": return "withdrew #" + l.target + ": " + l.note;
    }
    return "";
  }

  function actions(l) {
    var box = el("span", "acts");
    if (!l.counted || l.kind === "withdraw") return box;
    var c = el("button", null, "Correct");
    c.type = "button";
    c.setAttribute("aria-label", "Correct entry " + l.seq);
    c.addEventListener("click", function () { startCorrection(l); });
    box.appendChild(c);
    if (l.kind !== "facts") {
      var w = el("button", "danger", "Withdraw");
      w.type = "button";
      w.setAttribute("aria-label", "Withdraw entry " + l.seq);
      w.addEventListener("click", function () { withdraw(l, loadProject); });
      box.appendChild(w);
    }
    return box;
  }

  function withdraw(l, then) {
    var why = window.prompt("Withdraw entry #" + l.seq + " (" + (KIND[l.kind] || l.kind) + ")? It stays in the history, marked withdrawn. Say why:");
    if (why === null) return;
    api("POST", "/api/entry", { kind: "withdraw", project: l.project || "", target: l.seq, note: why })
      .then(function (e) { flash("Entry #" + l.seq + " withdrawn by entry #" + e.seq + ".", "ok"); return loadState(); }).then(then, fail);
  }

  byId("np-save").addEventListener("click", function () {
    api("POST", "/api/project", { name: val("np-name"), site: val("np-site"), client: val("np-client") }).then(function (p) {
      ["np-name", "np-site", "np-client"].forEach(function (i) { setVal(i, ""); });
      return loadState().then(function () {
        pick(p.id);
        show("record");
        byId("rec-kind").value = "facts";
        kindChanged();
        flash("Project added. Record its facts now: when it commenced and how the cess is collected.", "ok");
      });
    }, fail);
  });

  /* ---------- record ---------- */

  var recordData = null; // the project the record form is working against

  byId("rec-kind").addEventListener("change", kindChanged);
  byId("rec-project").addEventListener("change", function () {
    // What depends on the project goes when the project changes.
    cancelCorrection();
    clearKindFields();
    pick(val("rec-project"));
    prepareRecord();
  });
  byId("pay-how").addEventListener("change", function () { byId("pay-bill-field").hidden = val("pay-how") !== "deducted"; });

  function kindChanged() {
    var k = val("rec-kind");
    Array.prototype.forEach.call(document.querySelectorAll(".kindform"), function (f) { f.hidden = f.getAttribute("data-kind") !== k; });
    byId("pay-bill-field").hidden = val("pay-how") !== "deducted";
  }

  function clearKindFields() {
    Array.prototype.forEach.call(document.querySelectorAll(".kindform input"), function (i) { if (i.type === "checkbox") i.checked = false; else i.value = ""; });
    setVal("f-route", ""); setVal("e-year", "0"); setVal("pay-how", "paid");
  }

  function prepareRecord() {
    kindChanged();
    var id = val("rec-project");
    var bills = byId("pay-bill"), proofs = byId("pr-target");
    clear(bills); clear(proofs);
    option(bills, "", "Choose the bill");
    option(proofs, "", "Choose the deduction");
    if (!id) { recordData = null; return Promise.resolve(); }
    return api("GET", "/api/project" + q({ id: id })).then(function (data) {
      recordData = data;
      data.position.bills.forEach(function (b) { option(bills, String(b.root), b.ref + " of " + b.on + " · cess " + money(b.cess)); });
      data.position.payments.forEach(function (x) {
        if (x.how === "deducted") option(proofs, String(x.root), money(x.amount) + " from " + x.bill + " on " + x.on + (x.proofOn ? " (proof recorded)" : ""));
      });
    }, fail);
  }

  function payload() {
    var k = val("rec-kind"), p = { kind: k, project: val("rec-project") };
    if (correcting) p.supersedes = correcting.seq;
    switch (k) {
      case "facts":
        p.facts = { commenced: val("f-commenced"), durationMonths: val("f-duration"), route: val("f-route"), nature: val("f-nature"), area: val("f-area"),
          maxWorkers: val("f-workers"), ownResidence: byId("f-own").checked, factoryOrMine: byId("f-factory").checked };
        break;
      case "estimate":
        p.year = val("e-year"); p.cost = val("e-cost"); p.land = val("e-land"); p.compensation = val("e-comp");
        p.dueOn = val("e-due"); p.on = val("e-on"); p.ratesBasis = val("e-rates"); p.engineer = val("e-engineer");
        break;
      case "bill": p.ref = val("b-ref"); p.on = val("b-on"); p.amount = val("b-gross"); p.excluded = val("b-excluded"); p.note = val("b-note"); break;
      case "payment":
        p.how = val("pay-how"); p.on = val("pay-on"); p.amount = val("pay-amount"); p.ref = val("pay-ref");
        if (p.how === "deducted") p.target = parseInt(val("pay-bill"), 10) || 0;
        break;
      case "proof": p.target = parseInt(val("pr-target"), 10) || 0; p.on = val("pr-on"); p.ref = val("pr-ref"); break;
      case "stoppage": p.on = val("st-on"); p.note = val("st-note"); break;
      case "completion": p.on = val("c-on"); p.note = val("c-note"); break;
      case "order": p.ref = val("o-ref"); p.on = val("o-on"); p.amount = val("o-amount"); p.dueOn = val("o-due"); break;
      case "filed": p.form = val("fl-form"); p.on = val("fl-on"); p.ref = val("fl-ref"); break;
    }
    return p;
  }

  byId("rec-save").addEventListener("click", function () {
    if (!val("rec-project")) { flash("Choose a project first.", "bad"); return; }
    var body = payload(), was = correcting;
    api("POST", "/api/entry", body).then(function (e) {
      flash((was ? "Entry #" + was.seq + " corrected by entry #" + e.seq : "Recorded as entry #" + e.seq) + ". See it on the Projects tab.", "ok");
      cancelCorrection();
      clearKindFields();
      return loadState().then(prepareRecord);
    }, fail);
  });

  function startCorrection(l) {
    show("record");
    pick(l.project);
    byId("rec-kind").value = l.kind;
    clearKindFields();
    correcting = l;
    byId("correcting").hidden = false;
    byId("correcting-text").textContent = "Correcting entry #" + l.seq + " (" + KIND[l.kind] + "). The new entry replaces it; both stay in the history.";
    byId("rec-kind").disabled = true; byId("rec-project").disabled = true;
    prepareRecord().then(function () {
      switch (l.kind) {
        case "facts":
          var f = l.facts;
          setVal("f-commenced", f.commenced); setVal("f-duration", f.durationMonths || ""); setVal("f-route", f.route); setVal("f-nature", f.nature);
          setVal("f-area", f.area); setVal("f-workers", f.maxWorkers || ""); byId("f-own").checked = f.ownResidence; byId("f-factory").checked = f.factoryOrMine;
          break;
        case "estimate":
          setVal("e-year", String(l.year || 0)); setVal("e-cost", plain(l.cost)); setVal("e-land", plain(l.land)); setVal("e-comp", plain(l.compensation));
          setVal("e-due", l.dueOn); setVal("e-on", l.on); setVal("e-rates", l.ratesBasis); setVal("e-engineer", l.engineer);
          break;
        case "bill": setVal("b-ref", l.ref); setVal("b-on", l.on); setVal("b-gross", plain(l.amount)); setVal("b-excluded", plain(l.excluded)); setVal("b-note", l.note); break;
        case "payment":
          setVal("pay-how", l.how); setVal("pay-on", l.on); setVal("pay-amount", plain(l.amount)); setVal("pay-ref", l.ref);
          if (l.target) setVal("pay-bill", String(l.target));
          break;
        case "proof": setVal("pr-target", String(l.target)); setVal("pr-on", l.on); setVal("pr-ref", l.ref); break;
        case "stoppage": setVal("st-on", l.on); setVal("st-note", l.note); break;
        case "completion": setVal("c-on", l.on); setVal("c-note", l.note); break;
        case "order": setVal("o-ref", l.ref); setVal("o-on", l.on); setVal("o-amount", plain(l.amount) || "0"); setVal("o-due", l.dueOn); break;
        case "filed": setVal("fl-form", l.form); setVal("fl-on", l.on); setVal("fl-ref", l.ref); break;
      }
      kindChanged();
    });
  }
  function cancelCorrection() {
    correcting = null;
    byId("correcting").hidden = true;
    byId("rec-kind").disabled = false; byId("rec-project").disabled = false;
  }
  byId("correct-cancel").addEventListener("click", function () { cancelCorrection(); clearKindFields(); });

  /* ---------- workers ---------- */

  function loadWorkers() {
    return api("GET", "/api/workers" + q({ asOf: asOf() })).then(function (data) {
      workers = data.workers;
      var host = byId("worker-list");
      clear(host);
      if (!workers.length) { host.appendChild(el("p", "empty", "No workers on the register yet.")); return; }
      var meets = workers.filter(function (w) { return w.meets && !w.boardReg && !w.leftOn; }).length;
      var row = el("div", "counts");
      row.appendChild(countCard("On the register", workers.length));
      row.appendChild(countCard("Registered with the Board", workers.filter(function (w) { return w.boardReg; }).length));
      row.appendChild(countCard("Meet s. 106, not registered", meets, meets ? "red" : ""));
      host.appendChild(row);
      workers.forEach(function (w) {
        var card = el("div", "bgcard lv-" + (w.flags.some(function (f) { return f.level === "bad"; }) ? "bad" : w.flags.some(function (f) { return f.level === "warn"; }) ? "warn" : "ok"));
        var h = el("div", "head2");
        h.appendChild(el("span", "what", w.name + " · " + w.trade));
        h.appendChild(el("span", "amt", money(w.dailyWage) + "/day"));
        card.appendChild(h);
        card.appendChild(el("span", "where", "Aadhaar " + w.aadhaar + " · born " + w.born + " (" + w.age + ") · entry #" + w.seq));
        var ul = el("ul", "flags checks106");
        w.checks.forEach(function (c) { ul.appendChild(el("li", c.ok ? "lv-ok" : "lv-bad", (c.ok ? "Met: " : "Not met: ") + c.rule + " — " + c.found)); });
        card.appendChild(ul);
        card.appendChild(flagList(w.flags));
        var acts = el("div", "acts btnrow");
        var c = el("button", null, "Correct"); c.type = "button"; c.setAttribute("aria-label", "Correct " + w.name);
        c.addEventListener("click", function () { startWorkerCorrection(w); });
        var s = el("button", null, "Registration sheet"); s.type = "button"; s.setAttribute("aria-label", "Registration sheet for " + w.name);
        s.addEventListener("click", function () { show("sheets"); setVal("ws-form", "registration"); sheetFormChanged(); setVal("ws-worker", String(w.root)); drawSheet(); });
        var x = el("button", "danger", "Withdraw"); x.type = "button"; x.setAttribute("aria-label", "Withdraw " + w.name);
        x.addEventListener("click", function () { withdraw({ seq: w.seq, kind: "worker", project: "" }, loadWorkers); });
        acts.appendChild(c); acts.appendChild(s); acts.appendChild(x);
        card.appendChild(acts);
        host.appendChild(card);
      });
    }, fail);
  }

  var W = ["w-name", "w-trade", "w-aadhaar", "w-born", "w-wage", "w-address", "w-days", "w-asof", "w-left", "w-reg", "w-regon"];
  function startWorkerCorrection(w) {
    wCorrecting = w;
    setVal("w-name", w.name); setVal("w-trade", w.trade); setVal("w-aadhaar", ""); setVal("w-born", w.born); setVal("w-wage", plain(w.dailyWage));
    setVal("w-address", w.address); setVal("w-days", w.daysWorked); setVal("w-asof", w.daysAsOn); setVal("w-left", w.leftOn); setVal("w-reg", w.boardReg); setVal("w-regon", w.boardRegOn);
    byId("w-correcting").hidden = false;
    byId("w-correcting-text").textContent = "Correcting " + w.name + " (entry #" + w.seq + "). Leave the Aadhaar number empty to keep the one recorded (" + w.aadhaar + "), or type the whole number again to change it.";
    byId("w-title").textContent = "Correct a worker";
    byId("w-save").textContent = "Save the correction";
    byId("w-name").focus();
  }
  function cancelWorker() {
    wCorrecting = null;
    W.forEach(function (i) { setVal(i, ""); });
    byId("w-correcting").hidden = true;
    byId("w-title").textContent = "Add a worker";
    byId("w-save").textContent = "Add to the register";
  }
  byId("w-cancel").addEventListener("click", cancelWorker);
  byId("w-save").addEventListener("click", function () {
    var body = { kind: "worker", worker: { name: val("w-name"), trade: val("w-trade"), aadhaar: val("w-aadhaar"), born: val("w-born"), dailyWage: val("w-wage"),
      address: val("w-address"), daysWorked: val("w-days"), daysAsOn: val("w-asof"), leftOn: val("w-left"), boardReg: val("w-reg"), boardRegOn: val("w-regon") } };
    if (wCorrecting) body.supersedes = wCorrecting.seq;
    api("POST", "/api/entry", body).then(function (e) {
      flash((wCorrecting ? "Corrected as entry #" : "Added as entry #") + e.seq + ".", "ok");
      cancelWorker();
      loadWorkers();
    }, fail);
  });

  /* ---------- worksheets ---------- */

  byId("ws-form").addEventListener("change", function () { sheetFormChanged(); drawSheet(); });
  byId("ws-project").addEventListener("change", function () { pick(val("ws-project")); drawSheet(); });
  byId("ws-worker").addEventListener("change", drawSheet);
  byId("ws-print").addEventListener("click", function () { window.print(); });

  function sheetFormChanged() {
    var reg = val("ws-form") === "registration";
    byId("ws-worker-field").hidden = !reg;
    byId("ws-project").disabled = reg;
  }

  function drawSheet() {
    var host = byId("sheet");
    sheetFormChanged();
    var reg = val("ws-form") === "registration";
    var pre = reg ? api("GET", "/api/workers").then(function (d) {
      workers = d.workers;
      var sel = byId("ws-worker"), keep = sel.value;
      clear(sel);
      option(sel, "", workers.length ? "Choose a worker" : "No workers on the register yet");
      workers.forEach(function (w) { option(sel, String(w.root), w.name + " · " + w.trade + " · " + w.aadhaar); });
      if (keep) sel.value = keep;
    }) : Promise.resolve();
    return pre.then(function () {
      clear(host);
      if (reg && !val("ws-worker")) { host.appendChild(el("p", "empty", "Choose a worker.")); return; }
      if (!reg && !val("ws-project")) { host.appendChild(el("p", "empty", "Choose a project.")); return; }
      var path = reg ? "/api/worksheet" + q({ worker: val("ws-worker"), asOf: asOf() }) : "/api/worksheet" + q({ project: val("ws-project"), form: val("ws-form"), asOf: asOf() });
      return api("GET", path).then(function (d) { renderSheet(host, d.worksheet, d.asOf); });
    }).catch(function (err) { clear(host); host.appendChild(el("p", "empty", err.message)); });
  }

  function renderSheet(host, ws, on) {
    clear(host);
    if (ws.draft.length) {
      var d = el("div", "draft");
      d.appendChild(el("span", "stamp", "DRAFT — do not file "));
      d.appendChild(document.createTextNode(ws.draft.join(" ")));
      host.appendChild(d);
    }
    host.appendChild(el("p", "st-name", state.employer.establishment || "(establishment name: fill in under Employer & data)"));
    host.appendChild(el("h3", "st-title", ws.title));
    host.appendChild(el("p", "layout", ws.layout));
    host.appendChild(el("p", "k2", "Worked out as of " + on + "."));
    var t = el("table", "breakdown sheet");
    var tb = el("tbody");
    ws.rows.forEach(function (r) {
      var tr = el("tr", r.blank ? "blank" : null);
      tr.appendChild(el("td", "no", r.no));
      tr.appendChild(el("td", "item", r.label));
      tr.appendChild(el("td", "value", r.value));
      tb.appendChild(tr);
    });
    t.appendChild(tb);
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0; wrap.appendChild(t);
    host.appendChild(wrap);
    if (ws.warnings.length) host.appendChild(flagList(ws.warnings.map(function (w) { return { level: "warn", text: w }; })));
    if (ws.declaration && ws.declaration.length) {
      host.appendChild(el("h4", null, "Declaration"));
      ws.declaration.forEach(function (x, i) { host.appendChild(el("p", null, (ws.declaration.length > 1 ? (i + 1) + ". " : "") + x)); });
    }
    var sig = el("div", "signed");
    ws.signed.forEach(function (s) { sig.appendChild(el("p", null, s)); });
    host.appendChild(sig);
    host.appendChild(el("p", "st-foot", "Prepared with CessClear, an Open MSME tool. A working sheet: it is not filed with anyone and does not make anyone compliant."));
  }

  /* ---------- figures ---------- */

  var FG = { "fg-xv": "xvDays", "fg-xvii": "xviiDays", "fg-xviii": "xviiiDays", "fg-final": "finalPayDays", "fg-deposit": "depositDays", "fg-appeal": "appealDays",
    "fg-workers": "minWorkers", "fg-alert": "alertDays", "fg-fxv": "formXV", "fg-fxvi": "formXVI", "fg-fxvii": "formXVII", "fg-fxviii": "formXVIII", "fg-fxix": "formXIX" };

  function fillFigures(f) {
    var sel = byId("fg-state");
    if (!sel.options.length) { option(sel, "", "Choose"); state.states.forEach(function (s) { option(sel, s, s); }); }
    setVal("fg-state", f.state);
    setVal("fg-cess", pctPlain(f.cessBP)); setVal("fg-interest", pctPlain(f.interestBP));
    setVal("fg-scrutiny", plain(f.scrutinyAbove)); setVal("fg-home", plain(f.ownHomeLimit));
    Object.keys(FG).forEach(function (id) { setVal(id, f[FG[id]]); });
    byId("fg-confirm").checked = f.confirmed;
    setVal("fg-by", f.confirmedBy);
    byId("fg-status").textContent = f.confirmed ? "Confirmed for " + f.state + " by " + f.confirmedBy + " on " + f.confirmedOn + "." : "Not confirmed. Cess cannot be recorded, and every sheet says DRAFT.";
  }
  // Any change to a figure needs a fresh confirmation.
  Array.prototype.forEach.call(document.querySelectorAll("#panel-figures input:not(#fg-confirm):not(#fg-by), #panel-figures select"), function (i) {
    i.addEventListener("input", function () {
      if (byId("fg-confirm").checked && i.id !== "fg-alert") { byId("fg-confirm").checked = false; byId("fg-status").textContent = "A figure changed: check it and confirm again."; }
    });
  });
  byId("fg-save").addEventListener("click", function () {
    var body = { state: val("fg-state"), cess: val("fg-cess"), interest: val("fg-interest"), scrutinyAbove: val("fg-scrutiny"), ownHomeLimit: val("fg-home"),
      confirm: byId("fg-confirm").checked, confirmedBy: val("fg-by") };
    Object.keys(FG).forEach(function (id) { body[FG[id]] = val(id); });
    api("PUT", "/api/figures", body).then(function (r) {
      var msg = r.figures.confirmed ? "Figures saved and confirmed." : "Figures saved, not confirmed.";
      if (r.stale.length) msg += " " + r.stale.length + " entr" + (r.stale.length === 1 ? "y is" : "ies are") + " still worked at the earlier figures: " + r.stale.map(function (s) { return "#" + s.seq + " (" + s.project + ")"; }).join(", ") + ". Correct each to recount.";
      flash(msg, r.stale.length ? "bad" : "ok");
      return loadState();
    }, fail);
  });
  byId("fg-defaults").addEventListener("click", function () {
    var d = Object.assign({}, state.defaults, { state: val("fg-state"), confirmed: false, confirmedBy: "" });
    fillFigures(d);
    byId("fg-status").textContent = "Central defaults filled in. Not saved yet; check them for your State and confirm.";
  });

  function drawSources() {
    var host = byId("sources");
    clear(host);
    host.appendChild(table([{ label: "Figure" }, { label: "Central rule" }, { label: "Where" }, { label: "From" }, { label: "Source" }],
      state.sources.map(function (s) {
        var a = el("a", null, "open"); a.href = s.url; a.rel = "noreferrer"; a.target = "_blank";
        a.setAttribute("aria-label", "Source for " + s.label);
        return [s.label, s.value, s.rule, s.from, a];
      })));
    host.appendChild(el("p", "hint", "Read from the Gazette text on 29 December 2026. The cess rate itself is set by a central notification (S.O. 2322(E)), reported by the law firm source above; the other figures are in the Code or the central rules. Links open outside this tool; nothing is fetched by it."));
  }

  /* ---------- employer ---------- */

  byId("em-save").addEventListener("click", function () {
    api("PUT", "/api/employer", { establishment: val("em-est"), name: val("em-name"), address: val("em-address"), authorised: val("em-auth"), mobile: val("em-mobile"), email: val("em-email") })
      .then(loadState).then(function () { flash("Employer details saved.", "ok"); }, fail);
  });

  /* ---------- start ---------- */

  loadState().then(refresh, fail);
})();
