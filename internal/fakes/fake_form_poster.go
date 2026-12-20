package fakes

import (
	"context"
	"errors"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// ErrUnreachable is the error FormPoster returns when it has no reply.
var ErrUnreachable = errors.New("fakes: the provider cannot be reached")

// Post is a form FormPoster was asked to post.
type Post struct {
	URL    string
	Fields map[string]string
}

// FormPoster answers every post with a fixed reply and records what was
// posted (PHP FakeFormPoster). A nil Reply stands for a provider that
// cannot be reached: Post returns ErrUnreachable.
type FormPoster struct {
	Reply map[string]any
	Posts []Post
}

var _ contracts.FormPoster = (*FormPoster)(nil)

// NewFormPoster returns a poster whose reply is {"success": true}.
func NewFormPoster() *FormPoster {
	return &FormPoster{Reply: map[string]any{"success": true}}
}

// Post records the form and returns the reply.
func (p *FormPoster) Post(_ context.Context, url string, fields map[string]string) (map[string]any, error) {
	p.Posts = append(p.Posts, Post{URL: url, Fields: fields})
	if p.Reply == nil {
		return nil, ErrUnreachable
	}
	return p.Reply, nil
}
