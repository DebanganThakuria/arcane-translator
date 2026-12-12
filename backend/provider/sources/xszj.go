package sources

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var (
	// Books live at /b/<book> and chapters at /b/<book>/c/<chapter>. A long
	// chapter goes on at ?page=2, ?page=3 and so on.
	xszjNovelPath   = regexp.MustCompile(`^/b/(\d+)/?$`)
	xszjChapterPath = regexp.MustCompile(`^/b/(\d+)/c/(\d+)/?$`)
	xszjBaseURL     = &url.URL{Scheme: "https", Host: "xszj.org", Path: "/"}
)

// xszj reads xszj.org (小说之家), a Simplified Chinese site that splits long
// chapters across pages. Each page's pager has one rel="next" link: 下一页 to
// the chapter's next page and, on its last page, 下一章 to the next chapter.
// The newest chapter shows 没有了 (nothing more) in its place.
type xszj struct{}

func NewXszj() Source {
	return &xszj{}
}

func (x xszj) GetNovelId(novelURL string) string {
	// Example URL: https://xszj.org/b/489912
	// Prefixed because the bare ids are numeric and could collide with another
	// source's.
	u, err := url.Parse(novelURL)
	if err != nil {
		return ""
	}

	match := xszjNovelPath.FindStringSubmatch(u.Path)
	if match == nil {
		return ""
	}

	return "xszj-" + match[1]
}

func (x xszj) GetChapterId(chapterURL string) string {
	// Example URL: https://xszj.org/b/489912/c/1470533
	// A chapter's later pages (?page=2) are joined into its first page and
	// have no id of their own.
	u, err := url.Parse(chapterURL)
	if err != nil || xszjPage(u) > 1 {
		return ""
	}

	match := xszjChapterPath.FindStringSubmatch(u.Path)
	if match == nil {
		return ""
	}

	return "xszj-" + match[1] + "-" + match[2]
}

// GetNextChapterUrl reads the next chapter from a chapter's last page. The
// newest chapter has no next link, so it returns "".
func (x xszj) GetNextChapterUrl(chapterContent, currentChapterURL string) (string, error) {
	next, err := xszjNextLink(chapterContent, currentChapterURL)
	if err != nil || next == nil {
		return "", err
	}

	// Only another chapter's first page counts. A link to this chapter's next
	// page would mean chapterContent is not the chapter's last page.
	if x.GetChapterId(next.String()) == "" {
		return "", nil
	}

	return next.String(), nil
}

func (x xszj) GetNovelCoverImageUrl(pageContent string) (string, error) {
	doc, err := html.Parse(strings.NewReader(pageContent))
	if err != nil {
		return "", err
	}

	cover, found := findMetaOgImage(doc)
	// A book without a cover gets the site's nocover.jpg. Leave it empty so the
	// app draws its own cover instead.
	if !found || strings.Contains(cover, "/nocover.") {
		return "", nil
	}

	u, err := xszjBaseURL.Parse(cover)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// NextChapterPage returns the next page of the chapter page belongs to, or ""
// on the chapter's last page, whose next link leads to another chapter.
func (x xszj) NextChapterPage(page, pageURL string) string {
	next, err := xszjNextLink(page, pageURL)
	if err != nil || next == nil {
		return ""
	}

	current, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}

	// Requiring a later page number also stops a pager that links back to the
	// same page from looping.
	samePath := strings.TrimSuffix(next.Path, "/") == strings.TrimSuffix(current.Path, "/")
	if !samePath || xszjPage(next) <= xszjPage(current) {
		return ""
	}

	return next.String()
}

// JoinChapterPages joins the pages of one chapter into its first page: the
// paragraphs of every later page follow the first page's last paragraph, and
// the "(1/3)" page marker is dropped from the title.
func (x xszj) JoinChapterPages(pages []string) (string, error) {
	if len(pages) == 0 {
		return "", errors.New("xszj: no chapter pages to join")
	}

	doc, err := html.Parse(strings.NewReader(pages[0]))
	if err != nil {
		return "", err
	}
	content := xszjContent(doc)
	if content == nil {
		return "", errors.New("xszj: chapter page has no text block")
	}

	// The text block ends in an ad slot, so later paragraphs go after the last
	// paragraph rather than at the end of the block.
	var paragraphs []*html.Node
	collectParagraphs(content, &paragraphs)
	var last *html.Node
	if len(paragraphs) > 0 {
		last = paragraphs[len(paragraphs)-1]
	}

	for i, page := range pages[1:] {
		part, err := html.Parse(strings.NewReader(page))
		if err != nil {
			return "", err
		}
		partContent := xszjContent(part)
		if partContent == nil {
			return "", fmt.Errorf("xszj: page %d of the chapter has no text block", i+2)
		}

		var story []*html.Node
		collectParagraphs(partContent, &story)
		for _, p := range story {
			p.Parent.RemoveChild(p)
			if last == nil {
				content.AppendChild(p)
			} else {
				last.Parent.InsertBefore(p, last.NextSibling)
			}
			last = p
		}
	}

	dropPartMarkers(doc)

	var out strings.Builder
	if err := html.Render(&out, doc); err != nil {
		return "", err
	}
	return out.String(), nil
}

// xszjNextLink returns where the pager's rel="next" link leads from the page
// at pageURL, or nil when the pager has none.
func xszjNextLink(page, pageURL string) (*url.URL, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}

	link := findHTMLNode(doc, func(node *html.Node) bool {
		return node.Type == html.ElementNode && node.Data == "a" &&
			slices.Contains(strings.Fields(htmlAttr(node, "rel")), "next")
	})
	if link == nil {
		return nil, nil
	}
	href := strings.TrimSpace(htmlAttr(link, "href"))
	if href == "" {
		return nil, nil
	}

	base, err := url.Parse(pageURL)
	if err != nil {
		return nil, err
	}
	return base.Parse(href)
}

// xszjPage returns which page of its chapter u is: the ?page number, or 1.
func xszjPage(u *url.URL) int {
	page, err := strconv.Atoi(u.Query().Get("page"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

// xszjContent finds the chapter text block, <div id="booktxt">.
func xszjContent(doc *html.Node) *html.Node {
	return findHTMLNode(doc, func(node *html.Node) bool {
		return node.Type == html.ElementNode && node.Data == "div" && htmlAttr(node, "id") == "booktxt"
	})
}
