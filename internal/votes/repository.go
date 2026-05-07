package votes

import (
	"context"
	"database/sql"

	sq "github.com/Masterminds/squirrel"

	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
)

const votesTable = "votes"

type Repository struct {
	runner sq.StdSqlCtx
	psql   sq.StatementBuilderType
}

func NewRepository(runner sq.StdSqlCtx) *Repository {
	return &Repository{
		runner: runner,
		psql:   sq.StatementBuilder.PlaceholderFormat(sq.Dollar).RunWith(runner),
	}
}

func (r *Repository) Put(ctx context.Context, userID, targetID string, targetType models.VoteTargetType, voteType models.VoteDirection) error {
	_, err := r.psql.Insert(votesTable).
		Columns("user_id", "target_id", "target_type", "vote_type", "created_at").
		Values(userID, targetID, string(targetType), string(voteType), sq.Expr("datetime('now')")).
		Suffix("ON CONFLICT(user_id, target_id, target_type) DO UPDATE SET vote_type = excluded.vote_type").
		RunWith(r.runner).
		ExecContext(ctx)
	return err
}

func (r *Repository) Delete(ctx context.Context, userID, targetID string, targetType models.VoteTargetType) error {
	_, err := r.psql.Delete(votesTable).
		Where(sq.Eq{"user_id": userID, "target_id": targetID, "target_type": string(targetType)}).
		RunWith(r.runner).
		ExecContext(ctx)
	return err
}

func (r *Repository) GetInfoBatch(ctx context.Context, userID string, targetType models.VoteTargetType, targetIDs []string) (map[string]Info, error) {
	rows, err := r.psql.
		Select(
			"target_id",
			"COALESCE(SUM(CASE WHEN vote_type = 'up' THEN 1 WHEN vote_type = 'down' THEN -1 ELSE 0 END), 0)",
		).
		Column(sq.Expr("MAX(CASE WHEN user_id = ? THEN vote_type END)", userID)).
		From(votesTable).
		Where(sq.Eq{"target_id": targetIDs, "target_type": string(targetType)}).
		GroupBy("target_id").
		RunWith(r.runner).
		QueryContext(ctx)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]Info, len(targetIDs))
	for rows.Next() {
		var targetID string
		var rating int
		var userVote sql.NullString
		if err := rows.Scan(&targetID, &rating, &userVote); err != nil {
			return nil, err
		}
		info := Info{Rating: rating}
		if userVote.Valid {
			info.UserVote = &userVote.String
		}
		result[targetID] = info
	}
	return result, rows.Err()
}
