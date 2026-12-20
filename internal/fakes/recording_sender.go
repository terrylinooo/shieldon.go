package fakes

import (
	"context"

	"github.com/terrylinooo/shieldon.go/alerts"
)

// RecordingSender is an alerts.Sender that keeps every alert, or fails
// with the error it is given (PHP RecordingSender).
type RecordingSender struct {
	Alerts  []alerts.Alert
	failure error
}

// NewRecordingSender returns a sender that fails with failure, or records
// when failure is nil.
func NewRecordingSender(failure error) *RecordingSender {
	return &RecordingSender{failure: failure}
}

// Send records alert, or returns the failure.
func (s *RecordingSender) Send(_ context.Context, alert alerts.Alert) error {
	if s.failure != nil {
		return s.failure
	}
	s.Alerts = append(s.Alerts, alert)
	return nil
}

// Subjects returns the subjects of the alerts recorded, in order.
func (s *RecordingSender) Subjects() []string {
	subjects := []string{}
	for _, alert := range s.Alerts {
		subjects = append(subjects, alert.Subject)
	}
	return subjects
}
