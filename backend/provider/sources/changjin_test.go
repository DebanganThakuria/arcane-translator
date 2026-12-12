package sources

import "testing"

func TestChangjinIds(t *testing.T) {
	c := NewChangjin()

	novels := map[string]string{
		"https://www.changjin.org/book/9276/": "changjin-9276",
		"https://www.changjin.org/book/9276":  "changjin-9276",
		"https://m.changjin.org/book/9276/":   "changjin-9276",
		"https://www.changjin.org/":           "",
	}
	for url, want := range novels {
		if got := c.GetNovelId(url); got != want {
			t.Errorf("GetNovelId(%q) = %q, want %q", url, got, want)
		}
	}

	chapters := map[string]string{
		"https://www.changjin.org/book/9276/6485769.html": "changjin-9276-6485769",
		"https://www.changjin.org/book/9276/":             "",
	}
	for url, want := range chapters {
		if got := c.GetChapterId(url); got != want {
			t.Errorf("GetChapterId(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestChangjinNextChapterUrl(t *testing.T) {
	c := NewChangjin()
	current := "https://www.changjin.org/book/9276/6485769.html"

	tests := map[string]struct {
		page string
		want string
	}{
		"next chapter": {
			page: `<div class="bottem1"><a id="prev_page" href="/book/9276/" title="">上一章</a> &larr; <a id="index_page" href="/book/9276/">章节目录</a> &rarr; <a id="next_page" href="/book/9276/6485770.html" title="第2章就职道童">下一章</a></div>`,
			want: "https://www.changjin.org/book/9276/6485770.html",
		},
		"newest chapter links back to the book": {
			page: `<a id="prev_page" href="/book/9276/9379296.html" title="第239章">上一章</a> &larr; <a id="next_page" href="/book/9276/" title="">下一章</a>`,
			want: "",
		},
		"no pager": {
			page: `<html></html>`,
			want: "",
		},
	}
	for name, tt := range tests {
		got, err := c.GetNextChapterUrl(tt.page, current)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

func TestChangjinCover(t *testing.T) {
	tests := map[string]struct {
		page, want string
	}{
		"cover": {
			page: `<meta property="og:image" content="https://www.changjin.org/upimg/files/article/image/9/9276/9276s.jpg" />`,
			want: "https://www.changjin.org/upimg/files/article/image/9/9276/9276s.jpg",
		},
		"cover without a host": {
			page: `<meta property="og:image" content="/upimg/files/article/image/9/9276/9276s.jpg" />`,
			want: "https://www.changjin.org/upimg/files/article/image/9/9276/9276s.jpg",
		},
		"no og:image": {
			page: `<html></html>`,
			want: "",
		},
	}
	for name, tt := range tests {
		got, err := NewChangjin().GetNovelCoverImageUrl(tt.page)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if got != tt.want {
			t.Errorf("%s: cover = %q, want %q", name, got, tt.want)
		}
	}
}

func TestChangjinPrepareChapter(t *testing.T) {
	page := "<p>当然，仙道修行从不止苦修。</p>\r\n" +
		"<p>（本章未完，请点击下一页继续阅读）第1章职业面板，道童(第2/2页)</p>\r\n" +
		"<p>加快修炼速度的方法，江玄也是知道几种的。</p>"
	want := "<p>当然，仙道修行从不止苦修。</p>\r\n" +
		"<p>加快修炼速度的方法，江玄也是知道几种的。</p>"

	got, err := PrepareChapter("changjin", page, "https://www.changjin.org/book/9276/6485769.html")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
