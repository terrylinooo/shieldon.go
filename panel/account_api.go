package panel

import (
	"errors"
	"net/http"
	"slices"

	"github.com/terrylinooo/shieldon.go/auth"
)

// The account's own password and second factor (PHP AccountController).
// The TOTP secret, its otpauth URI and the recovery codes are in one
// answer each, and never again; the audit log records each change, never
// the password, the secret or the codes.

// requires reports whether the policy requires two-factor authentication
// of account's role.
func (p *Panel) requires(c *call, account Account) (bool, error) {
	roles, err := p.policy.Roles(c.ctx())
	return slices.Contains(roles, account.Role), err
}

// getAccount answers GET /api/account.
func (p *Panel) getAccount(c *call) reply {
	account := c.account()
	required, err := p.requires(c, account)
	if err != nil {
		return p.failure(c.r, "the two-factor policy failed", err)
	}
	left := 0
	if account.TwoFactor.Enabled() {
		left = len(account.TwoFactor.RecoveryCodes)
	}
	return jsonReply(http.StatusOK, map[string]any{
		"data":       toBody(account),
		"two_factor": map[string]any{"enabled": account.TwoFactor.Enabled(), "required": required, "recovery_left": left},
	})
}

// changePassword answers PUT /api/account/password {current_password,
// password, password_confirmation}: the account's other sessions end; this
// one stays signed in, on a new id.
func (p *Panel) changePassword(c *call) reply {
	account := c.account()
	in := readInput(c.r)
	if errs := validate(in,
		field{name: "current_password", required: true, maxLength: MaxPassword},
		field{name: "password", required: true, confirmed: true},
	); !errs.empty() {
		return invalid(errs)
	}
	if answer, ok := p.checkPassword(c, account, inputText(in, "current_password"), "current_password", EventConfirmFailed); !ok {
		return answer
	}
	err := p.accounts.SetPassword(c.ctx(), account, inputText(in, "password"))
	if answer := p.refused(c, err); answer != nil {
		return answer
	}
	account, found, err := p.accounts.Find(c.ctx(), account.ID)
	if err != nil || !found {
		return p.failure(c.r, "the account store failed", errors.Join(err, ErrNoAccount))
	}
	p.renew(c, account)
	p.record(c, &account, EventPasswordChanged, account.Username, nil)
	return jsonReply(http.StatusOK, map[string]string{"csrf_token": c.v.data.CSRFToken})
}

// refused answers an account change that failed: 422 for what the rules
// refuse, 500 for a store; nil for none.
func (p *Panel) refused(c *call, err error) reply {
	var refusal *AccountError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refusal):
		return invalidField(refusal.Field, refusal.Message)
	}
	return p.failure(c.r, "the account store failed", err)
}

// beginTwoFactor answers POST /api/account/two-factor: a new secret and
// its otpauth URI, to show as a QR code; nothing is in force until it is
// confirmed. It replaces one begun before, and is refused while one is
// on.
func (p *Panel) beginTwoFactor(c *call) reply {
	account := c.account()
	if account.TwoFactor.Enabled() {
		return invalidField("two_factor", "Two-factor authentication is already on: turn it off first.")
	}
	secret := auth.TOTPSecret()
	if err := p.accounts.store.SetTwoFactor(c.ctx(), account.ID, TwoFactor{Secret: p.box.seal(secret)}, p.accounts.now()); err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	return jsonReply(http.StatusOK, map[string]string{"secret": secret, "uri": auth.TOTPURI(secret, p.issuer, account.Username)})
}

// confirmTwoFactor answers POST /api/account/two-factor/confirm {code}:
// the secret begun is in force once a code from the app matches; the
// answer holds the recovery codes.
func (p *Panel) confirmTwoFactor(c *call) reply {
	account := c.account()
	in := readInput(c.r)
	if errs := validate(in, field{name: "code", required: true, maxLength: 32}); !errs.empty() {
		return invalid(errs)
	}
	ctx, counters := c.ctx(), codeCounters(account, p.clientIP(c.r))
	wait, err := p.limiter.wait(ctx, counters...)
	if err != nil || wait > 0 {
		return p.or500(c.r, "the counter store failed", err, tooMany(wait))
	}
	stored := account.TwoFactor
	secret, readable := p.box.open(stored.Secret)
	step, matched := int64(0), false
	if readable && !stored.Enabled() {
		step, matched, _ = auth.VerifyTOTP(secret, inputText(in, "code"), p.clock.Now().Unix(), stored.LastStep)
	}
	if !matched {
		if err := p.limiter.fail(ctx, counters...); err != nil {
			return p.failure(c.r, "the counter store failed", err)
		}
		p.record(c, &account, EventTwoFactorSetupFailed, account.Username, nil)
		return invalidField("code", "This code is not valid. Check the time on your phone, and scan the QR code again if it still fails.")
	}
	codes := auth.GenerateRecoveryCodes(auth.RecoveryCodeCount)
	err = p.accounts.store.SetTwoFactor(ctx, account.ID, TwoFactor{
		Secret:        stored.Secret,
		ConfirmedAt:   p.accounts.now(),
		RecoveryCodes: auth.HashRecoveryCodes(codes),
		LastStep:      &step,
	}, p.accounts.now())
	if err == nil {
		err = p.limiter.clear(ctx, counters...)
	}
	if err != nil {
		return p.failure(c.r, "a store failed", err)
	}
	p.record(c, &account, EventTwoFactorEnabled, account.Username, nil)
	return jsonReply(http.StatusOK, map[string][]string{"recovery_codes": codes})
}

// regenerateRecoveryCodes answers POST
// /api/account/two-factor/recovery-codes: new codes in place of the old.
func (p *Panel) regenerateRecoveryCodes(c *call) reply {
	account := c.account()
	if !account.TwoFactor.Enabled() {
		return invalidField("two_factor", "Two-factor authentication is off.")
	}
	codes := auth.GenerateRecoveryCodes(auth.RecoveryCodeCount)
	hashes, current := auth.HashRecoveryCodes(codes), account.TwoFactor.RecoveryCodes
	// In place of the codes as they are: one used up by another request
	// meanwhile is read again, rather than the write undoing nothing.
	for tries := 0; ; tries++ {
		swapped, err := p.accounts.store.SwapRecoveryCodes(c.ctx(), account.ID, current, hashes)
		if err == nil && !swapped && tries == 2 {
			err = errors.New("panel: the recovery codes kept changing")
		}
		if err != nil {
			return p.failure(c.r, "the account store failed", err)
		}
		if swapped {
			break
		}
		fresh, found, err := p.accounts.Find(c.ctx(), account.ID)
		if err != nil || !found {
			return p.failure(c.r, "the account store failed", errors.Join(err, ErrNoAccount))
		}
		current = fresh.TwoFactor.RecoveryCodes
	}
	p.record(c, &account, EventRecoveryCodesRegenerated, account.Username, nil)
	return jsonReply(http.StatusOK, map[string][]string{"recovery_codes": codes})
}

// disableTwoFactor answers DELETE /api/account/two-factor: off, the
// secret and the codes forgotten; refused while the policy requires it of
// the account's role.
func (p *Panel) disableTwoFactor(c *call) reply {
	account := c.account()
	required, err := p.requires(c, account)
	if err != nil {
		return p.failure(c.r, "the two-factor policy failed", err)
	}
	if required {
		return invalidField("two_factor", "Two-factor authentication is required for your role.")
	}
	if err := p.accounts.ResetTwoFactor(c.ctx(), account); err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	p.record(c, &account, EventTwoFactorDisabled, account.Username, nil)
	return noContent
}
