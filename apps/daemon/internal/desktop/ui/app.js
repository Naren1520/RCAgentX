// The interface draws whatever the Go side says is true and sends button
// presses back. It keeps no state of its own beyond a dismissed message.
(function () {
  "use strict";

  var $ = function (id) { return document.getElementById(id); };
  var api = bridge();
  var view = null;
  var actionProblem = null; // from the last button press; shown until the next press or a newer message
  var dismissed = null;
  var busy = false;

  var powerText = {
    off: ["Off", "Nobody can reach this laptop, and no agent is running for your account."],
    connecting: ["Connecting", "Trying to reach RCAgentX. It keeps trying by itself."],
    on: ["On", "Reachable from your account, on the website or by phone."],
  };

  function render() {
    if (!view) return;
    var phase = view.phase;
    var screen = view.needs_install ? "install" : phase === "signed_out" ? "signed-out" : phase === "signing_in" ? "signing-in" : "main";
    ["install", "signed-out", "signing-in", "main"].forEach(function (name) {
      $("screen-" + name).hidden = name !== screen;
    });
    $("footer").hidden = screen !== "main";

    var problem = actionProblem || view.problem;
    var key = problem ? problem.code + problem.title + problem.detail : null;
    $("problem").hidden = !problem || key === dismissed;
    if (problem) {
      $("problem-title").textContent = problem.title;
      $("problem-detail").textContent = problem.detail;
      $("problem").dataset.key = key;
    }

    if (screen === "install") {
      $("install-path").textContent = view.install_path;
    } else if (screen === "signing-in") {
      var code = view.code || "";
      $("code").textContent = code.slice(0, 4) + " " + code.slice(4);
    } else if (screen === "main") {
      var on = phase === "on" || phase === "connecting";
      var text = powerText[phase] || powerText.off;
      $("power").className = "power" + (phase === "on" ? " on" : "");
      $("power-word").textContent = text[0];
      $("power-line").textContent = view.working > 0 && phase === "on"
        ? "Reachable. " + (view.working === 1 ? "One agent is working." : view.working + " agents are working.")
        : text[1];
      setSwitch("power-switch", on);

      $("folder").textContent = view.folder || "No folder chosen yet";
      $("folder").className = "path" + (view.folder ? "" : " empty");
      $("choose-folder").textContent = view.folder ? "Change" : "Choose";
      var permission = permissionNotes[view.permission] ? view.permission : "read-only";
      Object.keys(permissionNotes).forEach(function (mode) { setSwitch("permission-" + mode, mode === permission); });
      $("permission-note").textContent = permissionNotes[permission];
      setSwitch("autostart-switch", view.autostart);
      $("device-name").textContent = view.device_name;
      $("version").textContent = view.version === "dev" ? "Development build" : "Version " + view.version;
      renderAgents(view.agents || []);
    }

    document.querySelectorAll("button").forEach(function (b) {
      if (b.id !== "problem-close") b.disabled = busy;
    });
  }

  var permissionNotes = {
    "read-only": "Agents can read the project but cannot change anything.",
    "ask": "Before an agent changes a file or runs a command, it asks you on the website, and waits four minutes for an answer. No answer means no.",
    "accept-edits": "Agents can create, edit and delete files in the project folder without asking.",
  };

  function setSwitch(id, on) { $(id).setAttribute("aria-checked", on ? "true" : "false"); }

  function renderAgents(agents) {
    var list = $("agents");
    list.textContent = "";
    if (agents.length === 0) {
      var none = document.createElement("li");
      none.className = "none";
      none.textContent = "Looking for coding agents…";
      list.appendChild(none);
      return;
    }
    // Installed agents get a row each; the rest share one line.
    var missing = agents.filter(function (a) { return !a.available; });
    if (missing.length === agents.length) {
      var nothing = document.createElement("li");
      nothing.className = "none";
      nothing.textContent = "No coding agent is installed on this laptop yet.";
      list.appendChild(nothing);
    }
    agents.filter(function (a) { return a.available; }).forEach(function (agent) {
      var li = document.createElement("li");
      li.className = "ready";
      var dot = document.createElement("span");
      dot.className = "dot";
      dot.setAttribute("aria-hidden", "true");
      var name = document.createElement("span");
      name.className = "name";
      name.textContent = agent.label;
      var state = document.createElement("span");
      state.className = "state";
      state.textContent = "ready" + (agent.version ? ", " + agent.version : "") + (agent.note ? ", " + agent.note.replace(/\.$/, "").toLowerCase() : "");
      li.append(dot, name, state);
      list.appendChild(li);
    });
    if (missing.length > 0) {
      var rest = document.createElement("li");
      rest.className = "none";
      rest.textContent = "Not installed: " + missing.map(function (a) { return a.label; }).join(", ") + ".";
      list.appendChild(rest);
    }
  }

  // Every button goes through here: one action at a time, and whatever comes
  // back replaces what is on screen.
  function act(call) {
    if (busy) return;
    busy = true;
    actionProblem = null;
    render();
    Promise.resolve()
      .then(call)
      .then(function (result) {
        if (result && result.view) {
          view = result.view;
          actionProblem = result.problem || null;
          if (actionProblem) dismissed = null;
        }
      })
      .catch(function (error) {
        actionProblem = { code: "app", title: "That did not work.", detail: "Close RCAgentX and open it again. If it keeps happening, send us the file in the log folder. (" + error + ")" };
        dismissed = null;
      })
      .then(function () {
        busy = false;
        render();
      });
  }

  function on(id, call) { $(id).addEventListener("click", function () { act(call); }); }

  on("install-go", function () { return api.Install($("install-autostart").checked); });
  on("sign-in", function () { return api.SignIn(); });
  on("cancel-sign-in", function () { return api.CancelSignIn(); });
  on("sign-out", function () { return api.SignOut(); });
  on("power-switch", function () { return api.SetEnabled($("power-switch").getAttribute("aria-checked") !== "true"); });
  on("choose-folder", function () { return api.ChooseFolder(); });
  Object.keys(permissionNotes).forEach(function (mode) {
    on("permission-" + mode, function () { return api.SetPermission(mode); });
  });
  on("autostart-switch", function () { return api.SetAutostart(!view.autostart); });
  on("refresh-agents", function () { return api.RefreshAgents(); });

  $("open-page").addEventListener("click", function () { api.OpenSignInPage(); });
  $("open-logs").addEventListener("click", function () { api.OpenLogs(); });
  $("copy-code").addEventListener("click", function () {
    Promise.resolve(api.CopyCode()).then(function (ok) {
      var button = $("copy-code");
      button.textContent = ok ? "Copied" : "Could not copy";
      setTimeout(function () { button.textContent = "Copy code"; }, 1800);
    });
  });
  $("problem-close").addEventListener("click", function () {
    dismissed = $("problem").dataset.key;
    render();
  });

  // Shows how long the sign-in code still works.
  setInterval(function () {
    if (!view || view.phase !== "signing_in" || !view.code_expires_at) return;
    var left = Math.max(0, Math.round((new Date(view.code_expires_at) - Date.now()) / 60000));
    $("code-wait").textContent = "Waiting for you to confirm. The code works for " + (left <= 1 ? "about a minute" : left + " more minutes") + ".";
  }, 1000);

  api.onView(function (next) {
    view = next;
    render();
  });
  Promise.resolve(api.State()).then(function (first) {
    view = first;
    render();
  });

  // The real bridge is provided by the app. Opening this file in a browser
  // with ?preview=<screen> uses a stand-in instead, for working on the design.
  function bridge() {
    if (window.go && window.go.desktop && window.go.desktop.App) {
      var real = Object.create(window.go.desktop.App);
      real.onView = function (fn) { window.runtime.EventsOn("view", fn); };
      return real;
    }
    var name = new URLSearchParams(location.search).get("preview") || "on";
    var base = {
      phase: "on", device_name: "DESKTOP-K7QM2", folder: "C:\\Users\\naren\\projects\\storefront", permission: "read-only", working: 0,
      agents: [{ name: "claude", label: "Claude Code", version: "2.1.4", available: true }, { name: "codex", label: "Codex", available: false, note: "Not installed." }],
      needs_install: false, install_path: "C:\\Users\\naren\\AppData\\Local\\Programs\\RCAgentX\\RCAgentX.exe", autostart: true, version: "1.0.0", platform: "windows",
    };
    var screens = {
      on: {}, off: { phase: "off" }, connecting: { phase: "connecting", problem: { code: "offline", title: "Not connected.", detail: "The RCAgentX server did not answer. Check this laptop's internet connection. It keeps trying by itself." } },
      working: { working: 2, permission: "accept-edits" }, ask: { permission: "ask" }, "signed-out": { phase: "signed_out", device_name: "" },
      "signing-in": { phase: "signing_in", code: "K7QM2XPD", code_expires_at: new Date(Date.now() + 9 * 60000).toISOString() },
      install: { needs_install: true, phase: "signed_out" }, "no-folder": { phase: "off", folder: "", problem: { code: "folder", title: "Choose a project folder.", detail: "Agents work inside one folder on this laptop. Choose it to switch on." } },
      removed: { phase: "signed_out", problem: { code: "removed", title: "This laptop was removed from your account.", detail: "Someone removed it on the website. Sign in again to reconnect it." } },
    };
    var fake = Object.assign({}, base, screens[name] || {});
    var result = function (change) { Object.assign(fake, change); return { view: Object.assign({}, fake) }; };
    return {
      State: function () { return Object.assign({}, fake); }, onView: function () {},
      SignIn: function () { return result(screens["signing-in"]); }, CancelSignIn: function () { return result({ phase: "signed_out" }); },
      SignOut: function () { return result({ phase: "signed_out" }); }, SetEnabled: function (v) { return result({ phase: v ? "on" : "off" }); },
      ChooseFolder: function () { return result({}); }, SetPermission: function (v) { return result({ permission: v }); },
      SetAutostart: function (v) { return result({ autostart: v }); }, RefreshAgents: function () { return result({}); },
      Install: function () { return result({ needs_install: false }); }, OpenSignInPage: function () {}, OpenLogs: function () {}, CopyCode: function () { return true; },
    };
  }
})();
