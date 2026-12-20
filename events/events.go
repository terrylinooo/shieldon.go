// Package events holds the events Shieldon dispatches through a
// contracts.EventDispatcher (src/Core/Events in PHP). Events are dispatched
// by pointer.
//
// The events the Firewall dispatches (IPBanned, BanEscalated,
// VisitorBlocked) came with it in stage 3; the other events that carry
// rules, visitors, verdicts or edge sync results land with the actions and
// the edge (stages 5 and 7 of PORTING.md).
package events
