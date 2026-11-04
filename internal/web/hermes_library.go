package web

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"opdshelf/internal/audio"
)

// When you ask the assistant to play something ("play Lilac by IU"), the server looks in your own audio libraries,
// puts a Play card under her answer for what it finds, and tells her what it found so her answer matches. A small
// chat model cannot be trusted to call a search tool and format a card, so this does not depend on the model.

// hermesCard is one thing from the library that the chat offers to play.
type hermesCard struct {
	Kind       string `json:"kind"`
	Library    string `json:"library"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle,omitempty"`
	StreamURL  string `json:"stream_url"`
	ArtworkURL string `json:"artwork_url,omitempty"`
}

const maximumHermesCards = 4

var (
	hermesPlayIntent = regexp.MustCompile(`\b(play|put on|listen to|start playing|speel|luister)\b`)
	// Asking for a speaker, a TV or a radio station is a Home Assistant request, not a library search.
	hermesDeviceWords = regexp.MustCompile(`\b(radio|speakers?|jbl|tv|television|living room|bedroom|kitchen|home group|everywhere|station|stream)\b`)
	hermesWordPattern = regexp.MustCompile(`[\p{L}\p{N}']+`)
	hermesStopWords   = map[string]bool{}
)

func init() {
	for _, word := range strings.Fields(`the a an some any my me i we you u your please can could would will hey hi hello ok okay
		song songs track tracks music audiobook audiobooks book podcast podcasts episode episodes album by from of on in at to for with
		app here phone now just local playback play put start playing listen something anything something want like it that this one
		again then and or is are be do ik wil graag een de het van door ze op in naar speel luister maar eens`) {
		hermesStopWords[word] = true
	}
}

// hermesPlayWords returns the words to look for when the message asks to play something from the library, or nil
// when it is not such a request.
func hermesPlayWords(message, assistantName string) []string {
	text := strings.ToLower(strings.TrimSpace(message))
	if len(text) > 160 || !hermesPlayIntent.MatchString(text) || hermesDeviceWords.MatchString(text) {
		return nil
	}
	name := strings.ToLower(strings.TrimSpace(assistantName))
	var words []string
	for _, word := range hermesWordPattern.FindAllString(text, -1) {
		word = strings.Trim(word, "'")
		if len(word) < 2 || hermesStopWords[word] || word == name {
			continue
		}
		words = append(words, word)
	}
	return words
}

// matchAudioItems keeps the items that contain every word somewhere (title, artist, album, series), best first: the
// more of the words are in the title itself, the better.
func matchAudioItems(items []audio.Item, words []string, limit int) []audio.Item {
	if len(words) == 0 || limit <= 0 {
		return nil
	}
	type scored struct {
		item   audio.Item
		inName int
		exact  bool // the title is exactly one of the words: asking for "lilac" means the song Lilac
	}
	var found []scored
	for _, item := range items {
		title := strings.ToLower(item.Title)
		all := title + " " + strings.ToLower(item.Artist+" "+item.AlbumArtist+" "+item.Album+" "+item.Series)
		inName, ok, exact := 0, true, false
		for _, word := range words {
			if !strings.Contains(all, word) {
				ok = false
				break
			}
			if strings.Contains(title, word) {
				inName++
			}
			if strings.TrimSpace(title) == word {
				exact = true
			}
		}
		if ok {
			found = append(found, scored{item, inName, exact})
		}
	}
	// Among equal matches the shorter title is the closer one ("LILAC" before a long file name that merely contains it).
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].exact != found[j].exact {
			return found[i].exact
		}
		if found[i].inName != found[j].inName {
			return found[i].inName > found[j].inName
		}
		return len(found[i].item.Title) < len(found[j].item.Title)
	})
	if len(found) > limit {
		found = found[:limit]
	}
	out := make([]audio.Item, len(found))
	for i := range found {
		out[i] = found[i].item
	}
	return out
}

// hermesPlayLookup returns the cards for a play request and the note to give the assistant, or nothing.
func (m *multiServer) hermesPlayLookup(account, message, assistantName string) ([]hermesCard, string) {
	words := hermesPlayWords(message, assistantName)
	if len(words) == 0 {
		return nil, ""
	}
	var cards []hermesCard
	for _, library := range m.libraries {
		if library.Audio == nil || len(cards) >= maximumHermesCards {
			continue
		}
		items, _ := library.Audio.Snapshot()
		for _, item := range matchAudioItems(items, words, maximumHermesCards-len(cards)) {
			view := m.audioView(account, library, item)
			subtitle := strings.TrimSpace(item.Artist)
			if subtitle == "" {
				subtitle = strings.TrimSpace(item.Album)
			}
			cards = append(cards, hermesCard{Kind: library.Kind, Library: library.ID, ID: item.ID, Title: item.Title, Subtitle: subtitle, StreamURL: view.StreamURL, ArtworkURL: view.ArtworkURL})
		}
	}
	if len(cards) == 0 {
		return nil, ""
	}
	lines := make([]string, 0, len(cards))
	for i, card := range cards {
		line := fmt.Sprintf("%d. %s", i+1, card.Title)
		if card.Subtitle != "" {
			line += " by " + card.Subtitle
		}
		lines = append(lines, line+" ("+card.Kind+")")
	}
	hint := "The person asked you to play something. It exists in their BoboBooks library:\n" + strings.Join(lines, "\n") +
		"\nA Play button for each is shown under your message, so say in one or two short sentences that you found it and that they can tap Play. " +
		"Do not say you cannot play music (any earlier reply in this chat saying so is out of date), do not use any tool, and do not search the web or use a speaker or radio tool for this."
	return cards, hint
}

func hermesCardsEvent(cards []hermesCard) []byte {
	body, _ := json.Marshal(map[string]any{"cards": cards})
	return []byte("event: hermes.cards\ndata: " + string(body) + "\n\n")
}
