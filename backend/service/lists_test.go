package service

import (
	"testing"

	"backend/models"
)

func TestAutoList(t *testing.T) {
	tests := map[string]struct {
		source, status string
		lastChapter    int
		next           string
		newChapterAt   int64
		want           models.ReadingList
	}{
		"never started":         {"twkan", "Ongoing", 0, "", 0, models.ListPlanToRead},
		"more to read":          {"69shuba", "Ongoing", 10, "https://www.69shuba.com/txt/74405/123", 0, models.ListReading},
		"no next link":          {"twkan", "Ongoing", 36, "", 0, models.ListCaughtUp},
		"book page placeholder": {"69shuba", "Ongoing", 419, "https://www.69shuba.com/book/74405.htm", 0, models.ListCaughtUp},
		"end placeholder":       {"twkan", "Ongoing", 123, "https://twkan.com/txt/98234/end.html", 0, models.ListCaughtUp},
		"finished":              {"69shuba", "Completed", 399, "https://www.69shuba.com/book/84040.htm", 0, models.ListCompleted},
		"new chapter found":     {"twkan", "Ongoing", 36, "https://twkan.com/txt/60148/59012345", 900, models.ListCaughtUp},
		"unknown source, link":  {"gone", "Ongoing", 5, "https://x/1", 0, models.ListReading},
		"unknown source, none":  {"gone", "Ongoing", 5, "", 0, models.ListCaughtUp},
	}
	for name, tt := range tests {
		novel := &models.ShelfNovel{
			Novel:             models.Novel{Source: tt.source, Status: tt.status, NewChapterAt: tt.newChapterAt},
			LastChapterNumber: tt.lastChapter,
			NextChapterURL:    tt.next,
		}
		if got := autoList(novel); got != tt.want {
			t.Errorf("%s: autoList = %q, want %q", name, got, tt.want)
		}
	}
}
