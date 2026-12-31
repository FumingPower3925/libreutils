package algorithms

import (
	"errors"
	"slices"
	"testing"
)

func TestCatalogIsConsistent(t *testing.T) {
	ids := map[string]bool{}
	groupIDs := map[string]bool{}
	for _, g := range Groups() {
		groupIDs[g.ID] = true
	}
	for _, info := range Catalog() {
		if ids[info.ID] {
			t.Errorf("%s appears twice", info.ID)
		}
		ids[info.ID] = true
		if !groupIDs[info.Group] {
			t.Errorf("%s is in the unknown group %q", info.ID, info.Group)
		}
		if info.HexLen <= 0 || info.Label == "" {
			t.Errorf("%s is incomplete: %+v", info.ID, info)
		}
	}
	if len(ids) != 25 {
		t.Errorf("%d algorithms, want 25", len(ids))
	}
	for _, id := range Defaults() {
		if !ids[id] {
			t.Errorf("the default %s is not in the catalog", id)
		}
	}
	if !slices.Equal(IDs(), func() []string {
		var out []string
		for _, info := range Catalog() {
			out = append(out, info.ID)
		}
		return out
	}()) {
		t.Error("IDs and Catalog disagree")
	}
}

func TestCanonical(t *testing.T) {
	for in, want := range map[string]string{
		"SHA-256": AlgoSHA256, "sha3_512": AlgoSHA3512, "SHA-512/256": AlgoSHA512256,
		"BLAKE2b": AlgoBLAKE2b512, "xxh64": AlgoXXHash64, " Adler-32 ": AlgoAdler32,
	} {
		got, err := Canonical(in)
		if err != nil || got != want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := Canonical("sha-999"); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Errorf("an unknown name gave %v", err)
	}
}

func TestCatalogCopiesAreIndependent(t *testing.T) {
	c := Catalog()
	c[0].Label = "changed"
	if Catalog()[0].Label == "changed" {
		t.Error("Catalog shares its storage")
	}
}
