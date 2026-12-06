package anime_character_staff_link_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weeb-vip/anime-api/internal/db"
	link "github.com/weeb-vip/anime-api/internal/db/repositories/anime_character_staff_link"
	"github.com/weeb-vip/anime-api/internal/testdb"
)

type seeded struct {
	animeID string
	cleanup func()
}

// seedCast writes one anime's cast: characters by role, voice actors in
// several languages, and one character with no voice actor at all.
func seedCast(t *testing.T, database *db.DB) seeded {
	t.Helper()
	g := database.DB
	animeID := uuid.NewString()
	require.NoError(t, g.Exec(`INSERT INTO anime (id, title_en) VALUES (?, 'Pagination test')`, animeID).Error)

	character := func(name, role string) string {
		id := uuid.NewString()
		require.NoError(t, g.Exec(`INSERT INTO anime_character (id, anime_id, name, role) VALUES (?, ?, ?, ?)`, id, animeID, name, role).Error)
		return id
	}
	staff := func(given, family, language string) string {
		id := uuid.NewString()
		require.NoError(t, g.Exec(`INSERT INTO anime_staff (id, given_name, family_name, language) VALUES (?, ?, ?, ?)`, id, given, family, language).Error)
		return id
	}
	var characterIDs, staffIDs []string
	linkTo := func(characterID, characterName, staffID string) {
		require.NoError(t, g.Exec(
			`INSERT INTO anime_character_staff_link (id, character_id, staff_id, character_name, staff_given_name, staff_family_name) VALUES (?, ?, ?, ?, '', '')`,
			uuid.NewString(), characterID, staffID, characterName,
		).Error)
	}

	luffy := character("Luffy", "Main")
	nami := character("Nami", "Main")
	zoro := character("Zoro", "Supporting")
	buggy := character("Buggy", "Background")
	lonely := character("Aaron", "Main") // no voice actor: never listed
	characterIDs = append(characterIDs, luffy, nami, zoro, buggy, lonely)

	italian := staff("Daniele", "Demma", "Italian")
	english := staff("Colleen", "Clinkenbeard", "English")
	japanese := staff("Mayumi", "Tanaka", "Japanese")
	german := staff("Benedikt", "Gutjan", "German")
	staffIDs = append(staffIDs, italian, english, japanese, german)

	// Inserted dub-first, so row order would put the original cast last.
	linkTo(luffy, "Luffy", italian)
	linkTo(luffy, "Luffy", german)
	linkTo(luffy, "Luffy", english)
	linkTo(luffy, "Luffy", japanese)
	linkTo(nami, "Nami", japanese)
	linkTo(zoro, "Zoro", japanese)
	linkTo(buggy, "Buggy", japanese)

	return seeded{animeID: animeID, cleanup: func() {
		g.Exec(`DELETE FROM anime_character_staff_link WHERE character_id IN ?`, characterIDs)
		g.Exec(`DELETE FROM anime_character WHERE id IN ?`, characterIDs)
		g.Exec(`DELETE FROM anime_staff WHERE id IN ?`, staffIDs)
		g.Exec(`DELETE FROM anime WHERE id = ?`, animeID)
	}}
}

func names(entries []*link.AnimeCharacterWithStaff) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name
	}
	return out
}

func TestFindAnimeCharacterPageByAnimeId(t *testing.T) {
	database := testdb.Open(t)
	s := seedCast(t, database)
	defer s.cleanup()
	repo := link.NewAnimeCharacterStaffLinkRepository(database)
	ctx := context.Background()

	t.Run("pages through the cast in reading order: main, supporting, the rest", func(t *testing.T) {
		first, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, s.animeID, link.RoleAll, 0, 2)
		require.NoError(t, err)
		// Four, not five: a character nobody voices is not listed, as in the full list.
		assert.EqualValues(t, 4, total)
		assert.Equal(t, []string{"Luffy", "Nami"}, names(first))

		second, _, err := repo.FindAnimeCharacterPageByAnimeId(ctx, s.animeID, link.RoleAll, 2, 2)
		require.NoError(t, err)
		assert.Equal(t, []string{"Zoro", "Buggy"}, names(second))
	})

	t.Run("narrows to one role bucket, with a total for that bucket", func(t *testing.T) {
		main, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, s.animeID, link.RoleMain, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 2, total)
		assert.Equal(t, []string{"Luffy", "Nami"}, names(main))

		minor, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, s.animeID, link.RoleMinor, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 1, total)
		assert.Equal(t, []string{"Buggy"}, names(minor))
	})

	t.Run("lists the original cast first, then English, then other dubs", func(t *testing.T) {
		page, _, err := repo.FindAnimeCharacterPageByAnimeId(ctx, s.animeID, link.RoleAll, 0, 1)
		require.NoError(t, err)
		require.Len(t, page, 1)
		var languages []string
		for _, va := range page[0].VoiceActors {
			languages = append(languages, va.Language)
		}
		assert.Equal(t, []string{"Japanese", "English", "German", "Italian"}, languages)
	})

	t.Run("an empty page past the end, with the total still right", func(t *testing.T) {
		page, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, s.animeID, link.RoleAll, 100, 10)
		require.NoError(t, err)
		assert.Empty(t, page)
		assert.EqualValues(t, 4, total)
	})
}
