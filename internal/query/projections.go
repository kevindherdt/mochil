package query

import (
	"sort"
	"strings"

	"mochil/internal/catalog"
)

type SeriesRequest struct {
	LibraryID      string
	Query          string
	Bucket         string
	Limit          int
	Offset         int
	AfterLibraryID string
	AfterID        string
	// Unpaged asks for every row, and is the only way to get them: a zero Limit means the default page. The
	// KOReader browse list is the caller that needs this, because the plugin draws the whole group list at once
	// and pages it itself.
	Unpaged bool
}

type SeriesResult struct {
	LibraryID      string
	LibraryName    string
	Name           string
	Bucket         string
	Count          int
	Unsorted       bool
	Representative catalog.Book
}

type SeriesPage struct {
	Items       []SeriesResult
	Total       int
	AnchorFound bool
	HasMore     bool
}

type AuthorResult struct {
	LibraryID      string
	LibraryName    string
	Name           string
	Bucket         string
	Count          int
	Unknown        bool
	Representative catalog.Book
}

type AuthorPage struct {
	Items       []AuthorResult
	Total       int
	AnchorFound bool
	HasMore     bool
}

func (s *Service) Series(request SeriesRequest) SeriesPage {
	query := strings.ToLower(strings.TrimSpace(request.Query))
	bucket := strings.ToUpper(strings.TrimSpace(request.Bucket))
	if query == "" && bucket == "" {
		if request.LibraryID != "" {
			for _, library := range s.libraries {
				if request.LibraryID == library.library.ID {
					return library.seriesPage(request)
				}
			}
			return SeriesPage{AnchorFound: request.AfterID == ""}
		}
		out := make([]SeriesResult, 0)
		for _, library := range s.libraries {
			if request.LibraryID == "" || request.LibraryID == library.library.ID {
				out = append(out, library.seriesSnapshot()...)
			}
		}
		sortSeriesResults(out)
		return paginateSeries(out, request)
	}
	selected := make([]*libraryIndex, 0, len(s.libraries))
	for _, library := range s.libraries {
		if request.LibraryID != "" && request.LibraryID != library.library.ID {
			continue
		}
		selected = append(selected, library)
	}
	if len(selected) == 1 {
		return selected[0].filteredSeriesPage(request, query, bucket)
	}
	out := make([]SeriesResult, 0)
	for _, library := range selected {
		out = append(out, library.filteredSeriesResults(query, bucket)...)
	}
	sortSeriesResults(out)
	return paginateSeries(out, request)
}

