// Leave Halyard in charge of the actual controls, confirmation and ordering.
// Disclose secondary actions in place so they remain usable in narrow panels.
export function linkedActions(root: HTMLElement) {
  function enhance(row: Element) {
    const group = row.querySelector(":scope > .hy-actions");
    if (!group || !row.querySelector('[data-field="_status"]')) return;
    const toggle = group.querySelector<HTMLButtonElement>(".sail-more");
    if (!group.querySelector('[data-action]:not([data-action^="linked:"])')) {
      toggle?.remove();
      return;
    }
    if (toggle) return;
    const button = document.createElement("button");
    button.type = "button";
    button.className = "sail-more";
    button.textContent = "•••";
    button.setAttribute("aria-label", [group.getAttribute("aria-label"), row.getAttribute("aria-label")].filter(Boolean).join(" · "));
    button.setAttribute("aria-expanded", "false");
    button.onclick = event => {
      event.stopPropagation();
      button.setAttribute("aria-expanded", String(button.getAttribute("aria-expanded") !== "true"));
    };
    group.prepend(button);
  }

  const selector = ".hy-relations--list .hy-relation-items > .hy-block";
  const observer = new MutationObserver(changes => {
    const rows = new Set<Element>();
    for (const change of changes) {
      const row = change.target instanceof Element && change.target.closest(selector);
      if (row) rows.add(row);
      for (const node of change.addedNodes) {
        if (!(node instanceof Element)) continue;
        if (node.matches(selector)) rows.add(node);
        node.querySelectorAll(selector).forEach(item => rows.add(item));
      }
    }
    rows.forEach(enhance);
  });
  observer.observe(root, { subtree: true, childList: true });
  root.querySelectorAll(selector).forEach(enhance);
  return () => observer.disconnect();
}
