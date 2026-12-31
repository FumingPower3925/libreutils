package main

// ToolMeta describes one client-side tool in the LibreUtils catalog.
type ToolMeta struct {
	Slug        string
	Name        string
	Description string
	Category    string
	EngineLabel string
	Keywords    string
}

// CategoryMeta describes a catalog filter category.
type CategoryMeta struct {
	ID   string
	Name string
}

var categories = []CategoryMeta{
	{ID: "all", Name: "All Tools"},
	{ID: "text", Name: "Text"},
	{ID: "encryption", Name: "Encryption"},
	{ID: "file", Name: "File"},
	{ID: "privacy", Name: "Privacy"},
	{ID: "image", Name: "Image"},
	{ID: "compression", Name: "Compression"},
}

var toolCatalog = []ToolMeta{
	{
		Slug:        "text-encoder",
		Name:        "Text Encoder / Decoder",
		Description: "Encode and decode Base64, Base64URL, URL percent-encoding, HTML entities, Hex, and Unicode escapes instantly.",
		Category:    "text",
		EngineLabel: "Zero-WASM JS",
		Keywords:    "base64 base64url url percent html entities hex unicode escape encode decode text",
	},
	{
		Slug:        "password-generator",
		Name:        "Password Generator",
		Description: "Generate cryptographically random passwords and memorable passphrases with live entropy estimates.",
		Category:    "encryption",
		EngineLabel: "Zero-WASM CSPRNG",
		Keywords:    "password passphrase generator random csprng entropy secure strong",
	},
	{
		Slug:        "encryption-decryption",
		Name:        "Encryptor / Decryptor",
		Description: "Authenticate and encrypt text or files with AES-256-GCM and PBKDF2-SHA256 using a versioned binary envelope.",
		Category:    "encryption",
		EngineLabel: "Web Crypto + Go WASM",
		Keywords:    "encrypt decrypt aes gcm pbkdf2 password cipher file crypto security",
	},
	{
		Slug:        "checksum-generator",
		Name:        "Checksum Generator",
		Description: "Compute and verify MD5, SHA-1, SHA-256, SHA-384, SHA-512, SHA3-256, and SHA3-512 digests locally.",
		Category:    "file",
		EngineLabel: "Lazy Go WASM",
		Keywords:    "checksum hash digest md5 sha1 sha256 sha384 sha512 sha3 verify integrity",
	},
	{
		Slug:        "metadata-scrubber",
		Name:        "Metadata Scrubber",
		Description: "Losslessly strip EXIF, XMP, IPTC, ID3, RIFF/INFO, MP4 atoms, and PDF metadata from files before sharing.",
		Category:    "privacy",
		EngineLabel: "Lazy Go WASM",
		Keywords:    "metadata scrub exif gps xmp iptc pdf jpeg png webp mp4 m4a mov mp3 wav privacy",
	},
	{
		Slug:        "image-compressor",
		Name:        "Image Compressor",
		Description: "Compress and proportionally resize JPEG, PNG, and WebP images with quality controls and live preview.",
		Category:    "image",
		EngineLabel: "Zero-WASM Canvas",
		Keywords:    "image compress resize webp jpeg png canvas optimize photo",
	},
	{
		Slug:        "archive-manager",
		Name:        "Archive Manager",
		Description: "Inspect, safely extract, and create ZIP, TAR, TAR.GZ, and GZ archives with zip-slip protection.",
		Category:    "compression",
		EngineLabel: "Lazy Go WASM",
		Keywords:    "archive zip tar gz tgz compress extract inspect zip-slip",
	},
}