// filteredSeriesPage filters the cached series projection in place: each group already carries its sorted
// position and member list, so a query only visits members and pages, without rebuilding maps or sorting every
// series on the shelf.
func (i *libraryIndex) filteredSeriesPage(request SeriesRequest, query, bucket string) SeriesPage {
	_ = i.snapshot()
	i.mu.RLock()
	defer i.mu.RUnlock()
	counts := i.countSeries(query, bucket)
	total := 0
	for _, count := range counts {
		if count > 0 {
			total++
		}
	}
	limit := pageLimit(request.Limit, total, request.Unpaged)
	offset := request.Offset
	anchorFound := request.AfterID == ""
	if request.AfterID != "" {
		offset = 0
		matched := 0
		for groupIndex := range i.series {
			if counts[groupIndex] == 0 {
				continue
			}
			representative := i.seriesRepresentative(groupIndex, query, bucket)
			if i.series[groupIndex].LibraryID == request.AfterLibraryID && i.books[representative].book.ID == request.AfterID {
				offset, anchorFound = matched+1, true
				break
			}
			matched++
		}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	items := make([]SeriesResult, 0, max(0, end-offset))
	if end > offset {
		matched := 0
		for groupIndex := range i.series {
			count := counts[groupIndex]
			if count == 0 {
				continue
			}
			if matched >= offset && matched < end {
				item := i.series[groupIndex]
				item.Count = count
				item.Representative = i.books[i.seriesRepresentative(groupIndex, query, bucket)].book
				items = append(items, item)
			}
			matched++
			if matched >= end {
				break
			}
		}
	}
	return SeriesPage{Items: items, Total: total, AnchorFound: anchorFound, HasMore: end < total}
}

func (i *libraryIndex) filteredSeriesResults(query, bucket string) []SeriesResult {
	_ = i.snapshot()
	i.mu.RLock()
	defer i.mu.RUnlock()
	counts := i.countSeries(query, bucket)
	out := make([]SeriesResult, 0)
	for groupIndex, count := range counts {
		if count == 0 {
			continue
		}
		group := i.series[groupIndex]
		group.Count = count
		group.Representative = i.books[i.seriesRepresentative(groupIndex, query, bucket)].book
		out = append(out, group)
	}
	return out
}

// countSeries counts the matching books in each cached series group. query and bucket are already normalised.
func (i *libraryIndex) countSeries(query, bucket string) []int {
	counts := make([]int, len(i.series))
	for groupIndex := range i.series {
		group := &i.series[groupIndex]
		from, to := i.seriesMemberStarts[groupIndex], i.seriesMemberStarts[groupIndex+1]
		count := 0
		for _, bookIndex := range i.seriesMembers[from:to] {
			indexed := i.books[bookIndex]
			if query != "" && !strings.Contains(indexed.searchKey, query) {
				continue
			}
			if group.Unsorted && bucket != "" && indexed.bucket != bucket {
				continue
			}
			count++
		}
		if count == 0 {
			continue
		}
		if !group.Unsorted && bucket != "" && group.Bucket != bucket {
			continue
		}
		counts[groupIndex] = count
	}
	return counts
}

// seriesRepresentative picks the best matching book of one group, in the same order the full scan used.
func (i *libraryIndex) seriesRepresentative(groupIndex int, query, bucket string) int {
	group := &i.series[groupIndex]
	from, to := i.seriesMemberStarts[groupIndex], i.seriesMemberStarts[groupIndex+1]
	best := -1
	for _, bookIndex := range i.seriesMembers[from:to] {
		indexed := i.books[bookIndex]
		if query != "" && !strings.Contains(indexed.searchKey, query) {
			continue
		}
		if group.Unsorted {
			if bucket != "" && indexed.bucket != bucket {
				continue
			}
			if best < 0 {
				best = bookIndex
			} else {
				current := i.books[best]
				if catalog.NaturalKeyLess(indexed.titleKey, current.titleKey) || (indexed.titleKey == current.titleKey && indexed.book.ID < current.book.ID) {
					best = bookIndex
				}
			}
		} else if best < 0 {
			best = bookIndex
		} else {
			current := i.books[best]
			if indexedSeriesLess(indexed, current) || (!indexedSeriesLess(current, indexed) && indexed.book.ID < current.book.ID) {
				best = bookIndex
			}
		}
	}
	return best
}

func paginateSeries(out []SeriesResult, request SeriesRequest) SeriesPage {
	total := len(out)
	// A limit of zero is not "everything" and neither is a limit the handler could not parse: the handlers start
	// from 0 and keep it when the query is missing, unparsable, negative or too large, so `?limit=abc` used to
	// return the entire list (and /api/books, which clamps, returned 120 for the same request). Missing means the
	// default page; anything else is clamped; Unpaged is how a caller asks for every row.
	limit := pageLimit(request.Limit, total, request.Unpaged)
	offset := request.Offset
	anchorFound := request.AfterID == ""
	if request.AfterID != "" {
		offset = 0
		for index, item := range out {
			if item.LibraryID == request.AfterLibraryID && item.Representative.ID == request.AfterID {
				offset, anchorFound = index+1, true
				break
			}
		}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return SeriesPage{Items: out[offset:end], Total: total, AnchorFound: anchorFound, HasMore: end < total}
}

func sortSeriesResults(out []SeriesResult) {
	keys := make(map[string]string, len(out))
	for _, item := range out {
		if _, exists := keys[item.Name]; !exists {
			keys[item.Name] = catalog.SortKey(item.Name)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Unsorted != out[j].Unsorted {
			return !out[i].Unsorted
		}
		left, right := keys[out[i].Name], keys[out[j].Name]
		// SortKey strips a leading "the"/"a"/"an", so "The Wire" and "Wire" compare equal and used to keep
		// whatever order the map produced — the same request could return two different orders, and an
		// offset page could skip or repeat rows between fetches.
		if left != right {
			return catalog.NaturalKeyLess(left, right)
		}
		if out[i].LibraryID != out[j].LibraryID {
			return out[i].LibraryID < out[j].LibraryID
		}
		return out[i].Name < out[j].Name
	})
}

func (s *Service) Authors(request SeriesRequest) AuthorPage {
	query := strings.ToLower(strings.TrimSpace(request.Query))
	bucket := strings.ToUpper(strings.TrimSpace(request.Bucket))
	if query == "" && bucket == "" && request.LibraryID != "" {
		for _, library := range s.libraries {
			if request.LibraryID == library.library.ID {
				return library.authorPage(request)
			}
		}
		return AuthorPage{AnchorFound: request.AfterID == ""}
	}
	out := make([]AuthorResult, 0)
	for _, library := range s.libraries {
		if request.LibraryID != "" && request.LibraryID != library.library.ID {
			continue
		}
		for _, author := range library.authorSnapshot() {
			if query != "" && !strings.Contains(strings.ToLower(author.Name), query) {
				continue
			}
			if bucket != "" && author.Bucket != bucket {
				continue
			}
			out = append(out, author)
		}
	}
	sortAuthorResults(out)
	return paginateAuthors(out, request)
}

func paginateAuthors(out []AuthorResult, request SeriesRequest) AuthorPage {
	total := len(out)
	limit := pageLimit(request.Limit, total, request.Unpaged)
	start := max(request.Offset, 0)
	anchorFound := request.AfterID == ""
	if request.AfterID != "" {
		start = 0
		for index, item := range out {
			if item.LibraryID == request.AfterLibraryID && item.Name == request.AfterID {
				start, anchorFound = index+1, true
				break
			}
		}
	}
	start = min(start, total)
	end := min(start+limit, total)
	if !anchorFound {
		end = start
	}
	return AuthorPage{Items: out[start:end], Total: total, AnchorFound: anchorFound, HasMore: anchorFound && end < total}
}

func sortAuthorResults(out []AuthorResult) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].Unknown != out[j].Unknown {
			return !out[i].Unknown
		}
		left, right := catalog.SortKey(out[i].Name), catalog.SortKey(out[j].Name)
		if left != right {
			return catalog.NaturalKeyLess(left, right)
		}
		if out[i].LibraryID != out[j].LibraryID {
			return out[i].LibraryID < out[j].LibraryID
		}
		return out[i].Name < out[j].Name
	})
}

