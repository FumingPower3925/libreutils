package archive

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"testing"
	"unicode/utf16"

	yzip "github.com/yeka/zip"
)

func TestEncryptedZIPRoundTripAES256(t *testing.T) {
	const password = "correct-horse-battery-staple"
	inputs := []InputFile{
		{Name: "notes/secret.txt", Data: []byte("top secret archive payload\n")},
		{Name: "data.bin", Data: bytes.Repeat([]byte{0xde, 0xad, 0xbe, 0xef}, 1024)},
		{Name: "empty.txt", Data: nil},
		{Name: "日本語/メモ.txt", Data: []byte("パスワード保護テスト")},
	}

	for _, level := range []CompressionLevel{LevelStore, LevelDefault, LevelBest} {
		t.Run(string(level), func(t *testing.T) {
			blob, err := CreateWithOptions(inputs, FormatZIP, CreateOptions{
				Level:    level,
				Password: password,
			})
			if err != nil {
				t.Fatalf("CreateWithOptions(%s): %v", level, err)
			}

			// List without password shows entries and flags Encrypted=true, Unlocked=false.
			noPassSrc := Source{Name: "secret.zip", Reader: bytes.NewReader(blob), Size: int64(len(blob))}
			listed, err := List(noPassSrc, Limits{})
			if err != nil {
				t.Fatalf("List(no password): %v", err)
			}
			if !listed.Encrypted || listed.Unlocked || len(listed.Entries) != len(inputs) {
				t.Fatalf("List(no password) = encrypted:%v unlocked:%v entries:%d", listed.Encrypted, listed.Unlocked, len(listed.Entries))
			}

			// Extract / ExtractOne / ExtractOneBounded / OpenExtractor without password return ErrPasswordRequired & ErrEncrypted.
			if _, err := Extract(noPassSrc, Limits{}); !errors.Is(err, ErrPasswordRequired) || !errors.Is(err, ErrEncrypted) {
				t.Fatalf("Extract(no password) err = %v, want ErrPasswordRequired", err)
			}
			if _, err := ExtractOne(noPassSrc, "notes/secret.txt", Limits{}); !errors.Is(err, ErrPasswordRequired) {
				t.Fatalf("ExtractOne(no password) err = %v, want ErrPasswordRequired", err)
			}
			if _, err := ExtractOneBounded(noPassSrc, "notes/secret.txt", 16, Limits{}); !errors.Is(err, ErrPasswordRequired) {
				t.Fatalf("ExtractOneBounded(no password) err = %v, want ErrPasswordRequired", err)
			}
			exNoPass, err := OpenExtractor(noPassSrc, Limits{})
			if err != nil {
				t.Fatalf("OpenExtractor(no password): %v", err)
			}
			_, err = exNoPass.Next()
			exNoPass.Close()
			if !errors.Is(err, ErrPasswordRequired) {
				t.Fatalf("Extractor.Next(no password) err = %v, want ErrPasswordRequired", err)
			}

			// Wrong password fails cleanly with ErrWrongPassword on List, Extract, ExtractOne, ExtractOneBounded, Extractor.
			wrongSrc := Source{Name: "secret.zip", Reader: bytes.NewReader(blob), Size: int64(len(blob)), Password: "wrong-password"}
			if _, err := List(wrongSrc, Limits{}); !errors.Is(err, ErrWrongPassword) {
				t.Fatalf("List(wrong password) err = %v, want ErrWrongPassword", err)
			}
			if _, err := Extract(wrongSrc, Limits{}); !errors.Is(err, ErrWrongPassword) {
				t.Fatalf("Extract(wrong password) err = %v, want ErrWrongPassword", err)
			}
			if _, err := ExtractOne(wrongSrc, "notes/secret.txt", Limits{}); !errors.Is(err, ErrWrongPassword) {
				t.Fatalf("ExtractOne(wrong password) err = %v, want ErrWrongPassword", err)
			}
			if _, err := ExtractOneBounded(wrongSrc, "notes/secret.txt", 16, Limits{}); !errors.Is(err, ErrWrongPassword) {
				t.Fatalf("ExtractOneBounded(wrong password) err = %v, want ErrWrongPassword", err)
			}
			exWrong, err := OpenExtractor(wrongSrc, Limits{})
			if err != nil {
				t.Fatalf("OpenExtractor(wrong password): %v", err)
			}
			_, err = exWrong.Next()
			exWrong.Close()
			if !errors.Is(err, ErrWrongPassword) {
				t.Fatalf("Extractor.Next(wrong password) err = %v, want ErrWrongPassword", err)
			}

			// Right password lists, previews, single-extracts, and full-extracts cleanly.
			goodSrc := Source{Name: "secret.zip", Reader: bytes.NewReader(blob), Size: int64(len(blob)), Password: password}
			unlockedList, err := List(goodSrc, Limits{})
			if err != nil {
				t.Fatalf("List(right password): %v", err)
			}
			if !unlockedList.Encrypted || !unlockedList.Unlocked || len(unlockedList.Entries) != len(inputs) {
				t.Fatalf("List(right password) = encrypted:%v unlocked:%v entries:%d", unlockedList.Encrypted, unlockedList.Unlocked, len(unlockedList.Entries))
			}

			one, err := ExtractOne(goodSrc, "notes/secret.txt", Limits{})
			if err != nil || string(one.Data) != "top secret archive payload\n" {
				t.Fatalf("ExtractOne(right password) = %+v, %v", one, err)
			}

			prev, err := ExtractOneBounded(goodSrc, "notes/secret.txt", 10, Limits{})
			if err != nil || !prev.Truncated || string(prev.Data) != "top secret" {
				t.Fatalf("ExtractOneBounded(right password) = %+v, %v", prev, err)
			}

			extracted, err := Extract(goodSrc, Limits{})
			if err != nil || len(extracted.Files) != len(inputs) {
				t.Fatalf("Extract(right password) = %+v, %v", extracted, err)
			}
			for i, want := range inputs {
				if extracted.Files[i].Name != want.Name || !bytes.Equal(extracted.Files[i].Data, want.Data) {
					t.Errorf("file[%d] = (%q, %dB), want (%q, %dB)", i, extracted.Files[i].Name, len(extracted.Files[i].Data), want.Name, len(want.Data))
				}
			}

			// Streaming Extractor round-trip.
			ex, err := OpenExtractor(goodSrc, Limits{})
			if err != nil {
				t.Fatalf("OpenExtractor(right password): %v", err)
			}
			defer ex.Close()
			got := map[string][]byte{}
			for {
				f, err := ex.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("Extractor.Next(right password): %v", err)
				}
				got[f.Name] = f.Data
			}
			for _, want := range inputs {
				if !bytes.Equal(got[want.Name], want.Data) {
					t.Errorf("Extractor %q mismatch", want.Name)
				}
			}
		})
	}
}

