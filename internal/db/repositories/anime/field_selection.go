package anime

import (
	"strings"
)

// FieldSelection represents which fields should be selected in the query
type FieldSelection struct {
	Fields map[string]bool
}

// NewFieldSelection creates a new FieldSelection from a list of field names
func NewFieldSelection(fields []string) *FieldSelection {
	fieldMap := make(map[string]bool)
	for _, field := range fields {
		fieldMap[field] = true
	}
	return &FieldSelection{Fields: fieldMap}
}

// Has checks if a field is selected
func (fs *FieldSelection) Has(field string) bool {
	if fs == nil || fs.Fields == nil {
		return true // If no field selection, select all
	}
	return fs.Fields[field]
}

// BuildSelectClause builds a SQL SELECT clause based on the selected fields
func (fs *FieldSelection) BuildSelectClause(tableName string) string {
	if fs == nil || fs.Fields == nil || len(fs.Fields) == 0 {
		return tableName + ".*" // Select all if no specific fields
	}

	// Map GraphQL field names to database column names
	fieldMapping := map[string]string{
		"id":            "id",
		"anidbid":       "anidbid",
		"thetvdbid":     "thetvdbid",
		"sourceWorkId":  "source_work_id",
		// Unmapped fields are silently dropped from the SELECT, so a field
		// missing here comes back null with no error anywhere -- which is how
		// animeBySeasons served slug: null while every other resolver worked.
		"slug":          "url_slug",
		"titleEn":       "title_en",
		"titleJp":       "title_jp",
		"titleRomaji":   "title_romaji",
		"titleKanji":    "title_kanji",
		"titleSynonyms": "title_synonyms",
		"description":   "synopsis",
		"imageUrl":      "image_url",
		"tags":          "genres",
		"studios":       "studios",
		"animeStatus":   "status",
		"episodeCount":  "episodes",
		"duration":      "duration",
		"rating":        "rating",
		"startDate":     "start_date",
		"endDate":       "end_date",
		"broadcast":     "broadcast",
		"source":        "source",
		"licensors":     "licensors",
		"ranking":       "ranking",
		"createdAt":     "created_at",
		"updatedAt":     "updated_at",
	}

	var selectedColumns []string

	// Always include ID for entity consistency
	selectedColumns = append(selectedColumns, tableName+".id")

	for field := range fs.Fields {
		if column, exists := fieldMapping[field]; exists && column != "id" {
			selectedColumns = append(selectedColumns, tableName+"."+column)
		}
	}

	// Always include created_at and updated_at for entity consistency
	if !fs.Has("createdAt") {
		selectedColumns = append(selectedColumns, tableName+".created_at")
	}
	if !fs.Has("updatedAt") {
		selectedColumns = append(selectedColumns, tableName+".updated_at")
	}

	if len(selectedColumns) == 0 {
		return tableName + ".*"
	}

	return strings.Join(selectedColumns, ", ")
}

// plainColumns maps each Anime field that is nothing more than a copy of one
// anime column to that column, in table order so the SELECT is deterministic.
//
// Deliberately separate from BuildSelectClause's mapping, and strict where that
// one is lenient: a field missing here is not dropped, it makes PlainColumns
// refuse, so the caller reads the whole row and nothing can come back null for
// want of a column. Fields with their own resolver (tags, episodes, sourceWork,
// relatedAnime, ...) are absent on purpose -- they may read anything on the
// parent, so a request for one gets the full row.
var plainColumns = []struct{ field, column string }{
	{"id", "id"},
	{"anidbid", "anidbid"},
	{"malId", "mal_id"},
	{"thetvdbid", "thetvdbid"},
	{"sourceWorkId", "source_work_id"},
	{"slug", "url_slug"},
	{"type", "type"},
	{"titleEn", "title_en"},
	{"titleJp", "title_jp"},
	{"titleRomaji", "title_romaji"},
	{"titleKanji", "title_kanji"},
	{"titleSynonyms", "title_synonyms"},
	{"imageUrl", "image_url"},
	{"description", "synopsis"},
	{"episodeCount", "episodes"},
	{"seasonNumber", "season_number"},
	{"animeStatus", "status"},
	{"startDate", "start_date"},
	{"endDate", "end_date"},
	{"duration", "duration"},
	{"broadcast", "broadcast"},
	{"source", "source"},
	{"licensors", "licensors"},
	{"studios", "studios"},
	{"rating", "rating"},
	{"ranking", "ranking"},
	{"createdAt", "created_at"},
	{"updatedAt", "updated_at"},
}

// PlainColumns returns the anime columns that answer this selection when every
// selected field is a plain column, always including id. ok is false when any
// field needs more than that -- a field resolver, or one this list does not
// know -- and also for a nil or empty selection, where nothing is known about
// what the caller wants. In every false case the caller should read whole rows.
func (fs *FieldSelection) PlainColumns() (columns []string, ok bool) {
	if fs == nil || len(fs.Fields) == 0 {
		return nil, false
	}

	known := make(map[string]bool, len(plainColumns))
	for _, pc := range plainColumns {
		known[pc.field] = true
	}
	for field := range fs.Fields {
		if field == "__typename" {
			continue
		}
		if !known[field] {
			return nil, false
		}
	}

	for _, pc := range plainColumns {
		if pc.field == "id" || fs.Fields[pc.field] {
			columns = append(columns, pc.column)
		}
	}
	return columns, true
}
