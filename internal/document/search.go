package document

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"opdshelf/internal/statefile"
)

const (
	textIndexVersion   = 1
	maximumIndexedText = int64(64 << 20)
	textIndexWorkers   = 4
)

type TextCoverage struct {
	Indexed  int  `json:"indexed"`
	Eligible int  `json:"eligible"`
	Complete bool `json:"complete"`
}

type textEntry struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Content  string `json:"content"`
}

type textIndexFile struct {
	Version int         `json:"version"`
	Entries []textEntry `json:"entries"`
	Built   time.Time   `json:"built"`
}

type TextIndex struct {
	store           *Store
	cache           string
	buildMu         sync.Mutex
	backlinkMu      sync.Mutex
	tagMu           sync.Mutex
	tags            []TagGroup
	tagCache        map[string]cachedTags
	tagVersion      uint64
	mu              sync.RWMutex
	version         uint64
	entries         map[string]textEntry
	cover           TextCoverage
	backlinks       map[string][]string
	linkCache       map[string]cachedLinks
	backlinkVersion uint64
}

func NewTextIndex(store *Store, cache string) *TextIndex {
	index := &TextIndex{store: store, cache: cache, entries: make(map[string]textEntry)}
	for _, entry := range index.load() {
		index.entries[entry.ID] = entry
	}
	return index
}

// cachedLinks is the distinct wiki-link targets of one page at one revision.
type cachedLinks struct {
	revision string
	targets  []string
}

// backlinkBuildHook runs between the snapshot and the publish. It is nil in
// production; a test sets it to publish a new index mid-build and prove the retry.
var backlinkBuildHook func()

// Backlinks returns indexed Markdown documents linking to any normalized
// Obsidian target. The reverse index is built once per published store version
// and remains bounded by the existing 64 MiB text-index budget.
func (i *TextIndex) Backlinks(targets ...string) ([]string, error) {
	if err := i.ensure(); err != nil {
		return nil, err
	}
	i.backlinkMu.Lock()
	defer i.backlinkMu.Unlock()
	// A build that finishes after the index moved on describes a version nobody
	// reads any more: publishing it is refused, and answering from the old map
	// would return a backlink list that is missing whatever was just added. So
	// rebuild against the newer snapshot instead of serving the stale one.
	for attempt := 0; attempt < 4; attempt++ {
		if reverse, ok := i.publishedBacklinks(); ok {
			return collectBacklinks(reverse, targets), nil
		}
		reverse, links, version := i.buildBacklinks()
		i.mu.Lock()
		if i.version == version {
			i.linkCache, i.backlinks, i.backlinkVersion = links, reverse, version
			i.mu.Unlock()
			return collectBacklinks(reverse, targets), nil
		}
		i.mu.Unlock()
	}
	// The index kept moving under us; answer from whatever is published rather
	// than failing the request.
	i.mu.Lock()
	defer i.mu.Unlock()
	return collectBacklinks(i.backlinks, targets), nil
}

// publishedBacklinks returns the reverse index when it matches the current
// version, which is the common case once one build has happened.
func (i *TextIndex) publishedBacklinks() (map[string][]string, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.backlinks == nil || i.backlinkVersion != i.version {
		return nil, false
	}
	return i.backlinks, true
}

// buildBacklinks snapshots the entries and builds the reverse index without
// holding the index lock, so a slow build never blocks a reader or a writer.
func (i *TextIndex) buildBacklinks() (map[string][]string, map[string]cachedLinks, uint64) {
	i.mu.RLock()
	entries := make(map[string]textEntry, len(i.entries))
	for id, entry := range i.entries {
		entries[id] = entry
	}
	cached := i.linkCache
	version := i.version
	i.mu.RUnlock()
	if backlinkBuildHook != nil {
		backlinkBuildHook()
	}
	reverse := make(map[string][]string)
	links := make(map[string]cachedLinks, len(entries))
	for id, entry := range entries {
		known, ok := cached[id]
		if !ok || known.revision != entry.Revision {
			known = cachedLinks{revision: entry.Revision}
			seen := make(map[string]struct{})
			for _, target := range wikiLinkTargets(entry.Content) {
				if _, exists := seen[target]; !exists {
					seen[target] = struct{}{}
					known.targets = append(known.targets, target)
				}
			}
		}
		links[id] = known
		for _, target := range known.targets {
			reverse[target] = append(reverse[target], id)
		}
	}
	return reverse, links, version
}

