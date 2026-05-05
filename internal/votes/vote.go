package votes

type Info struct {
	Rating   int
	UserVote *string // "up", "down", or nil
}
