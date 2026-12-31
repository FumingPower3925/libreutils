//go:build js && wasm

package main

import (
	"errors"
	"image"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
)

const (
	// maxEncodedInput bounds an encoded image file handed to compress/decode.
	maxEncodedInput = 64 << 20
	// maxRGBAInput bounds a raw RGBA pixel buffer handed to encodeRGBA
	// (64 megapixels × 4 bytes).
	maxRGBAInput = imagecompress.DefaultMaxPixels * 4
)

// compress(data, format, quality, maxWidth, maxHeight) decodes a Go-supported
// image (JPEG, PNG, GIF animated/static, WebP, BMP, TIFF, ICO), optionally
// downscales and quantizes it, and returns the encoded bytes and metadata.
func compress(a wasmrt.Args) (any, error) {
	data, err := a.Bytes(0, maxEncodedInput)
	if err != nil {
		return nil, err
	}
	format, err := a.String(1)
	if err != nil {
		return nil, err
	}
	quality, err := a.Int(2)
	if err != nil {
		return nil, err
	}
	maxWidth, err := a.Int(3)
	if err != nil {
		return nil, err
	}
	maxHeight, err := a.Int(4)
	if err != nil {
		return nil, err
	}

	res, err := imagecompress.Compress(data, imagecompress.Options{
		Format:    imagecompress.Format(format),
		Quality:   quality,
		MaxWidth:  maxWidth,
		MaxHeight: maxHeight,
	})
	if err != nil {
		return nil, err
	}
	return resultObject(res), nil
}

// encodeRGBA(rgba, width, height, format, quality, maxWidth, maxHeight) encodes
// raw 8-bit non-premultiplied RGBA pixels (from browser-decoded AVIF or SVG).
func encodeRGBA(a wasmrt.Args) (any, error) {
	width, err := a.Int(1)
	if err != nil {
		return nil, err
	}
	height, err := a.Int(2)
	if err != nil {
		return nil, err
	}
	if width <= 0 || height <= 0 || width > imagecompress.DefaultMaxPixels/height {
		return nil, imagecompress.ErrImageTooLarge
	}
	expected := width * height * 4
	rgba, err := a.Bytes(0, min(expected, maxRGBAInput))
	if err != nil {
		return nil, err
	}
	if len(rgba) != expected {
		return nil, errors.New("pixel buffer length does not match width × height × 4")
	}
	format, err := a.String(3)
	if err != nil {
		return nil, err
	}
	quality, err := a.Int(4)
	if err != nil {
		return nil, err
	}
	maxWidth, err := a.Int(5)
	if err != nil {
		return nil, err
	}
	maxHeight, err := a.Int(6)
	if err != nil {
		return nil, err
	}

	img := &image.NRGBA{
		Pix:    rgba,
		Stride: width * 4,
		Rect:   image.Rect(0, 0, width, height),
	}
	res, err := imagecompress.EncodeNRGBA(img, imagecompress.Options{
		Format:    imagecompress.Format(format),
		Quality:   quality,
		MaxWidth:  maxWidth,
		MaxHeight: maxHeight,
	})
	if err != nil {
		return nil, err
	}
	return resultObject(res), nil
}

// decode(data, maxWidth, maxHeight) decodes a Go-supported image (such as TIFF,
// ICO or BMP) to flat NRGBA bytes so the browser canvas can encode it as WebP
// or AVIF or render a preview.
func decode(a wasmrt.Args) (any, error) {
	data, err := a.Bytes(0, maxEncodedInput)
	if err != nil {
		return nil, err
	}
	maxWidth, err := a.Int(1)
	if err != nil {
		return nil, err
	}
	maxHeight, err := a.Int(2)
	if err != nil {
		return nil, err
	}

	dec, err := imagecompress.Decode(data, imagecompress.Options{
		MaxWidth:  maxWidth,
		MaxHeight: maxHeight,
	})
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"rgba":       dec.RGBA,
		"format":     string(dec.Format),
		"origWidth":  dec.OrigWidth,
		"origHeight": dec.OrigHeight,
		"width":      dec.Width,
		"height":     dec.Height,
		"frames":     dec.Frames,
	}, nil
}

func resultObject(res *imagecompress.Result) wasmrt.Object {
	return wasmrt.Object{
		"data":         res.Data,
		"format":       string(res.Format),
		"mime":         imagecompress.MIME(res.Format),
		"origWidth":    res.OrigWidth,
		"origHeight":   res.OrigHeight,
		"width":        res.Width,
		"height":       res.Height,
		"originalSize": res.OriginalSize,
		"outputSize":   res.OutputSize,
		"frames":       res.Frames,
		"colors":       res.Colors,
	}
}
