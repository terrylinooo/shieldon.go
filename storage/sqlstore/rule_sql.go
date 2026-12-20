package sqlstore

import (
	"fmt"

	"github.com/terrylinooo/shieldon.go/enums"
)

// The SQL of the rule repository's atomic writes (PHP RuleSql, @internal
// there and shared with the Laravel repository). Every value is a bound
// parameter; the table name comes quoted and prefixed from the caller. It
// stays unexported: nothing outside this package may build on it.

// ruleSQLActive is the condition for a rule that has not expired; it binds
// the current time.
const ruleSQLActive = "(expires_at IS NULL OR expires_at > ?)"

// ruleSQLRecordAttempt is RuleRepository.RecordAttempt in one statement,
// which decides from the stored values so concurrent attempts each count.
// MySQL evaluates SET left to right, so attempts must come before
// last_attempt_at changes. Bind ruleSQLRecordAttemptParams.
func ruleSQLRecordAttempt(table string) string {
	return fmt.Sprintf(`UPDATE %s SET
                attempts = CASE
                    WHEN ? - COALESCE(last_attempt_at, created_at) <= ? THEN attempts + 1
                    WHEN ? - COALESCE(last_attempt_at, created_at) > ? THEN 0
                    ELSE attempts
                END,
                last_attempt_at = ?
            WHERE ip = ? AND %s`, table, ruleSQLActive)
}

func ruleSQLRecordAttemptParams(ip string, now int64, within, resetAfter int) []any {
	return []any{now, int64(within), now, int64(resetAfter), now, ip, now}
}

// ruleSQLEscalate is RuleRepository.Escalate: the active temporary ban of
// an address becomes Rule.Escalated, and nothing else changes, in one
// conditional statement. Bind ruleSQLEscalateParams.
func ruleSQLEscalate(table string) string {
	return fmt.Sprintf(`UPDATE %s SET type = ?, expires_at = NULL, created_at = ?, attempts = 0, last_attempt_at = ?
            WHERE ip = ? AND type = ? AND %s`, table, ruleSQLActive)
}

func ruleSQLEscalateParams(ip string, now int64) []any {
	return []any{string(enums.RuleTypeDeny), now, now, ip, string(enums.RuleTypeTemporaryDeny), now}
}
