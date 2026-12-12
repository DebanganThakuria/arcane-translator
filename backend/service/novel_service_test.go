package service

import (
	"slices"
	"testing"

	"backend/models"
	"backend/repo"
)

// startedRepo serves a fixed list of started novels.
type startedRepo struct {
	repo.Repo
	started []*models.ShelfNovel
}

func (r *startedRepo) GetStartedNovels() ([]*models.ShelfNovel, error) { return r.started, nil }

func shelfNovel(id, source, status, next string, lastRead, newChapterAt int64) *models.ShelfNovel {
	return &models.ShelfNovel{
		Novel:          models.Novel{ID: id, Source: source, Status: status, LastReadTimestamp: lastRead},
		NextChapterURL: next,
		NewChapterAt:   newChapterAt,
	}
}

func TestGetCaughtUpNovels(t *testing.T) {
	r := &startedRepo{started: []*models.ShelfNovel{
		shelfNovel("no next link", "twkan", "Ongoing", "", 100, 0),
		shelfNovel("end placeholder", "twkan", "Ongoing", "https://twkan.com/txt/98234/end.html", 300, 0),
		shelfNovel("book page placeholder", "69shuba", "Ongoing", "https://www.69shuba.com/book/74405.htm", 200, 0),
		shelfNovel("more to read", "69shuba", "Ongoing", "https://www.69shuba.com/txt/74405/123", 400, 0),
		shelfNovel("finished", "69shuba", "Completed", "https://www.69shuba.com/book/84040.htm", 500, 0),
		shelfNovel("new chapter found", "twkan", "Ongoing", "https://twkan.com/txt/60148/59012345", 50, 900),
		shelfNovel("unknown source", "gone", "Ongoing", "", 600, 0),
	}}

	got, err := NewNovelService(r).GetCaughtUpNovels()
	if err != nil {
		t.Fatalf("GetCaughtUpNovels: %v", err)
	}

	var ids []string
	for _, novel := range got {
		ids = append(ids, novel.ID)
	}
	// A new chapter first, then the most recently read.
	want := []string{"new chapter found", "end placeholder", "book page placeholder", "no next link"}
	if !slices.Equal(ids, want) {
		t.Errorf("GetCaughtUpNovels = %q, want %q", ids, want)
	}
}

func TestGetCaughtUpNovelsIsNeverNull(t *testing.T) {
	got, err := NewNovelService(&startedRepo{}).GetCaughtUpNovels()
	if err != nil {
		t.Fatalf("GetCaughtUpNovels: %v", err)
	}
	if got == nil {
		t.Error("GetCaughtUpNovels = nil, want an empty list so the JSON is []")
	}
}
