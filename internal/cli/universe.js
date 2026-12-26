if (window === parent) return;
let leading = false;
const height = () => Math.max(0, document.documentElement.scrollHeight - innerHeight);
const controls = "button, a[href]";
const shareable = el => el?.matches?.("input, textarea, select") &&
  !["hidden", "file", "password"].includes(el.type) &&
  !/(?:^|\s)(?:current-password|new-password|one-time-code|cc-\S+|webauthn|off)(?:\s|$)/i.test(el.autocomplete) &&
  !el.closest('[data-hyla-sync="off"]');
const label = el => (el.getAttribute("aria-label") || el.textContent).trim();

// fieldKey names a control the same way in every lane's copy of the page:
// by id, else by name, else by its place in the DOM.
const fieldKey = el => {
  if (el.id) return "id:" + el.id;
  if (el.name && document.getElementsByName(el.name).length === 1) return "name:" + el.name;
  const parts = [];
  for (let node = el; node && node !== document.body; node = node.parentElement) {
    const tag = node.tagName.toLowerCase();
    const sibs = [...(node.parentElement?.children || [])].filter(s => s.tagName === node.tagName);
    parts.unshift(tag + ":" + (sibs.indexOf(node) + 1));
  }
  return "path:" + parts.join("/");
};
const fieldByKey = key => {
  if (typeof key !== "string") return null;
  if (key.startsWith("id:")) return document.getElementById(key.slice(3));
  if (key.startsWith("name:")) {
    const list = document.getElementsByName(key.slice(5));
    return list.length === 1 ? list[0] : null;
  }
  if (!key.startsWith("path:")) return null;
  let node = document.body;
  for (const part of key.slice(5).split("/")) {
    const at = part.lastIndexOf(":");
    const tag = part.slice(0, at);
    const n = Number(part.slice(at + 1));
    if (!node) return null;
    node = [...node.children].filter(s => s.tagName.toLowerCase() === tag)[n - 1] || null;
  }
  return node === document.body ? null : node;
};
const fieldState = el => el.type === "checkbox" || el.type === "radio"
  ? {checked: el.checked}
  : {value: el.value};

addEventListener("scroll", () => {
  if (leading && height()) parent.postMessage({type:"hyla-scroll", ratio:scrollY/height()}, controller);
}, {passive:true});

addEventListener("click", event => {
  if (!leading || !event.isTrusted) return;
  const el = event.target.closest(controls);
  if (el && (el.id || label(el))) {
    parent.postMessage({type:"hyla-click", tag:el.tagName, id:el.id, label:label(el)}, controller);
  }
}, true);

addEventListener("input", event => {
  const el = event.target;
  if (leading && event.isTrusted && shareable(el)) {
    parent.postMessage({type:"hyla-field", key:fieldKey(el), state:fieldState(el)}, controller);
  }
}, true);

addEventListener("change", event => {
  const el = event.target;
  if (leading && event.isTrusted && shareable(el)) {
    parent.postMessage({type:"hyla-field", key:fieldKey(el), state:fieldState(el)}, controller);
  }
}, true);

addEventListener("focusin", event => {
  const el = event.target;
  if (leading && shareable(el)) {
    parent.postMessage({type:"hyla-focus", key:fieldKey(el)}, controller);
  }
}, true);

// Navigation moves every pane to the same route, sent as an origin-relative
// path so each follower repeats it on its own host.
const navPath = () => location.pathname + location.search + location.hash;
const reportNav = () => { if (leading) parent.postMessage({type:"hyla-nav", path:navPath()}, controller); };
for (const method of ["pushState", "replaceState"]) {
  const original = history[method];
  history[method] = function(...args) {
    const result = original.apply(this, args);
    reportNav();
    return result;
  };
}
addEventListener("popstate", reportNav);
addEventListener("hashchange", reportNav);

addEventListener("message", event => {
  if (event.source !== parent || event.origin !== controller || !event.data) return;
  const msg = event.data;
  if (msg.type === "hyla-lead") {
    leading = msg.enabled === true;
    reportNav();
  } else if (msg.type === "hyla-scroll") {
    scrollTo(0, height()*msg.ratio);
  } else if (msg.type === "hyla-click") {
    const matches = [...document.querySelectorAll(controls)].filter(el =>
      el.tagName === msg.tag && (msg.id ? el.id === msg.id : msg.label && label(el) === msg.label));
    if (matches.length === 1) matches[0].click();
  } else if (msg.type === "hyla-field") {
    const el = fieldByKey(msg.key);
    if (!shareable(el) || !msg.state || typeof msg.state !== "object") return;
    if (msg.state && "checked" in msg.state && "checked" in el) el.checked = msg.state.checked;
    else if (msg.state && "value" in msg.state) el.value = msg.state.value;
    el.dispatchEvent(new Event("input", {bubbles:true}));
    el.dispatchEvent(new Event("change", {bubbles:true}));
  } else if (msg.type === "hyla-focus") {
    const el = fieldByKey(msg.key);
    if (shareable(el)) el.focus({preventScroll:true});
  } else if (msg.type === "hyla-nav") {
    if (typeof msg.path !== "string" || !msg.path.startsWith("/") || msg.path === navPath()) return;
    try {
      const target = new URL(msg.path, location.origin);
      if (target.origin === location.origin) location.assign(target.href);
    } catch { /* Ignore malformed routes from a lane. */ }
  }
});
parent.postMessage({type:"hyla-ready"}, controller);
