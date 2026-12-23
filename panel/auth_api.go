package panel

import (
	"context"
	"net/http"
	"time"

	"github.com/terrylinooo/shieldon.go/auth"
	"github.com/terrylinooo/shieldon.go/clock"
)

// challengeFor is how long a right password waits for its second factor
// (Session.state "two_factor").
const challengeFor = 5 * time.Minute

// accountBody is the contract's Account: never the password hash, the
// TOTP secret or the recovery codes.
type accountBody struct {
	ID          int64    `json:"id"`
	Username    string   `json:"username"`
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	Custom      bool     `json:"custom"`
	TwoFactor   bool     `json:"two_factor"`
	LastLoginAt *string  `json:"last_login_at"`
	LastLoginIP *string  `json:"last_login_ip"`
	CreatedAt   string   `json:"created_at"`
}

// timeText is a time as the contract writes it, 2026-12-01T08:30:00+00:00.
func timeText(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05+00:00") }

func toBody(a Account) accountBody {
	body := accountBody{
		ID:          a.ID,
		Username:    a.Username,
		Name:        a.Name,
		Role:        string(a.Role),
		Permissions: a.Granted().List(),
		Custom:      a.IsCustom(),
		TwoFactor:   a.TwoFactor.Enabled(),
		LastLoginIP: text(a.LastLoginIP),
		CreatedAt:   timeText(a.CreatedAt),
	}
	if !a.LastLoginAt.IsZero() {
		at := timeText(a.LastLoginAt)
		body.LastLoginAt = &at
	}
	return body
}

// sessionBody is the contract's Session.
type sessionBody struct {
	Mode           string       `json:"mode"`
	State          string       `json:"state"`
	User           *accountBody `json:"user"`
	AppUser        *struct{}    `json:"app_user"`
	Permissions    []string     `json:"permissions"`
	SetupRequired  bool         `json:"setup_required"`
	SessionMinutes int          `json:"session_minutes"`
	CSRFToken      string       `json:"csrf_token"`
}

// session answers who is signed in, and what they may do (PHP
// AuthController::state).
func (p *Panel) session(c *call) reply {
	who, err := c.actor()
	if err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	body := sessionBody{
		Mode:           "shieldon",
		State:          "guest",
		Permissions:    []string{},
		SessionMinutes: max(1, int(p.sessions.lifetime/time.Minute)),
		CSRFToken:      c.v.data.CSRFToken,
	}
	switch {
	case who != nil:
		user := toBody(who.account)
		body.User, body.Permissions, body.State = &user, who.permissions.List(), "signed_in"
		if who.mustSetUpTwoFactor {
			body.State = "two_factor_setup"
		}
	default:
		_, waiting, err := p.challenged(c)
		if err != nil {
			return p.failure(c.r, "the account store failed", err)
		}
		if waiting {
			body.State = "two_factor"
		}
		// No Owner yet: the login page explains the admin command. A store
		// that fails gives the same advice, as PHP's hasOwner (its users
		// table is missing: run the setup first); the error is logged.
		owner, err := p.accounts.HasOwner(c.ctx())
		if err != nil {
			p.logger.ErrorContext(c.ctx(), "shieldon panel: the account store failed", "error", err)
		}
		body.SetupRequired = err != nil || !owner
	}
	return jsonReply(http.StatusOK, body)
}

// getSession answers GET /api/auth/session.
func (p *Panel) getSession(c *call) reply { return p.session(c) }

// challenged returns the account whose password was right and whose code
// is awaited; a challenge older than challengeFor, or whose account is
// gone or has a new password, ends here.
func (p *Panel) challenged(c *call) (Account, bool, error) {
	s := &c.v.data
	if s.ChallengeID == 0 {
		return Account{}, false, nil
	}
	account, found, err := p.accounts.Find(c.ctx(), s.ChallengeID)
	if err != nil {
		return Account{}, false, err
	}
	if !found || p.clock.Now().Sub(s.ChallengeAt) > challengeFor || !equal(Fingerprint(account), s.ChallengeFingerprint) {
		s.ChallengeID, s.ChallengeFingerprint, s.ChallengeAt = 0, "", time.Time{}
		return Account{}, false, nil
	}
	return account, true, nil
}

// renew keeps account signed in on a new session id, confirmed now (PHP
// PanelAuth::renew): at sign-in, and after its password changed.
func (p *Panel) renew(c *call, account Account) {
	now := p.clock.Now()
	p.sessions.renew(c.v)
	s := &c.v.data
	s.ChallengeID, s.ChallengeFingerprint, s.ChallengeAt = 0, "", time.Time{}
	s.UserID, s.Fingerprint, s.SeenAt, s.ConfirmedAt = account.ID, Fingerprint(account), now, now
	c.forget()
}

// signIn signs account in and records it (PHP PanelAuth::login).
func (p *Panel) signIn(c *call, account Account) error {
	p.renew(c, account)
	return p.accounts.store.RecordLogin(c.ctx(), account.ID, clock.Truncate(p.clock.Now()), p.clientIP(c.r))
}

// login answers POST /api/auth/login {username, password}. A wrong
// username and a wrong password get the same answer, after the same work,
// and count alike towards the throttle, so nothing says whether an
// account exists.
func (p *Panel) login(c *call) reply {
	in := readInput(c.r)
	if errs := validate(in,
		field{name: "username", required: true, maxLength: 64},
		field{name: "password", required: true, maxLength: MaxPassword},
	); !errs.empty() {
		return invalid(errs)
	}
	ctx, username, ip := c.ctx(), inputText(in, "username"), p.clientIP(c.r)
	byName, byAddress := usernameCounter(username, ip), addressCounter(ip)
	wait, err := p.limiter.wait(ctx, byName, byAddress)
	if err != nil || wait > 0 {
		return p.or500(c.r, "the counter store failed", err, tooMany(wait))
	}
	account, ok, err := p.accounts.Attempt(ctx, username, inputText(in, "password"))
	if err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	if !ok {
		if err := p.limiter.fail(ctx, byName, byAddress); err != nil {
			return p.failure(c.r, "the counter store failed", err)
		}
		p.record(c, nil, EventLoginFailed, username, nil)
		return invalidField("username", "These credentials do not match an account.")
	}
	if err := p.limiter.clear(ctx, byName); err != nil {
		return p.failure(c.r, "the counter store failed", err)
	}
	if account.TwoFactor.Enabled() {
		// The password was right; a code comes next, on a new session id.
		p.sessions.renew(c.v)
		c.v.data = Session{CSRFToken: c.v.data.CSRFToken, ChallengeID: account.ID, ChallengeFingerprint: Fingerprint(account), ChallengeAt: p.clock.Now()}
		c.forget()
		return p.session(c)
	}
	if err := p.signIn(c, account); err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	p.record(c, &account, EventLogin, account.Username, map[string]any{"two_factor": false})
	return p.session(c)
}

// verifyTwoFactor answers POST /api/auth/two-factor {code}: the second
// step, a code from the app or a recovery code.
func (p *Panel) verifyTwoFactor(c *call) reply {
	in := readInput(c.r)
	if errs := validate(in, field{name: "code", required: true, maxLength: 32}); !errs.empty() {
		return invalid(errs)
	}
	account, waiting, err := p.challenged(c)
	if err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	if !waiting {
		return jsonReply(http.StatusUnauthorized, map[string]string{"message": "Sign in again.", "reason": "expired"})
	}
	answer, used := p.secondFactor(c, account, inputText(in, "code"), EventTwoFactorFailed, nil)
	if used == nil {
		return answer
	}
	if err := p.signIn(c, account); err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	used["two_factor"] = true
	p.record(c, &account, EventLogin, account.Username, used)
	return p.session(c)
}

// secondFactor checks code (with the throttle) for account; it returns
// what the audit log keeps of the factor used, or nil and the answer to
// give: a 429, a 422 (the failure counted and recorded as event, with
// after) or a 500.
func (p *Panel) secondFactor(c *call, account Account, code, event string, after map[string]any) (reply, map[string]any) {
	counters := codeCounters(account, p.clientIP(c.r))
	ctx := c.ctx()
	wait, err := p.limiter.wait(ctx, counters...)
	if err != nil || wait > 0 {
		return p.or500(c.r, "the counter store failed", err, tooMany(wait)), nil
	}
	used, err := p.verifyCode(ctx, account, code)
	if err == nil && used == nil {
		err = p.limiter.fail(ctx, counters...)
		if err == nil {
			p.record(c, &account, event, account.Username, after)
			return invalidField("code", "This code is not valid."), nil
		}
	}
	if err == nil {
		err = p.limiter.clear(ctx, counters...)
	}
	if err != nil {
		return p.failure(c.r, "a store failed", err), nil
	}
	return nil, used
}

// verifyCode returns which second factor code is (with, and after a
// recovery code how many are left), nil when it matches none: the app's
// current code, never used before, or a recovery code, used up then
// (PHP TwoFactor::verify).
func (p *Panel) verifyCode(ctx context.Context, account Account, code string) (map[string]any, error) {
	stored := account.TwoFactor
	secret, readable := p.box.open(stored.Secret)
	if !stored.Enabled() || !readable {
		return nil, nil
	}
	if step, ok, _ := auth.VerifyTOTP(secret, code, p.clock.Now().Unix(), stored.LastStep); ok {
		used, err := p.accounts.store.UseTOTPStep(ctx, account.ID, step)
		if err != nil || !used {
			return nil, err
		}
		return map[string]any{"with": "totp"}, nil
	}
	left, ok := auth.RedeemRecoveryCode(stored.RecoveryCodes, code)
	if !ok {
		return nil, nil
	}
	swapped, err := p.accounts.store.SwapRecoveryCodes(ctx, account.ID, stored.RecoveryCodes, left)
	if err != nil || !swapped {
		return nil, err
	}
	return map[string]any{"with": "recovery_code", "codes_left": len(left)}, nil
}

// logout answers POST /api/auth/logout: the session ends, with a new id
// and a new CSRF token; a guest may sign out too.
func (p *Panel) logout(c *call) reply {
	who, err := c.actor()
	if err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	if who != nil {
		p.record(c, &who.account, EventLogout, "", nil)
	}
	p.sessions.renew(c.v)
	c.v.data = Session{CSRFToken: randomToken()}
	c.forget()
	return p.session(c)
}

// confirmPassword answers POST /api/auth/confirm {password} or {code}:
// sudo mode for confirmFor, on a new session id.
func (p *Panel) confirmPassword(c *call) reply {
	in := readInput(c.r)
	if errs := validate(in,
		field{name: "password", requiredWithout: "code", maxLength: MaxPassword},
		field{name: "code", requiredWithout: "password", maxLength: 32},
	); !errs.empty() {
		return invalid(errs)
	}
	// Behind the sign-in check: someone is signed in.
	account := c.account()
	var answer reply
	var used map[string]any
	if password, given := in["password"].(string); given {
		answer, used = p.confirmWithPassword(c, account, password)
	} else {
		answer, used = p.secondFactor(c, account, inputText(in, "code"), EventConfirmFailed, map[string]any{"with": "code"})
	}
	if used == nil {
		return answer
	}
	p.sessions.renew(c.v)
	c.v.data.ConfirmedAt = p.clock.Now()
	p.record(c, &account, EventConfirmed, account.Username, used)
	return jsonReply(http.StatusOK, map[string]bool{"confirmed": true})
}

// confirmWithPassword is secondFactor for a password: with the code
// throttle, which counts a wrong password given again as a wrong code.
func (p *Panel) confirmWithPassword(c *call, account Account, password string) (reply, map[string]any) {
	if answer, ok := p.checkPassword(c, account, password, "password", EventConfirmFailed); !ok {
		return answer, nil
	}
	if err := p.limiter.clear(c.ctx(), codeCounters(account, p.clientIP(c.r))...); err != nil {
		return p.failure(c.r, "the counter store failed", err), nil
	}
	return nil, map[string]any{"with": "password"}
}

// checkPassword checks password for account with the code throttle; a
// wrong one is counted, recorded as event and answered 422 on field.
func (p *Panel) checkPassword(c *call, account Account, password, field, event string) (reply, bool) {
	counters := codeCounters(account, p.clientIP(c.r))
	wait, err := p.limiter.wait(c.ctx(), counters...)
	if err != nil || wait > 0 {
		return p.or500(c.r, "the counter store failed", err, tooMany(wait)), false
	}
	if p.accounts.PasswordMatches(account, password) {
		return nil, true
	}
	if err := p.limiter.fail(c.ctx(), counters...); err != nil {
		return p.failure(c.r, "the counter store failed", err), false
	}
	p.record(c, &account, event, account.Username, map[string]any{"with": field})
	return invalidField(field, "This password is not right."), false
}
