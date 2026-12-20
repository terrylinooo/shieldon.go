package probes

// ProbeMatch is what a catalogue says of a path (ProbeCatalogue.Find): the
// group and the pattern it matched, and the exception that lets it
// through, if any.
type ProbeMatch struct {
	// Path is the path as compared: decoded, resolved, in lower case.
	Path string
	// Group is the group of the pattern, CustomGroup for an
	// administrator's own.
	Group string
	// Pattern is the pattern, in lower case.
	Pattern string
	// Exception is the exception that matches the path too, which wins;
	// "" when none does.
	Exception string
}

// IsProbe reports whether the path counts as a probe: no exception covers
// it.
func (m ProbeMatch) IsProbe() bool { return m.Exception == "" }
