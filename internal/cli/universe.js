if (window === parent) return;
let leading = false;
const height = () => Math.max(0, document.documentElement.scrollHeight - innerHeight);
const controls = "button, a[href]";
const searches = 'input[type="search"][data-hyla-sync][id]';
const label = el => (el.getAttribute("aria-label") || el.textContent).trim();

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
  if (leading && event.isTrusted && el.id && el.matches(searches)) {
    parent.postMessage({type:"hyla-search", id:el.id, value:el.value}, controller);
  }
}, true);

addEventListener("message", event => {
  if (event.source !== parent || event.origin !== controller || !event.data) return;
  const msg = event.data;
  if (msg.type === "hyla-lead") {
    leading = msg.enabled;
  } else if (msg.type === "hyla-scroll") {
    scrollTo(0, height()*msg.ratio);
  } else if (msg.type === "hyla-click") {
    const matches = [...document.querySelectorAll(controls)].filter(el =>
      el.tagName === msg.tag && (msg.id ? el.id === msg.id : msg.label && label(el) === msg.label));
    if (matches.length === 1) matches[0].click();
  } else if (msg.type === "hyla-search") {
    const el = document.getElementById(msg.id);
    if (el && el.matches(searches)) {
      el.value = msg.value;
      el.dispatchEvent(new Event("input", {bubbles:true}));
    }
  }
});
parent.postMessage({type:"hyla-ready"}, controller);
