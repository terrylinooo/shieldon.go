// Package fakecaptcha holds FakeCaptcha (PHP tests/Core/Fakes/FakeCaptcha),
// apart from package fakes: the captcha package's own tests import fakes,
// so fakes cannot import captcha.
package fakecaptcha

import (
	"context"
	"net/url"
	"sync"

	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// Captcha passes the answer "human" and records how often it was asked.
// It is safe for concurrent use.
type Captcha struct {
	mu       sync.Mutex
	verified int
}

var _ captcha.Captcha = (*Captcha)(nil)

// Form returns one input named "answer".
func (*Captcha) Form(context.Context, *inspection.Visitor, captcha.FormOptions) (string, error) {
	return `<input name="answer" aria-label="Answer">`, nil
}

// Verify reports whether the field "answer" is "human".
func (c *Captcha) Verify(_ context.Context, _ *inspection.Visitor, input url.Values) (bool, error) {
	c.mu.Lock()
	c.verified++
	c.mu.Unlock()
	return input.Get("answer") == "human", nil
}

// Verified returns how often Verify was called.
func (c *Captcha) Verified() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.verified
}
