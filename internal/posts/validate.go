package posts

import (
	"strings"
	"unicode"

	"github.com/nikpivkin/roasti-app-backend/internal/api/apierr"
	"github.com/nikpivkin/roasti-app-backend/internal/api/models"
)

const maxTextWords = 500
const maxTitleLen = 100

var ErrEmptyPost = apierr.NewApiError(422, "post must contain text or at least one image")
var ErrTextTooLong = apierr.NewApiError(422, "post text must not exceed 500 words")
var ErrTitleEmpty = apierr.NewApiError(422, "post title must not be empty")
var ErrTitleTooLong = apierr.NewApiError(422, "post title must not exceed 100 characters")

func validatePostRequest(req models.CreatePostRequest) error {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return ErrTitleEmpty
	}
	if len([]rune(title)) > maxTitleLen {
		return ErrTitleTooLong
	}

	hasText := req.Text != nil && strings.TrimSpace(*req.Text) != ""
	hasImages := req.Images != nil && len(*req.Images) > 0

	if !hasText && !hasImages {
		return ErrEmptyPost
	}

	if hasText && countWords(*req.Text) > maxTextWords {
		return ErrTextTooLong
	}

	return nil
}

func countWords(s string) int {
	inWord := false
	count := 0
	for _, r := range s {
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			inWord = true
			count++
		}
	}
	return count
}
