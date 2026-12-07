package anime_character_staff_link

import (
	"context"
	"github.com/weeb-vip/anime-api/internal/db"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_character"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_staff"
	"github.com/weeb-vip/anime-api/metrics"
	"time"
)

type AnimeCharacterWithStaff struct {
	anime_character.AnimeCharacter
	VoiceActors []anime_staff.AnimeStaff `json:"voice_actors"`
}

func (AnimeCharacterWithStaff) TableName() string {
	table := AnimeCharacterStaffLink{}
	return table.TableName()
}

type AnimeCharacterStaffLinkRepositoryImpl interface {
	FindAnimeCharacterAndStaffByAnimeId(ctx context.Context, animeId string) ([]*AnimeCharacterWithStaff, error)
	FindAnimeCharacterPageByAnimeId(ctx context.Context, animeId string, role RoleFilter, offset int, limit int) ([]*AnimeCharacterWithStaff, int64, error)
	FindCharactersByStaffId(ctx context.Context, staffId string) ([]*anime_character.AnimeCharacter, error)
	FindCharacterPageByWorkId(ctx context.Context, workId string, role RoleFilter, offset int, limit int) ([]*AnimeCharacterWithStaff, int64, error)
}

type AnimeCharacterStaffLinkRepository struct {
	db *db.DB
}

func NewAnimeCharacterStaffLinkRepository(db *db.DB) AnimeCharacterStaffLinkRepositoryImpl {
	return &AnimeCharacterStaffLinkRepository{db: db}
}

// FindAnimeCharacterAndStaffByAnimeId returns an anime's whole cast with each
// character's voice actors: the page query with no page. It goes through
// anime_character_anime_link, falling back to anime_character.anime_id for an
// anime whose links have not synced -- see FindAnimeCharacterPageByAnimeId.
func (a *AnimeCharacterStaffLinkRepository) FindAnimeCharacterAndStaffByAnimeId(ctx context.Context, animeId string) ([]*AnimeCharacterWithStaff, error) {
	startTime := time.Now()
	result, _, err := a.animeCastPage(ctx, animeId, RoleAll, 0, -1)
	if err != nil {
		metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Error)
		return nil, err
	}
	metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Success)
	return result, nil
}

// FindCharactersByStaffId returns every character this staff member is linked
// to, once per anime they played it in, across every anime.
//
// anime_staff is deduplicated on (given_name, family_name) by the scraper and
// carries no anime_id, so one row is one real person and this join is the whole
// of their credited work -- no cross-anime name matching needed.
//
// Which anime a credit belongs to: the scraper hangs voice actors off its
// per-anime character row, so a character's own anime_id is normally the anime
// of the credit, and that row is returned once. A character that is now
// shared across titles can have no anime_id of its own (” downstream for one
// first seen in a manga); such a row is returned once per anime it is linked
// to through anime_character_anime_link. Either way the returned character's
// AnimeID is the anime of that credit, and its Role the role the link gives
// it there when there is a link.
//
// Ordered by the anime's start date, newest first, with undated anime last.
func (a *AnimeCharacterStaffLinkRepository) FindCharactersByStaffId(ctx context.Context, staffId string) ([]*anime_character.AnimeCharacter, error) {
	startTime := time.Now()

	type creditRow struct {
		anime_character.AnimeCharacter
		CreditAnimeID *string
		CreditRole    *string
	}
	var rows []creditRow

	const ownAnime = "NULLIF(anime_character.anime_id, '')"
	err := a.db.DB.WithContext(ctx).
		Table("anime_character_staff_link").
		Select("anime_character.*, COALESCE("+ownAnime+", al.anime_id) AS credit_anime_id, al.role AS credit_role").
		Joins("JOIN anime_character ON anime_character.id = anime_character_staff_link.character_id").
		Joins("LEFT JOIN anime_character_anime_link al ON al.character_id = anime_character.id AND ("+ownAnime+" IS NULL OR al.anime_id = anime_character.anime_id)").
		Joins("LEFT JOIN anime ON anime.id = COALESCE("+ownAnime+", al.anime_id)").
		Where("anime_character_staff_link.staff_id = ?", staffId).
		Order("anime.start_date IS NULL, anime.start_date DESC").
		Order("anime_character.name ASC").
		Scan(&rows).Error

	if err != nil {
		metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Error)
		return nil, err
	}

	characters := make([]*anime_character.AnimeCharacter, 0, len(rows))
	for i := range rows {
		character := rows[i].AnimeCharacter
		character.AnimeID = ""
		if rows[i].CreditAnimeID != nil {
			character.AnimeID = *rows[i].CreditAnimeID
		}
		if rows[i].CreditRole != nil && *rows[i].CreditRole != "" {
			character.Role = *rows[i].CreditRole
		}
		characters = append(characters, &character)
	}

	metrics.GetAppMetrics().DatabaseSince(startTime, "anime_character_staff_link", metrics.MethodSelect, metrics.Success)
	return characters, nil
}
