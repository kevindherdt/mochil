export function createSearchController({
  masthead,
  panel,
  toggle,
  input,
  label,
  onSearch,
  requestFrame = requestAnimationFrame,
  delay = 250,
}) {
  let timer;
  function setOpen(open) {
    masthead.classList.toggle("searching", open);
    panel.inert = !open;
    panel.setAttribute("aria-hidden", String(!open));
    toggle.setAttribute("aria-expanded", String(open));
    toggle.setAttribute("aria-label", open ? "Close search" : label());
    if (open) requestFrame(() => input.focus());
  }
  toggle.onclick = () =>
    setOpen(toggle.getAttribute("aria-expanded") !== "true");
  input.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      setOpen(false);
      toggle.focus();
      return;
    }
    if (event.key !== "Enter" || event.isComposing) return;
    event.preventDefault();
    clearTimeout(timer);
    onSearch();
    setOpen(false);
  });
  input.oninput = () => {
    clearTimeout(timer);
    timer = setTimeout(onSearch, delay);
  };
  return { setOpen };
}
