package jellyfinsource

import (
	"net/url"
	"strconv"
	"strings"
)

func itemsPath(userID, viewID, itemType, query, played string, limit, offset int) string {
	pathQuery := "ParentId=" + url.QueryEscape(viewID) +
		"&Recursive=true&IncludeItemTypes=" + itemType +
		"&SortBy=SortName&SortOrder=Ascending" +
		"&Fields=" + itemFields +
		"&Limit=" + strconv.Itoa(limit) +
		"&StartIndex=" + strconv.Itoa(offset)
	if query != "" {
		pathQuery += "&searchTerm=" + url.QueryEscape(query)
	}
	if filters := playedFiltersValue(played); filters != "" {
		pathQuery += "&Filters=" + filters
	}
	return "/Users/" + url.PathEscape(userID) + "/Items?" + pathQuery
}

// favoriteItemsPath builds the synthetic favorite library query: no ParentId,
// Jellyfin-side Filters=IsFavorite plus any played/unplayed filter, same sort,
// fields and paging as a normal view.
func favoriteItemsPath(userID, itemType, query, played string, limit, offset int) string {
	filters := "IsFavorite"
	if value := playedFiltersValue(played); value != "" {
		filters += "," + value
	}
	pathQuery := "Recursive=true&IncludeItemTypes=" + itemType +
		"&SortBy=SortName&SortOrder=Ascending" +
		"&Filters=" + filters +
		"&Fields=" + itemFields +
		"&Limit=" + strconv.Itoa(limit) +
		"&StartIndex=" + strconv.Itoa(offset)
	if query != "" {
		pathQuery += "&searchTerm=" + url.QueryEscape(query)
	}
	return "/Users/" + url.PathEscape(userID) + "/Items?" + pathQuery
}

func itemPath(userID, itemID string) string {
	return "/Users/" + url.PathEscape(userID) + "/Items/" + url.PathEscape(itemID) + "?Fields=" + itemDetailFields
}

func itemFitsLibrary(library Library, itemType string) bool {
	switch library.Kind {
	case "movies":
		return strings.EqualFold(strings.TrimSpace(itemType), "Movie")
	case "tv":
		return strings.EqualFold(strings.TrimSpace(itemType), "Episode")
	default:
		return false
	}
}

func episodesPath(userID, seriesID string, season *int, limit, offset int) string {
	pathQuery := "userId=" + url.QueryEscape(userID) +
		"&Fields=" + itemFields +
		"&SortBy=ParentIndexNumber,IndexNumber&SortOrder=Ascending" +
		"&Limit=" + strconv.Itoa(limit) +
		"&StartIndex=" + strconv.Itoa(offset)
	if season != nil {
		pathQuery += "&season=" + strconv.Itoa(*season)
	}
	return "/Shows/" + url.PathEscape(seriesID) + "/Episodes?" + pathQuery
}

func posterRoute(libraryID, itemID, tag string) string {
	return "/api/video-artwork/" + url.PathEscape(libraryID) + "/" + url.PathEscape(itemID) + "?v=" + url.QueryEscape(tag)
}

func backdropRoute(libraryID, itemID, tag string) string {
	return "/api/video-artwork/" + url.PathEscape(libraryID) + "/" + url.PathEscape(itemID) + "?kind=backdrop&v=" + url.QueryEscape(tag)
}
