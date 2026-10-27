export function wikiFailureMessage(error, fallback = 'The request failed. Check the connection and try again.') {
  return typeof error?.message === 'string' && error.message.trim()
    ? error.message.trim()
    : fallback
}

export function wikiSaveFailureMessage(error) {
  const message = wikiFailureMessage(error, 'The page could not be saved. Check the connection and try again.')
  return message.toLowerCase().includes('conflict')
    ? 'This page changed elsewhere. Copy your edits, reload it, and merge the changes.'
    : message
}
