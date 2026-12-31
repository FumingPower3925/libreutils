package envelopev2

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
)

type legacyFixture struct {
	File            string `json:"file"`
	Algorithm       string `json:"algorithm"`
	Password        string `json:"password"`
	PlaintextBase64 string `json:"plaintextBase64"`
	Filename        string `json:"filename"`
	MIMEType        string `json:"mimeType"`
}

func TestV2CipherAndKDFMetadata(t *testing.T) {
	if len(Ciphers()) != 5 {
		t.Fatalf("got %d ciphers, want 5", len(Ciphers()))
	}
	if len(PasswordKDFs()) != 4 {
		t.Fatalf("got %d password KDFs, want 4", len(PasswordKDFs()))
	}

	wantKeyNonce := map[CipherID][2]int{
		CipherAES256GCM:         {32, 12},
		CipherXChaCha20Poly1305: {32, 24},
		CipherChaCha20Poly1305:  {32, 12},
		CipherAES192GCM:         {24, 12},
		CipherAES128GCM:         {16, 12},
	}
	for _, c := range Ciphers() {
		if !c.Valid() {
			t.Errorf("cipher %d invalid", c)
		}
		got := [2]int{c.KeySize(), c.NonceSize()}
		if got != wantKeyNonce[c] {
			t.Errorf("%s key/nonce = %v, want %v", c.Label(), got, wantKeyNonce[c])
		}
		parsed, err := ParseCipher(c.Slug())
		if err != nil || parsed != c {
			t.Errorf("ParseCipher(%q) = (%d, %v), want %d", c.Slug(), parsed, err, c)
		}
		parsed2, err := ParseCipher(c.Label())
		if err != nil || parsed2 != c {
			t.Errorf("ParseCipher(%q) = (%d, %v), want %d", c.Label(), parsed2, err, c)
		}
	}
	if _, err := ParseCipher("aes-256-cbc"); !errors.Is(err, ErrInvalidCipher) {
		t.Errorf("ParseCipher(aes-256-cbc) = %v, want ErrInvalidCipher", err)
	}

	for _, k := range PasswordKDFs() {
		if !k.Valid() {
			t.Errorf("KDF %d invalid", k)
		}
		parsed, err := ParseKDF(k.Slug())
		if err != nil || parsed != k {
			t.Errorf("ParseKDF(%q) = (%d, %v), want %d", k.Slug(), parsed, err, k)
		}
	}
	if _, err := ParseKDF("md5"); !errors.Is(err, ErrInvalidKDF) {
		t.Errorf("ParseKDF(md5) = %v, want ErrInvalidKDF", err)
	}
}

