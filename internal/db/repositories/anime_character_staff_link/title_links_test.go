package anime_character_staff_link_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	link "github.com/weeb-vip/anime-api/internal/db/repositories/anime_character_staff_link"
	"github.com/weeb-vip/anime-api/internal/testdb"
)

// world writes rows the way the scraper does once characters are shared, and
// removes them all afterwards.
type world struct {
	t       *testing.T
	g       *gorm.DB
	cleanup []func()
}

func newWorld(t *testing.T, g *gorm.DB) *world {
	w := &world{t: t, g: g}
	t.Cleanup(func() {
		for i := len(w.cleanup) - 1; i >= 0; i-- {
			w.cleanup[i]()
		}
	})
	return w
}

func (w *world) exec(sql string, args ...interface{}) {
	w.t.Helper()
	require.NoError(w.t, w.g.Exec(sql, args...).Error)
}

func (w *world) anime(title, startDate string) string {
	id := uuid.NewString()
	w.exec(`INSERT INTO anime (id, title_en, start_date) VALUES (?, ?, NULLIF(?, '')::timestamptz)`, id, title, startDate)
	w.cleanup = append(w.cleanup, func() { w.g.Exec(`DELETE FROM anime WHERE id = ?`, id) })
	return id
}

func (w *world) work(title string) string {
	id := uuid.NewString()
	w.exec(`INSERT INTO work (id, title_en) VALUES (?, ?)`, id, title)
	w.cleanup = append(w.cleanup, func() { w.g.Exec(`DELETE FROM work WHERE id = ?`, id) })
	return id
}

// character is a row of anime_character. animeID is '' for a character first
// seen in a manga, which is how character-staff-sync writes the scraper's null.
func (w *world) character(animeID, name, role string) string {
	id := uuid.NewString()
	w.exec(`INSERT INTO anime_character (id, anime_id, name, role) VALUES (?, ?, ?, ?)`, id, animeID, name, role)
	w.cleanup = append(w.cleanup, func() { w.g.Exec(`DELETE FROM anime_character WHERE id = ?`, id) })
	return id
}

func (w *world) staff(given, family, language string) string {
	id := uuid.NewString()
	w.exec(`INSERT INTO anime_staff (id, given_name, family_name, language) VALUES (?, ?, ?, ?)`, id, given, family, language)
	w.cleanup = append(w.cleanup, func() { w.g.Exec(`DELETE FROM anime_staff WHERE id = ?`, id) })
	return id
}

func (w *world) voices(characterID, staffID string) {
	id := uuid.NewString()
	w.exec(`INSERT INTO anime_character_staff_link (id, character_id, staff_id, character_name, staff_given_name, staff_family_name) VALUES (?, ?, ?, '', '', '')`, id, characterID, staffID)
	w.cleanup = append(w.cleanup, func() { w.g.Exec(`DELETE FROM anime_character_staff_link WHERE id = ?`, id) })
}

func (w *world) inAnime(animeID, characterID, name, role string) {
	id := uuid.NewString()
	w.exec(`INSERT INTO anime_character_anime_link (id, anime_id, character_id, character_name, role) VALUES (?, ?, ?, ?, ?)`, id, animeID, characterID, name, role)
	w.cleanup = append(w.cleanup, func() { w.g.Exec(`DELETE FROM anime_character_anime_link WHERE id = ?`, id) })
}

func (w *world) inWork(workID, characterID, name, role string) {
	id := uuid.NewString()
	w.exec(`INSERT INTO work_character_link (id, work_id, character_id, character_name, role) VALUES (?, ?, ?, ?, ?)`, id, workID, characterID, name, role)
	w.cleanup = append(w.cleanup, func() { w.g.Exec(`DELETE FROM work_character_link WHERE id = ?`, id) })
}

func voiceNames(e *link.AnimeCharacterWithStaff) []string {
	out := make([]string, len(e.VoiceActors))
	for i, va := range e.VoiceActors {
		out[i] = va.GivenName
	}
	return out
}

func roles(entries []*link.AnimeCharacterWithStaff) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Role
	}
	return out
}

