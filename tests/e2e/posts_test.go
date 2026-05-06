package e2e

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
	"github.com/nikpivkin/roasti-app-backend/tests/client"
)

var defaultPostPayload = models.CreatePostRequest{
	Text: new("My first post"),
}

func createPost(t *testing.T, c *authenticatedClient, payload models.CreatePostRequest) *models.Post {
	t.Helper()
	resp, err := c.CreatePostWithResponse(t.Context(), payload)
	require.NoError(t, err)
	require.Equal(t, 201, resp.StatusCode())
	return resp.JSON201
}

func TestCreatePost(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("happy path - text only", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.CreatePostWithResponse(t.Context(), defaultPostPayload)
		require.NoError(t, err)
		assert.Equal(t, 201, resp.StatusCode())

		post := resp.JSON201
		assert.NotEmpty(t, post.Id)
		assert.Equal(t, *defaultPostPayload.Text, *post.Text)
		assert.Equal(t, c.Username, post.Author.Username)
		assert.Zero(t, post.Rating)
		assert.Equal(t, models.VoteDirectionNone, post.UserVote)
		assert.Empty(t, post.Comments)
	})

	t.Run("happy path - images only", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		images := []string{"img-1", "img-2"}
		resp, err := c.CreatePostWithResponse(t.Context(), models.CreatePostRequest{Images: &images})
		require.NoError(t, err)
		assert.Equal(t, 201, resp.StatusCode())
		require.NotNil(t, resp.JSON201.Images)
		assert.Equal(t, images, *resp.JSON201.Images)
	})

	t.Run("empty post returns 422", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.CreatePostWithResponse(t.Context(), models.CreatePostRequest{})
		require.NoError(t, err)
		assert.Equal(t, 422, resp.StatusCode())
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		c := newTestClient(t, srv)
		resp, err := c.CreatePostWithResponse(t.Context(), defaultPostPayload)
		require.NoError(t, err)
		assert.Equal(t, 401, resp.StatusCode())
	})
}

func TestGetPost(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("returns post by id", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		resp, err := c.GetPostWithResponse(t.Context(), created.Id)
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Equal(t, created.Id, resp.JSON200.Id)
		assert.Equal(t, *defaultPostPayload.Text, *resp.JSON200.Text)
		assert.Equal(t, c.Username, resp.JSON200.Author.Username)
	})

	t.Run("populates zero rating and no user_vote", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		resp, err := c.GetPostWithResponse(t.Context(), created.Id)
		require.NoError(t, err)
		assert.Zero(t, resp.JSON200.Rating)
		assert.Equal(t, models.VoteDirectionNone, resp.JSON200.UserVote)
	})

	t.Run("non-existent post returns 404", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.GetPostWithResponse(t.Context(), "non-existent-id")
		require.NoError(t, err)
		assert.Equal(t, 404, resp.StatusCode())
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		unauth := newTestClient(t, srv)
		resp, err := unauth.GetPostWithResponse(t.Context(), created.Id)
		require.NoError(t, err)
		assert.Equal(t, 401, resp.StatusCode())
	})
}

func TestListPosts(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("returns empty list", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.ListPostsWithResponse(t.Context(), &client.ListPostsParams{})
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Empty(t, resp.JSON200.Items)
	})

	t.Run("returns created posts", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		createPost(t, c, defaultPostPayload)

		resp, err := c.ListPostsWithResponse(t.Context(), &client.ListPostsParams{})
		require.NoError(t, err)
		require.Len(t, resp.JSON200.Items, 1)
		assert.Equal(t, *defaultPostPayload.Text, *resp.JSON200.Items[0].Text)
		assert.Equal(t, c.Username, resp.JSON200.Items[0].Author.Username)
	})

	t.Run("filters by author_id", func(t *testing.T) {
		c1 := newAuthenticatedTestClient(t, srv)
		c2 := newAuthenticatedTestClient(t, srv)
		createPost(t, c1, defaultPostPayload)
		createPost(t, c2, defaultPostPayload)

		resp, err := c1.ListPostsWithResponse(t.Context(), &client.ListPostsParams{AuthorId: &c1.ID})
		require.NoError(t, err)
		require.Len(t, resp.JSON200.Items, 1)
		assert.Equal(t, c1.Username, resp.JSON200.Items[0].Author.Username)
	})

	t.Run("respects pagination", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		for range 3 {
			createPost(t, c, defaultPostPayload)
		}

		limit := int32(2)
		resp, err := c.ListPostsWithResponse(t.Context(), &client.ListPostsParams{Limit: &limit, AuthorId: &c.ID})
		require.NoError(t, err)
		assert.Len(t, resp.JSON200.Items, 2)
		assert.Equal(t, int32(2), resp.JSON200.Pagination.LastPage)
	})
}

