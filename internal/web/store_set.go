package web

import (
	"sync"

	"mochil/internal/accounts"
	"mochil/internal/jellyfinsource"
)

// StoreSet is the mutable process state shared by handler generations: who
// exists, which devices may talk to the server, which KOReader devices are
// registered, and the Hardcover stores and worker.
//
// A live settings reload builds a whole new handler, and it used to open these
// stores again from disk. Two generations then held independent snapshots: an
// account disabled or a password reset through a request still being served by
// the old handler landed in the discarded snapshot, so the published server kept
// accepting the old credentials and the device tokens it had already loaded. One
// set per process, handed to each replacement, removes the second copy entirely.
type StoreSet struct {
	accounts            *accounts.Store
	androidDevices      *androidDeviceStore
	jellyfinDevices     *androidDeviceStore
	jellyfinConnections *jellyfinsource.Store
	devices             *koReaderDeviceStore

	hardcoverMu     sync.Mutex
	hardcoverStores *hardcoverStores
	hardcoverWorker *hardcoverWorkerRef
}

// hardcoverWorkerRef identifies the worker a handler generation started, so a
// replacement can retire it before starting its own.
type hardcoverWorkerRef struct {
	stop func()
}

// hardcoverState returns the process's Hardcover state, opening it on the first
// generation that needs it. A live reload reuses the same maps and file handles
// instead of opening a second snapshot whose writes would erase changes made
// after the reload.
func (s *StoreSet) hardcoverState(open func() (*hardcoverStores, error)) (*hardcoverStores, error) {
	if s == nil {
		return open()
	}
	s.hardcoverMu.Lock()
	defer s.hardcoverMu.Unlock()
	if s.hardcoverStores != nil {
		return s.hardcoverStores, nil
	}
	store, err := open()
	if err == nil {
		s.hardcoverStores = store
	}
	return store, err
}

func (s *StoreSet) existingHardcoverStores() *hardcoverStores {
	if s == nil {
		return nil
	}
	s.hardcoverMu.Lock()
	defer s.hardcoverMu.Unlock()
	return s.hardcoverStores
}

// swapHardcoverWorker records the new generation's worker and returns the one
// it replaced, if any.
func (s *StoreSet) swapHardcoverWorker(next *hardcoverWorkerRef) *hardcoverWorkerRef {
	if s == nil {
		return nil
	}
	s.hardcoverMu.Lock()
	defer s.hardcoverMu.Unlock()
	previous := s.hardcoverWorker
	s.hardcoverWorker = next
	return previous
}

func (s *StoreSet) clearHardcoverWorker(ref *hardcoverWorkerRef) {
	if s == nil || ref == nil {
		return
	}
	s.hardcoverMu.Lock()
	defer s.hardcoverMu.Unlock()
	if s.hardcoverWorker == ref {
		s.hardcoverWorker = nil
	}
}

// NewStoreSet is where a process records the stores it opens, so a later
// generation can continue them instead of re-reading their files.
func NewStoreSet() *StoreSet { return &StoreSet{} }

// deviceStore returns the Android device registry to use: the live one when this
// process already has it, otherwise the one just opened, remembered for the next
// generation.
func (s *StoreSet) deviceStore(open func() (*androidDeviceStore, error), jellyfin bool) (*androidDeviceStore, error) {
	if s == nil {
		return open()
	}
	if jellyfin {
		if s.jellyfinDevices != nil {
			return s.jellyfinDevices, nil
		}
		store, err := open()
		if err == nil {
			s.jellyfinDevices = store
		}
		return store, err
	}
	if s.androidDevices != nil {
		return s.androidDevices, nil
	}
	store, err := open()
	if err == nil {
		s.androidDevices = store
	}
	return store, err
}

func (s *StoreSet) koReaderDevices(open func() (*koReaderDeviceStore, error)) (*koReaderDeviceStore, error) {
	if s == nil {
		return open()
	}
	if s.devices != nil {
		return s.devices, nil
	}
	store, err := open()
	if err == nil {
		s.devices = store
	}
	return store, err
}

// jellyfinConnectionStore returns the single Jellyfin connection store the
// process has open. A live reload builds a new service around this store
// instead of opening a second snapshot of jellyfin-connections.json whose
// writes would erase connections saved through the old generation.
func (s *StoreSet) jellyfinConnectionStore(open func() (*jellyfinsource.Store, error)) (*jellyfinsource.Store, error) {
	if s == nil {
		return open()
	}
	if s.jellyfinConnections != nil {
		return s.jellyfinConnections, nil
	}
	store, err := open()
	if err == nil {
		s.jellyfinConnections = store
	}
	return store, err
}

func (s *StoreSet) accountStore(open func() (*accounts.Store, error)) (*accounts.Store, error) {
	if s == nil {
		return open()
	}
	if s.accounts != nil {
		return s.accounts, nil
	}
	store, err := open()
	if err == nil {
		s.accounts = store
	}
	return store, err
}

// adopt records a store this generation opened through a path the helpers above
// do not cover, such as the first-run page creating the administrator.
func (s *StoreSet) adoptAccounts(store *accounts.Store) {
	if s != nil {
		s.accounts = store
	}
}
