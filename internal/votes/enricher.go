package votes

import (
	"context"

	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
)

type Voteable interface {
	VoteTargetID() string
	VoteTargetType() models.VoteTargetType
	ApplyVoteInfo(rating int, userVote *string)
}

type InfoGetter interface {
	GetInfo(ctx context.Context, userID, targetID string, targetType models.VoteTargetType) (Info, error)
	GetInfoBatch(ctx context.Context, userID string, targetType models.VoteTargetType, targetIDs []string) (map[string]Info, error)
}

type Enricher struct {
	getter InfoGetter
}

func NewEnricher(getter InfoGetter) *Enricher {
	return &Enricher{getter: getter}
}

func (e *Enricher) EnrichOne(ctx context.Context, userID string, item Voteable) error {
	info, err := e.getter.GetInfo(ctx, userID, item.VoteTargetID(), item.VoteTargetType())
	if err != nil {
		return err
	}
	item.ApplyVoteInfo(info.Rating, info.UserVote)
	return nil
}

func (e *Enricher) EnrichMany(ctx context.Context, userID string, items []Voteable) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.VoteTargetID()
	}
	targetType := items[0].VoteTargetType()
	infos, err := e.getter.GetInfoBatch(ctx, userID, targetType, ids)
	if err != nil {
		return err
	}
	for i := range items {
		if info, ok := infos[items[i].VoteTargetID()]; ok {
			items[i].ApplyVoteInfo(info.Rating, info.UserVote)
		}
	}
	return nil
}
