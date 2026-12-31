package checksum

import (
	"strings"
	"testing"
)

func TestHashVectors(t *testing.T) {
	// Standard RFC / NIST test vectors for "abc".
	vectors := map[string]string{
		AlgoMD5:     "900150983cd24fb0d6963f7d28e17f72",
		AlgoSHA1:    "a9993e364706816aba3e25717850c26c9cd0d89d",
		AlgoSHA256:  "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		AlgoSHA384:  "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7",
		AlgoSHA512:  "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
		AlgoSHA3256: "3a985da74fe225b2045c172d6bd390bd855f086e3e9d525b46bfe24511431532",
		AlgoSHA3512: "b751850b1a57168a5693cd924b6b096e08f621827444f70d884f5d0240d2712e10e116e9192af3c91a7ec57647e3934057340b4cf408d5a56592f8274eec53f0",
	}

	all := HashAll([]byte("abc"))
	if len(all) != len(vectors) {
		t.Fatalf("HashAll returned %d digests, want %d", len(all), len(vectors))
	}

	for algo, want := range vectors {
		got, err := Hash(algo, []byte("abc"))
		if err != nil {
			t.Fatalf("Hash(%s): %v", algo, err)
		}
		if got != want {
			t.Errorf("Hash(%s) = %s, want %s", algo, got, want)
		}
		if all[algo] != want {
			t.Errorf("HashAll[%s] = %s, want %s", algo, all[algo], want)
		}

		ok, actual, err := Verify(algo, []byte("abc"), "  "+strings.ToUpper(want)+"  ")
		if err != nil || !ok || actual != want {
			t.Errorf("Verify(%s) = (%v, %s, %v), want match", algo, ok, actual, err)
		}

		bad, _, err := Verify(algo, []byte("abd"), want)
		if err != nil || bad {
			t.Errorf("Verify(%s) should fail on mismatched data", algo)
		}
	}

	if _, err := Hash("unknown-hash", []byte("abc")); err == nil {
		t.Fatal("expected error for unsupported algorithm")
	}
}
