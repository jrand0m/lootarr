//go:build race

package fedtest_test

// raceDetector is true when the race detector instruments the build; memory
// figures are not meaningful then.
const raceDetector = true
