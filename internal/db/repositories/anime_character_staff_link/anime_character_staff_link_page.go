package anime_character_staff_link

import (
	"context"
	"fmt"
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

// rolePriorityOf is a character's place in reading order, computed from the
// given role column: main (and protagonists) first, then supporting, then
// everyone else. The same buckets the frontend's filter chips use, so a
// filtered page and the order within it agree.
//
// A column rather than a constant because the role now lives in two places:
// on the title link (tl.role) -- a character can be Main in the manga and
// Supporting in a spin-off -- and, for anime whose links have not synced yet,
// on the legacy anime_character.role.
func rolePriorityOf(column string) string {
	return fmt.Sprintf(`CASE
	WHEN LOWER(%[1]s) LIKE '%%main%%' OR LOWER(%[1]s) LIKE '%%protagonist%%' THEN 0
	WHEN LOWER(%[1]s) LIKE '%%supporting%%' THEN 1
	ELSE 2
END`, column)
}

// voiceActorOrder puts the original cast first: Japanese, then English, then
// every other dub by language. Without it the voice actors came back in row
// order, and the first of them -- the one a card shows as the character's
// voice -- was as likely to be the Italian dub as the original.
const voiceActorOrder = `CASE
	WHEN LOWER(anime_staff.language) = 'japanese' THEN 0
	WHEN LOWER(anime_staff.language) = 'english' THEN 1
	ELSE 2
END`

// hasVoiceActor keeps a character on an anime's linked cast only if someone
// voices it in that anime. The voice actors hang off the scraper's per-anime
// character row (anime_character.anime_id = the anime, same name), which is
// not always the shared row the link points at -- see voiceActorsForAnime.
const hasVoiceActor = `(
	EXISTS (SELECT 1 FROM anime_character_staff_link l WHERE l.character_id = anime_character.id)
	OR EXISTS (
		SELECT 1 FROM anime_character lc
		JOIN anime_character_staff_link l ON l.character_id = lc.id
		WHERE lc.anime_id = tl.anime_id AND lc.name = tl.character_name
	)
)`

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

// castSource is how one title reaches its characters: the filtered query over
// anime_character, and the SQL expression its role comes from.
type castSource struct {
	from func() *gorm.DB
	role string
}

// castRow is a character as one title sees it: the character row plus the
// role it has in that title.
type castRow struct {
	anime_character.AnimeCharacter
	TitleRole string
}

func (a *AnimeCharacterStaffLinkRepository) linkedAnimeCast(ctx context.Context, animeId string) castSource {
	return castSource{
		role: "tl.role",
		from: func() *gorm.DB {
			return a.db.DB.WithContext(ctx).
				Table("anime_character").
				Joins("JOIN anime_character_anime_link tl ON tl.character_id = anime_character.id").
				Where("tl.anime_id = ?", animeId).
				Where(hasVoiceActor)
		},
	}
}

func (a *AnimeCharacterStaffLinkRepository) legacyAnimeCast(ctx context.Context, animeId string) castSource {
	return castSource{
		role: "anime_character.role",
		from: func() *gorm.DB {
			return a.db.DB.WithContext(ctx).
				Table("anime_character").
				Where("anime_character.anime_id = ?", animeId).
				Where("EXISTS (SELECT 1 FROM anime_character_staff_link l WHERE l.character_id = anime_character.id)")
		},
	}
}

// workCast has no voice-actor filter: a manga has no voice actors, and the
// filter the anime cast uses would drop every character it has.
func (a *AnimeCharacterStaffLinkRepository) workCast(ctx context.Context, workId string) castSource {
	return castSource{
		role: "tl.role",
		from: func() *gorm.DB {
			return a.db.DB.WithContext(ctx).
				Table("anime_character").
				Joins("JOIN work_character_link tl ON tl.character_id = anime_character.id").
				Where("tl.work_id = ?", workId)
		},
	}
}

// animeHasLinks says whether character-staff-sync has delivered any
// anime_character_anime_link rows for this anime yet.
func (a *AnimeCharacterStaffLinkRepository) animeHasLinks(ctx context.Context, animeId string) (bool, error) {
	var found bool
	err := a.db.DB.WithContext(ctx).
		Raw("SELECT EXISTS (SELECT 1 FROM anime_character_anime_link WHERE anime_id = ?)", animeId).
		Scan(&found).Error
	return found, err
}

// page counts a cast and loads one page of it, in reading order. A negative
// limit loads all of it.
func (s castSource) page(role RoleFilter, offset int, limit int) ([]castRow, int64, error) {
	priority := rolePriorityOf(s.role)
	base := func() *gorm.DB {
		q := s.from()
		if p, ok := role.priority(); ok {
			q = q.Where(priority+" = ?", p)
		}
		return q
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []castRow
	err := base().
		Select("anime_character.*, " + s.role + " AS title_role").
		Order(priority).
		Order("anime_character.name ASC").
		Order("anime_character.id ASC").
		Offset(offset).
		Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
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
// Characters are reached through anime_character_anime_link, with the role
// the link gives them in this anime. An anime with no link rows at all -- the
// links have not been synced yet -- falls back to the legacy
// anime_character.anime_id path. The decision is per anime, never per
// character: the scraper keeps writing a per-anime row next to the shared one
// it links, so merging both paths would list a character twice.
//
// Only characters someone voices in this anime are included.
func (a *AnimeCharacterStaffLinkRepository) FindAnimeCharacterPageByAnimeId(
	ctx context.Context,
	animeId string,
	role RoleFilter,
	offset int,
	limit int,
) ([]*AnimeCharacterWithStaff, int64, error) {
	startTime := time.Now()
	result, total, err := a.animeCastPage(ctx, animeId, role, offset, limit)
	if err != nil {
		metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Error)
		return nil, 0, err
	}
	metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Success)
	return result, total, nil
}

func (a *AnimeCharacterStaffLinkRepository) animeCastPage(
	ctx context.Context,
	animeId string,
	role RoleFilter,
	offset int,
	limit int,
) ([]*AnimeCharacterWithStaff, int64, error) {
	linked, err := a.animeHasLinks(ctx, animeId)
	if err != nil {
		return nil, 0, err
	}

	source := a.legacyAnimeCast(ctx, animeId)
	if linked {
		source = a.linkedAnimeCast(ctx, animeId)
	}

	rows, total, err := source.page(role, offset, limit)
	if err != nil {
		return nil, 0, err
	}

	result := withTitleRole(rows)
	for _, entry := range result {
		// The shared row's own anime_id is whichever anime first created it,
		// or '' for a character first seen in a manga. Here it is this anime.
		entry.AnimeID = animeId
	}
	if len(result) == 0 {
		return result, total, nil
	}

	if linked {
		err = a.voiceActorsForAnime(ctx, animeId, result)
	} else {
		err = a.attachVoiceActors(ctx, result, nil)
	}
	if err != nil {
		return nil, 0, err
	}
	return result, total, nil
}

// FindCharacterPageByWorkId returns one page of a work's characters -- a
// manga's or a light novel's -- in reading order, and how many match in
// total. The role is the one the work gives the character.
//
// Unlike the anime cast, characters are not required to have a voice actor:
// a manga has none, so every entry's VoiceActors is empty.
func (a *AnimeCharacterStaffLinkRepository) FindCharacterPageByWorkId(
	ctx context.Context,
	workId string,
	role RoleFilter,
	offset int,
	limit int,
) ([]*AnimeCharacterWithStaff, int64, error) {
	startTime := time.Now()
	rows, total, err := a.workCast(ctx, workId).page(role, offset, limit)
	if err != nil {
		metrics.GetAppMetrics().DatabaseSince(startTime, "work_character_link", metrics.MethodSelect, metrics.Error)
		return nil, 0, err
	}
	metrics.GetAppMetrics().DatabaseSince(startTime, "work_character_link", metrics.MethodSelect, metrics.Success)
	return withTitleRole(rows), total, nil
}

func withTitleRole(rows []castRow) []*AnimeCharacterWithStaff {
	result := make([]*AnimeCharacterWithStaff, 0, len(rows))
	for i := range rows {
		character := rows[i].AnimeCharacter
		character.Role = rows[i].TitleRole
		result = append(result, &AnimeCharacterWithStaff{AnimeCharacter: character, VoiceActors: []anime_staff.AnimeStaff{}})
	}
	return result
}

// voiceActorsForAnime gives each linked character the voice actors it has in
// this anime.
//
// Voice actors are linked to a character row, not to an appearance, and the
// scraper hangs them off its per-anime row -- the one with this anime_id and
// the character's name. The shared row a link points at is the per-anime row
// of whichever title saw the character first, so its own voice actors may be
// another anime's cast: Hellsing's English dub on Hellsing Ultimate. So the
// per-anime row's voice actors win, and the shared row's are used only when
// this anime has no per-anime row with any.
func (a *AnimeCharacterStaffLinkRepository) voiceActorsForAnime(ctx context.Context, animeId string, entries []*AnimeCharacterWithStaff) error {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}

	type appearanceRow struct {
		CharacterID  string
		AppearanceID string
	}
	var appearances []appearanceRow
	err := a.db.DB.WithContext(ctx).
		Table("anime_character_anime_link tl").
		Select("tl.character_id AS character_id, lc.id AS appearance_id").
		Joins("JOIN anime_character lc ON lc.anime_id = tl.anime_id AND lc.name = tl.character_name").
		Where("tl.anime_id = ?", animeId).
		Where("tl.character_id IN ?", ids).
		Scan(&appearances).Error
	if err != nil {
		return err
	}

	perAnime := make(map[string][]string, len(appearances))
	for _, ap := range appearances {
		perAnime[ap.CharacterID] = append(perAnime[ap.CharacterID], ap.AppearanceID)
	}
	return a.attachVoiceActors(ctx, entries, perAnime)
}

