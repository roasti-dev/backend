package posts

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
	"github.com/nikpivkin/roasti-app-backend/internal/events"
	"github.com/nikpivkin/roasti-app-backend/internal/votes"
	"github.com/nikpivkin/roasti-app-backend/internal/x/id"
)

type postRepository interface {
	Create(ctx context.Context, post models.Post) error
	GetByID(ctx context.Context, postID string) (models.Post, error)
	List(ctx context.Context, params ListPostsParams) ([]models.Post, int, error)
	Update(ctx context.Context, postID string, text *string, images *[]string, recipeID *string) error
	Delete(ctx context.Context, postID string) error
}

type commentService interface {
	Create(ctx context.Context, userID, targetID, targetType, text string, parentID *string) (models.Comment, error)
	List(ctx context.Context, targetID string, pag models.PaginationParams) (models.GenericPage[models.CommentThread], error)
}

type uploader interface {
	Confirm(ctx context.Context, fileID string) error
}

type eventPublisher interface {
	Publish(e events.Event)
}

type voteService interface {
	Put(ctx context.Context, userID, targetID string, targetType models.VoteTargetType, voteType string) error
	Delete(ctx context.Context, userID, targetID string, targetType models.VoteTargetType) error
}

type voteEnricher interface {
	EnrichOne(ctx context.Context, userID string, item votes.Voteable) error
	EnrichMany(ctx context.Context, userID string, items []votes.Voteable) error
}

type Service struct {
	logger         *slog.Logger
	repo           postRepository
	uploader       uploader
	publisher      eventPublisher
	commentService commentService
	voteService    voteService
	voteEnricher   voteEnricher
}

func NewService(repo postRepository, uploader uploader, publisher eventPublisher, commentService commentService, voteService voteService, voteEnricher voteEnricher) *Service {
	return &Service{
		logger:         slog.Default(),
		repo:           repo,
		uploader:       uploader,
		publisher:      publisher,
		commentService: commentService,
		voteService:    voteService,
		voteEnricher:   voteEnricher,
	}
}

func (s *Service) CreatePost(ctx context.Context, userID string, req models.CreatePostRequest) (models.Post, error) {
	if err := validatePostRequest(req); err != nil {
		return models.Post{}, err
	}
	now := time.Now().UTC()
	post := models.Post{
		Id:        id.NewID(),
		Author:    models.UserPreview{Id: userID},
		Text:      req.Text,
		Images:    req.Images,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if req.RecipeId != nil {
		post.Recipe = &models.PostRecipeRef{Id: *req.RecipeId}
	}

	if err := s.repo.Create(ctx, post); err != nil {
		return models.Post{}, err
	}
	created, err := s.getPost(ctx, post.Id, userID)
	if err != nil {
		return models.Post{}, err
	}
	s.confirmImages(ctx, created)
	return created, nil
}

func (s *Service) GetPost(ctx context.Context, userID, postID string) (models.Post, error) {
	post, err := s.getPost(ctx, postID, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Post{}, ErrNotFound
		}
		return models.Post{}, err
	}
	return post, nil
}

func (s *Service) ListPosts(ctx context.Context, userID string, params ListPostsParams) (models.GenericPage[models.Post], error) {
	pag := params.Pagination()
	postList, total, err := s.repo.List(ctx, params)
	if err != nil {
		return models.GenericPage[models.Post]{}, err
	}

	if len(postList) > 0 {
		voteables := make([]votes.Voteable, len(postList))
		for i := range postList {
			voteables[i] = &postList[i]
		}
		if err := s.voteEnricher.EnrichMany(ctx, userID, voteables); err != nil {
			return models.GenericPage[models.Post]{}, err
		}
	}

	return models.NewPage(postList, pag, total), nil
}

