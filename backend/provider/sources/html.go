package sources

import (
	"regexp"

	"golang.org/x/net/html"
)

// Helpers for reading and editing parsed pages, shared by the sources that
// rework a chapter page before it is translated.

// partMarker matches the page a split chapter's title ends in, as in
// "第1章 葉長安 (1/2)" or "第1章 弹指四十年（1/3）".
var partMarker = regexp.MustCompile(`\s*[(（]\s*\d+\s*/\s*\d+\s*[)）]`)

// dropPartMarkers removes the page markers from the <title> and <h1> text
// under node, for a chapter whose pages have been joined into one.
func dropPartMarkers(node *html.Node) {
	if node.Type == html.TextNode && node.Parent != nil && (node.Parent.Data == "title" || node.Parent.Data == "h1") {
		node.Data = partMarker.ReplaceAllString(node.Data, "")
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		dropPartMarkers(child)
	}
}

// collectParagraphs appends the <p> elements under node, in document order,
// to paragraphs. It does not look inside a <p>.
func collectParagraphs(node *html.Node, paragraphs *[]*html.Node) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "p" {
			*paragraphs = append(*paragraphs, child)
			continue
		}
		collectParagraphs(child, paragraphs)
	}
}

// findHTMLNode returns the first node under node, in document order, that
// match accepts, or nil.
func findHTMLNode(node *html.Node, match func(*html.Node) bool) *html.Node {
	if match(node) {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findHTMLNode(child, match); found != nil {
			return found
		}
	}
	return nil
}

// hasHTMLAttr reports whether node is an element with the attribute key.
func hasHTMLAttr(node *html.Node, key string) bool {
	if node.Type != html.ElementNode {
		return false
	}
	for _, a := range node.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

// htmlAttr returns the value of node's attribute key, or "" if it has none.
func htmlAttr(node *html.Node, key string) string {
	for _, a := range node.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// setHTMLAttr sets node's attribute key to value, adding it if needed.
func setHTMLAttr(node *html.Node, key, value string) {
	for i := range node.Attr {
		if node.Attr[i].Key == key {
			node.Attr[i].Val = value
			return
		}
	}
	node.Attr = append(node.Attr, html.Attribute{Key: key, Val: value})
}
