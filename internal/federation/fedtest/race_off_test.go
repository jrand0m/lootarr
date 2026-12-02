//go:build !race

package fedtest_test

// raceDetector is false in a plain build: memory figures and full sizes apply.
const raceDetector = false
