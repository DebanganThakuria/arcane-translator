package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"backend/provider/webscraper"

	"backend/models"
	"backend/provider/llm"
	"backend/provider/sources"
	"backend/repo"
	"backend/utils"
)

// TranslationService provides business logic for novel operations
type TranslationService interface {
	ExtractNovelDetails(ctx context.Context, request *models.NovelExtractionRequest) (*models.Novel, error)
	TranslateChapter(ctx context.Context, request *models.ChapterTranslationRequest) (*models.Chapter, error)
	TranslateFirstChapter(ctx context.Context, request *models.ChapterTranslationRequest) (*models.Chapter, error)
	RefreshNovel(ctx context.Context, request *models.NovelRefreshRequest) (*models.Novel, error)
	RefreshNextChapterURL(request *models.NextChapterRefreshRequest) (*models.Chapter, error)
}

type translationService struct {
	repo repo.Repo
}

var translationServiceInstance TranslationService

func init() {
	translationServiceInstance = NewTranslationService(repo.GetRepo())
}

// NewTranslationService creates a new novel service
func NewTranslationService(r repo.Repo) TranslationService {
	return &translationService{
		repo: r,
	}
}

// GetTranslationService returns the novel service instance
func GetTranslationService() TranslationService {
	return translationServiceInstance
}

// ErrManualHTMLRequired means the request needs the page's HTML pasted in by the
// reader because the server is not allowed to scrape that source. The client
// treats any failure as a cue to open the page and ask for its source.
var ErrManualHTMLRequired = errors.New("the server cannot read this source reliably; paste the page source instead")

// pageHTML returns the HTML the reader pasted if there is any, and otherwise
// scrapes pageURL, unless the source is one the server must not scrape.
func pageHTML(source, pageURL string, pasted *string) (string, error) {
	if pasted != nil {
		return *pasted, nil
	}
	if sources.RequiresManualHTML(source) {
		return "", fmt.Errorf("%s: %w", source, ErrManualHTMLRequired)
	}
	return webscraper.GetScraperService().ScrapeWebPage(pageURL)
}

// maxChapterPages bounds how many pages one chapter may span, so a pager that
// loops back on itself cannot fetch forever.
const maxChapterPages = 10

// wholeChapter fetches the remaining pages of a chapter whose source splits it
// across pages. It returns the page to translate, and the chapter's last page
// and its URL, which carry the link to the next chapter. For every other
// source it returns the first page unchanged.
func wholeChapter(source, chapterURL, firstPage string) (page, lastPage, lastURL string, err error) {
	multi, ok := sources.GetSource(source).(sources.MultiPageChapter)
	if !ok {
		return firstPage, firstPage, chapterURL, nil
	}

	pages := []string{firstPage}
	lastURL = chapterURL
	next := multi.NextChapterPage(firstPage, chapterURL)
	for next != "" {
		if len(pages) == maxChapterPages {
			return "", "", "", fmt.Errorf("%s: chapter %s spans more than %d pages", source, chapterURL, maxChapterPages)
		}

		part, err := webscraper.GetScraperService().ScrapeWebPage(next)
		if err != nil {
			return "", "", "", fmt.Errorf("%s: page %d of chapter %s: %w", source, len(pages)+1, chapterURL, err)
		}
		pages = append(pages, part)
		lastURL = next
		next = multi.NextChapterPage(part, next)
	}

	page, err = multi.JoinChapterPages(pages)
	if err != nil {
		return "", "", "", err
	}
	return page, pages[len(pages)-1], lastURL, nil
}