func TestEncryptedZIPZipCryptoAndSecurityChecks(t *testing.T) {
	const password = "legacy-zip-password"

	// Build a ZipCrypto (StandardEncryption) archive with a symlink and a regular file.
	var buf bytes.Buffer
	zw := yzip.NewWriter(&buf)

	linkHdr := &yzip.FileHeader{Name: "escape-link", Method: yzip.Store}
	linkHdr.SetMode(fs.ModeSymlink | 0o777)
	lw, err := zw.CreateHeader(linkHdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lw.Write([]byte("/etc/passwd")); err != nil {
		t.Fatal(err)
	}

	fw, err := zw.Encrypt("secret.txt", password, yzip.StandardEncryption)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("zipcrypto decrypted ok")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	blob := buf.Bytes()

	if _, err := Extract(Source{Name: "zc.zip", Data: blob}, Limits{}); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("ZipCrypto empty password err = %v, want ErrPasswordRequired", err)
	}
	if _, err := List(Source{Name: "zc.zip", Data: blob, Password: "nope"}, Limits{}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("ZipCrypto wrong password List err = %v, want ErrWrongPassword", err)
	}
	if _, err := Extract(Source{Name: "zc.zip", Data: blob, Password: "nope"}, Limits{}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("ZipCrypto wrong password Extract err = %v, want ErrWrongPassword", err)
	}

	res, err := Extract(Source{Name: "zc.zip", Data: blob, Password: password}, Limits{})
	if err != nil {
		t.Fatalf("ZipCrypto right password Extract: %v", err)
	}
	if len(res.Files) != 1 || res.Files[0].Name != "secret.txt" || string(res.Files[0].Data) != "zipcrypto decrypted ok" {
		t.Fatalf("ZipCrypto files = %+v", res.Files)
	}
	if len(res.Skipped) != 1 || res.Skipped[0].Name != "escape-link" || res.Skipped[0].Reason != reasonSymlink {
		t.Fatalf("ZipCrypto symlink was not skipped: %+v", res.Skipped)
	}

	// Verify zip-slip protection STILL holds on AES-256 encrypted ZIPs.
	var evilBuf bytes.Buffer
	ezw := yzip.NewWriter(&evilBuf)
	efw, err := ezw.Encrypt("../evil.txt", password, yzip.AES256Encryption)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = efw.Write([]byte("pwn"))
	_ = ezw.Close()
	if _, err := Extract(Source{Name: "evil.zip", Data: evilBuf.Bytes(), Password: password}, Limits{}); !errors.Is(err, ErrZipSlip) {
		t.Fatalf("encrypted zip-slip err = %v, want ErrZipSlip", err)
	}
}

