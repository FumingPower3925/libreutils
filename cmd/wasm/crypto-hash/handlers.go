//go:build js && wasm

package main

import (
	"errors"
	"fmt"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
)

const (
	// maxChunk bounds one hashUpdate or hashText call. The worker reads files
	// in pieces of 1 MiB.
	maxChunk = 16 << 20
	// maxHashes bounds the checksums in progress at once, so that a page
	// that never finishes them cannot grow the module without end.
	maxHashes = 16
	// maxPayload bounds what is encrypted or decrypted in one call.
	maxPayload = 256<<20 + envelope.Overhead
	// maxLegacyPayload bounds a legacy payload, which is Base64 text wrapped
	// around more Base64 and so roughly 1.8 times the size of its content.
	maxLegacyPayload = 2 * maxPayload
)

// The checksums in progress. Calls arrive one at a time, so no lock is needed.
var (
	hashes     = map[int]*checksum.MultiHasher{}
	lastHandle int
)

// hashInit(algorithm...) starts a checksum over the named algorithms and
// returns the handle the following calls refer to.
func hashInit(a wasmrt.Args) (any, error) {
	algorithms, err := a.Strings(0)
	if err != nil {
		return nil, err
	}
	hasher, err := checksum.NewMulti(algorithms...)
	if err != nil {
		return nil, err
	}
	if len(hashes) >= maxHashes {
		return nil, errors.New("too many checksums are in progress")
	}
	lastHandle++
	hashes[lastHandle] = hasher
	return wasmrt.Object{"handle": lastHandle, "algorithms": hasher.Algorithms()}, nil
}

func hasherFor(a wasmrt.Args) (int, *checksum.MultiHasher, error) {
	handle, err := a.Int(0)
	if err != nil {
		return 0, nil, err
	}
	hasher, ok := hashes[handle]
	if !ok {
		return 0, nil, fmt.Errorf("no checksum is in progress under handle %d", handle)
	}
	return handle, hasher, nil
}

// hashUpdate(handle, chunk) feeds the next part of the input.
func hashUpdate(a wasmrt.Args) (any, error) {
	_, hasher, err := hasherFor(a)
	if err != nil {
		return nil, err
	}
	chunk, err := a.Bytes(1, maxChunk)
	if err != nil {
		return nil, err
	}
	_, _ = hasher.Write(chunk)
	return wasmrt.Object{"size": hasher.Size()}, nil
}

// hashText(data, algorithm...) hashes a short input in one call and returns
// { digests, size }.
func hashText(a wasmrt.Args) (any, error) {
	data, err := a.Bytes(0, maxChunk)
	if err != nil {
		return nil, err
	}
	algorithms, err := a.Strings(1)
	if err != nil {
		return nil, err
	}
	hasher, err := checksum.NewMulti(algorithms...)
	if err != nil {
		return nil, err
	}
	_, _ = hasher.Write(data)
	return digestsOf(hasher), nil
}

func digestsOf(hasher *checksum.MultiHasher) wasmrt.Object {
	digests := wasmrt.Object{}
	for algorithm, digest := range hasher.Sums() {
		digests[algorithm] = digest
	}
	return wasmrt.Object{"digests": digests, "size": hasher.Size()}
}

// hashFinal(handle) returns the digests and forgets the checksum.
func hashFinal(a wasmrt.Args) (any, error) {
	handle, hasher, err := hasherFor(a)
	if err != nil {
		return nil, err
	}
	delete(hashes, handle)
	return digestsOf(hasher), nil
}

// hashAbort(handle) forgets a checksum that will not be finished. Aborting
// one that is already gone is not an error.
func hashAbort(a wasmrt.Args) (any, error) {
	handle, err := a.Int(0)
	if err != nil {
		return nil, err
	}
	delete(hashes, handle)
	return nil, nil
}

func payloadAndPassword(a wasmrt.Args, limit int) ([]byte, string, error) {
	data, err := a.Bytes(0, limit)
	if err != nil {
		return nil, "", err
	}
	password, err := a.String(1)
	if err != nil {
		return nil, "", err
	}
	return data, password, nil
}

// encrypt(plaintext, password) returns a LUE1 envelope.
func encrypt(a wasmrt.Args) (any, error) {
	plaintext, password, err := payloadAndPassword(a, maxPayload)
	if err != nil {
		return nil, err
	}
	sealed, err := envelope.Encrypt(plaintext, password)
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{"data": sealed}, nil
}

// decrypt(envelope, password) opens a LUE1 envelope.
func decrypt(a wasmrt.Args) (any, error) {
	sealed, password, err := payloadAndPassword(a, maxPayload)
	if err != nil {
		return nil, err
	}
	plaintext, err := envelope.Decrypt(sealed, password)
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{"data": plaintext}, nil
}

// decryptLegacy(payload, password) opens a payload written by the first
// LibreUtils release and returns what it says about the original file.
func decryptLegacy(a wasmrt.Args) (any, error) {
	payload, password, err := payloadAndPassword(a, maxLegacyPayload)
	if err != nil {
		return nil, err
	}
	opened, err := envelope.DecryptLegacyV1(string(payload), password)
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"data":       opened.Plaintext,
		"filename":   opened.Filename,
		"mimeType":   opened.MIMEType,
		"algorithm":  opened.Algorithm,
		"iterations": opened.Iterations,
	}, nil
}
