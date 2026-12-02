package federation

import (
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// vectorOf reads a stored vector; rows that are not valid streams are
// skipped (they cannot have been written by this package).
func vectorOf(v store.FedVector) crdt.VersionVector {
	out := crdt.VersionVector{}
	for st, n := range v {
		s, err := crdt.ParseStream(st.Origin + "/" + st.Kind)
		if err == nil {
			out[s] = n
		}
	}
	return out
}

// storedVector is the storage form of a vector.
func storedVector(v crdt.VersionVector) store.FedVector {
	out := store.FedVector{}
	for s, n := range v {
		out[streamOf(s)] = n
	}
	return out
}

func streamOf(s crdt.Stream) store.FedStream {
	return store.FedStream{Origin: s.Origin, Kind: string(s.Kind)}
}

func kindStrings(kinds []domain.MediaKind) []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = string(k)
	}
	return out
}
