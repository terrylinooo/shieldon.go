package inspection

import "github.com/terrylinooo/shieldon.go/enums"

// Verdict is the outcome of an inspection.
//
// Detail is a short, human-readable note for logs (the matched pattern, the
// bot name). Context carries machine-readable facts a responder may use,
// such as ContextRetryAfter (seconds) or a queue ContextPosition; values
// are int or string. Neither is meant to be shown to visitors as is:
// responders show only VisibleContext. Ban is the ban a deny asks the
// Firewall to store, or nil. Undecided marks the allow of a pipeline no
// stage returned a verdict to, as opposed to a stage's own allow.
//
// Only Deny takes a ban, so a ban on another action (a LogicException in
// PHP) cannot be built.
type Verdict struct {
	action    enums.Action
	reason    enums.Reason
	detail    string
	context   map[string]any
	ban       *BanRequest
	undecided bool
}

// VisibleContextKeys lists the context keys a visitor may see: ContextRetryAfter
// and ContextPosition. Every other key stays internal.
func VisibleContextKeys() []string { return []string{ContextRetryAfter, ContextPosition} }

// Undecided returns the allow of a pipeline every stage passed: no stage
// decided, so a stage looking again later may.
func Undecided() *Verdict {
	return &Verdict{action: enums.ActionAllow, undecided: true}
}

// Allow returns an allow; reason and detail may be empty.
func Allow(reason enums.Reason, detail string) *Verdict {
	return &Verdict{action: enums.ActionAllow, reason: reason, detail: detail}
}

// Deny returns a deny. ban, when not nil, is the ban the Firewall should
// store for the visitor (rules.RequestedBans).
func Deny(reason enums.Reason, detail string, context map[string]any, ban *BanRequest) *Verdict {
	v := &Verdict{action: enums.ActionDeny, reason: reason, detail: detail, context: clone(context)}
	if ban != nil {
		b := *ban
		v.ban = &b
	}
	return v
}

// Challenge returns a challenge.
func Challenge(reason enums.Reason, detail string, context map[string]any) *Verdict {
	return &Verdict{action: enums.ActionChallenge, reason: reason, detail: detail, context: clone(context)}
}

// Queue returns a queue verdict; PHP's default reason is
// enums.ReasonOnlineLimitReached.
func Queue(reason enums.Reason, context map[string]any) *Verdict {
	return &Verdict{action: enums.ActionQueue, reason: reason, context: clone(context)}
}

// Action returns what to do with the visitor.
func (v *Verdict) Action() enums.Action { return v.action }

// Reason returns why, or "" when the verdict gives no reason.
func (v *Verdict) Reason() enums.Reason { return v.reason }

// Detail returns the note for logs, or "".
func (v *Verdict) Detail() string { return v.detail }

// Context returns a copy of the context, never nil.
func (v *Verdict) Context() map[string]any {
	if v.context == nil {
		return map[string]any{}
	}
	return clone(v.context)
}

// ContextValue returns one value of the context and whether it is set.
func (v *Verdict) ContextValue(key string) (any, bool) {
	value, ok := v.context[key]
	return value, ok
}

// Ban returns the ban the verdict asks for, or nil.
func (v *Verdict) Ban() *BanRequest {
	if v.ban == nil {
		return nil
	}
	b := *v.ban
	return &b
}

// Undecided reports whether this is the allow of a pipeline no stage
// decided.
func (v *Verdict) Undecided() bool { return v.undecided }

// IsAllowed reports whether the action is an allow.
func (v *Verdict) IsAllowed() bool { return v.action == enums.ActionAllow }

// WithContext returns this verdict with context merged over its own.
func (v *Verdict) WithContext(context map[string]any) *Verdict {
	merged := clone(v.context)
	if merged == nil {
		merged = make(map[string]any, len(context))
	}
	for key, value := range context {
		merged[key] = value
	}
	w := *v
	w.context = merged
	return &w
}

// VisibleContext returns the part of the context a responder may show to
// the visitor.
func (v *Verdict) VisibleContext() map[string]any {
	visible := map[string]any{}
	for _, key := range VisibleContextKeys() {
		if value, ok := v.context[key]; ok {
			visible[key] = value
		}
	}
	return visible
}

func clone(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	c := make(map[string]any, len(m))
	for k, val := range m {
		c[k] = val
	}
	return c
}