func TestUpdatePost(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("author can update own post", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		updated := new("Updated text")
		resp, err := c.UpdatePostWithResponse(t.Context(), created.Id, models.UpdatePostRequest{Text: updated})
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Equal(t, *updated, *resp.JSON200.Text)
		assert.Equal(t, created.Id, resp.JSON200.Id)
	})

	t.Run("non-author cannot update", func(t *testing.T) {
		c1 := newAuthenticatedTestClient(t, srv)
		c2 := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c1, defaultPostPayload)

		resp, err := c2.UpdatePostWithResponse(t.Context(), created.Id, models.UpdatePostRequest{Text: new("hijack")})
		require.NoError(t, err)
		assert.Equal(t, 403, resp.StatusCode())
	})

	t.Run("non-existent post returns 404", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.UpdatePostWithResponse(t.Context(), "non-existent-id", models.UpdatePostRequest{Text: new("x")})
		require.NoError(t, err)
		assert.Equal(t, 404, resp.StatusCode())
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		unauth := newTestClient(t, srv)
		resp, err := unauth.UpdatePostWithResponse(t.Context(), created.Id, models.UpdatePostRequest{Text: new("x")})
		require.NoError(t, err)
		assert.Equal(t, 401, resp.StatusCode())
	})
}

func TestDeletePost(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("author can delete own post", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		resp, err := c.DeletePostWithResponse(t.Context(), created.Id)
		require.NoError(t, err)
		assert.Equal(t, 204, resp.StatusCode())
	})

	t.Run("deleted post no longer appears in list", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		_, err := c.DeletePostWithResponse(t.Context(), created.Id)
		require.NoError(t, err)

		resp, err := c.ListPostsWithResponse(t.Context(), &client.ListPostsParams{})
		require.NoError(t, err)
		assert.Empty(t, resp.JSON200.Items)
	})

	t.Run("non-author delete returns 403", func(t *testing.T) {
		c1 := newAuthenticatedTestClient(t, srv)
		c2 := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c1, defaultPostPayload)

		resp, err := c2.DeletePostWithResponse(t.Context(), created.Id)
		require.NoError(t, err)
		assert.Equal(t, 403, resp.StatusCode())
	})

	t.Run("non-existent post returns 204", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.DeletePostWithResponse(t.Context(), "non-existent-id")
		require.NoError(t, err)
		assert.Equal(t, 204, resp.StatusCode())
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		created := createPost(t, c, defaultPostPayload)

		unauth := newTestClient(t, srv)
		resp, err := unauth.DeletePostWithResponse(t.Context(), created.Id)
		require.NoError(t, err)
		assert.Equal(t, 401, resp.StatusCode())
	})
}

func TestPutPostVote(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("upvote increases rating", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		voter := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		resp, err := voter.PutPostVoteWithResponse(t.Context(), post.Id, client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeUp})
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Equal(t, int32(1), resp.JSON200.Rating)
		assert.Equal(t, models.VoteDirectionUp, resp.JSON200.UserVote)
	})

	t.Run("downvote decreases rating", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		voter := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		resp, err := voter.PutPostVoteWithResponse(t.Context(), post.Id, client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeDown})
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Equal(t, int32(-1), resp.JSON200.Rating)
		assert.Equal(t, models.VoteDirectionDown, resp.JSON200.UserVote)
	})

	t.Run("changing vote replaces previous", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		voter := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		_, err := voter.PutPostVoteWithResponse(t.Context(), post.Id, client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeUp})
		require.NoError(t, err)

		resp, err := voter.PutPostVoteWithResponse(t.Context(), post.Id, client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeDown})
		require.NoError(t, err)
		assert.Equal(t, int32(-1), resp.JSON200.Rating)
	})

	t.Run("user_vote reflects in get post", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		voter := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		_, err := voter.PutPostVoteWithResponse(t.Context(), post.Id, client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeUp})
		require.NoError(t, err)

		resp, err := voter.GetPostWithResponse(t.Context(), post.Id)
		require.NoError(t, err)
		assert.Equal(t, int32(1), resp.JSON200.Rating)
		assert.Equal(t, models.VoteDirectionUp, resp.JSON200.UserVote)
	})

	t.Run("non-existent post returns 404", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.PutPostVoteWithResponse(t.Context(), "non-existent-id", client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeUp})
		require.NoError(t, err)
		assert.Equal(t, 404, resp.StatusCode())
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		unauth := newTestClient(t, srv)
		resp, err := unauth.PutPostVoteWithResponse(t.Context(), post.Id, client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeUp})
		require.NoError(t, err)
		assert.Equal(t, 401, resp.StatusCode())
	})
}