func TestEncryptedRARAnd7zPasswords(t *testing.T) {
	t.Run("rar_encrypted_header", func(t *testing.T) {
		data := mustReadFile(t, "testdata/encrypted.rar")
		noPass := Source{Name: "encrypted.rar", Reader: bytes.NewReader(data), Size: int64(len(data))}
		if _, err := List(noPass, Limits{}); !errors.Is(err, ErrPasswordRequired) || !errors.Is(err, ErrEncrypted) {
			t.Fatalf("List(encrypted.rar, empty) err = %v, want ErrPasswordRequired", err)
		}
		if _, err := Extract(noPass, Limits{}); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("Extract(encrypted.rar, empty) err = %v, want ErrPasswordRequired", err)
		}

		// RAR5 encrypted-header archive with password check value (flag 0x01):
		// empty password returns ErrPasswordRequired and wrong password returns ErrWrongPassword.
		rar5 := buildEncryptedRAR5Header(t, "rar-secret-pw")
		if _, err := List(Source{Name: "enc5.rar", Data: rar5}, Limits{}); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("List(rar5, empty) err = %v, want ErrPasswordRequired", err)
		}
		if _, err := List(Source{Name: "enc5.rar", Data: rar5, Password: "wrong"}, Limits{}); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("List(rar5, wrong) err = %v, want ErrWrongPassword", err)
		}
	})

	t.Run("7z_encrypted_content", func(t *testing.T) {
		const pw = "sevenzip-secret-42"
		const content = "Hello from AES-256-SHA256 7z archive!\n"
		blob := buildEncrypted7z(t, "docs/secret.txt", []byte(content), pw)

		if got := DetectFormat("enc.7z", blob); got != Format7z {
			t.Fatalf("DetectFormat = %q, want 7z", got)
		}

		noPass := Source{Name: "enc.7z", Reader: bytes.NewReader(blob), Size: int64(len(blob))}
		// Content-encrypted 7z lists entries without password, then requires password on extract/preview.
		listed, err := List(noPass, Limits{})
		if err != nil || len(listed.Entries) != 1 || listed.Entries[0].Name != "docs/secret.txt" {
			t.Fatalf("List(7z noPass) = %+v, %v", listed, err)
		}
		if _, err := Extract(noPass, Limits{}); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("Extract(7z noPass) err = %v, want ErrPasswordRequired", err)
		}
		if _, err := ExtractOne(noPass, "docs/secret.txt", Limits{}); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("ExtractOne(7z noPass) err = %v, want ErrPasswordRequired", err)
		}

		// Wrong password fails cleanly with ErrWrongPassword on List, Extract, ExtractOne, OpenExtractor.
		wrong := Source{Name: "enc.7z", Reader: bytes.NewReader(blob), Size: int64(len(blob)), Password: "wrong-password"}
		if _, err := List(wrong, Limits{}); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("List(7z wrong) err = %v, want ErrWrongPassword", err)
		}
		if _, err := Extract(wrong, Limits{}); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("Extract(7z wrong) err = %v, want ErrWrongPassword", err)
		}
		if _, err := ExtractOne(wrong, "docs/secret.txt", Limits{}); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("ExtractOne(7z wrong) err = %v, want ErrWrongPassword", err)
		}

		// Right password unlocks and decrypts cleanly.
		good := Source{Name: "enc.7z", Reader: bytes.NewReader(blob), Size: int64(len(blob)), Password: pw}
		ul, err := List(good, Limits{})
		if err != nil || !ul.Unlocked || len(ul.Entries) != 1 {
			t.Fatalf("List(7z good) = %+v, %v", ul, err)
		}
		one, err := ExtractOne(good, "docs/secret.txt", Limits{})
		if err != nil || string(one.Data) != content {
			t.Fatalf("ExtractOne(7z good) = %+v, %v", one, err)
		}
		res, err := Extract(good, Limits{})
		if err != nil || len(res.Files) != 1 || string(res.Files[0].Data) != content {
			t.Fatalf("Extract(7z good) = %+v, %v", res, err)
		}
	})
}