func TestV2FullMatrixRoundTrip(t *testing.T) {
	plaintext := []byte("LibreUtils v2 authenticated encryption payload — 日本語 🔐 \x00\xff")
	aad := []byte("context:invoice-2026-Q4")
	fastParams := KDFParams{
		Argon2Time:      envelope.MinArgon2Time,
		Argon2MemoryKiB: envelope.MinArgon2MemoryKiB,
		Argon2Threads:   1,
		Iterations:      envelope.MinIterations,
		ScryptLogN:      envelope.MinScryptLogN,
		ScryptR:         8,
		ScryptP:         1,
	}
	outputFormats := []OutputFormat{OutputBase64, OutputBase64URL, OutputHex, OutputArmor}
	keyFormats := []KeyFormat{KeyFormatHex, KeyFormatBase64, KeyFormatBase64URL}
	arbitraryKeyfile := bytes.Repeat([]byte("keyfile-entropy-material!"), 10)

	for _, c := range Ciphers() {
		t.Run(c.Label(), func(t *testing.T) {
			// 1. All 4 password KDFs × all 4 envelope output formats + AAD.
			for _, kdf := range PasswordKDFs() {
				t.Run("password/"+kdf.Slug(), func(t *testing.T) {
					env, meta, err := EncryptV2(plaintext, EncryptV2Options{
						Cipher:    c,
						KeyMode:   KeyModePassword,
						KDF:       kdf,
						KDFParams: fastParams,
						Password:  "correct horse battery staple",
						AAD:       aad,
					})
					if err != nil {
						t.Fatalf("EncryptV2: %v", err)
					}
					if !IsEnvelopeV2(env) {
						t.Fatal("IsEnvelopeV2 = false")
					}
					if meta.Format != envelope.MagicV2 || meta.Cipher != c.Label() || meta.KDF != kdf.Label() || !meta.HasAAD {
						t.Fatalf("unexpected meta: %+v", meta)
					}

					inspected, err := Inspect(env)
					if err != nil || inspected.Cipher != c.Label() || inspected.KDF != kdf.Label() || !inspected.HasAAD {
						t.Fatalf("Inspect = (%+v, %v)", inspected, err)
					}

					// Direct binary decrypt.
					res, err := DecryptAuto(env, DecryptV2Options{Password: "correct horse battery staple", AAD: aad})
					if err != nil || !bytes.Equal(res.Plaintext, plaintext) {
						t.Fatalf("DecryptAuto(binary) = (%+v, %v)", res, err)
					}

					// Every text output format round-trips through auto-detection.
					for _, ofmt := range outputFormats {
						encoded, err := FormatEnvelope(env, ofmt)
						if err != nil {
							t.Fatalf("FormatEnvelope(%s): %v", ofmt, err)
						}
						if ofmt == OutputArmor && (!strings.HasPrefix(encoded, envelope.ArmorHeader+"\n") || !strings.HasSuffix(encoded, "\n"+envelope.ArmorFooter)) {
							t.Fatalf("malformed ASCII armor:\n%s", encoded)
						}
						parsedRaw, detectedFmt, err := ParseEnvelopeText("  \n" + encoded + "\r\n")
						if err != nil {
							t.Fatalf("ParseEnvelopeText(%s): %v", ofmt, err)
						}
						if !bytes.Equal(parsedRaw, env) {
							t.Fatalf("ParseEnvelopeText(%s) decoded different bytes", ofmt)
						}
						if ofmt == OutputArmor && detectedFmt != OutputArmor {
							t.Errorf("detected format = %q, want %q", detectedFmt, OutputArmor)
						}
						if ofmt == OutputHex && detectedFmt != OutputHex {
							t.Errorf("detected format = %q, want %q", detectedFmt, OutputHex)
						}

						res2, err := DecryptAuto([]byte(encoded), DecryptV2Options{Password: "correct horse battery staple", AAD: aad})
						if err != nil || !bytes.Equal(res2.Plaintext, plaintext) {
							t.Fatalf("DecryptAuto(%s) failed: %v", ofmt, err)
						}
					}

					// Wrong password, missing AAD, tampered AAD all fail with ErrAuthFailed.
					if _, err := DecryptV2(env, DecryptV2Options{Password: "wrong", AAD: aad}); !errors.Is(err, envelope.ErrAuthFailed) {
						t.Errorf("wrong password err = %v, want ErrAuthFailed", err)
					}
					if _, err := DecryptV2(env, DecryptV2Options{Password: "correct horse battery staple"}); !errors.Is(err, envelope.ErrAuthFailed) {
						t.Errorf("missing AAD err = %v, want ErrAuthFailed", err)
					}
					if _, err := DecryptV2(env, DecryptV2Options{Password: "correct horse battery staple", AAD: []byte("other")}); !errors.Is(err, envelope.ErrAuthFailed) {
						t.Errorf("wrong AAD err = %v, want ErrAuthFailed", err)
					}
				})
			}

			// 2. Raw Symmetric Key in Hex, Base64, Base64URL + Raw+IV detached mode.
			rawKey := make([]byte, c.KeySize())
			rand.Read(rawKey)
			for _, kf := range keyFormats {
				encodedKey, err := FormatKey(rawKey, kf)
				if err != nil {
					t.Fatalf("FormatKey(%s): %v", kf, err)
				}
				parsedKey, err := ParseKey(encodedKey, kf, c.KeySize())
				if err != nil || !bytes.Equal(parsedKey, rawKey) {
					t.Fatalf("ParseKey(%s) = (%x, %v)", kf, parsedKey, err)
				}

				env, meta, err := EncryptV2(plaintext, EncryptV2Options{
					Cipher:  c,
					KeyMode: KeyModeRaw,
					RawKey:  parsedKey,
					IsFile:  true,
				})
				if err != nil {
					t.Fatalf("EncryptV2(raw/%s): %v", kf, err)
				}
				if meta.KeyMode != KeyModeRaw.Slug() || meta.KDF != KDFNone.Label() || !meta.IsFile {
					t.Fatalf("raw meta = %+v", meta)
				}
				res, err := DecryptAuto(env, DecryptV2Options{RawKey: parsedKey})
				if err != nil || !bytes.Equal(res.Plaintext, plaintext) || !res.Meta.IsFile {
					t.Fatalf("DecryptAuto(raw/%s) = (%+v, %v)", kf, res, err)
				}
				// Exact-length keyfile can also decrypt a RawKey envelope.
				resKF, err := DecryptV2(env, DecryptV2Options{Keyfile: parsedKey})
				if err != nil || !bytes.Equal(resKF.Plaintext, plaintext) {
					t.Fatalf("exact-length keyfile failed to decrypt raw-key envelope: %v", err)
				}
			}

			// Raw + IV detached mode (auto nonce and explicit nonce, with & without AAD).
			ct, usedNonce, err := EncryptRaw(plaintext, rawKey, nil, aad, c)
			if err != nil {
				t.Fatalf("EncryptRaw(auto nonce): %v", err)
			}
			if len(usedNonce) != c.NonceSize() {
				t.Fatalf("usedNonce len = %d, want %d", len(usedNonce), c.NonceSize())
			}
			plainRaw, err := DecryptRaw(ct, rawKey, usedNonce, aad, c)
			if err != nil || !bytes.Equal(plainRaw, plaintext) {
				t.Fatalf("DecryptRaw = (%q, %v)", plainRaw, err)
			}
			// Tampered AAD or nonce must fail.
			if _, err := DecryptRaw(ct, rawKey, usedNonce, []byte("bad"), c); !errors.Is(err, envelope.ErrAuthFailed) {
				t.Errorf("DecryptRaw wrong AAD = %v, want ErrAuthFailed", err)
			}
			badNonce := bytes.Clone(usedNonce)
			badNonce[0] ^= 1
			if _, err := DecryptRaw(ct, rawKey, badNonce, aad, c); !errors.Is(err, envelope.ErrAuthFailed) {
				t.Errorf("DecryptRaw wrong nonce = %v, want ErrAuthFailed", err)
			}

			// Explicit nonce round-trip.
			ct2, usedNonce2, err := EncryptRaw(plaintext, rawKey, usedNonce, aad, c)
			if err != nil || !bytes.Equal(usedNonce2, usedNonce) || !bytes.Equal(ct2, ct) {
				t.Fatalf("EncryptRaw with same key+nonce+aad must be deterministic: err=%v", err)
			}

			// 3. Keyfile mode: exact cipher key length (direct) AND arbitrary length (HKDF-SHA256).
			envDirect, metaDirect, err := EncryptV2(plaintext, EncryptV2Options{
				Cipher:  c,
				KeyMode: KeyModeKeyfileHKDF,
				Keyfile: rawKey,
			})
			if err != nil {
				t.Fatalf("EncryptV2(keyfile direct): %v", err)
			}
			if metaDirect.KeyMode != KeyModeKeyfileDirect.Slug() || metaDirect.KDF != KDFNone.Label() {
				t.Fatalf("direct keyfile meta = %+v", metaDirect)
			}
			if res, err := DecryptV2(envDirect, DecryptV2Options{Keyfile: rawKey}); err != nil || !bytes.Equal(res.Plaintext, plaintext) {
				t.Fatalf("DecryptV2(keyfile direct) = %v", err)
			}
			// RawKey can also decrypt a direct keyfile envelope.
			if res, err := DecryptV2(envDirect, DecryptV2Options{RawKey: rawKey}); err != nil || !bytes.Equal(res.Plaintext, plaintext) {
				t.Fatalf("RawKey decrypt of direct keyfile envelope failed: %v", err)
			}

			envHKDF, metaHKDF, err := EncryptV2(plaintext, EncryptV2Options{
				Cipher:  c,
				KeyMode: KeyModeKeyfileHKDF,
				Keyfile: arbitraryKeyfile,
			})
			if err != nil {
				t.Fatalf("EncryptV2(keyfile HKDF): %v", err)
			}
			if metaHKDF.KeyMode != KeyModeKeyfileHKDF.Slug() || metaHKDF.KDF != KDFHKDFSHA256.Label() {
				t.Fatalf("HKDF keyfile meta = %+v", metaHKDF)
			}
			if res, err := DecryptV2(envHKDF, DecryptV2Options{Keyfile: arbitraryKeyfile}); err != nil || !bytes.Equal(res.Plaintext, plaintext) {
				t.Fatalf("DecryptV2(keyfile HKDF) = %v", err)
			}
			// Wrong keyfile fails.
			otherKeyfile := bytes.Clone(arbitraryKeyfile)
			otherKeyfile[0] ^= 0xff
			if _, err := DecryptV2(envHKDF, DecryptV2Options{Keyfile: otherKeyfile}); !errors.Is(err, envelope.ErrAuthFailed) {
				t.Errorf("wrong keyfile err = %v, want ErrAuthFailed", err)
			}
		})
	}
}

