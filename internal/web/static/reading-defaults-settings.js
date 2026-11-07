import { loadReaderSettings, saveReaderSettings } from './reader-settings.js?v=2'

export function createReadingDefaults({ document, storage }) {
  const fields = {
    fontSize: document.querySelector('#reading-default-size'),
    fontFamily: document.querySelector('#reading-default-font'),
    lineHeight: document.querySelector('#reading-default-line-height'),
    flow: document.querySelector('#reading-default-flow'),
    columnCount: document.querySelector('#reading-default-columns'),
    pageGutter: document.querySelector('#reading-default-margin'),
    theme: document.querySelector('#reading-default-theme'),
  }
  function load() {
    const settings = loadReaderSettings(storage)
    for (const [name, element] of Object.entries(fields)) {
      element.value = name === 'fontSize' ? Math.round(settings[name] * 100) : String(settings[name])
    }
  }
  function bind() {
    for (const [name, element] of Object.entries(fields)) {
      element.addEventListener('change', () => {
        if (!element.checkValidity()) { load(); return }
        const settings = loadReaderSettings(storage)
        settings[name] = name === 'fontSize' ? Number(element.value) / 100 :
          ['lineHeight', 'columnCount', 'pageGutter'].includes(name) ? Number(element.value) : element.value
        saveReaderSettings(storage, settings)
        load()
      })
    }
    document.querySelector('[data-settings-tab="reading"]').addEventListener('click', load)
  }
  return { bind, load }
}