func TestCompressionLevelsAllFormats(t *testing.T) {
	// Highly compressible payload so Store vs Best produces a large size gap.
	compressible := bytes.Repeat([]byte("LibreUtils archive compression level benchmark line 0123456789\n"), 800)
	inputs := []InputFile{
		{Name: "report.txt", Data: compressible},
		{Name: "sub/notes.txt", Data: []byte("second entry\n")},
	}
	single := []InputFile{{Name: "report.txt", Data: compressible}}

	// ZIP: Store vs Fast vs Default vs Best.
	zipSizes := map[CompressionLevel]int{}
	for _, lvl := range []CompressionLevel{LevelStore, LevelFast, LevelDefault, LevelBest} {
		blob, err := CreateWithOptions(inputs, FormatZIP, CreateOptions{Level: lvl})
		if err != nil {
			t.Fatalf("ZIP(%s): %v", lvl, err)
		}
		zipSizes[lvl] = len(blob)
		res, err := Extract(Source{Name: "a.zip", Data: blob}, Limits{})
		if err != nil || len(res.Files) != 2 || !bytes.Equal(res.Files[0].Data, compressible) {
			t.Fatalf("ZIP(%s) extract failed: %v", lvl, err)
		}
	}
	if zipSizes[LevelStore] <= zipSizes[LevelBest]*4 {
		t.Errorf("expected ZIP Store (%d B) to be much larger than Best (%d B)", zipSizes[LevelStore], zipSizes[LevelBest])
	}

	// Multi-file compressed tarballs across Fast, Default, Best (and Better for zst).
	for _, tc := range []struct {
		format Format
		levels []CompressionLevel
	}{
		{FormatTarGz, []CompressionLevel{LevelFast, LevelDefault, LevelBest}},
		{FormatTarZst, []CompressionLevel{LevelFast, LevelDefault, LevelBetter, LevelBest}},
		{FormatTarBz2, []CompressionLevel{LevelFast, LevelDefault, LevelBest}},
		{FormatTarXz, []CompressionLevel{LevelFast, LevelDefault, LevelBest}},
		{FormatTAR, []CompressionLevel{LevelStore, LevelDefault}},
	} {
		for _, lvl := range tc.levels {
			blob, err := CreateWithOptions(inputs, tc.format, CreateOptions{Level: lvl})
			if err != nil {
				t.Fatalf("%s(%s): %v", tc.format, lvl, err)
			}
			res, err := Extract(Source{Name: "a." + string(tc.format), Data: blob}, Limits{})
			if err != nil || len(res.Files) != 2 || !bytes.Equal(res.Files[0].Data, compressible) {
				t.Fatalf("%s(%s) round-trip failed: %v", tc.format, lvl, err)
			}
		}
	}

	// Single-file compressed formats across Fast, Default, Best.
	for _, tc := range []struct {
		format Format
		levels []CompressionLevel
	}{
		{FormatGzip, []CompressionLevel{LevelFast, LevelDefault, LevelBest}},
		{FormatZstd, []CompressionLevel{LevelFast, LevelDefault, LevelBetter, LevelBest}},
		{FormatBzip2, []CompressionLevel{LevelFast, LevelDefault, LevelBest}},
		{FormatXz, []CompressionLevel{LevelFast, LevelDefault, LevelBest}},
	} {
		for _, lvl := range tc.levels {
			blob, err := CreateWithOptions(single, tc.format, CreateOptions{Level: lvl})
			if err != nil {
				t.Fatalf("%s(%s): %v", tc.format, lvl, err)
			}
			res, err := Extract(Source{Name: "report.txt." + string(tc.format), Data: blob}, Limits{})
			if err != nil || len(res.Files) != 1 || !bytes.Equal(res.Files[0].Data, compressible) {
				t.Fatalf("%s(%s) round-trip failed: %v", tc.format, lvl, err)
			}
		}
	}

	// Validation errors: password on non-ZIP, Store on compressed non-ZIP, unknown level.
	if _, err := CreateWithOptions(inputs, FormatTarGz, CreateOptions{Password: "pw"}); err == nil {
		t.Error("expected password on tar.gz to fail")
	}
	if _, err := CreateWithOptions(inputs, FormatTarGz, CreateOptions{Level: LevelStore}); err == nil {
		t.Error("expected LevelStore on tar.gz to fail")
	}
	if _, err := CreateWithOptions(inputs, FormatZIP, CreateOptions{Level: CompressionLevel("turbo")}); err == nil {
		t.Error("expected unknown level to fail")
	}
}

