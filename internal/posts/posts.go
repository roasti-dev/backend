package posts

import (
	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
	"github.com/nikpivkin/roasti-app-backend/internal/x/ptr"
)

type ListPostsParams struct {
	AuthorID *string
	Limit    *int32
	Page     *int32
}

func (p ListPostsParams) Pagination() models.PaginationParams {
	return models.NewPaginationParams(
		ptr.GetOr(p.Page, models.DefaultPage),
		ptr.GetOr(p.Limit, models.DefaultLimit),
	)
}

type VoteResult struct {
	Rating   int
	UserVote *string // "up", "down", or nil
}
