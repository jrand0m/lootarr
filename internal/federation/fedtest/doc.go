// Package fedtest runs several federation nodes in one test process: each
// node has its own temporary store, a real event bus, fake movie, TV and
// music libraries, fake searchers and an HTTP server for its peers. All
// nodes share one controllable clock, so timers (push delay, hint wait,
// sync interval) fire when a test advances it and never on the wall clock.
// A partition switch cuts the network between chosen nodes.
//
// It is imported only from tests.
package fedtest