// buildEncrypted7z constructs a minimal valid 7z archive containing a single
// file encrypted with standard 7z AES-256-CBC + SHA-256 key derivation.
func buildEncrypted7z(t *testing.T, filename string, plaintext []byte, password string) []byte {
	t.Helper()
	// Derive 7z AES-256 key with 2^12 = 4096 cycles (fast in tests, standard KDF).
	const cyclesPower = 12
	iv := []byte{0x10, 0x21, 0x32, 0x43, 0x54, 0x65, 0x76, 0x87, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	u16 := utf16.Encode([]rune(password))
	pwBytes := make([]byte, len(u16)*2)
	for i, r := range u16 {
		binary.LittleEndian.PutUint16(pwBytes[i*2:], r)
	}
	h := sha256.New()
	var counter [8]byte
	for i := range uint64(1 << cyclesPower) {
		_, _ = h.Write(pwBytes)
		binary.LittleEndian.PutUint64(counter[:], i)
		_, _ = h.Write(counter[:])
	}
	key := h.Sum(nil)

	// Pad plaintext to AES block boundary (16 bytes).
	paddedLen := ((len(plaintext) + aes.BlockSize - 1) / aes.BlockSize) * aes.BlockSize
	if paddedLen == 0 {
		paddedLen = aes.BlockSize
	}
	padded := make([]byte, paddedLen)
	copy(padded, plaintext)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext := make([]byte, paddedLen)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)

	// 7z AES coder properties: p[0] = 0x40 (IV present) | cyclesPower; p[1] = 7 (ivLen-1 => 8 bytes stored).
	aesProps := append([]byte{0x40 | cyclesPower, 7}, iv[:8]...)
	// 7z AES-256-SHA256 codec ID: 06 F1 07 01 (len 4) | 0x20 (has properties) = 0x24.
	codecID := []byte{0x06, 0xF1, 0x07, 0x01}

	var hdr bytes.Buffer
	writeU64 := func(v uint64) {
		if v < 0x80 {
			hdr.WriteByte(byte(v))
			return
		}
		if v < 0x4000 {
			hdr.WriteByte(byte(0x80 | (v >> 8)))
			hdr.WriteByte(byte(v & 0xff))
			return
		}
		t.Fatalf("buildEncrypted7z helper only encodes small values (<16384), got %d", v)
	}

	// kHeader (0x01)
	hdr.WriteByte(0x01)
	// kMainStreamsInfo (0x04)
	hdr.WriteByte(0x04)
	// kPackInfo (0x06)
	hdr.WriteByte(0x06)
	writeU64(0)                       // PackPos
	writeU64(1)                       // NumPackStreams
	hdr.WriteByte(0x09)               // kSize
	writeU64(uint64(len(ciphertext))) // packed size
	hdr.WriteByte(0x00)               // kEnd PackInfo

	// kUnPackInfo (0x07)
	hdr.WriteByte(0x07)
	hdr.WriteByte(0x0b) // kFolder
	writeU64(1)         // NumFolders
	hdr.WriteByte(0x00) // inline folder data
	// Folder: 1 coder (AES-256-SHA256)
	writeU64(1)
	hdr.WriteByte(byte(len(codecID) | 0x20)) // flags: idSize=4, hasAttributes=1
	hdr.Write(codecID)
	writeU64(uint64(len(aesProps)))
	hdr.Write(aesProps)
	hdr.WriteByte(0x0c)              // kCodersUnPackSize
	writeU64(uint64(len(plaintext))) // unpacked size
	hdr.WriteByte(0x00)              // kEnd UnPackInfo

	// kSubStreamsInfo (0x08) with CRC so wrong password fails integrity check cleanly.
	hdr.WriteByte(0x08)
	hdr.WriteByte(0x0a) // kCRC
	hdr.WriteByte(0x01) // all CRCs defined
	var crcBuf [4]byte
	binary.LittleEndian.PutUint32(crcBuf[:], crc32.ChecksumIEEE(plaintext))
	hdr.Write(crcBuf[:])
	hdr.WriteByte(0x00) // kEnd SubStreamsInfo

	hdr.WriteByte(0x00) // kEnd MainStreamsInfo

	// kFilesInfo (0x05)
	hdr.WriteByte(0x05)
	writeU64(1) // NumFiles
	// kName (0x11)
	nameU16 := utf16.Encode([]rune(filename))
	var nameBuf bytes.Buffer
	nameBuf.WriteByte(0x00) // inline filename data
	for _, r := range nameU16 {
		_ = binary.Write(&nameBuf, binary.LittleEndian, r)
	}
	nameBuf.Write([]byte{0x00, 0x00}) // UTF-16 NUL terminator
	hdr.WriteByte(0x11)
	writeU64(uint64(nameBuf.Len()))
	hdr.Write(nameBuf.Bytes())
	hdr.WriteByte(0x00) // kEnd FilesInfo
	hdr.WriteByte(0x00) // kEnd Header

	headerBytes := hdr.Bytes()

	// Build 32-byte signature header + ciphertext + nextHeader.
	var startHdr [20]byte
	binary.LittleEndian.PutUint64(startHdr[0:8], uint64(len(ciphertext)))
	binary.LittleEndian.PutUint64(startHdr[8:16], uint64(len(headerBytes)))
	binary.LittleEndian.PutUint32(startHdr[16:20], crc32.ChecksumIEEE(headerBytes))

	var out bytes.Buffer
	out.Write([]byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C, 0x00, 0x04})
	_ = binary.Write(&out, binary.LittleEndian, crc32.ChecksumIEEE(startHdr[:]))
	out.Write(startHdr[:])
	out.Write(ciphertext)
	out.Write(headerBytes)
	return out.Bytes()
}