// attachVoiceActors loads voice actors for a page of characters in one query.
// With perAnime set, a character takes the voice actors of its per-anime rows
// when they have any, and its own otherwise.
func (a *AnimeCharacterStaffLinkRepository) attachVoiceActors(ctx context.Context, entries []*AnimeCharacterWithStaff, perAnime map[string][]string) error {
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.ID)
		ids = append(ids, perAnime[e.ID]...)
	}

	type staffRow struct {
		CharacterID string
		anime_staff.AnimeStaff
	}
	var rows []staffRow
	err := a.db.DB.WithContext(ctx).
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
		return err
	}

	byCharacter := make(map[string][]anime_staff.AnimeStaff, len(ids))
	for _, row := range rows {
		byCharacter[row.CharacterID] = append(byCharacter[row.CharacterID], row.AnimeStaff)
	}

	for _, e := range entries {
		var voices []anime_staff.AnimeStaff
		seen := map[string]bool{}
		for _, appearanceID := range perAnime[e.ID] {
			for _, va := range byCharacter[appearanceID] {
				if !seen[va.ID] {
					seen[va.ID] = true
					voices = append(voices, va)
				}
			}
		}
		if len(voices) == 0 {
			voices = byCharacter[e.ID]
		}
		if voices != nil {
			e.VoiceActors = voices
		}
	}
	return nil
}
