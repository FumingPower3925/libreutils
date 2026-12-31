package archive

import (
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	yzip "github.com/yeka/zip"
)

// openYekaZIP opens a ZIP reader with yeka/zip while guarding against panics
// on malformed extra headers in untrusted inputs.
func openYekaZIP(r io.ReaderAt, size int64) (zr *yzip.Reader, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			zr = nil
			err = fmt.Errorf("invalid zip archive: malformed header (%v)", rec)
		}
	}()
	zr, err = yzip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	return zr, nil
}

// winZipAESInfo inspects a yeka/zip File's extra field for the WinZip AES
// block (0x9901) without trusting malformed lengths.
func winZipAESInfo(extra []byte) (isAES bool, strength byte) {
	b := extra
	for len(b) >= 4 {
		tag := binary.LittleEndian.Uint16(b[0:2])
		sz := int(binary.LittleEndian.Uint16(b[2:4]))
		b = b[4:]
		if sz > len(b) {
			return false, 0
		}
		if tag == 0x9901 && sz >= 7 {
			return true, b[4]
		}
		b = b[sz:]
	}
	return false, 0
}

func aesOverhead(strength byte) (uint64, bool) {
	switch strength {
	case 1: // AES-128: 8-byte salt + 2-byte pwv + 10-byte HMAC
		return 20, true
	case 2: // AES-192: 12-byte salt + 2-byte pwv + 10-byte HMAC
		return 24, true
	case 3: // AES-256: 16-byte salt + 2-byte pwv + 10-byte HMAC
		return 28, true
	default:
		return 0, false
	}
}

// checkZipCryptoHeader checks the PKWARE 12-byte encryption header check byte
// before allocating the full entry buffer in yeka/zip's ZipCryptoDecryptor.
func checkZipCryptoHeader(r io.ReaderAt, f *yzip.File, password string) (bool, error) {
	off, err := f.DataOffset()
	if err != nil {
		return false, err
	}
	var enc [12]byte
	if _, err := r.ReadAt(enc[:], off); err != nil {
		return false, err
	}
	dec := yzip.NewZipCrypto([]byte(password)).Decrypt(enc[:])
	var expected byte
	if f.Flags&0x8 != 0 {
		expected = byte(f.ModifiedTime >> 8)
	} else {
		expected = byte(f.CRC32 >> 24)
	}
	return dec[11] == expected, nil
}

func isFlateCorrupt(err error) bool {
	if _, ok := errors.AsType[flate.CorruptInputError](err); ok {
		return true
	}
	if _, ok := errors.AsType[flate.InternalError](err); ok {
		return true
	}
	return false
}

func isYekaPasswordError(err error) bool {
	return errors.Is(err, yzip.ErrPassword) ||
		errors.Is(err, yzip.ErrAuthentication) ||
		errors.Is(err, yzip.ErrDecryption) ||
		errors.Is(err, yzip.ErrChecksum)
}

func wrapEncryptedZIPReadError(err error, name string) error {
	if errors.Is(err, ErrSizeLimitExceeded) {
		return err
	}
	if isYekaPasswordError(err) || errors.Is(err, io.ErrUnexpectedEOF) || isFlateCorrupt(err) {
		return fmt.Errorf("%w: could not decrypt %q", ErrWrongPassword, name)
	}
	return fmt.Errorf("read zip entry %q: %w", name, err)
}

