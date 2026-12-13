// Package valobj holds the core's value objects: the raw image types the
// readers work on, geometry, what one look at the game saw, the snapshot the
// overlay draws, the commands the overlay sends, and the typed errors the
// domain and the adapters share.
//
// It imports only the standard library, so every other package may use it.
// The types here are the first cut that the ports in internal/ports name;
// each phase of docs/plan.md fills in the ones it makes real.
package valobj
