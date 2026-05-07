package posts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	sq "github.com/Masterminds/squirrel"

	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
	"github.com/nikpivkin/roasti-app-backend/internal/x/sqlutil"
)

const postsTable = "posts"

var postSelectColumns = []string{
	"posts.id",
	"posts.author_id",
	"posts.title",
	"posts.text",
	"posts.images",
	"posts.recipe_id",
	"CASE WHEN posts.recipe_id IS NULL THEN NULL WHEN recipes.id IS NOT NULL THEN 'available' ELSE 'unavailable' END",
	"posts.created_at",
	"posts.updated_at",
	"users.username",
	"users.name",
	"users.avatar_id",
	"(SELECT COUNT(*) FROM comments WHERE comments.target_id = posts.id AND comments.target_type = 'post' AND comments.deleted_at IS NULL)",
}

type Repository struct {
	db     *sql.DB
	runner sq.StdSqlCtx
	psql   sq.StatementBuilderType
}

func NewRepository(db *sql.DB, runner sq.StdSqlCtx) *Repository {
	return &Repository{
		db:     db,
		runner: runner,
		psql:   sq.StatementBuilder.PlaceholderFormat(sq.Dollar).RunWith(runner),
	}
}

func (r *Repository) Create(ctx context.Context, post models.Post) error {
	var imagesJSON *string
	if post.Images != nil && len(*post.Images) > 0 {
		b, err := json.Marshal(*post.Images)
		if err != nil {
			return fmt.Errorf("marshal images: %w", err)
		}
		s := string(b)
		imagesJSON = &s
	}

	var recipeID *string
	if post.Recipe != nil {
		recipeID = &post.Recipe.Id
	}

	_, err := r.psql.Insert(postsTable).
		Columns("id", "author_id", "title", "text", "images", "recipe_id", "created_at", "updated_at").
		Values(post.Id, post.Author.Id, post.Title, post.Text, imagesJSON, recipeID, post.CreatedAt, post.UpdatedAt).
		RunWith(r.runner).
		ExecContext(ctx)
	return err
}

func (r *Repository) GetByID(ctx context.Context, postID string) (models.Post, error) {
	row := r.psql.
		Select(postSelectColumns...).
		From(postsTable).
		Join("users ON users.id = posts.author_id").
		LeftJoin("recipes ON recipes.id = posts.recipe_id AND recipes.public = 1").
		Where(sq.Eq{"posts.id": postID}).
		Limit(1).
		RunWith(r.runner).
		QueryRowContext(ctx)

	return scanPost(row)
}

func (r *Repository) List(ctx context.Context, params ListPostsParams) ([]models.Post, int, error) {
	pag := params.Pagination()

	q := r.psql.
		Select(postSelectColumns...).
		From(postsTable).
		Join("users ON users.id = posts.author_id").
		LeftJoin("recipes ON recipes.id = posts.recipe_id AND recipes.public = 1").
		OrderBy("posts.created_at DESC, posts.id DESC").
		Limit(uint64(pag.GetLimit())).
		Offset(uint64(pag.Offset()))

	if params.AuthorID != nil {
		q = q.Where(sq.Eq{"posts.author_id": *params.AuthorID})
	}

	rows, err := q.RunWith(r.runner).QueryContext(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var postList []models.Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, err
		}
		postList = append(postList, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	if len(postList) == 0 {
		return postList, 0, nil
	}

	countQ := r.psql.Select("COUNT(*)").From(postsTable)
	if params.AuthorID != nil {
		countQ = countQ.Where(sq.Eq{"author_id": *params.AuthorID})
	}
	var total int
	if err := countQ.RunWith(r.runner).QueryRowContext(ctx).Scan(&total); err != nil {
		return nil, 0, err
	}

	return postList, total, nil
}

func (r *Repository) Update(ctx context.Context, postID string, title string, text *string, images *[]string, recipeID *string) error {
	var imagesJSON *string
	if images != nil {
		b, err := json.Marshal(*images)
		if err != nil {
			return fmt.Errorf("marshal images: %w", err)
		}
		s := string(b)
		imagesJSON = &s
	}

	_, err := r.psql.Update(postsTable).
		Set("title", title).
		Set("text", text).
		Set("images", imagesJSON).
		Set("recipe_id", recipeID).
		Set("updated_at", sq.Expr("datetime('now')")).
		Where(sq.Eq{"id": postID}).
		RunWith(r.runner).
		ExecContext(ctx)
	return err
}

func (r *Repository) Delete(ctx context.Context, postID string) error {
	_, err := r.psql.Delete(postsTable).
		Where(sq.Eq{"id": postID}).
		RunWith(r.runner).
		ExecContext(ctx)
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanPost(s scanner) (models.Post, error) {
	var (
		post                       models.Post
		text, imagesJSON, recipeID sql.NullString
		recipeStatus               sql.NullString
		name, avatarID             sql.NullString
		authorUsername             string
	)

	err := s.Scan(
		&post.Id, &post.Author.Id, &post.Title, &text, &imagesJSON, &recipeID, &recipeStatus,
		&post.CreatedAt, &post.UpdatedAt,
		&authorUsername, &name, &avatarID,
		&post.CommentsCount,
	)
	if err != nil {
		return models.Post{}, err
	}

	post.Author = sqlutil.BuildUserPreview(post.Author.Id, authorUsername, name, avatarID)

	if text.Valid {
		post.Text = &text.String
	}

	if imagesJSON.Valid {
		var images []string
		if err := json.Unmarshal([]byte(imagesJSON.String), &images); err != nil {
			return models.Post{}, fmt.Errorf("unmarshal images: %w", err)
		}
		post.Images = &images
	}

	if recipeID.Valid {
		post.Recipe = &models.PostRecipeRef{
			Id:     recipeID.String,
			Status: models.PostRecipeRefStatus(recipeStatus.String),
		}
	}

	return post, nil
}
