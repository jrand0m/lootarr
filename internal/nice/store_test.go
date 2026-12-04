package nice_test

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/nice/nicetest"
)

func TestMemoryStore(t *testing.T) { nicetest.Contract(t, &nice.Memory{}) }
