package posts_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
	"github.com/nikpivkin/roasti-app-backend/internal/posts"
	"github.com/nikpivkin/roasti-app-backend/internal/recipes"
	"github.com/nikpivkin/roasti-app-backend/internal/testutil"
)

func setupPostRepo(t *testing.T) (*posts.Repository, *sql.DB) {
	t.Helper()
	database := testutil.SetupTestDB(t)
	testutil.CreateTestUser(t, database, "user-1")
	testutil.CreateTestUser(t, database, "user-2")
	return posts.NewRepository(database, database), database
}

func TestPostRepository_Create(t *testing.T) {
	t.Run("text only", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		p := testutil.CreateTestPost(t, repo, "post-1", "user-1")

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		assert.Equal(t, p.Id, got.Id)
		assert.Equal(t, *p.Text, *got.Text)
		assert.Equal(t, "user-1", got.Author.Id)
		assert.Equal(t, "user-1", got.Author.Username)
		assert.Nil(t, got.Images)
		assert.Nil(t, got.Recipe)
		assert.Equal(t, int32(0), got.CommentsCount)
	})

	t.Run("with images", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		images := []string{"img-1", "img-2"}
		p := models.Post{
			Id:        "post-1",
			Author:    models.UserPreview{Id: "user-1"},
			Images:    &images,
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		require.NoError(t, repo.Create(t.Context(), p))

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		require.NotNil(t, got.Images)
		assert.Equal(t, images, *got.Images)
	})

	t.Run("with recipe - unavailable when recipe does not exist", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		p := models.Post{
			Id:        "post-1",
			Author:    models.UserPreview{Id: "user-1"},
			Text:      new("post with recipe"),
			Recipe:    &models.PostRecipeRef{Id: "recipe-1"},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		require.NoError(t, repo.Create(t.Context(), p))

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		require.NotNil(t, got.Recipe)
		assert.Equal(t, "recipe-1", got.Recipe.Id)
		assert.Equal(t, models.Unavailable, got.Recipe.Status)
	})

	t.Run("with recipe - unavailable when recipe is private", func(t *testing.T) {
		repo, db := setupPostRepo(t)
		recipeRepo := recipes.NewRepository(db, db)
		recipe := testutil.CreateTestRecipe(t, recipeRepo, "recipe-1", "user-1")
		recipe.Public = false
		require.NoError(t, recipeRepo.UpsertRecipe(t.Context(), recipe))

		p := models.Post{
			Id:        "post-1",
			Author:    models.UserPreview{Id: "user-1"},
			Text:      new("post with recipe"),
			Recipe:    &models.PostRecipeRef{Id: recipe.Id},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		require.NoError(t, repo.Create(t.Context(), p))

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		assert.Equal(t, models.Unavailable, got.Recipe.Status)
	})

	t.Run("with recipe - available when recipe is public", func(t *testing.T) {
		repo, db := setupPostRepo(t)
		recipeRepo := recipes.NewRepository(db, db)
		recipe := testutil.CreateTestRecipe(t, recipeRepo, "recipe-1", "user-1")

		p := models.Post{
			Id:        "post-1",
			Author:    models.UserPreview{Id: "user-1"},
			Text:      new("post with recipe"),
			Recipe:    &models.PostRecipeRef{Id: recipe.Id},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		require.NoError(t, repo.Create(t.Context(), p))

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		assert.Equal(t, models.Available, got.Recipe.Status)
	})
}

func TestPostRepository_CommentsCount(t *testing.T) {
	t.Run("reflects comment count", func(t *testing.T) {
		repo, db := setupPostRepo(t)
		p := testutil.CreateTestPost(t, repo, "post-1", "user-1")
		testutil.CreateTestPostComment(t, db, "comment-1", p.Id, "user-1", "great post")
		testutil.CreateTestPostComment(t, db, "comment-2", p.Id, "user-1", "really great")

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		assert.Equal(t, int32(2), got.CommentsCount)
	})
}

func TestPostRepository_GetByID(t *testing.T) {
	t.Run("returns post with author info", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		p := testutil.CreateTestPost(t, repo, "post-1", "user-1")

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		assert.Equal(t, p.Id, got.Id)
		assert.Equal(t, "user-1", got.Author.Id)
		assert.Equal(t, "user-1", got.Author.Username)
	})

	t.Run("not found returns sql.ErrNoRows", func(t *testing.T) {
		repo, _ := setupPostRepo(t)

		_, err := repo.GetByID(t.Context(), "non-existent")
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})
}

