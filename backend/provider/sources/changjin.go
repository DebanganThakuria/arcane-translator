package sources

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var (
	// Books live at /book/<book>/ and chapters at /book/<book>/<chapter>.html.
	changjinNovelPath   = regexp.MustCompile(`^/book/(\d+)/?$`)
	changjinChapterPath = regexp.MustCompile(`^/book/(\d+)/(\d+)\.html$`)
	changjinBaseURL     = &url.URL{Scheme: "https", Host: "www.changjin.org", Path: "/"}
	// The site copies its chapters from a source that split them in two, and
	// keeps that source's "chapter continues on the next page" line, as in
	// "（本章未完，请点击下一页继续阅读）第1章职业面板，道童(第2/2页)", in the
	// middle of the text. The rest of the chapter follows on the same page.
	changjinSplitNote = regexp.MustCompile(`<p>\s*（本章未完，请点击下一页继续阅读）[^<]*</p>\s*`)
)

// changjin reads www.changjin.org (长锦小说网), a Simplified Chinese site with
// each chapter on one page. The pager's 下一章 link, <a id="next_page">, leads
// to the next chapter, or back to the book page from the newest one.
type changjin struct{}

func NewChangjin() Source {
	return &changjin{}
}

func (c changjin) GetNovelId(novelURL string) string {
	// Example URL: https://www.changjin.org/book/9276/
	// Prefixed because the bare ids are numeric and could collide with another
	// source's.
	u, err := url.Parse(novelURL)
	if err != nil {
		return ""
	}

	match := changjinNovelPath.FindStringSubmatch(u.Path)
	if match == nil {
		return ""
	}

	return "changjin-" + match[1]
}

func (c changjin) GetChapterId(chapterURL string) string {
	// Example URL: https://www.changjin.org/book/9276/6485769.html
	u, err := url.Parse(chapterURL)
	if err != nil {
		return ""
	}

	match := changjinChapterPath.FindStringSubmatch(u.Path)
	if match == nil {
		return ""
	}

	return "changjin-" + match[1] + "-" + match[2]
}

func (c changjin) GetNextChapterUrl(chapterContent, currentChapterURL string) (string, error) {
	doc, err := html.Parse(strings.NewReader(chapterContent))
	if err != nil {
		return "", err
	}

	link := findHTMLNode(doc, func(node *html.Node) bool {
		return node.Type == html.ElementNode && node.Data == "a" && htmlAttr(node, "id") == "next_page"
	})
	if link == nil {
		return "", nil
	}

	current, err := url.Parse(currentChapterURL)
	if err != nil {
		return "", err
	}
	next, err := current.Parse(strings.TrimSpace(htmlAttr(link, "href")))
	if err != nil {
		return "", err
	}

	// The newest chapter's link leads back to the book page.
	if c.GetChapterId(next.String()) == "" {
		return "", nil
	}

	return next.String(), nil
}

func (c changjin) GetNovelCoverImageUrl(pageContent string) (string, error) {
	doc, err := html.Parse(strings.NewReader(pageContent))
	if err != nil {
		return "", err
	}

	cover, found := findMetaOgImage(doc)
	if !found || strings.Contains(cover, "nocover") {
		return "", nil
	}

	u, err := changjinBaseURL.Parse(cover)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// PrepareChapter drops the leftover "chapter continues on the next page" line
// so it is not translated into the middle of the chapter.
func (c changjin) PrepareChapter(chapterContent, _ string) (string, error) {
	return changjinSplitNote.ReplaceAllString(chapterContent, ""), nil
}
