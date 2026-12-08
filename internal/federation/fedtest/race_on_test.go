// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build race

package fedtest_test

// raceDetector is true when the race detector instruments the build; memory
// figures are not meaningful then.
const raceDetector = true