// openEncryptedZIPEntry validates bounds and opens an encrypted ZIP entry
// through yeka/zip with panic protection.
func openEncryptedZIPEntry(r io.ReaderAt, f *yzip.File, name, password string, limits Limits) (rc io.ReadCloser, err error) {
	if password == "" {
		return nil, errPasswordRequired(fmt.Sprintf("%q is password-protected", name))
	}
	if f.CompressedSize64 > uint64(limits.MaxFileSize) {
		return nil, ErrSizeLimitExceeded
	}
	isAES, strength := winZipAESInfo(f.Extra)
	if isAES {
		minLen, ok := aesOverhead(strength)
		if !ok || f.CompressedSize64 < minLen {
			return nil, fmt.Errorf("invalid zip archive: malformed AES entry %q", name)
		}
	} else {
		if f.CompressedSize64 < 12 {
			return nil, fmt.Errorf("invalid zip archive: truncated encrypted entry %q", name)
		}
		ok, err := checkZipCryptoHeader(r, f, password)
		if err != nil {
			return nil, fmt.Errorf("open zip entry %q: %w", name, err)
		}
		if !ok {
			return nil, fmt.Errorf("%w: could not decrypt %q", ErrWrongPassword, name)
		}
	}

	defer func() {
		if rec := recover(); rec != nil {
			rc = nil
			err = fmt.Errorf("invalid zip archive: malformed encrypted entry %q (%v)", name, rec)
		}
	}()

	f.SetPassword(password)
	rc, err = f.Open()
	if err != nil {
		if isYekaPasswordError(err) {
			return nil, fmt.Errorf("%w: could not decrypt %q", ErrWrongPassword, name)
		}
		return nil, fmt.Errorf("open zip entry %q: %w", name, err)
	}
	return rc, nil
}

// verifyZIPPassword checks password against the first encrypted regular file
// in the archive so unlocking fails immediately on wrong passwords.
func verifyZIPPassword(r io.ReaderAt, size int64, password string, limits Limits) error {
	zr, err := openYekaZIP(r, size)
	if err != nil {
		return err
	}
	const maxVerifyBytes = 4 << 20 // 4 MiB
	for i, f := range zr.File {
		if i >= limits.MaxFiles {
			break
		}
		isDir, skipReason := modeEntryKind(f.Mode(), f.Name)
		if isDir || skipReason != "" || !f.IsEncrypted() {
			continue
		}
		name, err := safeName(f.Name)
		if err != nil {
			continue
		}
		rc, err := openEncryptedZIPEntry(r, f, name, password, limits)
		if err != nil {
			return err
		}
		// Read enough to verify AES HMAC (for entries <= 4 MiB) or ZipCrypto
		// flate + CRC32 (for entries <= 4 MiB). For larger AES entries,
		// Open() already validated the 2-byte password verification value.
		isAES, _ := winZipAESInfo(f.Extra)
		var readErr error
		if f.UncompressedSize64 <= maxVerifyBytes && f.CompressedSize64 <= maxVerifyBytes {
			_, readErr = io.Copy(io.Discard, io.LimitReader(rc, maxVerifyBytes+1))
		} else if !isAES {
			var probe [64 << 10]byte
			_, readErr = io.ReadFull(rc, probe[:])
			if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
				readErr = nil
			}
		}
		_ = rc.Close()
		if readErr != nil {
			return wrapEncryptedZIPReadError(readErr, name)
		}
		return nil
	}
	return nil
}

// writeEncryptedZIPStreams packs files into a WinZip AES-256 encrypted ZIP.
func writeEncryptedZIPStreams(w io.Writer, files []InputStream, now time.Time, buf []byte, level CompressionLevel, password string) error {
	zw := yzip.NewWriter(w)
	method := yzip.Deflate
	if level == LevelStore {
		method = yzip.Store
	}
	for _, f := range files {
		fh := &yzip.FileHeader{
			Name:   f.Name,
			Method: method,
		}
		fh.SetModTime(now)
		fh.Flags |= 0x800 // UTF-8 filename encoding
		fh.SetPassword(password)
		fh.SetEncryptionMethod(yzip.AES256Encryption)

		fw, err := zw.CreateHeader(fh)
		if err != nil {
			return err
		}
		n, err := io.CopyBuffer(fw, f.Reader, buf)
		if err != nil {
			return err
		}
		// yeka/zip writes the AES salt and password verifier on the first
		// Write call; ensure empty stored files still emit a valid AES header.
		if n == 0 && method == yzip.Store {
			if _, err := fw.Write(nil); err != nil {
				return err
			}
		}
	}
	return zw.Close()
}