func TestV2ProductionDefaults(t *testing.T) {
	if testing.Short() {
		t.Skip("derives keys at production work factors")
	}
	plain := []byte("production default parameters")
	for _, tc := range []struct {
		name       string
		cipher     CipherID
		kdf        KDFID
		wantDetail string
	}{
		{"Argon2id default", CipherAES256GCM, KDFArgon2id, "t=3, m=32 MiB, p=1"},
		{"XChaCha20 + Argon2id", CipherXChaCha20Poly1305, KDFArgon2id, "t=3, m=32 MiB, p=1"},
		{"PBKDF2-SHA256 default", CipherAES256GCM, KDFPBKDF2SHA256V2, "600000 rounds"},
		{"PBKDF2-SHA512 default", CipherChaCha20Poly1305, KDFPBKDF2SHA512, "210000 rounds"},
		{"scrypt default", CipherAES256GCM, KDFScrypt, "N=32768, r=8, p=1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, meta, err := EncryptV2(plain, EncryptV2Options{
				Cipher:   tc.cipher,
				KeyMode:  KeyModePassword,
				KDF:      tc.kdf,
				Password: "strong passphrase",
			})
			if err != nil {
				t.Fatalf("EncryptV2: %v", err)
			}
			if meta.KDFDetail != tc.wantDetail {
				t.Errorf("KDFDetail = %q, want %q", meta.KDFDetail, tc.wantDetail)
			}
			res, err := DecryptAuto(env, DecryptV2Options{Password: "strong passphrase"})
			if err != nil || !bytes.Equal(res.Plaintext, plain) {
				t.Fatalf("DecryptAuto = (%v, %v)", res, err)
			}
			if res.Meta.KDFDetail != tc.wantDetail {
				t.Errorf("decrypted KDFDetail = %q, want %q", res.Meta.KDFDetail, tc.wantDetail)
			}
		})
	}
}

