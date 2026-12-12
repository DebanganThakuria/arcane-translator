package repo

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"backend/config"
	"backend/models"

	"github.com/google/uuid"
)

var repository Repo

type Repo interface {
	GetStatus() (bool, error)

	// Stats methods
	GetStats() (int, int, error) // Returns (novelCount, chapterCount, error)

	// Novel methods
	QueryNovels(query models.NovelQuery) ([]*models.Novel, int, error)
	GetNovelByID(id string) (*models.Novel, error)
	GetNovelsByRecentlyUpdated(count int) ([]*models.Novel, error)
	GetNovelsByRecentlyRead(count int) ([]*models.Novel, error)
	CreateNovel(novel *models.Novel) (*models.Novel, error)
	SearchNovel(query string) ([]*models.Novel, error)
	UpdateNovel(novel *models.Novel) error
	DeleteNovel(id string) error
	UpdateLastReadChapter(novelID string, chapterNumber int) error

	// Chapter methods
	QueryChapters(novelID string, query models.ChapterQuery) ([]*models.Chapter, int, error)
	ChapterNumberBounds(novelID string) (first, last int, err error)
	GetNovelChapters(novelID string) ([]*models.Chapter, error)
	GetLastChapter(novelID string) (*models.Chapter, error)
	GetChapterByID(novelID string, chapterID string) (*models.Chapter, error)
	GetChapterByNumber(novelID string, chapterNumber int) (*models.Chapter, error)
	GetChapterByURL(url string) (*models.Chapter, error)
	CreateChapter(chapter *models.Chapter) (*models.Chapter, error)
	UpdateChapter(chapter *models.Chapter) error
	DeleteChapter(novelID string, chapterID string) error

	// Check methods
	RecordNovelCheck(novelID string, checkedAt int64, newChapter bool) error
	ClearNewChapter(novelID string) error

	// Reading list methods
	GetShelfNovels() ([]*models.ShelfNovel, error)
	GetShelfNovel(id string) (*models.ShelfNovel, error)
	SaveAutoList(novelID string, list models.ReadingList, at int64) error
	PickList(novelID string, list models.ReadingList, at int64) error
	ClearListPick(novelID string) error
	CountNovelsByList() (map[models.ReadingList]int, error)
}

type repo struct {
	db DB
}

// novelSelect reads every novels column, then the reading list and check
// columns models.ScanNovel expects after them. Callers add WHERE, ORDER BY
// and LIMIT; the joined tables' column names do not clash with the novels
// table's, so those clauses need no table prefix.
const novelSelect = `
	SELECT n.*,
		COALESCE(l.list, ''),
		COALESCE(l.picked, 0),
		COALESCE(k.new_chapter_at, 0),
		COALESCE(k.last_checked_at, 0)
	FROM novels n
	LEFT JOIN novel_lists l ON l.novel_id = n.id
	LEFT JOIN novel_checks k ON k.novel_id = n.id`

// novelFrom is novelSelect's FROM clause, for counting what it would list.
const novelFrom = `
	FROM novels n
	LEFT JOIN novel_lists l ON l.novel_id = n.id`