func (i *libraryIndex) seriesSnapshot() []SeriesResult {
	_ = i.snapshot()
	i.mu.RLock()
	defer i.mu.RUnlock()
	return append([]SeriesResult(nil), i.series...)
}

func (i *libraryIndex) seriesPage(request SeriesRequest) SeriesPage {
	_ = i.snapshot()
	i.mu.RLock()
	defer i.mu.RUnlock()
	start := max(request.Offset, 0)
	anchorFound := request.AfterID == ""
	if request.AfterID != "" && request.AfterLibraryID == i.library.ID {
		if position, ok := i.seriesPositions[request.AfterID]; ok {
			start, anchorFound = position+1, true
		}
	}
	start = min(start, len(i.series))
	limit := pageLimit(request.Limit, len(i.series), request.Unpaged)
	end := min(start+limit, len(i.series))
	if !anchorFound {
		end = start
	}
	items := append([]SeriesResult(nil), i.series[start:end]...)
	return SeriesPage{Items: items, Total: len(i.series), AnchorFound: anchorFound, HasMore: anchorFound && end < len(i.series)}
}

func (i *libraryIndex) authorSnapshot() []AuthorResult {
	_ = i.snapshot()
	i.mu.RLock()
	defer i.mu.RUnlock()
	return append([]AuthorResult(nil), i.authors...)
}

func (i *libraryIndex) authorPage(request SeriesRequest) AuthorPage {
	_ = i.snapshot()
	i.mu.RLock()
	defer i.mu.RUnlock()
	start := max(request.Offset, 0)
	anchorFound := request.AfterID == ""
	if request.AfterID != "" && request.AfterLibraryID == i.library.ID {
		if position, ok := i.authorPositions[request.AfterID]; ok {
			start, anchorFound = position+1, true
		}
	}
	start = min(start, len(i.authors))
	limit := pageLimit(request.Limit, len(i.authors), request.Unpaged)
	end := min(start+limit, len(i.authors))
	if !anchorFound {
		end = start
	}
	items := append([]AuthorResult(nil), i.authors[start:end]...)
	return AuthorPage{Items: items, Total: len(i.authors), AnchorFound: anchorFound, HasMore: anchorFound && end < len(i.authors)}
}

