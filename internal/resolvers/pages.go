package resolvers

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/weeb-vip/anime-api/graph/model"
	"github.com/weeb-vip/anime-api/internal/db/repositories/anime_character_staff_link"
	"github.com/weeb-vip/anime-api/internal/pagination"
	anime_character_staff_link2 "github.com/weeb-vip/anime-api/internal/services/anime_character_staff_link"
	"github.com/weeb-vip/anime-api/internal/services/episodes"
	"github.com/weeb-vip/anime-api/tracing"
)

func roleFilter(role *model.CharacterRole) anime_character_staff_link.RoleFilter {
	if role == nil {
		return anime_character_staff_link.RoleAll
	}
	switch *role {
	case model.CharacterRoleMain:
		return anime_character_staff_link.RoleMain
	case model.CharacterRoleSupporting:
		return anime_character_staff_link.RoleSupporting
	case model.CharacterRoleMinor:
		return anime_character_staff_link.RoleMinor
	default:
		return anime_character_staff_link.RoleAll
	}
}

// CharacterPageByAnimeID is one page of an anime's cast, in reading order.
func CharacterPageByAnimeID(
	ctx context.Context,
	service anime_character_staff_link2.AnimeCharacterStaffLinkImpl,
	animeID string,
	page *int,
	perPage *int,
	role *model.CharacterRole,
) (*model.CharacterWithStaffPage, error) {
	w := pagination.From(page, perPage)
	entities, total, err := service.FindAnimeCharacterPageByAnimeId(ctx, animeID, roleFilter(role), w.Offset, w.PerPage)
	if err != nil {
		return nil, err
	}
	return characterPage(entities, total, w)
}

// CharacterPageByWorkID resolves Work.characterPage: one page of a manga's or
// novel's characters, in reading order. Each character's role is the one it
// has in this work, and staff is empty -- a work has no voice actors.
func CharacterPageByWorkID(
	ctx context.Context,
	service anime_character_staff_link2.AnimeCharacterStaffLinkImpl,
	obj *model.Work,
	page *int,
	perPage *int,
	role *model.CharacterRole,
) (*model.CharacterWithStaffPage, error) {
	tracer := tracing.GetTracer(ctx)
	ctx, span := tracer.Start(ctx, "CharacterPageByWorkID",
		trace.WithAttributes(
			attribute.String("work.id", obj.ID),
			attribute.String("resolver.name", "CharacterPageByWorkID"),
		),
		tracing.GetEnvironmentAttribute(),
	)
	defer span.End()

	w := pagination.From(page, perPage)
	entities, total, err := service.FindCharacterPageByWorkId(ctx, obj.ID, roleFilter(role), w.Offset, w.PerPage)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	span.SetAttributes(attribute.Int64("work.character_total", total))
	return characterPage(entities, total, w)
}

func characterPage(entities []*anime_character_staff_link.AnimeCharacterWithStaff, total int64, w pagination.Window) (*model.CharacterWithStaffPage, error) {
	characters := make([]*model.CharacterWithStaff, 0, len(entities))
	for _, entity := range entities {
		character, err := convertAnimeCharacterToGraphql(entity)
		if err != nil {
			return nil, err
		}
		if character != nil {
			characters = append(characters, character)
		}
	}

	return &model.CharacterWithStaffPage{Characters: characters, Total: int(total), Page: w.Page, PerPage: w.PerPage}, nil
}

// EpisodePageByAnimeID is one page of an anime's episodes.
func EpisodePageByAnimeID(
	ctx context.Context,
	service episodes.AnimeEpisodeServiceImpl,
	animeID string,
	page *int,
	perPage *int,
	newestFirst *bool,
) (*model.EpisodePage, error) {
	w := pagination.From(page, perPage)
	entities, total, err := service.GetEpisodePageByAnimeID(ctx, animeID, newestFirst != nil && *newestFirst, w.Offset, w.PerPage)
	if err != nil {
		return nil, err
	}

	result := make([]*model.Episode, 0, len(entities))
	for _, entity := range entities {
		episode, err := transformEpisodeToGraphql(*entity)
		if err != nil {
			return nil, err
		}
		result = append(result, episode)
	}

	return &model.EpisodePage{Episodes: result, Total: int(total), Page: w.Page, PerPage: w.PerPage}, nil
}