func TestDeletePostVote(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("removes vote and resets rating", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		voter := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		_, err := voter.PutPostVoteWithResponse(t.Context(), post.Id, client.PutPostVoteJSONRequestBody{Type: models.PostVoteTypeUp})
		require.NoError(t, err)

		resp, err := voter.DeletePostVoteWithResponse(t.Context(), post.Id)
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Equal(t, int32(0), resp.JSON200.Rating)
		assert.Equal(t, models.VoteDirectionNone, resp.JSON200.UserVote)
	})

	t.Run("delete with no prior vote returns 200", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		voter := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		resp, err := voter.DeletePostVoteWithResponse(t.Context(), post.Id)
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Equal(t, int32(0), resp.JSON200.Rating)
	})

	t.Run("non-existent post returns 404", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.DeletePostVoteWithResponse(t.Context(), "non-existent-id")
		require.NoError(t, err)
		assert.Equal(t, 404, resp.StatusCode())
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		author := newAuthenticatedTestClient(t, srv)
		post := createPost(t, author, defaultPostPayload)

		unauth := newTestClient(t, srv)
		resp, err := unauth.DeletePostVoteWithResponse(t.Context(), post.Id)
		require.NoError(t, err)
		assert.Equal(t, 401, resp.StatusCode())
	})
}

func TestCreatePostComment(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("author can comment on own post", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		post := createPost(t, c, defaultPostPayload)

		resp, err := c.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{Text: "nice post"})
		require.NoError(t, err)
		assert.Equal(t, 201, resp.StatusCode())
		assert.Equal(t, "nice post", resp.JSON201.Text)
		assert.Equal(t, c.Username, resp.JSON201.Author.Username)
		assert.NotEmpty(t, resp.JSON201.Id)
	})

	t.Run("another user can comment", func(t *testing.T) {
		c1 := newAuthenticatedTestClient(t, srv)
		c2 := newAuthenticatedTestClient(t, srv)
		post := createPost(t, c1, defaultPostPayload)

		resp, err := c2.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{Text: "great!"})
		require.NoError(t, err)
		assert.Equal(t, 201, resp.StatusCode())
		assert.Equal(t, c2.Username, resp.JSON201.Author.Username)
	})

	t.Run("reply has parent_id set", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		post := createPost(t, c, defaultPostPayload)

		parentResp, err := c.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{Text: "root"})
		require.NoError(t, err)
		require.Equal(t, 201, parentResp.StatusCode())

		parentID := parentResp.JSON201.Id
		replyResp, err := c.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{
			Text:     "reply",
			ParentId: &parentID,
		})
		require.NoError(t, err)
		require.Equal(t, 201, replyResp.StatusCode())
		require.NotNil(t, replyResp.JSON201.ParentId)
		assert.Equal(t, parentID, *replyResp.JSON201.ParentId)
	})

	t.Run("non-existent post returns 404", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.CreatePostCommentWithResponse(t.Context(), "non-existent-id", models.CreateCommentRequest{Text: "hi"})
		require.NoError(t, err)
		assert.Equal(t, 404, resp.StatusCode())
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		post := createPost(t, c, defaultPostPayload)

		unauth := newTestClient(t, srv)
		resp, err := unauth.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{Text: "hi"})
		require.NoError(t, err)
		assert.Equal(t, 401, resp.StatusCode())
	})
}

func TestListPostComments(t *testing.T) {
	srv := setupTestServer(t)

	t.Run("returns empty page when no comments", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		post := createPost(t, c, defaultPostPayload)

		resp, err := c.ListPostCommentsWithResponse(t.Context(), post.Id, &client.ListPostCommentsParams{})
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode())
		assert.Empty(t, resp.JSON200.Items)
		assert.Equal(t, int32(0), resp.JSON200.Pagination.ItemsCount)
	})

	t.Run("returns root comments with replies", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		post := createPost(t, c, defaultPostPayload)

		rootResp, err := c.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{Text: "root"})
		require.NoError(t, err)
		require.Equal(t, 201, rootResp.StatusCode())

		_, err = c.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{
			Text:     "reply",
			ParentId: &rootResp.JSON201.Id,
		})
		require.NoError(t, err)

		resp, err := c.ListPostCommentsWithResponse(t.Context(), post.Id, &client.ListPostCommentsParams{})
		require.NoError(t, err)
		require.Len(t, resp.JSON200.Items, 1)
		assert.Equal(t, "root", resp.JSON200.Items[0].Text)
		require.Len(t, resp.JSON200.Items[0].Replies, 1)
		assert.Equal(t, "reply", resp.JSON200.Items[0].Replies[0].Text)
	})

	t.Run("respects pagination", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		post := createPost(t, c, defaultPostPayload)

		for i := range 3 {
			_, err := c.CreatePostCommentWithResponse(t.Context(), post.Id, models.CreateCommentRequest{
				Text: fmt.Sprintf("comment %d", i),
			})
			require.NoError(t, err)
		}

		limit := int32(2)
		resp, err := c.ListPostCommentsWithResponse(t.Context(), post.Id, &client.ListPostCommentsParams{Limit: &limit})
		require.NoError(t, err)
		assert.Len(t, resp.JSON200.Items, 2)
		assert.Equal(t, int32(2), resp.JSON200.Pagination.LastPage)
	})

	t.Run("post not found returns 404", func(t *testing.T) {
		c := newAuthenticatedTestClient(t, srv)
		resp, err := c.ListPostCommentsWithResponse(t.Context(), "non-existent", &client.ListPostCommentsParams{})
		require.NoError(t, err)
		assert.Equal(t, 404, resp.StatusCode())
	})
}
