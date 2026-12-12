package models

import (
	"database/sql"
	"encoding/json"
)

// Novel represents a novel in the database
type Novel struct {
	ID                    string   `json:"id"`
	Title                 string   `json:"title"`
	OriginalTitle         string   `json:"original_title,omitempty"`
	Cover                 string   `json:"cover,omitempty"`
	Source                string   `json:"source"`
	URL                   string   `json:"url"`
	Summary               string   `json:"summary"`
	Author                string   `json:"author,omitempty"`
	Status                string   `json:"status,omitempty"`
	Genres                []string `json:"genres,omitempty"`
	ChaptersCount         int      `json:"chapters_count"`
	LastReadChapterNumber int      `json:"last_read_chapter_number,omitempty"`
	LastReadTimestamp     int64    `json:"last_read_timestamp,omitempty"`
	LastUpdated           int64    `json:"last_updated"`
	DateAdded             int64    `json:"date_added"`

	// The fields below are not columns of the novels table: the novel
	// queries join them in from novel_lists and novel_checks.

	// List is the reading list the novel is on.
	List ReadingList `json:"list,omitempty"`
	// ListPicked says the reader chose List rather than the app.
	ListPicked bool `json:"list_picked,omitempty"`
	// NewChapterAt is when a check found a chapter not yet translated.
	NewChapterAt int64 `json:"new_chapter_at,omitempty"`
	// LastCheckedAt is when the app last looked for a newer chapter.
	LastCheckedAt int64 `json:"last_checked_at,omitempty"`
}

// ReadingList names one of the lists a novel can be on.
type ReadingList string

const (
	ListCaughtUp   ReadingList = "caught_up"
	ListReading    ReadingList = "reading"
	ListPlanToRead ReadingList = "plan_to_read"
	ListOnHold     ReadingList = "on_hold"
	ListDropped    ReadingList = "dropped"
	ListCompleted  ReadingList = "completed"
)

// ReadingLists holds every list, in the order the Library shows them.
var ReadingLists = []ReadingList{
	ListCaughtUp, ListReading, ListPlanToRead, ListOnHold, ListDropped, ListCompleted,
}

// ParseReadingList returns the list named s, and whether s names one.
func ParseReadingList(s string) (ReadingList, bool) {
	for _, list := range ReadingLists {
		if string(list) == s {
			return list, true
		}
	}
	return "", false
}

// Chapter represents a chapter in the database
type Chapter struct {
	ID             string `json:"id"`
	NovelID        string `json:"novel_id"`
	Number         int    `json:"number"`
	Title          string `json:"title"`
	OriginalTitle  string `json:"original_title,omitempty"`
	Content        string `json:"content"`
	DateTranslated int64  `json:"date_translated"`
	WordCount      int    `json:"word_count,omitempty"`
	URL            string `json:"url,omitempty"`
	NextChapterURL string `json:"next_chapter_url,omitempty"`
}

// SourceSite represents a source site for novels
type SourceSite struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Language string `json:"language"` // "Chinese", "Korean", "Japanese", "Other"
	Icon     string `json:"icon,omitempty"`
	// Mirrors are other addresses the same site serves its novels from, such
	// as https://ixdzs8.com for ixdzs. The add page matches a pasted link
	// against URL and these to pick the source.
	Mirrors []string `json:"mirrors,omitempty"`
}

// ShelfNovel is a novel with where its reading stands, which is what decides
// the list it belongs on.
type ShelfNovel struct {
	Novel
	// LastChapterNumber is the last translated chapter's number, or 0 if no
	// chapter is translated yet.
	LastChapterNumber int
	LastChapterURL    string
	// NextChapterURL is the last chapter's next link as stored. It may be a
	// placeholder such as a link back to the book page, which only the
	// novel's source can tell apart from a chapter.
	NextChapterURL string
}