// collectBacklinks resolves the requested targets against a reverse index.
func collectBacklinks(reverse map[string][]string, targets []string) []string {
	ids := make(map[string]struct{})
	for _, target := range targets {
		for _, id := range reverse[normalizeWikiLinkTarget(target)] {
			ids[id] = struct{}{}
		}
	}
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	return out
}

func wikiLinkTargets(content string) []string {
	result := make([]string, 0)
	text := markdownProse(content)
	for offset := 0; offset < len(text); {
		start := strings.Index(text[offset:], "[[")
		if start < 0 {
			break
		}
		start += offset + 2
		end := strings.Index(text[start:], "]]")
		if end < 0 {
			break
		}
		// An opener inside the candidate means this one never closed: `oops [[broken then [[Good]]`
		// links to Good, so resume the scan at the inner opener instead of swallowing it.
		if inner := strings.Index(text[start:], "[["); inner >= 0 && inner < end {
			offset = start + inner
			continue
		}
		end += start
		offset = end + 2
		target := text[start:end]
		// A bracket inside the target is not a link Obsidian would make, so it is not a mention.
		if strings.ContainsAny(target, "[]") {
			continue
		}
		if separator := strings.IndexAny(target, "|#"); separator >= 0 {
			target = target[:separator]
		}
		if normalized := normalizeWikiLinkTarget(target); normalized != "" {
			result = append(result, normalized)
		}
	}
	return result
}

// markdownProse returns the page's text with fenced blocks and inline code removed, so a [[link]]
// shown as an example is not read as a real mention. Tags are read the same way (pageTags).
func markdownProse(content string) string {
	var prose strings.Builder
	prose.Grow(len(content))
	fenceChar, fenceLen := byte(0), 0
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if fenceChar != 0 {
			if run, rest := fenceRun(trimmed, fenceChar); run >= fenceLen && strings.TrimSpace(rest) == "" {
				fenceChar, fenceLen = 0, 0
			}
			prose.WriteByte('\n')
			continue
		}
		if char, run := fenceStart(trimmed); run >= 3 {
			fenceChar, fenceLen = char, run
			prose.WriteByte('\n')
			continue
		}
		// Even pieces of a line split on backticks are outside inline code.
		parts := strings.Split(line, "`")
		for part := 0; part < len(parts); part += 2 {
			prose.WriteString(parts[part])
		}
		prose.WriteByte('\n')
	}
	return prose.String()
}

func normalizeWikiLinkTarget(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	value = strings.TrimSuffix(strings.ToLower(value), ".md")
	return strings.Trim(value, "/")
}

