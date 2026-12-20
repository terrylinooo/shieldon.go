package contracts

import _ "github.com/terrylinooo/shieldon.go/enums"

type Clock interface {
	Now() int64
}

type (
	Impl struct{}
)

func New() Clock { return nil }

const Version = 1

var Default Clock
