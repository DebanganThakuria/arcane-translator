package service

import (
	"errors"
	"testing"

	"backend/models"
	"backend/repo"
)

func TestPageHTMLUsesPastedHTML(t *testing.T) {
	pasted := "<html>pasted</html>"

	got, err := pageHTML("ixdzs", "https://ixdzs.tw/read/526058/p1.html", &pasted)
	if err != nil {
		t.Fatalf("pageHTML returned error: %v", err)
	}
	if got != pasted {
		t.Fatalf("pageHTML = %q, want the pasted HTML", got)
	}
}

func TestPageHTMLRefusesToScrapeManualSources(t *testing.T) {
	// An unroutable URL: if the refusal regressed, the test fails on the
	// error type rather than quietly reaching the real site.
	_, err := pageHTML("ixdzs", "http://127.0.0.1:1/read/526058/", nil)
	if !errors.Is(err, ErrManualHTMLRequired) {
		t.Fatalf("pageHTML error = %v, want ErrManualHTMLRequired", err)
	}
}

// chapterRepo serves one novel and its last chapter, and records the update,
// the check and the list the novel is placed on.
type chapterRepo struct {
	repo.Repo
	novel   *models.Novel
	last    *models.Chapter
	updated *models.Chapter
	checked bool
	found   bool
	list    models.ReadingList
}

func (r *chapterRepo) RecordNovelCheck(_ string, _ int64, newChapter bool) error {
	r.checked, r.found = true, newChapter
	return nil
}

// GetShelfNovel reports the novel as the service has left it.
func (r *chapterRepo) GetShelfNovel(string) (*models.ShelfNovel, error) {
	last := r.last
	if r.updated != nil {
		last = r.updated
	}
	novel := *r.novel
	if r.found {
		novel.NewChapterAt = 1
	}
	return &models.ShelfNovel{Novel: novel, LastChapterNumber: last.Number, NextChapterURL: last.NextChapterURL}, nil
}

func (r *chapterRepo) SaveAutoList(_ string, list models.ReadingList, _ int64) error {
	r.list = list
	return nil
}

func (r *chapterRepo) GetNovelByID(string) (*models.Novel, error) { return r.novel, nil }

func (r *chapterRepo) GetLastChapter(string) (*models.Chapter, error) {
	// A copy, so a test sees only what the service saved.
	last := *r.last
	return &last, nil
}

func (r *chapterRepo) UpdateChapter(chapter *models.Chapter) error {
	r.updated = chapter
	return nil
}

func TestRefreshNextChapterURL(t *testing.T) {
	pasted := func(page string) *string { return &page }

	tests := map[string]struct {
		source      string
		last        string
		linked      string
		page        *string
		wantNext    string
		wantUpdated bool
		// wantChecked says the page was read; wantFound, that a new chapter
		// was recorded for the shelf.
		wantChecked, wantFound bool
	}{
		"a new chapter is out": {
			source:      "69shubatw",
			last:        "https://69shuba.tw/read/88917/491713",
			page:        pasted(`<a href="/read/88917/491715">下一章</a>`),
			wantNext:    "https://69shuba.tw/read/88917/491715",
			wantUpdated: true,
			wantChecked: true,
			wantFound:   true,
		},
		"no new chapter yet": {
			source:      "69shubatw",
			last:        "https://69shuba.tw/read/88917/491713",
			page:        pasted(`<a href="/book/88917/">下一章</a>`),
			wantChecked: true,
		},
		// ixdzs refuses server fetches, so reaching for the page would fail.
		"a chapter that already links onward is not fetched": {
			source:   "ixdzs",
			last:     "https://ixdzs.tw/read/526058/p10.html",
			linked:   "https://ixdzs.tw/read/526058/p11.html",
			wantNext: "https://ixdzs.tw/read/526058/p11.html",
		},
		"a placeholder link is checked again": {
			source:      "twkan",
			last:        "https://twkan.com/txt/60148/58925199",
			linked:      "https://twkan.com/txt/60148/end.html",
			page:        pasted(`<a href="https://twkan.com/txt/60148/59012345">下一章</a>`),
			wantNext:    "https://twkan.com/txt/60148/59012345",
			wantUpdated: true,
			wantChecked: true,
			wantFound:   true,
		},
		"a placeholder link is cleared while no new chapter is out": {
			source:      "twkan",
			last:        "https://twkan.com/txt/60148/58925199",
			linked:      "https://twkan.com/txt/60148/end.html",
			page:        pasted(`<a href="https://twkan.com/txt/60148/end.html">下一章</a>`),
			wantUpdated: true,
			wantChecked: true,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r := &chapterRepo{
				novel: &models.Novel{ID: "novel", Source: tt.source},
				last:  &models.Chapter{Number: 10, URL: tt.last, NextChapterURL: tt.linked},
			}

			got, err := NewTranslationService(r).RefreshNextChapterURL(&models.NextChapterRefreshRequest{NovelID: "novel", HTMLContent: tt.page})
			if err != nil {
				t.Fatalf("RefreshNextChapterURL: %v", err)
			}
			if got.NextChapterURL != tt.wantNext {
				t.Errorf("NextChapterURL = %q, want %q", got.NextChapterURL, tt.wantNext)
			}
			if updated := r.updated != nil; updated != tt.wantUpdated {
				t.Errorf("chapter saved = %v, want %v", updated, tt.wantUpdated)
			}
			if r.checked != tt.wantChecked || r.found != tt.wantFound {
				t.Errorf("check recorded = %v, new chapter = %v; want %v, %v", r.checked, r.found, tt.wantChecked, tt.wantFound)
			}
			// Every check leaves the novel on Caught up: either nothing is out
			// yet, or a new chapter is waiting with its badge.
			wantList := models.ReadingList("")
			if tt.wantChecked {
				wantList = models.ListCaughtUp
			}
			if r.list != wantList {
				t.Errorf("placed on %q, want %q", r.list, wantList)
			}
		})
	}
}

func TestRefreshNextChapterURLAsksForThePageItCannotFetch(t *testing.T) {
	r := &chapterRepo{
		novel: &models.Novel{ID: "novel", Source: "ixdzs"},
		last:  &models.Chapter{Number: 10, URL: "http://127.0.0.1:1/read/526058/p10.html"},
	}

	_, err := NewTranslationService(r).RefreshNextChapterURL(&models.NextChapterRefreshRequest{NovelID: "novel"})
	if !errors.Is(err, ErrManualHTMLRequired) {
		t.Fatalf("error = %v, want ErrManualHTMLRequired", err)
	}
}
