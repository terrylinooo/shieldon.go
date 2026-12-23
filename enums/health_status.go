package enums

// HealthStatus is how a health check of the admin panel's System page
// came out (PHP Shieldon\Laravel\Enums\HealthStatus, shieldon:doctor's).
type HealthStatus string

const (
	HealthStatusOK   HealthStatus = "ok"
	HealthStatusWarn HealthStatus = "warn"
	HealthStatusFail HealthStatus = "fail"
	HealthStatusSkip HealthStatus = "skip"
)

// HealthStatuses returns every HealthStatus in declaration order.
func HealthStatuses() []HealthStatus {
	return []HealthStatus{HealthStatusOK, HealthStatusWarn, HealthStatusFail, HealthStatusSkip}
}

// ParseHealthStatus returns the HealthStatus whose value is s.
func ParseHealthStatus(s string) (HealthStatus, bool) { return parse(s, HealthStatuses()) }