func (s *translationService) ExtractNovelDetails(ctx context.Context, request *models.NovelExtractionRequest) (*models.Novel, error) {
	if request == nil {
		return nil, errors.New("request cannot be nil")
	}
	if request.URL == "" {
		return nil, errors.New("URL cannot be empty")
	}
	if request.Source == "" {
		return nil, errors.New("source cannot be empty")
	}

	success := utils.Mutex.TryLock("extractNovelDetails"+request.URL, 5*time.Millisecond)
	if !success {
		return nil, errors.New("another request is in progress")
	}
	defer func() {
		utils.Mutex.Unlock("extractNovelDetails" + request.URL)
	}()

	novelId := sources.GetSource(request.Source).GetNovelId(request.URL)
	existingNovel, err := s.repo.GetNovelByID(novelId)
	if existingNovel != nil && existingNovel.ID != "" {
		return existingNovel, nil
	}

	webpageContent, err := pageHTML(request.Source, request.URL, request.HTMLContent)
	if err != nil {
		return nil, err
	}
	request.HTMLContent = &webpageContent

	// Get cover image URL
	coverUrl, err := sources.GetSource(request.Source).GetNovelCoverImageUrl(*request.HTMLContent)
	if err != nil {
		return nil, err
	}

	// Translate the novel details
	translator, err := llm.Get(ctx)
	if err != nil {
		return nil, err
	}

	novelDetails, err := translator.TranslateNovelDetails(ctx, *request.HTMLContent)
	if err != nil {
		return nil, err
	}

	// Create a new novel entry in the database
	newNovel := &models.Novel{
		ID:                novelId,
		Title:             novelDetails.NovelTitleTranslated,
		OriginalTitle:     novelDetails.NovelTitleOriginal,
		Cover:             coverUrl,
		Source:            request.Source,
		URL:               request.URL,
		Summary:           novelDetails.NovelSummaryTranslated,
		Author:            novelDetails.NovelAuthorNameTranslated,
		Status:            novelDetails.Status,
		Genres:            novelDetails.PossibleNovelGenres,
		ChaptersCount:     novelDetails.NumberOfChapters,
		LastReadTimestamp: time.Now().Unix(),
		LastUpdated:       time.Now().Unix(),
		DateAdded:         time.Now().Unix(),
	}

	created, err := s.repo.CreateNovel(newNovel)
	if err != nil {
		return nil, err
	}

	updateList(s.repo, created.ID)
	return created, nil
}

// chapterTranslated brings a novel's lists up to date after a new chapter of
// it is translated: a chapter a check found waiting is now read, and a list
// the reader picked gives way to automatic placement again.
func (s *translationService) chapterTranslated(novelID string) {
	if err := s.repo.ClearNewChapter(novelID); err != nil {
		log.Printf("Failed to clear the new chapter of novel %s: %v", novelID, err)
	}
	if err := s.repo.ClearListPick(novelID); err != nil {
		log.Printf("Failed to clear the list pick of novel %s: %v", novelID, err)
	}
	updateList(s.repo, novelID)
}

func (s *translationService) TranslateFirstChapter(ctx context.Context, request *models.ChapterTranslationRequest) (*models.Chapter, error) {
	if request == nil {
		return nil, errors.New("request cannot be nil")
	}
	if request.NovelID == "" {
		return nil, errors.New("novel ID cannot be empty")
	}

	success := utils.Mutex.TryLock("translateChapter"+request.NovelID, 5*time.Millisecond)
	if !success {
		return nil, errors.New("another request is in progress")
	}
	defer func() {
		utils.Mutex.Unlock("translateChapter" + request.NovelID)
	}()

	existingChapters, err := s.repo.GetNovelChapters(request.NovelID)
	if len(existingChapters) > 0 {
		return existingChapters[0], nil
	}

	// Get the novel by ID to ensure it exists
	novel, err := s.repo.GetNovelByID(request.NovelID)
	if err != nil {
		return nil, err
	}

	chapterContent, err := pageHTML(novel.Source, request.ChapterURL, request.HTMLContent)
	if err != nil {
		return nil, err
	}
	request.HTMLContent = &chapterContent

	fullChapter, lastPage, lastURL, err := wholeChapter(novel.Source, request.ChapterURL, chapterContent)
	if err != nil {
		return nil, err
	}

	// Get the next chapter URL
	nextChapterURL, err := sources.GetSource(novel.Source).GetNextChapterUrl(lastPage, lastURL)
	if err != nil {
		log.Printf("Failed to get next chapter url: %v", err)
		return nil, err
	}

	// Translate the chapter content
	translator, err := llm.Get(ctx)
	if err != nil {
		return nil, err
	}

	chapterPage, err := sources.PrepareChapter(novel.Source, fullChapter, request.ChapterURL)
	if err != nil {
		return nil, err
	}

	translatedContent, err := translator.TranslateNovelChapter(ctx, novel.Genres, chapterPage)
	if err != nil {
		log.Printf("Failed to translate chapter: %v", err)
		return nil, err
	}

	novel.LastReadTimestamp = time.Now().Unix()
	novel.Genres = append(novel.Genres, translatedContent.PossibleNewGenres...)
	novel.Genres = utils.RemoveDuplicatesFromSlice(novel.Genres)
	if err = s.repo.UpdateNovel(novel); err != nil {
		log.Printf("Failed to update novel genres: %v", err)
	}

	// Create a new chapter entry
	chapter := &models.Chapter{
		ID:             sources.GetSource(novel.Source).GetChapterId(request.ChapterURL),
		NovelID:        novel.ID,
		Number:         1,
		Title:          translatedContent.TranslatedChapterTitle,
		OriginalTitle:  translatedContent.OriginalChapterTitle,
		Content:        translatedContent.TranslatedChapterContents,
		DateTranslated: time.Now().Unix(),
		WordCount:      utils.CountWords(translatedContent.TranslatedChapterContents),
		URL:            request.ChapterURL,
		NextChapterURL: nextChapterURL,
	}

	created, err := s.repo.CreateChapter(chapter)
	if err != nil {
		return nil, err
	}

	s.chapterTranslated(novel.ID)
	return created, nil
}

