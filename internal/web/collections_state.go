package web

func cloneCollection(collection savedCollection) savedCollection {
	clone := collection
	if collection.Members != nil {
		clone.Members = make([]collectionMember, len(collection.Members))
		copy(clone.Members, collection.Members)
	}
	if collection.Rule != nil {
		rule := *collection.Rule
		clone.Rule = &rule
	}
	return clone
}

func cloneCollectionData(data collectionData) collectionData {
	clone := collectionData{Version: data.Version, Accounts: make(map[string][]savedCollection, len(data.Accounts))}
	for account, collections := range data.Accounts {
		copyCollections := make([]savedCollection, len(collections))
		for index, collection := range collections {
			copyCollections[index] = cloneCollection(collection)
		}
		clone.Accounts[account] = copyCollections
	}
	return clone
}
