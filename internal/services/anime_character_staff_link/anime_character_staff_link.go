package anime_character_staff_link

import (
	"context"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_character"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_character_staff_link"
)

type AnimeCharacterStaffLinkImpl interface {
	FindAnimeCharacterAndStaffByAnimeId(ctx context.Context, animeId string) ([]*anime_character_staff_link.AnimeCharacterWithStaff, error)
	FindAnimeCharacterPageByAnimeId(ctx context.Context, animeId string, role anime_character_staff_link.RoleFilter, offset int, limit int) ([]*anime_character_staff_link.AnimeCharacterWithStaff, int64, error)
	FindCharactersByStaffId(ctx context.Context, staffId string) ([]*anime_character.AnimeCharacter, error)
	FindCharacterPageByWorkId(ctx context.Context, workId string, role anime_character_staff_link.RoleFilter, offset int, limit int) ([]*anime_character_staff_link.AnimeCharacterWithStaff, int64, error)
}

type AnimeCharacterStaffLinkService struct {
	Repository anime_character_staff_link.AnimeCharacterStaffLinkRepositoryImpl
}

func NewAnimeCharacterStaffLinkService(repository anime_character_staff_link.AnimeCharacterStaffLinkRepositoryImpl) AnimeCharacterStaffLinkImpl {
	return &AnimeCharacterStaffLinkService{
		Repository: repository,
	}
}

func (a *AnimeCharacterStaffLinkService) FindAnimeCharacterAndStaffByAnimeId(ctx context.Context, animeId string) ([]*anime_character_staff_link.AnimeCharacterWithStaff, error) {
	animeCharacters, err := a.Repository.FindAnimeCharacterAndStaffByAnimeId(ctx, animeId)
	if err != nil {
		return nil, err
	}
	return animeCharacters, nil
}

// FindAnimeCharacterPageByAnimeId is one page of the cast, in reading order.
func (a *AnimeCharacterStaffLinkService) FindAnimeCharacterPageByAnimeId(ctx context.Context, animeId string, role anime_character_staff_link.RoleFilter, offset int, limit int) ([]*anime_character_staff_link.AnimeCharacterWithStaff, int64, error) {
	return a.Repository.FindAnimeCharacterPageByAnimeId(ctx, animeId, role, offset, limit)
}

func (a *AnimeCharacterStaffLinkService) FindCharactersByStaffId(ctx context.Context, staffId string) ([]*anime_character.AnimeCharacter, error) {
	characters, err := a.Repository.FindCharactersByStaffId(ctx, staffId)
	if err != nil {
		return nil, err
	}
	return characters, nil
}

// FindCharacterPageByWorkId is one page of a manga's or novel's characters, in
// reading order. No voice actors: a work has none.
func (a *AnimeCharacterStaffLinkService) FindCharacterPageByWorkId(ctx context.Context, workId string, role anime_character_staff_link.RoleFilter, offset int, limit int) ([]*anime_character_staff_link.AnimeCharacterWithStaff, int64, error) {
	return a.Repository.FindCharacterPageByWorkId(ctx, workId, role, offset, limit)
}
