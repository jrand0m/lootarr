package nicetest

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/nice"
)

func TestContractHoldsForTheMemoryStore(t *testing.T) { Contract(t, &nice.Memory{}) }