func TestAnimeCastThroughLinks(t *testing.T) {
	database := testdb.Open(t)
	repo := link.NewAnimeCharacterStaffLinkRepository(database)
	ctx := context.Background()
	w := newWorld(t, database.DB)

	japanese := w.staff("Joji", "Nakata", "Japanese")
	tvDub := w.staff("Crispin", "Freeman", "English")
	ovaDub := w.staff("Crispin2", "Freeman", "English")
	italian := w.staff("Luca", "Ward", "Italian")

	tv := w.anime("Hellsing", "2001-10-10")
	ova := w.anime("Hellsing Ultimate", "2006-02-10")

	// Hellsing's scrape: per-anime rows, the first of which became the shared
	// row for Alucard. The legacy role says Supporting; the link says Main.
	alucard := w.character(tv, "Alucard", "Supporting")
	w.voices(alucard, japanese)
	w.voices(alucard, tvDub)
	w.inAnime(tv, alucard, "Alucard", "Main")

	integra := w.character(tv, "Integra", "Main")
	w.voices(integra, japanese)
	w.inAnime(tv, integra, "Integra", "Main")

	walter := w.character(tv, "Walter", "Supporting")
	w.voices(walter, italian)
	w.inAnime(tv, walter, "Walter", "Supporting")

	// Seras has a link but nobody voices her anywhere: not listed.
	seras := w.character(tv, "Seras", "Main")
	w.inAnime(tv, seras, "Seras", "Main")

	// Hellsing Ultimate's scrape: a per-anime Alucard row carrying this
	// anime's cast, with the link pointing at the shared row instead.
	ovaAlucard := w.character(ova, "Alucard", "Main")
	w.voices(ovaAlucard, japanese)
	w.voices(ovaAlucard, ovaDub)
	w.inAnime(ova, alucard, "Alucard", "Main")
	// Integra is linked with no per-anime row in this anime, so she keeps the
	// shared row's own cast.
	w.inAnime(ova, integra, "Integra", "Supporting")

	t.Run("lists the linked cast, with the role the link gives", func(t *testing.T) {
		page, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, tv, link.RoleAll, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 3, total, "Seras has no voice actor")
		assert.Equal(t, []string{"Alucard", "Integra", "Walter"}, names(page))
		assert.Equal(t, []string{"Main", "Main", "Supporting"}, roles(page))
		for _, e := range page {
			assert.Equal(t, tv, e.AnimeID)
		}
	})

	t.Run("filters by the link's role, with a total for the bucket", func(t *testing.T) {
		main, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, tv, link.RoleMain, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 2, total)
		assert.Equal(t, []string{"Alucard", "Integra"}, names(main), "Alucard is Main by link, Supporting by the legacy column")

		supporting, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, tv, link.RoleSupporting, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 1, total)
		assert.Equal(t, []string{"Walter"}, names(supporting))
	})

	t.Run("pages, with the total across every page", func(t *testing.T) {
		first, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, tv, link.RoleAll, 0, 2)
		require.NoError(t, err)
		assert.EqualValues(t, 3, total)
		assert.Equal(t, []string{"Alucard", "Integra"}, names(first))

		second, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, tv, link.RoleAll, 2, 2)
		require.NoError(t, err)
		assert.EqualValues(t, 3, total)
		assert.Equal(t, []string{"Walter"}, names(second))
	})

	t.Run("a shared character shows this anime's voice actors, once", func(t *testing.T) {
		page, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, ova, link.RoleAll, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 2, total, "the per-anime Alucard row is not listed beside the shared one")
		require.Equal(t, []string{"Alucard", "Integra"}, names(page))
		assert.Equal(t, alucard, page[0].ID, "the shared row")
		assert.Equal(t, []string{"Joji", "Crispin2"}, voiceNames(page[0]), "Ultimate's dub, not the TV series'")
		assert.Equal(t, "Supporting", page[1].Role)
		assert.Equal(t, []string{"Joji"}, voiceNames(page[1]), "no per-anime row: the shared row's cast")
	})

	t.Run("the full list goes through the links too", func(t *testing.T) {
		all, err := repo.FindAnimeCharacterAndStaffByAnimeId(ctx, ova)
		require.NoError(t, err)
		assert.Equal(t, []string{"Alucard", "Integra"}, names(all))
		assert.Equal(t, []string{"Joji", "Crispin2"}, voiceNames(all[0]))
	})
}

func TestAnimeCastLegacyFallback(t *testing.T) {
	database := testdb.Open(t)
	repo := link.NewAnimeCharacterStaffLinkRepository(database)
	ctx := context.Background()
	w := newWorld(t, database.DB)

	va := w.staff("Mayumi", "Tanaka", "Japanese")
	unsynced := w.anime("Links not synced yet", "")
	luffy := w.character(unsynced, "Luffy", "Main")
	zoro := w.character(unsynced, "Zoro", "Supporting")
	w.voices(luffy, va)
	w.voices(zoro, va)

	t.Run("an anime with no link rows reads anime_character.anime_id", func(t *testing.T) {
		page, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, unsynced, link.RoleAll, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 2, total)
		assert.Equal(t, []string{"Luffy", "Zoro"}, names(page))
		assert.Equal(t, []string{"Main", "Supporting"}, roles(page))
		assert.Equal(t, []string{"Mayumi"}, voiceNames(page[0]))

		main, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, unsynced, link.RoleMain, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 1, total)
		assert.Equal(t, []string{"Luffy"}, names(main))

		all, err := repo.FindAnimeCharacterAndStaffByAnimeId(ctx, unsynced)
		require.NoError(t, err)
		assert.Equal(t, []string{"Luffy", "Zoro"}, names(all))
	})

	t.Run("once any link arrives, the links alone are the cast", func(t *testing.T) {
		// Zoro resolved to a shared row elsewhere; the anime now links that.
		// The legacy per-anime Zoro row must not appear beside it.
		other := w.anime("Where Zoro was first seen", "")
		sharedZoro := w.character(other, "Zoro", "Main")
		w.voices(sharedZoro, va)
		w.inAnime(unsynced, luffy, "Luffy", "Main")
		w.inAnime(unsynced, sharedZoro, "Zoro", "Supporting")

		page, total, err := repo.FindAnimeCharacterPageByAnimeId(ctx, unsynced, link.RoleAll, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 2, total)
		assert.Equal(t, []string{"Luffy", "Zoro"}, names(page))
		assert.Equal(t, sharedZoro, page[1].ID)
		assert.Equal(t, "Supporting", page[1].Role)
	})
}

