package web

import (
	"net/http"
	"strings"

	catalogquery "opdshelf/internal/query"
)

// koReaderHomeBook is one line of "Continue reading" on the plugin's home page.
type koReaderHomeBook struct {
	Title    string   `json:"title"`
	Authors  []string `json:"authors"`
	Fraction float64  `json:"fraction"`
}

// koReaderHome is everything the plugin's home page shows: text and counts only, so it stays small on a slow link.
type koReaderHome struct {
	Account     string             `json:"account"`
	Server      string             `json:"server"`
	Continue    []koReaderHomeBook `json:"continue"`
	Books       int                `json:"books"`
	Series      int                `json:"series"`
	Authors     int                `json:"authors"`
	Collections int                `json:"collections"`
}

func (m *multiServer) koReaderHomeView(account, server string) koReaderHome {
	home := koReaderHome{Account: account, Server: server, Continue: []koReaderHomeBook{}}
	if m.reading != nil {
		for _, view := range m.readingViews(account, false, "", 5) {
			home.Continue = append(home.Continue, koReaderHomeBook{Title: view.Title, Authors: view.Authors, Fraction: view.Fraction})
		}
	}
	if m.query != nil {
		home.Books = m.query.Books(catalogquery.BooksRequest{Limit: 1}).Total
		home.Series = m.query.Series(catalogquery.SeriesRequest{Limit: 1}).Total
		home.Authors = m.query.Authors(catalogquery.SeriesRequest{Limit: 1}).Total
	}
	if m.collections != nil {
		home.Collections = len(m.collections.list(account))
	}
	return home
}

func (m *multiServer) serveKoReaderHome(w http.ResponseWriter, account string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, m.koReaderHomeView(account, strings.TrimRight(m.cfg.PublicURL, "/")))
}
