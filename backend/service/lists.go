package service

import (
	"log"
	"strings"
	"time"

	"backend/models"
	"backend/provider/sources"
	"backend/repo"
)

// autoList returns the reading list novel belongs on from its reading alone.
// On hold and Dropped are only ever the reader's pick, so it never returns
// them.
//
// A next link the novel's source does not take for a chapter, such as
// 69shuba's link back to the book page or twkan's end.html, counts as none.
// A novel a check found a new chapter for stays Caught up, with its badge,
// until that chapter is translated.
func autoList(novel *models.ShelfNovel) models.ReadingList {
	if novel.LastChapterNumber == 0 {
		return models.ListPlanToRead
	}
	if novel.NewChapterAt > 0 {
		return models.ListCaughtUp
	}
	if hasNextChapter(novel) {
		return models.ListReading
	}
	if strings.EqualFold(novel.Status, "completed") {
		return models.ListCompleted
	}
	return models.ListCaughtUp
}

// hasNextChapter reports whether novel's last chapter links to a chapter.
// Without a source to read the link, any link counts.
func hasNextChapter(novel *models.ShelfNovel) bool {
	if novel.NextChapterURL == "" {
		return false
	}
	source := sources.GetSource(novel.Source)
	return source == nil || source.GetChapterId(novel.NextChapterURL) != ""
}

// placeNovel puts novelID on the list its reading calls for, unless the
// reader picked one.
func placeNovel(r repo.Repo, novelID string) error {
	novel, err := r.GetShelfNovel(novelID)
	if err != nil {
		return err
	}
	return r.SaveAutoList(novelID, autoList(novel), time.Now().Unix())
}

// updateList places novelID after something changed its reading. A failure
// only leaves the list as it was, so it is logged rather than failing the
// reader's action that caused it.
func updateList(r repo.Repo, novelID string) {
	if err := placeNovel(r, novelID); err != nil {
		log.Printf("Failed to place novel %s on a reading list: %v", novelID, err)
	}
}

// placeAllNovels places every novel without a picked list. It fills the lists
// for a library created before them, and corrects any list a missed update
// left wrong.
func placeAllNovels(r repo.Repo) error {
	novels, err := r.GetShelfNovels()
	if err != nil {
		return err
	}

	now := time.Now().Unix()
	for _, novel := range novels {
		if err := r.SaveAutoList(novel.ID, autoList(novel), now); err != nil {
			return err
		}
	}
	return nil
}
