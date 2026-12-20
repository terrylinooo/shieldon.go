// Package events holds the events Shieldon dispatches through a
// contracts.EventDispatcher (src/Core/Events in PHP). Events are dispatched
// by pointer.
//
// The Firewall dispatches IPBanned (temporary and requested bans),
// BanEscalated and VisitorBlocked; the actions dispatch the others.
package events