func (i *TextIndex) Search(query string) (map[string]string, TextCoverage, error) {
	if err := i.ensure(); err != nil {
		return nil, TextCoverage{}, err
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	i.mu.RLock()
	defer i.mu.RUnlock()
	matches := make(map[string]string)
	if needle != "" {
		for id, entry := range i.entries {
			folded := strings.ToLower(entry.Content)
			position := strings.Index(folded, needle)
			if position < 0 {
				continue
			}
			// Case folding can change the byte length ("\u1E9E" is three bytes,
			// its lower-case form two), so the folded offset is not an offset
			// into the original text.
			if len(folded) != len(entry.Content) {
				position = originalOffset(entry.Content, position)
			}
			matches[id] = textSnippet(entry.Content, position, len(needle))
		}
	}
	return matches, i.cover, nil
}

func (i *TextIndex) ensure() error {
	version := i.store.Version()
	i.mu.RLock()
	ready := i.version == version
	i.mu.RUnlock()
	if ready {
		return nil
	}
	i.buildMu.Lock()
	defer i.buildMu.Unlock()
	i.store.scanMu.Lock()
	defer i.store.scanMu.Unlock()
	version = i.store.Version()
	i.mu.RLock()
	ready = i.version == version
	i.mu.RUnlock()
	if ready {
		return nil
	}
	items := i.store.Items()
	i.mu.RLock()
	previous := make(map[string]textEntry, len(i.entries))
	for id, entry := range i.entries {
		previous[id] = entry
	}
	i.mu.RUnlock()
	entries := make(map[string]textEntry)
	jobs := make([]Item, 0)
	var reserved int64
	coverage := TextCoverage{}
	for _, item := range items {
		if !TextReadable(item.Format) {
			continue
		}
		coverage.Eligible++
		if old, ok := previous[item.ID]; ok && old.Revision == item.Revision && reserved+int64(len(old.Content)) <= maximumIndexedText {
			entries[item.ID] = old
			reserved += int64(len(old.Content))
			continue
		}
		reservation := min(item.Size, DefaultTextLimit)
		if officeTextReadable(item.Format) && item.Size > maximumOfficeContainer {
			continue
		}
		if officeTextReadable(item.Format) {
			reservation = DefaultTextLimit
		}
		// RTF carries uncompressed bytes, so its encoded size says nothing about its
		// text length; the decoder budget bounds what is indexed.
		if manageableTextSize(item) {
			if reserved+reservation > maximumIndexedText {
				continue
			}
			jobs = append(jobs, item)
			reserved += reservation
		}
	}
	type result struct {
		entry textEntry
		err   error
	}
	queue := make(chan Item)
	results := make(chan result)
	workers := min(textIndexWorkers, len(jobs))
	var wait sync.WaitGroup
	for range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for item := range queue {
				content, err := readTextContained(i.store, item.ID)
				results <- result{entry: textEntry{ID: item.ID, Revision: item.Revision, Content: string(content)}, err: err}
			}
		}()
	}
	go func() {
		for _, item := range jobs {
			queue <- item
		}
		close(queue)
		wait.Wait()
		close(results)
	}()
	for result := range results {
		if result.err == nil {
			entries[result.entry.ID] = result.entry
		}
	}
	coverage.Indexed = len(entries)
	coverage.Complete = coverage.Indexed == coverage.Eligible
	list := make([]textEntry, 0, len(entries))
	for _, item := range items {
		if entry, ok := entries[item.ID]; ok {
			list = append(list, entry)
		}
	}
	if err := i.save(list); err != nil {
		return err
	}
	i.mu.Lock()
	i.entries, i.cover, i.version = entries, coverage, version
	i.mu.Unlock()
	return nil
}

// originalOffset maps a byte offset in strings.ToLower(content) back to content.
func originalOffset(content string, foldedPosition int) int {
	folded := 0
	for index, value := range content {
		if folded >= foldedPosition {
			return index
		}
		folded += len(strings.ToLower(string(value)))
	}
	return len(content)
}

func textSnippet(content string, bytePosition, needleBytes int) string {
	if !utf8.ValidString(content) {
		return ""
	}
	before := content[:min(bytePosition, len(content))]
	startRune := len([]rune(before))
	needleRunes := len([]rune(content[bytePosition:min(bytePosition+needleBytes, len(content))]))
	runes := []rune(content)
	start := max(0, startRune-48)
	end := min(len(runes), startRune+needleRunes+72)
	snippet := strings.Join(strings.Fields(string(runes[start:end])), " ")
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(runes) {
		snippet += "…"
	}
	return snippet
}

func (i *TextIndex) load() []textEntry {
	var cached textIndexFile
	if statefile.DecodeJSON(i.cache, statefile.MaximumCatalogueBytes, &cached) != nil || cached.Version != textIndexVersion || len(cached.Entries) > 1_000_000 {
		return nil
	}
	return cached.Entries
}

func (i *TextIndex) save(entries []textEntry) error {
	if i.cache == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(i.cache), 0o750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(i.cache), ".document-text-index-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err = statefile.EncodeJSON(temporary, statefile.MaximumCatalogueBytes, textIndexFile{Version: textIndexVersion, Entries: entries, Built: time.Now().UTC()}, false); err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, i.cache)
}

// readTextContained keeps a parser panic on one malformed document from ending the index.
func readTextContained(store *Store, id string) (content []byte, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("reading %s panicked: %v", id, recovered)
		}
	}()
	content, _, err = store.ReadText(id, DefaultTextLimit)
	return content, err
}
