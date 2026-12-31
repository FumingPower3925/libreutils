package textencode

import "testing"

func TestTextEncodeDecodeRoundTrip(t *testing.T) {
	sample := `<script>alert("Hello, 世界 & 100% + /?=")</script>`

	for _, mode := range Modes() {
		t.Run(mode, func(t *testing.T) {
			enc, err := Encode(mode, sample)
			if err != nil {
				t.Fatalf("Encode(%s): %v", mode, err)
			}
			if enc == sample {
				t.Fatalf("Encode(%s) did not transform sample", mode)
			}
			dec, err := Decode(mode, enc)
			if err != nil {
				t.Fatalf("Decode(%s): %v", mode, err)
			}
			if dec != sample {
				t.Fatalf("round-trip(%s) = %q, want %q", mode, dec, sample)
			}
		})
	}

	// Verify UTF-16 surrogate pair decoding in Unicode mode.
	dec, err := Decode(ModeUnicode, `\u0041\uD83D\uDE80`)
	if err != nil || dec != "A\U0001F680" {
		t.Fatalf("surrogate decode = (%q, %v)", dec, err)
	}

	if _, err := Encode("bogus", "hi"); err == nil {
		t.Fatal("expected error for unknown mode")
	}
}
