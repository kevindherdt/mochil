package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	episodeMarker = regexp.MustCompile(`(?i)\bS0*([0-9]{1,3})E0*([0-9]{1,4})\b`)
	seasonFolder  = regexp.MustCompile(`(?i)^season[ ._-]*0*([0-9]{1,3})$`)
	providerTag   = regexp.MustCompile(`(?i)\s*\[(?:tvdbid|tmdbid|imdbid)=[^]]+\]\s*`)
	bracketed     = regexp.MustCompile(`\s*\[\([^)\]]*\)\]`)
	fansubEpisode = regexp.MustCompile(`(?i)(?:\bS0*([0-9]{1,3})\s*-\s*|\s-\s)0*([0-9]{1,4})(?:v[0-9])?\s*$`)
	releaseTail   = regexp.MustCompile(`(?i)\s+(?:WEB[- ]?DL|WEBRip|BluRay|BDRip|HDTV|DVDRip|Remux)(?:[- ._]*(?:2160|1080|720|576|480)p?)?.*$`)
)

// Mirror of InferEpisode + inferFansubEpisode.
func infer(itemPath, title string) (show string, season, episode int, etitle string) {
	type item struct {
		Path, Title string
		Show        string
		Season, Episode int
		EpisodeTitle string
	}
	var it item
	it.Path, it.Title = itemPath, title
	parts := strings.Split(filepath.ToSlash(it.Path), "/")
	match := episodeMarker.FindStringSubmatch(it.Title)
	if len(match) != 3 {
		if len(parts) >= 3 {
			fm := fansubEpisode.FindStringSubmatch(strings.TrimSpace(bracketed.ReplaceAllString(it.Title, "")))
			if len(fm) == 3 {
				folder := seasonFolder.FindStringSubmatch(parts[len(parts)-2])
				if len(folder) == 2 {
					if s, err := strconv.Atoi(folder[1]); err == nil {
						it.Season, it.Episode = s, mustAtoi(fm[2])
						it.Show = strings.TrimSpace(providerTag.ReplaceAllString(parts[0], ""))
					}
				}
			}
		}
		return it.Show, it.Season, it.Episode, it.EpisodeTitle
	}
	it.Season, _ = strconv.Atoi(match[1])
	it.Episode, _ = strconv.Atoi(match[2])
	if len(parts) >= 2 {
		it.Show = strings.TrimSpace(providerTag.ReplaceAllString(parts[0], ""))
	}
	if len(parts) >= 3 {
		if folder := seasonFolder.FindStringSubmatch(parts[len(parts)-2]); len(folder) == 2 {
			if season, err := strconv.Atoi(folder[1]); err == nil {
				it.Season = season
			}
		}
	}
	end := episodeMarker.FindStringIndex(it.Title)
	if len(end) == 2 {
		tt := strings.TrimSpace(strings.TrimLeft(it.Title[end[1]:], cutset))
		tt = strings.TrimSpace(releaseTail.ReplaceAllString(tt, ""))
		if tt != "" {
			it.EpisodeTitle = tt
		}
	}
	return it.Show, it.Season, it.Episode, it.EpisodeTitle
}

func mustAtoi(s string) int { n, _ := strconv.Atoi(s); return n }

var cutset = string([]rune{' ', '\u002d', '\u2010', '\u2014', ':', '.', '_'})

func main() {
	type tc struct {
		path, title string
	}
	cases := []tc{
		{"Baki Hanma (2021) [tvdbid=406152]/Season 2/Baki Hanma - S02E07 - Moment of the Heat WEBDL-1080p.mkv", "Baki Hanma - S02E07 - Moment of the Heat WEBDL-1080p"},
		{"Movies/2001 A Space Odyssey 2160p.mkv", "2001 A Space Odyssey 2160p"},
		{"When They Cry - Higurashi (2006) [tvdbid=79682]/Season 02/[Okay-Subs] Higurashi no Naku Koro ni S2 - 01 (BD 576p) [1FA38EDE].mkv", "[Okay-Subs] Higurashi no Naku Koro ni S2 - 01 (BD 576p) [1FA38EDE]"},
		{"Movies/Blade Runner - 2049.mkv", "Blade Runner - 2049"},
		// adversarial: title is just "Season 02/Show S01E01" style already covered; test trimLeft chars
		{"Show/Season 01/Show S01E01 - Title.mkv", "Show S01E01 - Title"},
		{"Show/Season 01/Show S01E01: Title.mkv", "Show S01E01: Title"},
		{"Show/Season 01/Show S01E01—Title.mkv", "Show S01E01—Title"},
		{"Show/Season 01/Show S01E01...Title.mkv", "Show S01E01...Title"},
		// trailing release tags / resolutions
		{"S/Season 1/A S01E01 WEBRip.mkv", "A S01E01 WEBRip"},
		{"S/Season 1/A S01E01 BluRay-720p.mkv", "A S01E01 BluRay-720p"},
		// fansub without season folder -> should NOT guess
		{"Movies/Show S2 - 01 (BD 576p) [X].mkv", "Show S2 - 01 (BD 576p) [X]"},
		// fansub in season folder
		{"S/Season 02/Show S2 - 01 (BD 576p) [X].mkv", "Show S2 - 01 (BD 576p) [X]"},
		{"S/Season 02/Show - 05.mkv", "Show - 05"},
		{"S/Season 02/Show S2 - 05 (v2).mkv", "Show S2 - 05 (v2)"},
		// marker in middle of title
		{"Show/Season 01/Show S01E01.mkv", "Intro S01E01 Real Title"},
		// marker immediately followed by dash-space title
		{"Show/Season 01/Show S01E01.mkv", "Show S01E01 - Real Title"},
		// marker with nothing after
		{"Show/Season 01/Show S01E01.mkv", "Show S01E01"},
		// double marker: only first consumed, rest leaks into title
		{"Show/Season 01/Show S01E01.mkv", "S01E01 then S02E02"},
		// trailing dash right after marker (title empty after trim)
		{"Show/Season 01/Show S01E01.mkv", "Show S01E01 -"},
	}
	for i, c := range cases {
		show, se, ep, et := infer(c.path, c.title)
		fmt.Printf("%d: path=%q\n   title=%q\n   => show=%q season=%d episode=%d etitle=%q\n\n", i, c.path, c.title, show, se, ep, et)
	}
}
