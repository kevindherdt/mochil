package web

import (
	"mochil/internal/added"
	"mochil/internal/catalog"
)

type addedRecorderSetter interface {
	SetAddedRecorder(libraryID string, recorder *added.Store)
}

func attachAddedToBackend(backend catalog.Backend, libraryID string, recorder *added.Store) {
	for backend != nil {
		if setter, ok := backend.(addedRecorderSetter); ok {
			setter.SetAddedRecorder(libraryID, recorder)
			return
		}
		unwrapper, ok := backend.(interface{ Underlying() catalog.Backend })
		if !ok {
			return
		}
		backend = unwrapper.Underlying()
	}
}

func (m *multiServer) attachAddedRecorders() {
	if m.added == nil {
		return
	}
	for index := range m.libraries {
		library := &m.libraries[index]
		if library.Store != nil {
			attachAddedToBackend(library.Store, library.ID, m.added)
		}
		if library.Audio != nil {
			library.Audio.SetAddedRecorder(library.ID, m.added)
		}
		if library.Video != nil {
			library.Video.SetAddedRecorder(library.ID, m.added)
		}
	}
}