func (s *translationService) TranslateChapter(ctx context.Context, request *models.ChapterTranslationRequest) (*models.Chapter, error) {
	if request == nil {
		return nil, errors.New("request cannot be nil")
	}
	if request.NovelID == "" {
		return nil, errors.New("novel ID cannot be empty")
	}

	success := utils.Mutex.TryLock("translateChapter"+request.NovelID, 5*time.Millisecond)
	if !success {
		return nil, errors.New("another request is in progress")
	}
	defer func() {
		utils.Mutex.Unlock("translateChapter" + request.NovelID)
	}()

	existingChapter, err := s.repo.GetChapterByURL(request.ChapterURL)
	if existingChapter != nil && existingChapter.ID != "" {
		return existingChapter, nil
	}

	// Get the novel by ID to ensure it exists
	novel, err := s.repo.GetNovelByID(request.NovelID)
	if err != nil {
		return nil, err
	}

	lastChapter, err := s.repo.GetLastChapter(novel.ID)
	if err != nil {
		return nil, err
	}

	chapterContent, err := pageHTML(novel.Source, lastChapter.NextChapterURL, request.HTMLContent)
	if err != nil {
		return nil, err
	}
	request.HTMLContent = &chapterContent

	fullChapter, lastPage, lastURL, err := wholeChapter(novel.Source, request.ChapterURL, chapterContent)
	if err != nil {
		return nil, err
	}

	// Get the next chapter URL
	nextChapterUrl, err := sources.GetSource(novel.Source).GetNextChapterUrl(lastPage, lastURL)
	if err != nil {
		return nil, err
	}

	// Translate the chapter content
	translator, err := llm.Get(ctx)
	if err != nil {
		return nil, err
	}

	chapterPage, err := sources.PrepareChapter(novel.Source, fullChapter, request.ChapterURL)
	if err != nil {
		return nil, err
	}

	translatedContent, err := translator.TranslateNovelChapter(ctx, novel.Genres, chapterPage)
	if err != nil {
		return nil, err
	}

	novel.LastReadTimestamp = time.Now().Unix()
	novel.Genres = append(novel.Genres, translatedContent.PossibleNewGenres...)
	novel.Genres = utils.RemoveDuplicatesFromSlice(novel.Genres)
	if err = s.repo.UpdateNovel(novel); err != nil {
		log.Printf("Failed to update novel genres: %v", err)
	}

	// Create a new chapter entry
	chapter := &models.Chapter{
		ID:             sources.GetSource(novel.Source).GetChapterId(request.ChapterURL),
		NovelID:        novel.ID,
		Number:         lastChapter.Number + 1,
		Title:          translatedContent.TranslatedChapterTitle,
		OriginalTitle:  translatedContent.OriginalChapterTitle,
		Content:        translatedContent.TranslatedChapterContents,
		DateTranslated: time.Now().Unix(),
		WordCount:      utils.CountWords(translatedContent.TranslatedChapterContents),
		URL:            request.ChapterURL,
		NextChapterURL: nextChapterUrl,
	}

	created, err := s.repo.CreateChapter(chapter)
	if err != nil {
		return nil, err
	}

	s.chapterTranslated(novel.ID)
	return created, nil
}

