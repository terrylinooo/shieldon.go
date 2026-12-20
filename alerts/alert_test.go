package alerts_test

import (
	"testing"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/enums"
)

// PHP AlertTest: "writes itself as plain text, details one per line"
func TestAlertWritesItselfAsPlainTextDetailsOnePerLine(t *testing.T) {
	alert := alerts.Alert{
		Kind: enums.AlertKindManualBan, Subject: "Subject", Intro: "Intro.",
		Details: []alerts.Detail{{Label: "IP address", Value: "192.0.2.1"}, {Label: "Reason", Value: "manual_ban"}},
		IP:      "192.0.2.1",
	}
	equal(t, "text", alert.Text(), "Subject\nIntro.\nIP address: 192.0.2.1\nReason: manual_ban")
	equal(t, "bare text", alerts.Alert{Subject: "S", Intro: "I"}.Text(), "S\nI")

	if value, ok := alert.Detail("Reason"); !ok || value != "manual_ban" {
		t.Errorf("Detail(Reason) = %q, %v", value, ok)
	}
	if _, ok := alert.Detail("Missing"); ok {
		t.Error("Detail(Missing) found")
	}
}
