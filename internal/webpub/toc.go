package webpub

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"net/url"
	"path"
	"strings"
)

func tocHref(base, href string, files map[string]*zip.File) string {
	if href == "" {
		return ""
	}
	fragment := ""
	if i := strings.IndexByte(href, '#'); i >= 0 {
		href, fragment = href[:i], href[i:]
	}
	if unescaped, err := url.PathUnescape(href); err == nil {
		href = unescaped
	}
	resolved := path.Clean(path.Join(base, href))
	if _, ok := files[resolved]; !ok {
		return ""
	}
	return resolved + fragment
}

// ncxTOC reads an EPUB 2 navMap.
func ncxTOC(file *zip.File, base string, files map[string]*zip.File) []Link {
	type point struct {
		Label struct {
			Text string `xml:"text"`
		} `xml:"navLabel"`
		Content struct {
			Src string `xml:"src,attr"`
		} `xml:"content"`
		Children []point `xml:"navPoint"`
	}
	var ncx struct {
		Points []point `xml:"navMap>navPoint"`
	}
	if readXML(file, &ncx) != nil {
		return nil
	}
	var convert func([]point) []Link
	convert = func(points []point) []Link {
		var out []Link
		for _, p := range points {
			link := Link{Title: strings.TrimSpace(p.Label.Text), Href: tocHref(base, p.Content.Src, files), Children: convert(p.Children)}
			if link.Href != "" || len(link.Children) > 0 {
				out = append(out, link)
			}
		}
		return out
	}
	return convert(ncx.Points)
}

// navigationTOC reads the <nav epub:type="toc"> list of an EPUB 3 navigation
// document by walking its tokens, since the markup is XHTML and nests freely.
func navigationTOC(file *zip.File, base string, files map[string]*zip.File) []Link {
	if file == nil || file.UncompressedSize64 > maximumDocumentBytes {
		return nil
	}
	handle, err := file.Open()
	if err != nil {
		return nil
	}
	defer handle.Close()
	decoder := xml.NewDecoder(io.LimitReader(handle, maximumDocumentBytes))
	decoder.Strict = false
	decoder.AutoClose = xml.HTMLAutoClose
	decoder.Entity = xml.HTMLEntity

	var root []Link
	// stack holds the list currently being filled, as pointers into the tree.
	stack := []*[]Link{&root}
	var current *Link
	inTOC, depthInTOC := false, 0
	var label strings.Builder
	var href string
	collecting := false
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if name == "nav" {
				for _, attr := range t.Attr {
					if attr.Name.Local == "type" && strings.Contains(attr.Value, "toc") {
						inTOC, depthInTOC = true, 0
					}
				}
				continue
			}
			if !inTOC {
				continue
			}
			switch name {
			case "ol":
				depthInTOC++
				if depthInTOC > 1 && current != nil {
					stack = append(stack, &current.Children)
				}
			case "li":
				*stack[len(stack)-1] = append(*stack[len(stack)-1], Link{})
				list := *stack[len(stack)-1]
				current = &list[len(list)-1]
			case "a", "span":
				if current != nil && !collecting {
					collecting = true
					label.Reset()
					href = ""
					for _, attr := range t.Attr {
						if attr.Name.Local == "href" {
							href = attr.Value
						}
					}
				}
			}
		case xml.CharData:
			if collecting {
				label.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "nav":
				if inTOC {
					return prune(root, base, files)
				}
			case "a", "span":
				if collecting && current != nil {
					current.Title = strings.Join(strings.Fields(label.String()), " ")
					current.Href = href
					collecting = false
				}
			case "ol":
				if inTOC {
					if depthInTOC > 1 && len(stack) > 1 {
						stack = stack[:len(stack)-1]
					}
					depthInTOC--
				}
			}
		}
	}
	return prune(root, base, files)
}

// prune resolves hrefs and drops entries with neither a target nor children.
func prune(links []Link, base string, files map[string]*zip.File) []Link {
	var out []Link
	for _, link := range links {
		link.Href = tocHref(base, link.Href, files)
		link.Children = prune(link.Children, base, files)
		if link.Href != "" || len(link.Children) > 0 {
			out = append(out, link)
		}
	}
	return out
}