func TestV2EveryHeaderByteAuthenticated(t *testing.T) {
	rawKey := make([]byte, 32)
	rand.Read(rawKey)

	// Test every single byte of a Raw-key XChaCha20 envelope (header + ciphertext + tag).
	envRaw, _, err := EncryptV2([]byte("header tamper check"), EncryptV2Options{
		Cipher:  CipherXChaCha20Poly1305,
		KeyMode: KeyModeRaw,
		RawKey:  rawKey,
	})
	if err != nil {
		t.Fatalf("EncryptV2(raw): %v", err)
	}
	for i := range len(envRaw) {
		tampered := bytes.Clone(envRaw)
		tampered[i] ^= 0x01
		if _, err := DecryptV2(tampered, DecryptV2Options{RawKey: rawKey}); err == nil {
			t.Fatalf("bitflip at byte %d of raw-key envelope was accepted", i)
		}
	}

	// Test every single byte of a Password+Argon2id envelope (including KDF params, flags, salt, nonce).
	envArgon, _, err := EncryptV2([]byte("argon2 header tamper check"), EncryptV2Options{
		Cipher:  CipherAES256GCM,
		KeyMode: KeyModePassword,
		KDF:     KDFArgon2id,
		KDFParams: KDFParams{
			Argon2Time:      2,
			Argon2MemoryKiB: envelope.MinArgon2MemoryKiB,
			Argon2Threads:   1,
		},
		Password: "pw",
	})
	if err != nil {
		t.Fatalf("EncryptV2(argon2): %v", err)
	}
	for i := range len(envArgon) {
		tampered := bytes.Clone(envArgon)
		tampered[i] ^= 0x01
		if i >= 12 && i <= 15 {
			m := binary.BigEndian.Uint32(tampered[12:16])
			if m >= envelope.MinArgon2MemoryKiB && m <= envelope.MaxArgon2MemoryKiB {
				binary.BigEndian.PutUint32(tampered[12:16], envelope.MinArgon2MemoryKiB+1024)
			}
		}
		if _, err := DecryptV2(tampered, DecryptV2Options{Password: "pw"}); err == nil {
			t.Fatalf("bitflip at byte %d of argon2 envelope was accepted", i)
		}
	}
}