// buildEncryptedRAR5Header builds a RAR5 archive with an encryption header
// block that carries a valid PBKDF2-SHA256 password verification check value.
func buildEncryptedRAR5Header(t *testing.T, password string) []byte {
	t.Helper()
	const kdfLog = 6 // 2^6 = 64 iterations for fast tests
	salt := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

	prf := hmac.New(sha256.New, []byte(password))
	_, _ = prf.Write(salt)
	_, _ = prf.Write([]byte{0, 0, 0, 1})
	tKey := prf.Sum(nil)
	u := bytes.Clone(tKey)
	var keys [3][]byte
	for idx, iters := range []int{(1 << kdfLog) - 1, 16, 16} {
		for range iters {
			prf.Reset()
			_, _ = prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range u {
				tKey[j] ^= u[j]
			}
		}
		keys[idx] = bytes.Clone(tKey)
	}
	pwCheck := make([]byte, 8)
	copy(pwCheck, keys[2][:8])
	for i, v := range keys[2][8:] {
		pwCheck[i&7] ^= v
	}
	sum := sha256.Sum256(pwCheck)
	pwCheck = append(pwCheck, sum[:4]...)

	// RAR5 encryption block: type=4, flags=0, version=0, encFlags=1 (pwCheck present), kdfCount=kdfLog, salt[16], pwCheck[12].
	var body bytes.Buffer
	body.WriteByte(4)      // header type: encryption (4)
	body.WriteByte(0)      // header flags
	body.WriteByte(0)      // encryption version: AES-256 (0)
	body.WriteByte(1)      // encryption flags: password check present
	body.WriteByte(kdfLog) // KDF count (log2)
	body.Write(salt)
	body.Write(pwCheck)

	var block bytes.Buffer
	block.WriteByte(byte(body.Len())) // vint header size (<128)
	block.Write(body.Bytes())

	var out bytes.Buffer
	out.Write([]byte{'R', 'a', 'r', '!', 0x1A, 0x07, 0x01, 0x00})
	_ = binary.Write(&out, binary.LittleEndian, crc32.ChecksumIEEE(block.Bytes()))
	out.Write(block.Bytes())
	return out.Bytes()
}
