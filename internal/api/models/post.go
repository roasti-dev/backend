package models

import "github.com/oapi-codegen/nullable"

func (p *Article) LikeTargetID() string           { return p.Id }
func (p *Article) LikeTargetType() LikeTargetType { return LikeTargetTypeArticle }
func (p *Article) ApplyLikeInfo(isLiked bool, count int) {
	p.IsLiked = isLiked
	p.LikesCount = int32(count)
}

func (p *Post) VoteTargetID() string           { return p.Id }
func (p *Post) VoteTargetType() VoteTargetType { return VoteTargetTypePost }

func (p *Post) ApplyVoteInfo(rating int, userVote *string) {
	p.Rating = int32(rating)
	if userVote != nil {
		p.UserVote = nullable.NewNullableWithValue(PostUserVote(*userVote))
	} else {
		p.UserVote = nullable.NewNullNullable[PostUserVote]()
	}
}
