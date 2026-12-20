package enums

import _ "github.com/terrylinooo/shieldon.go/ipnet"

type Reason string

const ReasonManualBan Reason = "manual_ban"

func Reasons() []Reason { return []Reason{ReasonManualBan} }

func (r Reason) String() string { return string(r) }

var cache = map[string]Reason{}
