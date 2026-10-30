const KEY = "bobobooks-editor-look"

/** Classic or Modern styling for the editor: the same grid with a different skin, switched by an attribute on the body. */
export function mountLook(button, body = document.body, storage = globalThis.localStorage) {
  let look = "classic"
  try { if (storage?.getItem(KEY) === "modern") look = "modern" } catch { /* private window */ }
  function apply() {
    body.dataset.look = look
    if (button) { button.textContent = look === "modern" ? "Look: Modern" : "Look: Classic"; button.setAttribute("aria-pressed", String(look === "modern")) }
  }
  button?.addEventListener("click", () => {
    look = look === "modern" ? "classic" : "modern"
    try { storage?.setItem(KEY, look) } catch { /* keep going without saving */ }
    apply()
  })
  apply()
  return () => look
}
