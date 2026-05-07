package votes

import (
	"context"

	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
)

type voteRepository interface {
	Put(ctx context.Context, userID, targetID string, targetType models.VoteTargetType, voteType models.VoteDirection) error
	Delete(ctx context.Context, userID, targetID string, targetType models.VoteTargetType) error
	GetInfoBatch(ctx context.Context, userID string, targetType models.VoteTargetType, targetIDs []string) (map[string]Info, error)
}

type Service struct {
	repo voteRepository
}

func NewService(repo voteRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Put(ctx context.Context, userID, targetID string, targetType models.VoteTargetType, voteType models.VoteDirection) error {
	return s.repo.Put(ctx, userID, targetID, targetType, voteType)
}

func (s *Service) Delete(ctx context.Context, userID, targetID string, targetType models.VoteTargetType) error {
	return s.repo.Delete(ctx, userID, targetID, targetType)
}

func (s *Service) GetInfo(ctx context.Context, userID, targetID string, targetType models.VoteTargetType) (Info, error) {
	batch, err := s.GetInfoBatch(ctx, userID, targetType, []string{targetID})
	if err != nil {
		return Info{}, err
	}
	return batch[targetID], nil
}

func (s *Service) GetInfoBatch(ctx context.Context, userID string, targetType models.VoteTargetType, targetIDs []string) (map[string]Info, error) {
	return s.repo.GetInfoBatch(ctx, userID, targetType, targetIDs)
}
