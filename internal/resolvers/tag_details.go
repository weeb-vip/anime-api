package resolvers

import (
	"context"

	"github.com/weeb-vip/anime-api/graph/model"
	"github.com/weeb-vip/anime-api/internal/db/repositories/tag_detail"
	"github.com/weeb-vip/anime-api/internal/loaders"
)

// TagDetailsForAnime serves Anime.tagDetails: strongest first, spoilers only
// when asked for.
func TagDetailsForAnime(ctx context.Context, repo tag_detail.TagDetailRepositoryImpl, animeID string, includeSpoilers *bool) ([]*model.TagDetail, error) {
	tags, err := loadTagDetails(ctx, animeID, animeTagLoader, repo.TagDetailsForAnimeIDs)
	if err != nil {
		return nil, err
	}

	return toTagDetailModels(tags, includeSpoilers), nil
}

// TagDetailsForWork serves Work.tagDetails, as TagDetailsForAnime does for an
// anime.
func TagDetailsForWork(ctx context.Context, repo tag_detail.TagDetailRepositoryImpl, workID string, includeSpoilers *bool) ([]*model.TagDetail, error) {
	tags, err := loadTagDetails(ctx, workID, workTagLoader, repo.TagDetailsForWorkIDs)
	if err != nil {
		return nil, err
	}

	return toTagDetailModels(tags, includeSpoilers), nil
}

// TagNamesForWork serves Work.tags: every name, spoilers included, as
// Anime.tags does. Read through the same loader as Work.tagDetails, so a
// query asking for both costs one batch rather than two.
func TagNamesForWork(ctx context.Context, repo tag_detail.TagDetailRepositoryImpl, workID string) ([]string, error) {
	tags, err := loadTagDetails(ctx, workID, workTagLoader, repo.TagDetailsForWorkIDs)
	if err != nil {
		return nil, err
	}

	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}

	return names, nil
}

type tagLoaderLoad func(ctx context.Context, id string) ([]tag_detail.TagDetail, error)

func animeTagLoader(l *loaders.Loaders) tagLoaderLoad {
	if l.TagDetailsByAnimeID == nil {
		return nil
	}

	return l.TagDetailsByAnimeID.Load
}

func workTagLoader(l *loaders.Loaders) tagLoaderLoad {
	if l.TagDetailsByWorkID == nil {
		return nil
	}

	return l.TagDetailsByWorkID.Load
}

// loadTagDetails batches through the request's loader when there is one, and
// otherwise asks the repository for this one title -- slow on a list, but a
// route that forgot the middleware should be slow rather than broken.
func loadTagDetails(
	ctx context.Context,
	id string,
	pick func(*loaders.Loaders) tagLoaderLoad,
	direct func(ctx context.Context, ids []string) (map[string][]tag_detail.TagDetail, error),
) ([]tag_detail.TagDetail, error) {
	if l := loaders.For(ctx); l != nil {
		if load := pick(l); load != nil {
			return load(ctx, id)
		}
	}

	found, err := direct(ctx, []string{id})
	if err != nil {
		return nil, err
	}

	return found[id], nil
}

// toTagDetailModels keeps the repository's order, which is already strongest
// first. Never nil: a title with no tags has an empty list.
func toTagDetailModels(tags []tag_detail.TagDetail, includeSpoilers *bool) []*model.TagDetail {
	if includeSpoilers == nil || !*includeSpoilers {
		tags = tag_detail.WithoutSpoilers(tags)
	}

	out := make([]*model.TagDetail, len(tags))
	for i, t := range tags {
		out[i] = &model.TagDetail{
			Slug:      t.Slug,
			Name:      t.Name,
			Category:  t.Category,
			IsAdult:   t.IsAdult,
			Score:     t.Score64(),
			IsSpoiler: t.IsSpoiler,
		}
	}

	return out
}
