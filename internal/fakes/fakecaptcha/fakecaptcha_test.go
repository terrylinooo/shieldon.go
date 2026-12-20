package fakecaptcha

import (
	"net/url"
	"testing"

	"github.com/terrylinooo/shieldon.go/captcha"
)

func TestFakeCaptchaPassesHumanAndCountsTheChecks(t *testing.T) {
	c := &Captcha{}
	form, err := c.Form(t.Context(), nil, captcha.FormOptions{})
	if err != nil || form != `<input name="answer" aria-label="Answer">` {
		t.Fatalf("Form() = %q, %v", form, err)
	}
	if ok, _ := c.Verify(t.Context(), nil, url.Values{"answer": {"human"}}); !ok {
		t.Error("human failed")
	}
	if ok, _ := c.Verify(t.Context(), nil, url.Values{"answer": {"bot"}}); ok {
		t.Error("bot passed")
	}
	if c.Verified() != 2 {
		t.Errorf("Verified() = %d", c.Verified())
	}
}
