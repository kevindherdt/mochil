package main

import (
	"mochil/internal/added"
	"mochil/internal/catalog"
	"mochil/internal/web"
)

func openAddedStore(path string, shared *added.Store) (*added.Store, error) {
	if shared != nil {
		return shared, nil
	}
	return added.Open(path)
}

func attachAddedToLibrary(library *web.Library, recorder *added.Store) {
	if recorder == nil {
		return
	}
	if library.Store != nil {
		backend := library.Store
		for backend != nil {
			if setter, ok := backend.(interface {
				SetAddedRecorder(string, *added.Store)
			}); ok {
				setter.SetAddedRecorder(library.ID, recorder)
				break
			}
			unwrapper, ok := backend.(interface{ Underlying() catalog.Backend })
			if !ok {
				break
			}
			backend = unwrapper.Underlying()
		}
	}
	if library.Audio != nil {
		library.Audio.SetAddedRecorder(library.ID, recorder)
	}
	if library.Video != nil {
		library.Video.SetAddedRecorder(library.ID, recorder)
	}
}