func (s *Service) UpdatePost(ctx context.Context, userID, postID string, req models.UpdatePostRequest) (models.Post, error) {
	if err := validatePostRequest(req); err != nil {
		return models.Post{}, err
	}
	post, err := s.repo.GetByID(ctx, postID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Post{}, ErrNotFound
		}
		return models.Post{}, err
	}
	if post.Author.Id != userID {
		return models.Post{}, ErrForbidden
	}

	if err := s.repo.Update(ctx, postID, req.Text, req.Images, req.RecipeId); err != nil {
		return models.Post{}, err
	}
	updated, err := s.getPost(ctx, postID, userID)
	if err != nil {
		return models.Post{}, err
	}
	s.confirmImages(ctx, updated)
	return updated, nil
}

func (s *Service) DeletePost(ctx context.Context, userID, postID string) error {
	post, err := s.repo.GetByID(ctx, postID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if post.Author.Id != userID {
		return ErrForbidden
	}
	return s.repo.Delete(ctx, postID)
}

func (s *Service) PutVote(ctx context.Context, userID, postID string, voteType models.PostVoteType) (VoteResult, error) {
	post, err := s.repo.GetByID(ctx, postID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return VoteResult{}, ErrNotFound
		}
		return VoteResult{}, err
	}
	if err := s.voteService.Put(ctx, userID, postID, models.VoteTargetTypePost, string(voteType)); err != nil {
		return VoteResult{}, err
	}
	if voteType == models.PostVoteTypeUp && s.publisher != nil && post.Author.Id != userID {
		s.publisher.Publish(events.PostVoted{
			PostID:   postID,
			OwnerID:  post.Author.Id,
			ByUserID: userID,
		})
	}
	return s.getVoteResult(ctx, userID, postID)
}

func (s *Service) DeleteVote(ctx context.Context, userID, postID string) (VoteResult, error) {
	if _, err := s.repo.GetByID(ctx, postID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return VoteResult{}, ErrNotFound
		}
		return VoteResult{}, err
	}
	if err := s.voteService.Delete(ctx, userID, postID, models.VoteTargetTypePost); err != nil {
		return VoteResult{}, err
	}
	return s.getVoteResult(ctx, userID, postID)
}

func (s *Service) CreateComment(ctx context.Context, userID, postID, text string, parentID *string) (models.Comment, error) {
	post, err := s.repo.GetByID(ctx, postID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Comment{}, ErrNotFound
		}
		return models.Comment{}, err
	}
	created, err := s.commentService.Create(ctx, userID, postID, "post", text, parentID)
	if err != nil {
		return models.Comment{}, err
	}
	if s.publisher != nil {
		s.publisher.Publish(events.PostCommentCreated{
			PostID:    postID,
			OwnerID:   post.Author.Id,
			ByUserID:  userID,
			CommentID: created.Id,
		})
	}
	return created, nil
}

func (s *Service) ListComments(ctx context.Context, postID string, pag models.PaginationParams) (models.GenericPage[models.CommentThread], error) {
	if _, err := s.repo.GetByID(ctx, postID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.GenericPage[models.CommentThread]{}, ErrNotFound
		}
		return models.GenericPage[models.CommentThread]{}, err
	}
	return s.commentService.List(ctx, postID, pag)
}

func (s *Service) getPost(ctx context.Context, postID, userID string) (models.Post, error) {
	post, err := s.repo.GetByID(ctx, postID)
	if err != nil {
		return models.Post{}, err
	}
	if err := s.voteEnricher.EnrichOne(ctx, userID, &post); err != nil {
		return models.Post{}, err
	}
	return post, nil
}

func (s *Service) getVoteResult(ctx context.Context, userID, postID string) (VoteResult, error) {
	post, err := s.getPost(ctx, postID, userID)
	if err != nil {
		return VoteResult{}, err
	}
	result := VoteResult{Rating: int(post.Rating)}
	if post.UserVote.IsSpecified() && !post.UserVote.IsNull() {
		v := string(post.UserVote.MustGet())
		result.UserVote = &v
	}
	return result, nil
}

func (s *Service) confirmImages(ctx context.Context, post models.Post) {
	if post.Images == nil {
		return
	}
	for _, imageID := range *post.Images {
		if err := s.uploader.Confirm(ctx, imageID); err != nil {
			s.logger.WarnContext(ctx, "failed to confirm post image",
				slog.String("post_id", post.Id),
				slog.String("image_id", imageID),
			)
		}
	}
}