func buildSeriesIndex(library Library, books []indexedBook) []SeriesResult {
	counts := make(map[string]int)
	representatives := make(map[string]indexedBook)
	standaloneCount := 0
	var standalone indexedBook
	for _, indexed := range books {
		book := indexed.book
		if book.Series == "" {
			standaloneCount++
			if standalone.book.ID == "" || catalog.NaturalKeyLess(indexed.titleKey, standalone.titleKey) || indexed.titleKey == standalone.titleKey && book.ID < standalone.book.ID {
				standalone = indexed
			}
			continue
		}
		counts[book.Series]++
		current, exists := representatives[book.Series]
		if !exists || indexedSeriesLess(indexed, current) || !indexedSeriesLess(current, indexed) && book.ID < current.book.ID {
			representatives[book.Series] = indexed
		}
	}
	groups := make([]SeriesResult, 0, len(counts)+1)
	for name, count := range counts {
		groups = append(groups, SeriesResult{LibraryID: library.ID, LibraryName: library.Name, Name: name, Bucket: catalog.Bucket(name), Count: count, Representative: representatives[name].book})
	}
	if standaloneCount > 0 {
		groups = append(groups, SeriesResult{LibraryID: library.ID, LibraryName: library.Name, Name: StandaloneSeriesName, Count: standaloneCount, Unsorted: true, Representative: standalone.book})
	}
	sortSeriesResults(groups)
	return groups
}

// buildSeriesMembers stores every book's position in the sorted series projection, one contiguous run per
// group, so a filtered request can recount a group without rescans or maps.
func buildSeriesMembers(series []SeriesResult, books []indexedBook) ([]int, []int) {
	starts := make([]int, len(series)+1)
	groupForName := make(map[string]int, len(series))
	standaloneGroup := -1
	for groupIndex := range series {
		if series[groupIndex].Unsorted {
			standaloneGroup = groupIndex
		} else {
			groupForName[series[groupIndex].Name] = groupIndex
		}
		starts[groupIndex+1] = starts[groupIndex] + series[groupIndex].Count
	}
	members := make([]int, len(books))
	cursor := append([]int(nil), starts[:len(series)]...)
	for bookIndex := range books {
		var groupIndex int
		if books[bookIndex].book.Series == "" {
			groupIndex = standaloneGroup
		} else {
			groupIndex = groupForName[books[bookIndex].book.Series]
		}
		members[cursor[groupIndex]] = bookIndex
		cursor[groupIndex]++
	}
	return members, starts
}

func buildAuthorIndex(library Library, books []indexedBook) []AuthorResult {
	counts := make(map[string]int)
	representatives := make(map[string]indexedBook)
	displayNames := make(map[string]string)
	for _, indexed := range books {
		authors := indexed.book.Authors
		if len(authors) == 0 {
			authors = []string{"Unknown author"}
		}
		seen := make(map[string]bool, len(authors))
		for _, raw := range authors {
			name := strings.TrimSpace(raw)
			if name == "" {
				name = "Unknown author"
			}
			key := strings.ToLower(name)
			if seen[key] {
				continue
			}
			seen[key] = true
			counts[key]++
			if _, exists := displayNames[key]; !exists {
				displayNames[key] = name
			}
			if current, ok := representatives[key]; !ok || catalog.NaturalKeyLess(indexed.titleKey, current.titleKey) || indexed.titleKey == current.titleKey && indexed.book.ID < current.book.ID {
				representatives[key] = indexed
			}
		}
	}
	out := make([]AuthorResult, 0, len(counts))
	for key, count := range counts {
		name := displayNames[key]
		out = append(out, AuthorResult{LibraryID: library.ID, LibraryName: library.Name, Name: name, Bucket: catalog.Bucket(name), Count: count, Unknown: key == "unknown author", Representative: representatives[key].book})
	}
	sortAuthorResults(out)
	return out
}

func indexedSeriesLess(a, b indexedBook) bool {
	if a.book.Series == b.book.Series && a.pathDepth != b.pathDepth {
		return a.pathDepth < b.pathDepth
	}
	if a.book.SeriesIndex == nil && b.book.SeriesIndex != nil {
		return false
	}
	if a.book.SeriesIndex != nil && b.book.SeriesIndex == nil {
		return true
	}
	if a.book.SeriesIndex != nil && b.book.SeriesIndex != nil && *a.book.SeriesIndex != *b.book.SeriesIndex {
		return *a.book.SeriesIndex < *b.book.SeriesIndex
	}
	return catalog.NaturalKeyLess(a.titleKey, b.titleKey)
}
