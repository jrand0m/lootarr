// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice_test

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/nice/nicetest"
)

func TestMemoryStore(t *testing.T) { nicetest.Contract(t, &nice.Memory{}) }