func TestDecryptAutoBackwardsCompatibility(t *testing.T) {
	// 1. Existing LUE1 envelope (binary, Base64, Base64URL, Hex, ASCII Armor).
	lue1, err := envelope.EncryptWithIterations([]byte("legacy lue1 secret"), "pw", envelope.MinIterations)
	if err != nil {
		t.Fatal(err)
	}
	inputs := [][]byte{lue1}
	for _, ofmt := range []OutputFormat{OutputBase64, OutputBase64URL, OutputHex, OutputArmor} {
		s, err := FormatEnvelope(lue1, ofmt)
		if err != nil {
			t.Fatalf("FormatEnvelope(%s): %v", ofmt, err)
		}
		inputs = append(inputs, []byte(s))
	}
	for i, in := range inputs {
		res, err := DecryptAuto(in, DecryptV2Options{Password: "pw"})
		if err != nil || string(res.Plaintext) != "legacy lue1 secret" {
			t.Fatalf("LUE1 input %d: (%v, %v)", i, res, err)
		}
		if res.Meta.Format != envelope.Magic || res.Meta.Cipher != "AES-256-GCM" || res.Meta.KDF != "PBKDF2-HMAC-SHA256" {
			t.Errorf("LUE1 input %d meta = %+v", i, res.Meta)
		}
	}

	// 2. Existing legacy v1 fixtures (AES-128/192/256-GCM, text & file).
	legacyDir := filepath.Join("..", "testdata", "legacy_v1")
	raw, err := os.ReadFile(filepath.Join(legacyDir, "fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []legacyFixture
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		payload, err := os.ReadFile(filepath.Join(legacyDir, f.File))
		if err != nil {
			t.Fatal(err)
		}
		want, err := base64.StdEncoding.DecodeString(f.PlaintextBase64)
		if err != nil {
			t.Fatal(err)
		}
		res, err := DecryptAuto(payload, DecryptV2Options{Password: f.Password})
		if err != nil {
			t.Fatalf("DecryptAuto(%s): %v", f.File, err)
		}
		if !bytes.Equal(res.Plaintext, want) || res.Meta.Format != "Legacy v1" || res.Meta.Cipher != f.Algorithm || res.Meta.Filename != f.Filename {
			t.Fatalf("DecryptAuto(%s) mismatch: meta=%+v", f.File, res.Meta)
		}
	}
}

func TestV2KeyModeMismatchAndValidation(t *testing.T) {
	rawKey := make([]byte, 32)
	rand.Read(rawKey)

	envPass, _, err := EncryptV2([]byte("x"), EncryptV2Options{
		Cipher:    CipherAES256GCM,
		KeyMode:   KeyModePassword,
		KDF:       KDFPBKDF2SHA256V2,
		KDFParams: KDFParams{Iterations: envelope.MinIterations},
		Password:  "pw",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecryptV2(envPass, DecryptV2Options{RawKey: rawKey}); !errors.Is(err, ErrKeyModeMismatch) {
		t.Errorf("raw key on password envelope: %v, want ErrKeyModeMismatch", err)
	}

	envRaw, _, err := EncryptV2([]byte("x"), EncryptV2Options{
		Cipher:  CipherAES256GCM,
		KeyMode: KeyModeRaw,
		RawKey:  rawKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecryptV2(envRaw, DecryptV2Options{Password: "pw"}); !errors.Is(err, ErrKeyModeMismatch) {
		t.Errorf("password on raw envelope: %v, want ErrKeyModeMismatch", err)
	}
	if _, err := DecryptV2(envRaw, DecryptV2Options{RawKey: rawKey[:16]}); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("short key on raw envelope: %v, want ErrInvalidKey", err)
	}

	// Keyfile HKDF domain separation differs per cipher.
	kf := []byte("shared keyfile of arbitrary length > 32 bytes for hkdf test")
	k256, m1, err := DeriveKeyfileKey(CipherAES256GCM, kf)
	if err != nil || m1 != KeyModeKeyfileHKDF || len(k256) != 32 {
		t.Fatalf("DeriveKeyfileKey(AES256) = (%d, %v, %v)", len(k256), m1, err)
	}
	kCha, m2, err := DeriveKeyfileKey(CipherChaCha20Poly1305, kf)
	if err != nil || m2 != KeyModeKeyfileHKDF || len(kCha) != 32 {
		t.Fatalf("DeriveKeyfileKey(ChaCha20) = (%d, %v, %v)", len(kCha), m2, err)
	}
	if bytes.Equal(k256, kCha) {
		t.Error("HKDF keyfile derivation must be domain-separated by cipher")
	}

	// ParseKey validation.
	if _, err := ParseKey(hex.EncodeToString(rawKey[:16]), KeyFormatHex, 32); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("ParseKey wrong length = %v, want ErrInvalidKey", err)
	}
	if _, err := ParseKey("zzzz", KeyFormatHex, 0); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("ParseKey invalid hex = %v, want ErrInvalidKey", err)
	}
	if _, _, err := EncryptRaw([]byte("x"), rawKey, make([]byte, 12), nil, CipherXChaCha20Poly1305); !errors.Is(err, ErrInvalidNonce) {
		t.Errorf("EncryptRaw 12B nonce for XChaCha20 = %v, want ErrInvalidNonce", err)
	}
}

func FuzzDecryptV2(f *testing.F) {
	rawKey := make([]byte, 32)
	envRaw, _, _ := EncryptV2([]byte("seed"), EncryptV2Options{Cipher: CipherXChaCha20Poly1305, KeyMode: KeyModeRaw, RawKey: rawKey})
	envPass, _, _ := EncryptV2([]byte("seed"), EncryptV2Options{
		Cipher: CipherAES256GCM, KeyMode: KeyModePassword, KDF: KDFPBKDF2SHA256V2,
		KDFParams: KDFParams{Iterations: envelope.MinIterations}, Password: "pw",
	})
	armor, _ := FormatEnvelope(envRaw, OutputArmor)
	f.Add(envRaw, "pw", rawKey, []byte("aad"))
	f.Add(envPass, "pw", []byte(nil), []byte(nil))
	f.Add([]byte(armor), "", rawKey, []byte(nil))
	f.Add([]byte("LUE2\x02\x01\x01\x01\x00\x07"), "pw", []byte(nil), []byte(nil))

	f.Fuzz(func(t *testing.T, data []byte, password string, key []byte, aad []byte) {
		if len(data) >= v2FixedHeaderSize && IsEnvelopeV2(data) {
			kdf := KDFID(data[7])
			if kdf == KDFArgon2id || kdf == KDFScrypt || kdf == KDFPBKDF2SHA256V2 || kdf == KDFPBKDF2SHA512 {
				if _, err := Inspect(data); err != nil {
					return
				}
				return
			}
		}
		res, err := DecryptAuto(data, DecryptV2Options{Password: password, RawKey: key, AAD: aad})
		if (err == nil) != (res != nil) {
			t.Fatalf("DecryptAuto returned (%v, %v)", res, err)
		}
	})
}