func TestFindCharacterPageByWorkId(t *testing.T) {
	database := testdb.Open(t)
	repo := link.NewAnimeCharacterStaffLinkRepository(database)
	ctx := context.Background()
	w := newWorld(t, database.DB)

	manga := w.work("Hellsing (manga)")
	tv := w.anime("Hellsing", "")

	// Shared with the anime, and voiced there -- but not in the manga.
	alucard := w.character(tv, "Alucard", "Main")
	w.voices(alucard, w.staff("Joji", "Nakata", "Japanese"))
	w.inWork(manga, alucard, "Alucard", "Main")
	// Seen only in the manga: no anime, no voice actor.
	integra := w.character("", "Integra", "Main")
	w.inWork(manga, integra, "Integra", "Main")
	walter := w.character("", "Walter", "Supporting")
	w.inWork(manga, walter, "Walter", "Supporting")
	// Linked to the anime only: not in the work.
	w.inAnime(tv, w.character("", "Anderson", "Main"), "Anderson", "Main")

	t.Run("lists characters nobody voices, without voice actors", func(t *testing.T) {
		page, total, err := repo.FindCharacterPageByWorkId(ctx, manga, link.RoleAll, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 3, total)
		assert.Equal(t, []string{"Alucard", "Integra", "Walter"}, names(page))
		assert.Equal(t, []string{"Main", "Main", "Supporting"}, roles(page))
		for _, e := range page {
			assert.NotNil(t, e.VoiceActors)
			assert.Empty(t, e.VoiceActors, "a work has no voice actors, even for a character voiced in an anime")
		}
	})

	t.Run("filters by the work's role and pages with a total", func(t *testing.T) {
		main, total, err := repo.FindCharacterPageByWorkId(ctx, manga, link.RoleMain, 0, 1)
		require.NoError(t, err)
		assert.EqualValues(t, 2, total)
		assert.Equal(t, []string{"Alucard"}, names(main))

		rest, total, err := repo.FindCharacterPageByWorkId(ctx, manga, link.RoleMain, 1, 1)
		require.NoError(t, err)
		assert.EqualValues(t, 2, total)
		assert.Equal(t, []string{"Integra"}, names(rest))

		minor, total, err := repo.FindCharacterPageByWorkId(ctx, manga, link.RoleMinor, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 0, total)
		assert.Empty(t, minor)
	})

	t.Run("a work with no characters is an empty page", func(t *testing.T) {
		page, total, err := repo.FindCharacterPageByWorkId(ctx, w.work("Unscraped"), link.RoleAll, 0, 10)
		require.NoError(t, err)
		assert.EqualValues(t, 0, total)
		assert.Empty(t, page)
	})
}

func TestFindCharactersByStaffIdAcrossTitles(t *testing.T) {
	database := testdb.Open(t)
	repo := link.NewAnimeCharacterStaffLinkRepository(database)
	ctx := context.Background()
	w := newWorld(t, database.DB)

	va := w.staff("Joji", "Nakata", "Japanese")
	tv := w.anime("Hellsing", "2001-10-10")
	ova := w.anime("Hellsing Ultimate", "2006-02-10")
	film := w.anime("Hellsing film", "2010-01-01")

	// The shared row is Hellsing's per-anime row and is linked to both anime.
	// Its credit is still the one anime it was voiced in, with that link's role.
	alucard := w.character(tv, "Alucard", "Supporting")
	w.voices(alucard, va)
	w.inAnime(tv, alucard, "Alucard", "Main")
	w.inAnime(ova, alucard, "Alucard", "Main")

	// A shared row with no anime of its own (first seen in a manga), voiced
	// and linked to two anime: one credit per anime.
	anderson := w.character("", "Anderson", "Main")
	w.voices(anderson, va)
	w.inAnime(ova, anderson, "Anderson", "Supporting")
	w.inAnime(film, anderson, "Anderson", "Main")

	credits, err := repo.FindCharactersByStaffId(ctx, va)
	require.NoError(t, err)

	type credit struct{ name, anime, role string }
	got := make([]credit, len(credits))
	for i, c := range credits {
		got[i] = credit{c.Name, c.AnimeID, c.Role}
	}
	assert.Equal(t, []credit{
		{"Anderson", film, "Main"},
		{"Anderson", ova, "Supporting"},
		{"Alucard", tv, "Main"},
	}, got, "newest anime first")
}
