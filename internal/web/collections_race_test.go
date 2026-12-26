package web

import (
	"fmt"
	"sync"
	"testing"
)

// list() used to copy only the savedCollection structs, sharing each Members
// backing array with the store. A reader walking a listed collection while a
// member write shifted that array was a data race on the slice elements.
func TestCollectionListDoesNotShareMembersWithMemberWrites(t *testing.T) {
	t.Parallel()
	store, err := newCollectionStore("")
	if err != nil {
		t.Fatal(err)
	}
	collection, err := store.create("alice", "Favorites", "books", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 64; i++ {
		member := collectionMember{Type: "book", LibraryID: "books", BookID: fmt.Sprintf("book-%02d", i)}
		if err := store.member("alice", collection.ID, member, true); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var readEmpty, writeErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 4000; i++ {
			for _, item := range store.list("alice") {
				for _, member := range item.Members {
					if member.BookID == "" && readEmpty == nil {
						readEmpty = fmt.Errorf("empty member")
					}
				}
			}
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 4000; i++ {
			member := collectionMember{Type: "book", LibraryID: "books", BookID: fmt.Sprintf("temp-%d", i%8)}
			if err := store.member("alice", collection.ID, member, true); err != nil {
				writeErr = err
				return
			}
			if err := store.member("alice", collection.ID, member, false); err != nil {
				writeErr = err
				return
			}
		}
	}()
	close(start)
	wg.Wait()
	if readEmpty != nil || writeErr != nil {
		t.Fatalf("concurrent collection access: read=%v write=%v", readEmpty, writeErr)
	}
}
