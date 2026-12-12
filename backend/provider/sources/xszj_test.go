package sources

import (
	"strings"
	"testing"
)

// xszjTestPage builds a chapter page laid out as xszj.org's: the text block
// opens and closes with an ad slot, and the pager follows it.
func xszjTestPage(heading, paragraphs, pager string) string {
	return `<html><head><title>` + heading + `-小说之家</title></head><body><article>` +
		`<header><h1>` + heading + `</h1></header>` +
		`<div id="booktxt" class="chapter-content py-2"><div><script>try {t();} catch (err) {}</script></div>` +
		paragraphs +
		`<div><script>try {b();} catch (err) {}</script></div></div>` +
		`<nav aria-label="章节翻页">` + pager + `</nav></article></body></html>`
}

const (
	xszjIndexLink = `<a href="/b/489912/cs/1" rel="index">目录</a>`
	xszjNone      = `<span class="btn">没有了</span>`
)

func TestXszjIds(t *testing.T) {
	x := NewXszj()

	novels := map[string]string{
		"https://xszj.org/b/489912":   "xszj-489912",
		"https://xszj.org/b/489912/":  "xszj-489912",
		"https://m.xszj.org/b/489912": "xszj-489912",
		"https://xszj.org/":           "",
	}
	for url, want := range novels {
		if got := x.GetNovelId(url); got != want {
			t.Errorf("GetNovelId(%q) = %q, want %q", url, got, want)
		}
	}

	chapters := map[string]string{
		"https://xszj.org/b/489912/c/1470533":        "xszj-489912-1470533",
		"https://xszj.org/b/489912/c/1470533?page=1": "xszj-489912-1470533",
		"https://xszj.org/b/489912/c/1470533?page=2": "",
		"https://xszj.org/b/489912/cs/1":             "",
		"https://xszj.org/b/489912":                  "",
	}
	for url, want := range chapters {
		if got := x.GetChapterId(url); got != want {
			t.Errorf("GetChapterId(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestXszjPager(t *testing.T) {
	x := NewXszj()
	multi := x.(MultiPageChapter)

	tests := map[string]struct {
		pageURL, pager            string
		wantPage, wantNextChapter string
	}{
		"first page of a split chapter": {
			pageURL:  "https://xszj.org/b/489912/c/1470533",
			pager:    xszjNone + xszjIndexLink + `<a href="/b/489912/c/1470533?page=2" rel="next" class="btn btn-primary">下一页</a>`,
			wantPage: "https://xszj.org/b/489912/c/1470533?page=2",
		},
		"last page links the next chapter": {
			pageURL:         "https://xszj.org/b/489912/c/1470533?page=3",
			pager:           `<a href="/b/489912/c/1470533?page=2" rel="prev">上一页</a>` + xszjIndexLink + `<a href="/b/489912/c/1470536" rel="next" class="btn btn-primary">下一章</a>`,
			wantNextChapter: "https://xszj.org/b/489912/c/1470536",
		},
		"single-page chapter": {
			pageURL:         "https://xszj.org/b/489912/c/1470536",
			pager:           `<a href="/b/489912/c/1470533" rel="prev">上一章</a>` + xszjIndexLink + `<a href="/b/489912/c/1470539" rel="next">下一章</a>`,
			wantNextChapter: "https://xszj.org/b/489912/c/1470539",
		},
		"newest chapter has nothing next": {
			pageURL: "https://xszj.org/b/489912/c/5726113",
			pager:   `<a href="/b/489912/c/5650053" rel="prev">上一章</a>` + xszjIndexLink + xszjNone,
		},
		"a pager linking the same page does not loop": {
			pageURL: "https://xszj.org/b/489912/c/1470533?page=2",
			pager:   `<a href="/b/489912/c/1470533?page=2" rel="next">下一页</a>`,
		},
	}
	for name, tt := range tests {
		page := xszjTestPage("第1章 第001章 弹指四十年，皮肤打开！", "<p>一</p>", tt.pager)

		if got := multi.NextChapterPage(page, tt.pageURL); got != tt.wantPage {
			t.Errorf("%s: NextChapterPage = %q, want %q", name, got, tt.wantPage)
		}

		got, err := x.GetNextChapterUrl(page, tt.pageURL)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if got != tt.wantNextChapter {
			t.Errorf("%s: GetNextChapterUrl = %q, want %q", name, got, tt.wantNextChapter)
		}
	}
}

func TestXszjCover(t *testing.T) {
	tests := map[string]struct {
		page, want string
	}{
		"no cover": {
			page: `<meta property="og:image" content="https://xszj.org/static/default/img/nocover.jpg"/>`,
			want: "",
		},
		"cover": {
			page: `<meta property="og:image" content="https://xszj.org/files/489912.jpg"/>`,
			want: "https://xszj.org/files/489912.jpg",
		},
		"cover without a host": {
			page: `<meta property="og:image" content="/files/489912.jpg"/>`,
			want: "https://xszj.org/files/489912.jpg",
		},
		"no og:image": {
			page: `<html></html>`,
			want: "",
		},
	}
	for name, tt := range tests {
		got, err := NewXszj().GetNovelCoverImageUrl(tt.page)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if got != tt.want {
			t.Errorf("%s: cover = %q, want %q", name, got, tt.want)
		}
	}
}

func TestXszjJoinChapterPages(t *testing.T) {
	pages := []string{
		xszjTestPage("第1章 第001章 弹指四十年（1/3）", "<p>一</p><p>二</p>", `<a href="?page=2" rel="next">下一页</a>`),
		xszjTestPage("第1章 第001章 弹指四十年（2/3）", "<p>三</p>", `<a href="?page=3" rel="next">下一页</a>`),
		xszjTestPage("第1章 第001章 弹指四十年（3/3）", "<p>四</p><p>五</p>", `<a href="/b/489912/c/1470536" rel="next">下一章</a>`),
	}

	joined, err := NewXszj().(MultiPageChapter).JoinChapterPages(pages)
	if err != nil {
		t.Fatal(err)
	}

	want := `<p>一</p><p>二</p><p>三</p><p>四</p><p>五</p><div><script>try {b();}`
	if !strings.Contains(joined, want) {
		t.Errorf("paragraphs are not joined in order ahead of the closing ad slot:\n%s", joined)
	}
	if strings.Contains(joined, "1/3") {
		t.Errorf("the page marker is left in the title:\n%s", joined)
	}
	if !strings.Contains(joined, "<h1>第1章 第001章 弹指四十年</h1>") {
		t.Errorf("the heading is changed beyond its page marker:\n%s", joined)
	}
	// The first page's pager stays, so the joined page reads as page one.
	if strings.Contains(joined, "1470536") {
		t.Errorf("a later page's pager leaked into the joined page:\n%s", joined)
	}
}
