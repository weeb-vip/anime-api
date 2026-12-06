package anime_character_staff_link

import (
	"context"
	"time"

	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_character"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_staff"
	"github.com/weeb-vip/anime-api/metrics"
	"gorm.io/gorm"
)

// RoleFilter narrows a cast page to one importance bucket. Empty means every
// character.
type RoleFilter string

const (
	RoleAll        RoleFilter = ""
	RoleMain       RoleFilter = "MAIN"
	RoleSupporting RoleFilter = "SUPPORTING"
	RoleMinor      RoleFilter = "MINOR"
)

// rolePriority is a character's place in reading order: main (and
// protagonists) first, then supporting, then everyone else. The same buckets
// the frontend's filter chips use, so a filtered page and the order within it
// agree.
const rolePriority = `CASE
	WHEN LOWER(anime_character.role) LIKE '%main%' OR LOWER(anime_character.role) LIKE '%protagonist%' THEN 0
	WHEN LOWER(anime_character.role) LIKE '%supporting%' THEN 1
	ELSE 2
END`

// voiceActorOrder puts the original cast first: Japanese, then English, then
// every other dub by language. Without it the voice actors came back in row
// order, and the first of them -- the one a card shows as the character's
// voice -- was as likely to be the Italian dub as the original.
const voiceActorOrder = `CASE
	WHEN LOWER(anime_staff.language) = 'japanese' THEN 0
	WHEN LOWER(anime_staff.language) = 'english' THEN 1
	ELSE 2
END`

func (r RoleFilter) priority() (int, bool) {
	switch r {
	case RoleMain:
		return 0, true
	case RoleSupporting:
		return 1, true
	case RoleMinor:
		return 2, true
	default:
		return 0, false
	}
}

// FindAnimeCharacterPageByAnimeId returns one page of an anime's cast, in
// reading order, with each character's voice actors, and how many characters
// match in total.
//
// Two queries rather than one join: the page is chosen over characters, not
// over (character, voice actor) rows, so LIMIT counts characters. The second
// query loads the voice actors for just that page. The full-list method this
// sits beside loads a long-running series' whole cast -- over 1,300 entries
// for One Piece -- to show the first two dozen.
//
// Like the full list, only characters with at least one staff link are
// included.
func (a *AnimeCharacterStaffLinkRepository) FindAnimeCharacterPageByAnimeId(
	ctx context.Context,
	animeId string,
	role RoleFilter,
	offset int,
	limit int,
) ([]*AnimeCharacterWithStaff, int64, error) {
	startTime := time.Now()
	fail := func(err error) ([]*AnimeCharacterWithStaff, int64, error) {
		metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Error)
		return nil, 0, err
	}

	base := func() *gorm.DB {
		q := a.db.DB.WithContext(ctx).
			Table("anime_character").
			Where("anime_character.anime_id = ?", animeId).
			Where("EXISTS (SELECT 1 FROM anime_character_staff_link l WHERE l.character_id = anime_character.id)")
		if p, ok := role.priority(); ok {
			q = q.Where(rolePriority+" = ?", p)
		}
		return q
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return fail(err)
	}

	var characters []anime_character.AnimeCharacter
	err := base().
		Select("anime_character.*").
		Order(rolePriority).
		Order("anime_character.name ASC").
		Order("anime_character.id ASC").
		Offset(offset).
		Limit(limit).
		Find(&characters).Error
	if err != nil {
		return fail(err)
	}

	result := make([]*AnimeCharacterWithStaff, 0, len(characters))
	if len(characters) == 0 {
		metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Success)
		return result, total, nil
	}

	ids := make([]string, len(characters))
	byID := make(map[string]*AnimeCharacterWithStaff, len(characters))
	for i := range characters {
		ids[i] = characters[i].ID
		entry := &AnimeCharacterWithStaff{AnimeCharacter: characters[i], VoiceActors: []anime_staff.AnimeStaff{}}
		byID[characters[i].ID] = entry
		result = append(result, entry)
	}

	type staffRow struct {
		CharacterID string
		anime_staff.AnimeStaff
	}
	var rows []staffRow
	err = a.db.DB.WithContext(ctx).
		Table("anime_character_staff_link").
		Select("anime_character_staff_link.character_id AS character_id, anime_staff.*").
		Joins("JOIN anime_staff ON anime_staff.id = anime_character_staff_link.staff_id").
		Where("anime_character_staff_link.character_id IN ?", ids).
		Order(voiceActorOrder).
		Order("anime_staff.language ASC").
		Order("anime_staff.family_name ASC").
		Order("anime_staff.given_name ASC").
		Scan(&rows).Error
	if err != nil {
		return fail(err)
	}
	for _, row := range rows {
		if entry, ok := byID[row.CharacterID]; ok {
			entry.VoiceActors = append(entry.VoiceActors, row.AnimeStaff)
		}
	}

	metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Success)
	return result, total, nil
}