func TestPostRepository_Update(t *testing.T) {
	t.Run("updates text", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		p := testutil.CreateTestPost(t, repo, "post-1", "user-1")

		require.NoError(t, repo.Update(t.Context(), p.Id, "Updated title", new("updated text"), nil, nil))

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		assert.Equal(t, "updated text", *got.Text)
	})

	t.Run("updates images", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		p := testutil.CreateTestPost(t, repo, "post-1", "user-1")

		images := []string{"img-1", "img-2"}
		require.NoError(t, repo.Update(t.Context(), p.Id, "Updated title", nil, &images, nil))

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		require.NotNil(t, got.Images)
		assert.Equal(t, images, *got.Images)
	})

	t.Run("clears recipe when set to nil", func(t *testing.T) {
		repo, db := setupPostRepo(t)
		recipeRepo := recipes.NewRepository(db, db)
		recipe := testutil.CreateTestRecipe(t, recipeRepo, "recipe-1", "user-1")

		p := models.Post{
			Id:        "post-1",
			Author:    models.UserPreview{Id: "user-1"},
			Title:     "Test post",
			Text:      new("with recipe"),
			Recipe:    &models.PostRecipeRef{Id: recipe.Id},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		require.NoError(t, repo.Create(t.Context(), p))

		require.NoError(t, repo.Update(t.Context(), p.Id, "Updated title", new("no recipe"), nil, nil))

		got, err := repo.GetByID(t.Context(), p.Id)
		require.NoError(t, err)
		assert.Nil(t, got.Recipe)
	})
}

func TestPostRepository_Delete(t *testing.T) {
	t.Run("deletes existing post", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		p := testutil.CreateTestPost(t, repo, "post-1", "user-1")

		require.NoError(t, repo.Delete(t.Context(), p.Id))

		_, err := repo.GetByID(t.Context(), p.Id)
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("no error on non-existent post", func(t *testing.T) {
		repo, _ := setupPostRepo(t)

		assert.NoError(t, repo.Delete(t.Context(), "non-existent"))
	})
}

func TestPostRepository_List(t *testing.T) {
	t.Run("returns posts with author info", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		testutil.CreateTestPost(t, repo, "post-1", "user-1")

		result, total, err := repo.List(t.Context(), posts.ListPostsParams{Page: new(int32(1)), Limit: new(int32(20))})
		require.NoError(t, err)
		assert.Equal(t, 1, total)
		require.Len(t, result, 1)
		assert.Equal(t, "user-1", result[0].Author.Id)
		assert.Equal(t, "user-1", result[0].Author.Username)
	})

	t.Run("returns empty comments slice", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		testutil.CreateTestPost(t, repo, "post-1", "user-1")

		result, _, err := repo.List(t.Context(), posts.ListPostsParams{Page: new(int32(1)), Limit: new(int32(20))})
		require.NoError(t, err)
		assert.Equal(t, int32(0), result[0].CommentsCount)
	})

	t.Run("returns posts in descending order by created_at", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		testutil.CreateTestPost(t, repo, "post-1", "user-1")
		testutil.CreateTestPost(t, repo, "post-2", "user-1")

		result, _, err := repo.List(t.Context(), posts.ListPostsParams{Page: new(int32(1)), Limit: new(int32(20))})
		require.NoError(t, err)
		require.Len(t, result, 2)
		assert.Equal(t, "post-2", result[0].Id)
		assert.Equal(t, "post-1", result[1].Id)
	})

	t.Run("filters by author_id", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		testutil.CreateTestPost(t, repo, "post-1", "user-1")
		testutil.CreateTestPost(t, repo, "post-2", "user-2")

		result, total, err := repo.List(t.Context(), posts.ListPostsParams{
			AuthorID: new("user-1"),
			Page:     new(int32(1)),
			Limit:    new(int32(20)),
		})
		require.NoError(t, err)
		assert.Equal(t, 1, total)
		require.Len(t, result, 1)
		assert.Equal(t, "user-1", result[0].Author.Id)
	})

	t.Run("respects pagination", func(t *testing.T) {
		repo, _ := setupPostRepo(t)
		testutil.CreateTestPost(t, repo, "post-1", "user-1")
		testutil.CreateTestPost(t, repo, "post-2", "user-1")
		testutil.CreateTestPost(t, repo, "post-3", "user-1")

		page1, total, err := repo.List(t.Context(), posts.ListPostsParams{Page: new(int32(1)), Limit: new(int32(2))})
		require.NoError(t, err)
		assert.Equal(t, 3, total)
		assert.Len(t, page1, 2)

		page2, _, err := repo.List(t.Context(), posts.ListPostsParams{Page: new(int32(2)), Limit: new(int32(2))})
		require.NoError(t, err)
		assert.Len(t, page2, 1)
	})

	t.Run("returns empty when no posts", func(t *testing.T) {
		repo, _ := setupPostRepo(t)

		result, total, err := repo.List(t.Context(), posts.ListPostsParams{Page: new(int32(1)), Limit: new(int32(20))})
		require.NoError(t, err)
		assert.Equal(t, 0, total)
		assert.Empty(t, result)
	})
}
