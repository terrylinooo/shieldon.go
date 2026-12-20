package strayenum

type Color string

const (
	Red Color = "red"
	Blue
)

// Plain has no constants: allowed.
type Plain string

// Alias is an alias, not a new type: allowed.
type Alias = string

const untyped = "x"

const (
	Small = Level(1)
	Large
)

type Level int

var _ = untyped