// rowScanner is the Scan method *sql.Row and *sql.Rows share.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanNovel reads the novels table's columns, in table order, then the list
// and check columns every novel query joins in (see the repo's novelSelect),
// then the columns in extra.
func scanNovel(row rowScanner, extra ...any) (*Novel, error) {
	var novel Novel
	var genresJSON string

	dest := append([]any{
		&novel.ID,
		&novel.Title,
		&novel.OriginalTitle,
		&novel.Cover,
		&novel.Source,
		&novel.URL,
		&novel.Summary,
		&novel.Author,
		&novel.Status,
		&genresJSON,
		&novel.ChaptersCount,
		&novel.LastReadChapterNumber,
		&novel.LastReadTimestamp,
		&novel.LastUpdated,
		&novel.DateAdded,
		&novel.List,
		&novel.ListPicked,
		&novel.NewChapterAt,
		&novel.LastCheckedAt,
	}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}

	// Genres are stored as a JSON array; one that does not parse reads as none.
	if genresJSON != "" {
		if err := json.Unmarshal([]byte(genresJSON), &novel.Genres); err != nil {
			novel.Genres = []string{}
		}
	}

	return &novel, nil
}

// ScanNovel scans a novel from a SQL row
func ScanNovel(row *sql.Row) (*Novel, error) {
	return scanNovel(row)
}

// ScanNovels scans multiple novels from SQL rows
func ScanNovels(rows *sql.Rows) ([]*Novel, error) {
	var novels []*Novel

	for rows.Next() {
		novel, err := scanNovel(rows)
		if err != nil {
			return nil, err
		}
		novels = append(novels, novel)
	}

	return novels, rows.Err()
}

// ScanShelfNovels scans rows of a novel query followed by the last chapter's
// number, URL and next link.
func ScanShelfNovels(rows *sql.Rows) ([]*ShelfNovel, error) {
	var novels []*ShelfNovel

	for rows.Next() {
		var shelf ShelfNovel
		novel, err := scanNovel(rows,
			&shelf.LastChapterNumber,
			&shelf.LastChapterURL,
			&shelf.NextChapterURL,
		)
		if err != nil {
			return nil, err
		}
		shelf.Novel = *novel
		novels = append(novels, &shelf)
	}

	return novels, rows.Err()
}

// ScanChapter scans a chapter from a SQL row
func ScanChapter(row *sql.Row) (*Chapter, error) {
	var chapter Chapter
	var dateTranslatedUnix int64

	err := row.Scan(
		&chapter.ID,
		&chapter.NovelID,
		&chapter.Number,
		&chapter.Title,
		&chapter.OriginalTitle,
		&chapter.Content,
		&dateTranslatedUnix,
		&chapter.WordCount,
		&chapter.URL,
		&chapter.NextChapterURL,
	)
	if err != nil {
		return nil, err
	}

	chapter.DateTranslated = dateTranslatedUnix

	return &chapter, nil
}

// ScanChapters scans multiple chapters from SQL rows
func ScanChapters(rows *sql.Rows) ([]*Chapter, error) {
	var chapters []*Chapter

	for rows.Next() {
		var chapter Chapter

		err := rows.Scan(
			&chapter.ID,
			&chapter.NovelID,
			&chapter.Number,
			&chapter.Title,
			&chapter.OriginalTitle,
			&chapter.DateTranslated,
			&chapter.WordCount,
			&chapter.URL,
			&chapter.NextChapterURL,
		)
		if err != nil {
			return nil, err
		}

		chapters = append(chapters, &chapter)
	}

	return chapters, nil
}

// GenresToJSON converts a slice of genre strings to a JSON string for storage
func GenresToJSON(genres []string) (string, error) {
	if len(genres) == 0 {
		return "[]", nil
	}

	bytes, err := json.Marshal(genres)
	if err != nil {
		return "", err
	}

	return string(bytes), nil
}

func GenresToString(genres []string) string {
	if len(genres) == 0 {
		return ""
	}

	bytes, err := json.Marshal(genres)
	if err != nil {
		return ""
	}

	return string(bytes)
}