func init() {
	// Set up the database file path
	dbPath := config.Get().DBPath

	// Initialize SQLite database
	db, err := NewSQLiteDB(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Initialize repository
	repository = NewRepo(db)
}

func NewRepo(db DB) Repo {
	return &repo{
		db: db,
	}
}

func GetRepo() Repo {
	return repository
}

func (r *repo) GetStatus() (bool, error) {
	err := r.db.Ping()
	return err == nil, err
}

// GetStats returns the total count of novels and chapters
func (r *repo) GetStats() (int, int, error) {
	// Get novel count
	var novelCount int
	err := r.db.QueryRow("SELECT COUNT(*) FROM novels").Scan(&novelCount)
	if err != nil {
		return 0, 0, err
	}

	// Get chapter count
	var chapterCount int
	err = r.db.QueryRow("SELECT COUNT(*) FROM chapters").Scan(&chapterCount)
	if err != nil {
		return 0, 0, err
	}

	return novelCount, chapterCount, nil
}

// Novel CRUD Operations

// QueryNovels is the single filtered/sorted/paginated novel lookup. Filters
// compose with AND, so language, genre, status and a search term can be applied
// together, and the count reflects the same filters as the page.
//
// The ORDER BY fragment comes from models.NovelSort, never from raw input.
func (r *repo) QueryNovels(query models.NovelQuery) ([]*models.Novel, int, error) {
	var conditions []string
	var args []any

	if len(query.SourceIDs) > 0 {
		placeholders := make([]string, len(query.SourceIDs))
		for i, source := range query.SourceIDs {
			placeholders[i] = "?"
			args = append(args, source)
		}
		conditions = append(conditions, "source IN ("+strings.Join(placeholders, ",")+")")
	}

	if query.Genre != "" {
		conditions = append(conditions, "genres LIKE ? COLLATE NOCASE")
		args = append(args, "%"+query.Genre+"%")
	}

	if query.Status != "" {
		conditions = append(conditions, "status = ? COLLATE NOCASE")
		args = append(args, query.Status)
	}

	if query.Search != "" {
		conditions = append(conditions, `(
			title LIKE ? COLLATE NOCASE
			OR original_title LIKE ? COLLATE NOCASE
			OR author LIKE ? COLLATE NOCASE
			OR genres LIKE ? COLLATE NOCASE
		)`)
		term := "%" + query.Search + "%"
		args = append(args, term, term, term, term)
	}

	if query.List != "" {
		conditions = append(conditions, "l.list = ?")
		args = append(args, query.List)
	}

	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}

	var count int
	if err := r.db.QueryRow("SELECT COUNT(*)"+novelFrom+where, args...).Scan(&count); err != nil {
		return nil, 0, err
	}

	direction := "DESC"
	if query.Ascending {
		direction = "ASC"
	}

	listSQL := fmt.Sprintf(
		"%s%s ORDER BY %s %s LIMIT ? OFFSET ?",
		novelSelect, where, query.Sort.Expression(), direction,
	)

	rows, err := r.db.Query(listSQL, append(append([]any{}, args...), query.Limit, query.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	novels, err := models.ScanNovels(rows)
	if err != nil {
		return nil, 0, err
	}

	return novels, count, nil
}

func (r *repo) GetNovelByID(id string) (*models.Novel, error) {
	row := r.db.QueryRow(novelSelect+" WHERE id = ?", id)
	return models.ScanNovel(row)
}

func (r *repo) GetNovelsByRecentlyUpdated(count int) ([]*models.Novel, error) {
	query := novelSelect + " ORDER BY last_updated DESC LIMIT ?"

	rows, err := r.db.Query(query, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return models.ScanNovels(rows)
}

func (r *repo) GetNovelsByRecentlyRead(count int) ([]*models.Novel, error) {
	query := novelSelect + " ORDER BY last_read_timestamp DESC LIMIT ?"

	rows, err := r.db.Query(query, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return models.ScanNovels(rows)
}

func (r *repo) SearchNovel(query string) ([]*models.Novel, error) {
	sqlQuery := novelSelect + `
		WHERE title LIKE ? COLLATE NOCASE
		ORDER BY last_read_timestamp DESC
		LIMIT 20
	`

	searchTerm := "%" + query + "%"

	rows, err := r.db.Query(sqlQuery, searchTerm)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return models.ScanNovels(rows)
}

func (r *repo) CreateNovel(novel *models.Novel) (*models.Novel, error) {
	// Convert genres to JSON
	genresJSON, err := models.GenresToJSON(novel.Genres)
	if err != nil {
		return nil, err
	}

	query := `
		INSERT INTO novels (id, title, original_title, cover, source, url, summary, author, status, genres, chapters_count, last_read_chapter_number, last_read_timestamp, last_updated, date_added)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err = r.db.Exec(
		query,
		novel.ID,
		novel.Title,
		novel.OriginalTitle,
		novel.Cover,
		novel.Source,
		novel.URL,
		novel.Summary,
		novel.Author,
		novel.Status,
		genresJSON,
		novel.ChaptersCount,
		novel.LastReadChapterNumber,
		novel.LastReadTimestamp,
		novel.LastUpdated,
		novel.DateAdded,
	)
	if err != nil {
		return nil, err
	}

	return novel, nil
}

func (r *repo) UpdateNovel(novel *models.Novel) error {
	// Convert genres to JSON
	genresJSON, err := models.GenresToJSON(novel.Genres)
	if err != nil {
		return err
	}

	query := `
		UPDATE novels
		SET title = ?, original_title = ?, cover = ?, source = ?, url = ?, 
		    summary = ?, author = ?, status = ?, genres = ?, chapters_count = ?, 
		    last_read_chapter_number = ?, last_read_timestamp = ?, last_updated = ?
		WHERE id = ?
	`

	result, err := r.db.Exec(
		query,
		novel.Title,
		novel.OriginalTitle,
		novel.Cover,
		novel.Source,
		novel.URL,
		novel.Summary,
		novel.Author,
		novel.Status,
		genresJSON,
		novel.ChaptersCount,
		novel.LastReadChapterNumber,
		novel.LastReadTimestamp,
		novel.LastUpdated,
		novel.ID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return errors.New("novel not found")
	}

	return nil
}

func (r *repo) DeleteNovel(id string) error {
	// First delete all chapters for this novel
	_, err := r.db.Exec("DELETE FROM chapters WHERE novel_id = ?", id)
	if err != nil {
		return err
	}

	if _, err = r.db.Exec("DELETE FROM novel_checks WHERE novel_id = ?", id); err != nil {
		return err
	}
	if _, err = r.db.Exec("DELETE FROM novel_lists WHERE novel_id = ?", id); err != nil {
		return err
	}

	// Then delete the novel
	result, err := r.db.Exec("DELETE FROM novels WHERE id = ?", id)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return errors.New("novel not found")
	}

	return nil
}

func (r *repo) UpdateLastReadChapter(novelID string, chapterNumber int) error {
	currentTime := time.Now().Unix()

	query := `
		UPDATE novels
		SET last_read_chapter_number = ?,
		    last_read_timestamp = ?
		WHERE id = ?
	`

	_, err := r.db.Exec(query, chapterNumber, currentTime, novelID)
	return err
}

// Chapter CRUD Operations

// chapterListColumns omits `content`, which is by far the largest column and is
// only ever needed when reading one chapter.
const chapterListColumns = `id, novel_id, number, title, original_title,
	date_translated, word_count, url, next_chapter_url`

// QueryChapters returns one page of a novel's chapters plus the total matching
// the same filter. Novels here reach several hundred chapters, so the list is
// paged in SQL rather than loaded whole and sliced in the client.
func (r *repo) QueryChapters(novelID string, query models.ChapterQuery) ([]*models.Chapter, int, error) {
	conditions := []string{"novel_id = ?"}
	args := []any{novelID}

	if query.Search != "" {
		conditions = append(conditions,
			"(title LIKE ? COLLATE NOCASE OR original_title LIKE ? COLLATE NOCASE)")
		term := "%" + query.Search + "%"
		args = append(args, term, term)
	}

	where := " WHERE " + strings.Join(conditions, " AND ")

	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM chapters"+where, args...).Scan(&count); err != nil {
		return nil, 0, err
	}

	direction := "DESC"
	if query.Ascending {
		direction = "ASC"
	}

	listSQL := fmt.Sprintf(
		"SELECT %s FROM chapters%s ORDER BY number %s LIMIT ? OFFSET ?",
		chapterListColumns, where, direction,
	)

	rows, err := r.db.Query(listSQL, append(append([]any{}, args...), query.Limit, query.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	chapters, err := models.ScanChapters(rows)
	if err != nil {
		return nil, 0, err
	}

	return chapters, count, nil
}

// ChapterNumberBounds returns the lowest and highest chapter numbers a novel
// has, or zeroes when it has none.
func (r *repo) ChapterNumberBounds(novelID string) (int, int, error) {
	var first, last sql.NullInt64

	err := r.db.
		QueryRow("SELECT MIN(number), MAX(number) FROM chapters WHERE novel_id = ?", novelID).
		Scan(&first, &last)
	if err != nil {
		return 0, 0, err
	}

	return int(first.Int64), int(last.Int64), nil
}

func (r *repo) GetNovelChapters(novelID string) ([]*models.Chapter, error) {
	// We are not loading the content of the chapters to decrease the memory usage
	query := `
		SELECT ` + chapterListColumns + `
		FROM chapters
		WHERE novel_id = ?
		ORDER BY number
	`

	rows, err := r.db.Query(query, novelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return models.ScanChapters(rows)
}

func (r *repo) GetLastChapter(novelID string) (*models.Chapter, error) {
	query := `
		SELECT *
		FROM chapters
		WHERE novel_id = ?
		ORDER BY number DESC
		LIMIT 1
	`

	row := r.db.QueryRow(query, novelID)
	return models.ScanChapter(row)
}

func (r *repo) GetChapterByID(novelID string, chapterID string) (*models.Chapter, error) {
	query := `
		SELECT *
		FROM chapters
		WHERE novel_id = ? AND id = ?
	`

	row := r.db.QueryRow(query, novelID, chapterID)
	return models.ScanChapter(row)
}

func (r *repo) GetChapterByNumber(novelID string, chapterNumber int) (*models.Chapter, error) {
	query := `
		SELECT *
		FROM chapters
		WHERE novel_id = ? AND number = ?
	`

	row := r.db.QueryRow(query, novelID, chapterNumber)
	return models.ScanChapter(row)
}

func (r *repo) GetChapterByURL(url string) (*models.Chapter, error) {
	query := `
		SELECT *
		FROM chapters
		WHERE url = ?
	`

	row := r.db.QueryRow(query, url)
	return models.ScanChapter(row)
}

func (r *repo) CreateChapter(chapter *models.Chapter) (*models.Chapter, error) {
	// Generate a new UUID if not provided
	if chapter.ID == "" {
		chapter.ID = uuid.New().String()
	}

	query := `
		INSERT INTO chapters (
			id, novel_id, number, title, original_title, content, date_translated, word_count, url, next_chapter_url
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := r.db.Exec(
		query,
		chapter.ID,
		chapter.NovelID,
		chapter.Number,
		chapter.Title,
		chapter.OriginalTitle,
		chapter.Content,
		chapter.DateTranslated,
		chapter.WordCount,
		chapter.URL,
		chapter.NextChapterURL,
	)
	if err != nil {
		return nil, err
	}

	return chapter, nil
}

func (r *repo) UpdateChapter(chapter *models.Chapter) error {
	query := `
		UPDATE chapters
		SET number = ?, title = ?, original_title = ?, content = ?, 
		    date_translated = ?, word_count = ?, url = ?, next_chapter_url = ?
		WHERE id = ? AND novel_id = ?
	`

	result, err := r.db.Exec(
		query,
		chapter.Number,
		chapter.Title,
		chapter.OriginalTitle,
		chapter.Content,
		chapter.DateTranslated,
		chapter.WordCount,
		chapter.URL,
		chapter.NextChapterURL,
		chapter.ID,
		chapter.NovelID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return errors.New("chapter not found")
	}

	return nil
}

func (r *repo) DeleteChapter(novelID string, chapterID string) error {
	query := `
		DELETE FROM chapters
		WHERE novel_id = ? AND id = ?
	`

	result, err := r.db.Exec(query, novelID, chapterID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return errors.New("chapter not found")
	}

	return nil
}

// Reading list operations

// shelfSelect is novelSelect plus each novel's last translated chapter, as
// models.ScanShelfNovels reads it; a novel with no chapter gets number 0. The
// chapters table shares column names with novels, so clauses added to it name
// the table (n.id).
const shelfSelect = `
	SELECT n.*,
		COALESCE(l.list, ''),
		COALESCE(l.picked, 0),
		COALESCE(k.new_chapter_at, 0),
		COALESCE(k.last_checked_at, 0),
		COALESCE(c.number, 0),
		COALESCE(c.url, ''),
		COALESCE(c.next_chapter_url, '')
	FROM novels n
	LEFT JOIN novel_lists l ON l.novel_id = n.id
	LEFT JOIN novel_checks k ON k.novel_id = n.id
	LEFT JOIN chapters c ON c.novel_id = n.id
		AND c.number = (SELECT MAX(number) FROM chapters WHERE novel_id = n.id)`

// GetShelfNovels returns every novel with where its reading stands.
func (r *repo) GetShelfNovels() ([]*models.ShelfNovel, error) {
	rows, err := r.db.Query(shelfSelect)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return models.ScanShelfNovels(rows)
}

// GetShelfNovel returns one novel with where its reading stands.
func (r *repo) GetShelfNovel(id string) (*models.ShelfNovel, error) {
	rows, err := r.db.Query(shelfSelect+" WHERE n.id = ?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	novels, err := models.ScanShelfNovels(rows)
	if err != nil {
		return nil, err
	}
	if len(novels) == 0 {
		return nil, sql.ErrNoRows
	}
	return novels[0], nil
}

// SaveAutoList puts novelID on the list the app placed it on. A list the
// reader picked stays as it is.
func (r *repo) SaveAutoList(novelID string, list models.ReadingList, at int64) error {
	query := `
		INSERT INTO novel_lists (novel_id, list, picked, updated_at)
		VALUES (?, ?, 0, ?)
		ON CONFLICT(novel_id) DO UPDATE SET
			list = excluded.list,
			updated_at = excluded.updated_at
		WHERE novel_lists.picked = 0 AND novel_lists.list <> excluded.list
	`

	_, err := r.db.Exec(query, novelID, list, at)
	return err
}

// PickList puts novelID on the list the reader chose, which automatic
// placement leaves alone until ClearListPick.
func (r *repo) PickList(novelID string, list models.ReadingList, at int64) error {
	query := `
		INSERT INTO novel_lists (novel_id, list, picked, updated_at)
		VALUES (?, ?, 1, ?)
		ON CONFLICT(novel_id) DO UPDATE SET
			list = excluded.list,
			picked = 1,
			updated_at = excluded.updated_at
	`

	_, err := r.db.Exec(query, novelID, list, at)
	return err
}

// ClearListPick hands novelID's list back to automatic placement.
func (r *repo) ClearListPick(novelID string) error {
	_, err := r.db.Exec("UPDATE novel_lists SET picked = 0 WHERE novel_id = ?", novelID)
	return err
}

// CountNovelsByList counts the novels on each list. A list with no novels is
// absent from the map.
func (r *repo) CountNovelsByList() (map[models.ReadingList]int, error) {
	rows, err := r.db.Query(`
		SELECT l.list, COUNT(*)
		FROM novel_lists l
		JOIN novels n ON n.id = l.novel_id
		GROUP BY l.list
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[models.ReadingList]int{}
	for rows.Next() {
		var list models.ReadingList
		var count int
		if err := rows.Scan(&list, &count); err != nil {
			return nil, err
		}
		counts[list] = count
	}
	return counts, rows.Err()
}

// RecordNovelCheck notes that the app read novelID's last chapter page for a
// newer chapter at checkedAt, and whether it found one. A check that finds
// none leaves an earlier find in place.
func (r *repo) RecordNovelCheck(novelID string, checkedAt int64, newChapter bool) error {
	var newChapterAt int64
	if newChapter {
		newChapterAt = checkedAt
	}

	query := `
		INSERT INTO novel_checks (novel_id, last_checked_at, new_chapter_at)
		VALUES (?, ?, ?)
		ON CONFLICT(novel_id) DO UPDATE SET
			last_checked_at = excluded.last_checked_at,
			new_chapter_at = CASE
				WHEN excluded.new_chapter_at > 0 THEN excluded.new_chapter_at
				ELSE novel_checks.new_chapter_at
			END
	`

	_, err := r.db.Exec(query, novelID, checkedAt, newChapterAt)
	return err
}

// ClearNewChapter forgets a check's find once the chapter it found is
// translated.
func (r *repo) ClearNewChapter(novelID string) error {
	_, err := r.db.Exec("UPDATE novel_checks SET new_chapter_at = 0 WHERE novel_id = ?", novelID)
	return err
}
