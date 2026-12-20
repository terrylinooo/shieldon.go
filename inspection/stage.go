package inspection

import "context"

// Stage is one step of the inspection pipeline: a rule or a filter.
type Stage interface {
	// Inspect returns a verdict to stop the pipeline, or nil to hand the
	// visitor to the next stage. An error (a store or a lookup that
	// failed, a done context) stops the pipeline too.
	Inspect(ctx context.Context, visitor *Visitor) (*Verdict, error)
}

// DescribedStage is a stage that says what it is, so the panel can show it
// with a name and an explanation, and the order judge can check where it
// stands. Optional: a plain Stage still runs and shows, under its type
// name (Describe), but the judge knows nothing about it.
//
// Describe must not read the receiver: the panel describes a stage that is
// switched off without building it, by calling Describe on the type's zero
// value or a nil pointer ((*CountryRule)(nil).Describe()). The id is how
// the stored order and the switch remember the stage, so keep it once
// released.
//
// What the description promises is relied on:
//
//   - Verdicts: every action Inspect can return. The judge reads them, so
//     leaving one out hides a problem.
//   - Cost: enums.StageCostMemory promises that Inspect reads the request
//     only and has no side effect (no store, no counter, no network),
//     because the panel's dry run then runs it on a made-up request.
//   - Translations: a stage of an app's or a package's gives its name and
//     description in other languages, by locale ("zh_TW").
//
// Build the description with a struct literal and keep it valid:
// NewStageDescription returns it unchanged for a valid, normalized one.
type DescribedStage interface {
	Stage
	Describe() StageDescription
}

// Resettable is a stage that keeps counts per visitor and can start them
// over.
//
// When a visitor proves to be a person (they pass a challenge), the
// pipeline resets every such stage for them, so the counts that tripped
// the challenge do not trip it again on the next request.
type Resettable interface {
	// Reset forgets what this stage counted for the visitor in its current
	// windows.
	Reset(ctx context.Context, visitor *Visitor) error
}
