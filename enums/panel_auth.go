package enums

// PanelAuth is who may call an operation of the admin panel: the
// contract's x-shieldon-auth (contracts/panel/README.md, "Signing in").
type PanelAuth string

const (
	// PanelAuthGuest: anyone (the login page, the session, signing in and
	// out).
	PanelAuthGuest PanelAuth = "guest"
	// PanelAuthSetup: someone signed in, even while a second factor the
	// role requires is not set up yet (sudo mode, the account's own
	// two-factor setup).
	PanelAuthSetup PanelAuth = "setup"
	// PanelAuthSignedIn: someone signed in and set up; an account that
	// must set up two-factor authentication first gets 403
	// "two_factor_setup" from what answers JSON.
	PanelAuthSignedIn PanelAuth = "signed_in"
)

// PanelAuths returns every PanelAuth in declaration order.
func PanelAuths() []PanelAuth {
	return []PanelAuth{PanelAuthGuest, PanelAuthSetup, PanelAuthSignedIn}
}

// ParsePanelAuth returns the PanelAuth whose value is s.
func ParsePanelAuth(s string) (PanelAuth, bool) { return parse(s, PanelAuths()) }
