package alerts

import (
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
)

// Detail is one labelled value of an Alert.
type Detail struct {
	Label string
	Value string
}

// Alert is a message to administrators, already worded, for any channel
// (PHP Alert). The Composer writes them from the firewall's events; each
// Sender formats them for its channel.
type Alert struct {
	// Kind is the kind of ban it is about; "" for a test or another
	// message of your own (null in PHP).
	Kind enums.AlertKind
	// Subject is one line that says what happened.
	Subject string
	// Intro is a sentence or two of explanation.
	Intro string
	// Details are labels and values, in order.
	Details []Detail
	// IP is the address the alert is about; "" if none.
	IP string
}

// Text returns the alert as plain text: the subject, the intro, then one
// "label: value" line per detail.
func (a Alert) Text() string {
	return strings.Join(append([]string{a.Subject, a.Intro}, a.DetailLines()...), "\n")
}

// DetailLines returns one "label: value" line per detail.
func (a Alert) DetailLines() []string {
	lines := make([]string, 0, len(a.Details))
	for _, d := range a.Details {
		lines = append(lines, d.Label+": "+d.Value)
	}
	return lines
}

// Detail returns the value labelled label, if the alert has one.
func (a Alert) Detail(label string) (string, bool) {
	for _, d := range a.Details {
		if d.Label == label {
			return d.Value, true
		}
	}
	return "", false
}