func (s *translationService) RefreshNovel(ctx context.Context, request *models.NovelRefreshRequest) (*models.Novel, error) {
	if request.NovelID == "" {
		return nil, errors.New("novel ID cannot be empty")
	}

	success := utils.Mutex.TryLock("refreshNovel"+request.NovelID, 5*time.Millisecond)
	if !success {
		return nil, errors.New("another request is in progress")
	}
	defer func() {
		utils.Mutex.Unlock("refreshNovel" + request.NovelID)
	}()

	// Get the novel by ID to ensure it exists
	novel, err := s.repo.GetNovelByID(request.NovelID)
	if err != nil {
		return nil, err
	}

	webpageContent, err := pageHTML(novel.Source, novel.URL, request.HTMLContent)
	if err != nil {
		return nil, err
	}
	request.HTMLContent = &webpageContent

	// Cover image URL
	coverUrl, err := sources.GetSource(novel.Source).GetNovelCoverImageUrl(*request.HTMLContent)
	if err != nil {
		return nil, err
	}

	// Translate the novel details
	translator, err := llm.Get(ctx)
	if err != nil {
		return nil, err
	}

	novelDetails, err := translator.TranslateNovelDetails(ctx, *request.HTMLContent)
	if err != nil {
		return nil, err
	}

	// Update the novel details in the database
	novel.Title = novelDetails.NovelTitleTranslated
	novel.OriginalTitle = novelDetails.NovelTitleOriginal
	novel.Summary = novelDetails.NovelSummaryTranslated
	novel.Cover = coverUrl
	novel.Author = novelDetails.NovelAuthorNameTranslated
	novel.Status = novelDetails.Status
	novel.ChaptersCount = novelDetails.NumberOfChapters
	novel.LastUpdated = time.Now().Unix()
	novel.LastReadTimestamp = time.Now().Unix()

	if err = s.repo.UpdateNovel(novel); err != nil {
		return nil, err
	}

	// The site may now call the novel completed.
	updateList(s.repo, novel.ID)
	return s.repo.GetNovelByID(request.NovelID)
}

// RefreshNextChapterURL looks for a chapter released after the novel's last
// translated one, by reading the next link off the last chapter's page again.
// It returns the last chapter, whose NextChapterURL is set if one came out.
//
// A last chapter that already links to a chapter is returned as is, so the
// source site is not fetched for nothing. A link the source does not take for
// a chapter, such as twkan's end.html placeholder recorded before the source
// knew better, counts as none.
func (s *translationService) RefreshNextChapterURL(request *models.NextChapterRefreshRequest) (*models.Chapter, error) {
	if request == nil || request.NovelID == "" {
		return nil, errors.New("novel ID cannot be empty")
	}

	// Shares the refresh lock: a second click must not fetch the page twice.
	if !utils.Mutex.TryLock("refreshNovel"+request.NovelID, 5*time.Millisecond) {
		return nil, errors.New("another request is in progress")
	}
	defer utils.Mutex.Unlock("refreshNovel" + request.NovelID)

	novel, err := s.repo.GetNovelByID(request.NovelID)
	if err != nil {
		return nil, err
	}

	lastChapter, err := s.repo.GetLastChapter(novel.ID)
	if err != nil {
		return nil, fmt.Errorf("last chapter of novel %s: %w", novel.ID, err)
	}
	source := sources.GetSource(novel.Source)
	if lastChapter.NextChapterURL != "" && source.GetChapterId(lastChapter.NextChapterURL) != "" {
		return lastChapter, nil
	}

	page, err := pageHTML(novel.Source, lastChapter.URL, request.HTMLContent)
	if err != nil {
		return nil, err
	}

	_, lastPage, lastURL, err := wholeChapter(novel.Source, lastChapter.URL, page)
	if err != nil {
		return nil, err
	}

	nextChapterURL, err := source.GetNextChapterUrl(lastPage, lastURL)
	if err != nil {
		return nil, err
	}
	// Also clears a placeholder link when no new chapter is out yet.
	if nextChapterURL != lastChapter.NextChapterURL {
		lastChapter.NextChapterURL = nextChapterURL
		if err = s.repo.UpdateChapter(lastChapter); err != nil {
			return nil, err
		}
	}

	// The last chapter had no next chapter coming in, so a chapter link now is
	// a new chapter. Caught up shows it until that chapter is translated.
	found := nextChapterURL != "" && source.GetChapterId(nextChapterURL) != ""
	if err = s.repo.RecordNovelCheck(novel.ID, time.Now().Unix(), found); err != nil {
		log.Printf("Failed to record the check of novel %s: %v", novel.ID, err)
	}
	updateList(s.repo, novel.ID)
	return lastChapter, nil
}
