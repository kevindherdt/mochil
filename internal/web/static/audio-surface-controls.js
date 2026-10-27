export function createAudioSurfaceControls({ $, musicDestinations, audiobookDestinations }) {
  const podcastOnly = [
    $('#podcast-subscriptions'),
    $('#podcast-manage-toggle'),
    $('#podcast-layout-field'),
    $('#podcast-state-field'),
  ]
  const audiobookOnly = [
    $('#audiobook-series-layout-field'),
    $('#audiobook-item-layout-field'),
  ]
  const musicLayout = $('#music-layout-field')
  const playlistCreate = $('#playlist-create')
  const seriesSort = $('#audio-sort option[value="series"]')
  $('#music-browse-field').hidden = true

  return {
    show(kind) {
      const podcasts = kind === 'podcasts'
      const audiobooks = kind === 'audiobooks'
      const music = kind === 'music'
      podcastOnly.forEach(element => { element.hidden = !podcasts })
      audiobookOnly.forEach(element => { element.hidden = !audiobooks })
      seriesSort.hidden = !audiobooks
      musicLayout.hidden = !music
      musicDestinations.setVisible(music)
      audiobookDestinations.setVisible(audiobooks)
      playlistCreate.hidden = true
    },
  }
}
