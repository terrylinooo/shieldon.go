// Package contracts holds the interfaces Shieldon's I/O goes through
// (src/Core/Contracts and the PSR interfaces in PHP). It declares only
// interfaces and imports no other package of this module; interfaces that
// name module types live next to those types (see PORTING.md).
//
// Every I/O method takes a context.Context first and returns an error.
package contracts
