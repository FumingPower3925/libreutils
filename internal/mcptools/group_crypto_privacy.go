package mcptools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/pkg/tools/certtool"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
	envelopev2 "github.com/FumingPower3925/libreutils/pkg/tools/envelope/v2"
	"github.com/FumingPower3925/libreutils/pkg/tools/jwttool"
	"github.com/FumingPower3925/libreutils/pkg/tools/passhash"
	"github.com/FumingPower3925/libreutils/pkg/tools/password"
	"github.com/FumingPower3925/libreutils/pkg/tools/sshkey"
	"github.com/FumingPower3925/libreutils/pkg/tools/totptool"
)

func cryptoPrivacyAdapters() []Adapter {
	return []Adapter{
		{
			Slug:    "jwt-inspector",
			Support: SupportFull,
			Example: map[string]any{"operation": "sign", "algorithm": "HS256", "payload": `{"sub":"123"}`, "password": "secret"},
			Ops: map[string]OpHandler{
				"decode": handleJWTDecode,
				"verify": handleJWTVerify,
				"sign":   handleJWTSign,
			},
		},
		{
			Slug:    "cert-decoder",
			Support: SupportFull,
			Example: map[string]any{"pem": "-----BEGIN CERTIFICATE-----\n...\n-----END CERTIFICATE-----"},
			Ops: map[string]OpHandler{
				"decode": handleCertDecode,
			},
		},
		{
			Slug:    "ssh-keygen",
			Support: SupportFull,
			Example: map[string]any{"operation": "generate", "algorithm": "ed25519", "output_path": "id_ed25519"},
			Ops: map[string]OpHandler{
				"generate": handleSSHGenerate,
				"inspect":  handleSSHInspect,
			},
		},
		{
			Slug:    "password-hasher",
			Support: SupportFull,
			Example: map[string]any{"operation": "hash", "password": "correct horse battery staple", "algorithm": "argon2id"},
			Ops: map[string]OpHandler{
				"hash":   handlePassHash,
				"verify": handlePassVerify,
				"parse":  handlePassParse,
			},
		},
		{
			Slug:    "password-generator",
			Support: SupportFull,
			Example: map[string]any{"operation": "password", "length": 20},
			Ops: map[string]OpHandler{
				"password":   handlePasswordGen,
				"passphrase": handlePassphraseGen,
			},
		},
		{
			Slug:    "totp-authenticator",
			Support: SupportFull,
			Example: map[string]any{"operation": "parse_uri", "uri": "otpauth://totp/Example:alice@example.com?issuer=Example"},
			Ops: map[string]OpHandler{
				"totp":      handleTOTP,
				"hotp":      handleHOTP,
				"parse_uri": handleOTPParseURI,
				"build_uri": handleOTPBuildURI,
			},
		},
		{
			Slug:    "checksum-generator",
			Support: SupportFull,
			Example: map[string]any{"operation": "hash", "text": "hello", "algorithms": []string{"sha256", "blake3"}},
			Ops: map[string]OpHandler{
				"hash":   handleChecksumHash,
				"verify": handleChecksumVerify,
			},
		},
		{
			Slug:    "encryption-decryption",
			Support: SupportFull,
			Example: map[string]any{"operation": "encrypt", "text": "secret note", "password_env": "MY_PASSPHRASE"},
			Ops: map[string]OpHandler{
				"encrypt": handleEncrypt,
				"decrypt": handleDecrypt,
				"inspect": handleEncryptInspect,
			},
		},
	}
}

func handleJWTDecode(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Token string `json:"token"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	tok, err := jwttool.Parse(in.Token)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("token")
	}
	headerPretty, _ := jwttool.Pretty(tok.HeaderJSON)
	payloadPretty, _ := jwttool.Pretty(tok.PayloadJSON)
	return mcp.SuccessResult(map[string]any{
		"algorithm": tok.Algorithm,
		"critical":  tok.Critical,
		"header":    headerPretty,
		"payload":   payloadPretty,
		"analysis":  jwttool.Analyze(tok.PayloadJSON, time.Now().UTC()),
	})
}

func handleJWTVerify(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Token           string `json:"token"`
		Password        string `json:"password"`
		PasswordEnv     string `json:"password_env"`
		PasswordFile    string `json:"password_file"`
		Base64URLSecret bool   `json:"base64url_secret"`
		PublicKey       string `json:"public_key"`
		PublicKeyPath   string `json:"public_key_path"`
		Kid             string `json:"kid"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	tok, err := jwttool.Parse(in.Token)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("token")
	}

	var key any
	if strings.HasPrefix(strings.ToUpper(tok.Algorithm), "HS") {
		secret, err := sb.ResolveSecret(in.Password, in.PasswordEnv, in.PasswordFile)
		if err != nil {
			return mcp.CallResult{}, err
		}
		key, err = jwttool.ParseSecret(secret, in.Base64URLSecret)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	} else {
		var keyBytes []byte
		if in.PublicKey != "" && in.PublicKeyPath != "" {
			return mcp.CallResult{}, mcp.ErrInvalidInput("provide either public_key or public_key_path, not both")
		}
		switch {
		case in.PublicKeyPath != "":
			keyBytes, err = sb.ReadFile(in.PublicKeyPath, 1<<20)
			if err != nil {
				return mcp.CallResult{}, err
			}
		case in.PublicKey != "":
			keyBytes = []byte(in.PublicKey)
		default:
			return mcp.CallResult{}, mcp.ErrInvalidInput("public_key or public_key_path is required for asymmetric JWT algorithms")
		}
		key, err = jwttool.ParsePublicKey(keyBytes, in.Kid)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	}

	verifyErr := jwttool.Verify(tok, key)
	valid := verifyErr == nil
	res := map[string]any{
		"valid":     valid,
		"algorithm": tok.Algorithm,
		"analysis":  jwttool.Analyze(tok.PayloadJSON, time.Now().UTC()),
	}
	if verifyErr != nil {
		res["verify_error"] = verifyErr.Error()
	}
	return mcp.SuccessResult(res)
}

func handleJWTSign(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Algorithm       string `json:"algorithm"`
		Payload         string `json:"payload"`
		Header          string `json:"header"`
		Password        string `json:"password"`
		PasswordEnv     string `json:"password_env"`
		PasswordFile    string `json:"password_file"`
		Base64URLSecret bool   `json:"base64url_secret"`
		PrivateKey      string `json:"private_key"`
		PrivateKeyPath  string `json:"private_key_path"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Algorithm, "algorithm"); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Payload, "payload"); err != nil {
		return mcp.CallResult{}, err
	}

	var key any
	var err error
	if strings.HasPrefix(strings.ToUpper(in.Algorithm), "HS") {
		secret, sErr := sb.ResolveSecret(in.Password, in.PasswordEnv, in.PasswordFile)
		if sErr != nil {
			return mcp.CallResult{}, sErr
		}
		key, err = jwttool.ParseSecret(secret, in.Base64URLSecret)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	} else {
		var keyBytes []byte
		if in.PrivateKey != "" && in.PrivateKeyPath != "" {
			return mcp.CallResult{}, mcp.ErrInvalidInput("provide either private_key or private_key_path, not both")
		}
		switch {
		case in.PrivateKeyPath != "":
			keyBytes, err = sb.ReadFile(in.PrivateKeyPath, 1<<20)
			if err != nil {
				return mcp.CallResult{}, err
			}
		case in.PrivateKey != "":
			keyBytes = []byte(in.PrivateKey)
		default:
			return mcp.CallResult{}, mcp.ErrInvalidInput("private_key or private_key_path is required for asymmetric JWT algorithms")
		}
		key, err = jwttool.ParsePrivateKey(keyBytes)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	}

	header := []byte(in.Header)
	if strings.TrimSpace(in.Header) == "" {
		hBytes, _ := json.Marshal(map[string]string{
			"alg": in.Algorithm,
			"typ": "JWT",
		})
		header = hBytes
	}
	token, err := jwttool.Sign(in.Algorithm, header, []byte(in.Payload), key)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"token":     token,
		"algorithm": in.Algorithm,
	})
}

func handleCertDecode(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		PEM         string `json:"pem"`
		InputBase64 string `json:"input_base64"`
		InputPath   string `json:"input_path"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	var data []byte
	var err error
	if in.PEM != "" {
		if in.InputBase64 != "" || in.InputPath != "" {
			return mcp.CallResult{}, mcp.ErrInvalidInput("provide only one of pem, input_base64, or input_path")
		}
		data = []byte(in.PEM)
	} else {
		data, _, err = sb.ReadInputBytes(in.InputPath, in.InputBase64, certtool.MaxInputBytes)
		if err != nil {
			return mcp.CallResult{}, err
		}
	}
	certs, err := certtool.Parse(data, time.Now().UTC())
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"count":        len(certs),
		"certificates": certs,
	})
}

func handleSSHGenerate(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Algorithm     string `json:"algorithm"`
		Comment       string `json:"comment"`
		OutputPath    string `json:"output_path"`
		Overwrite     bool   `json:"overwrite"`
		CreateDirs    bool   `json:"create_dirs"`
		InlinePrivate bool   `json:"inline_private"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if in.OutputPath == "" && !in.InlinePrivate {
		return mcp.CallResult{}, mcp.ErrInvalidInput("pass output_path to save the 0600 private key file, or set inline_private: true to return it inline").WithPath("output_path")
	}
	alg := stringOrDefault(in.Algorithm, sshkey.AlgEd25519)
	pair, err := sshkey.Generate(alg, in.Comment)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	out := map[string]any{
		"public_key":         pair.PublicKey,
		"key_type":           pair.Info.KeyType,
		"algorithm":          pair.Info.Algorithm,
		"bits":               pair.Info.Bits,
		"fingerprint_sha256": pair.Info.SHA256,
		"fingerprint_md5":    pair.Info.MD5,
		"randomart":          pair.Info.Randomart,
	}
	if in.OutputPath != "" {
		wRes, err := sb.WriteFile(in.OutputPath, []byte(pair.PrivateKey), mcp.WriteOptions{
			Overwrite:  in.Overwrite,
			CreateDirs: in.CreateDirs,
			Mode:       0o600,
		})
		if err != nil {
			return mcp.CallResult{}, err
		}
		out["private_key_file"] = wRes
	}
	if in.InlinePrivate {
		out["private_key"] = pair.PrivateKey
	}
	return mcp.SuccessResult(out)
}

func handleSSHInspect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		PublicKey      string `json:"public_key"`
		PrivateKeyPath string `json:"private_key_path"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if (in.PublicKey != "") == (in.PrivateKeyPath != "") {
		return mcp.CallResult{}, mcp.ErrInvalidInput("provide exactly one of public_key or private_key_path")
	}
	if in.PublicKey != "" {
		info, err := sshkey.InspectPublicKey(in.PublicKey)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("public_key")
		}
		return mcp.SuccessResult(info)
	}
	data, err := sb.ReadFile(in.PrivateKeyPath, 1<<20)
	if err != nil {
		return mcp.CallResult{}, err
	}
	info, err := sshkey.ParsePrivateKey(string(data))
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("private_key_path")
	}
	return mcp.SuccessResult(info)
}

func handlePassHash(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Password     string `json:"password"`
		PasswordEnv  string `json:"password_env"`
		PasswordFile string `json:"password_file"`
		Algorithm    string `json:"algorithm"`
		MemoryKiB    uint32 `json:"memory_kib"`
		Time         uint32 `json:"time"`
		Threads      uint8  `json:"threads"`
		KeyLen       uint32 `json:"key_len"`
		BcryptCost   int    `json:"bcrypt_cost"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	secret, err := sb.ResolveSecret(in.Password, in.PasswordEnv, in.PasswordFile)
	if err != nil {
		return mcp.CallResult{}, err
	}
	encoded, parsed, err := passhash.Hash(secret, passhash.HashOptions{
		Algorithm:  stringOrDefault(in.Algorithm, passhash.AlgArgon2id),
		MemoryKiB:  in.MemoryKiB,
		Time:       in.Time,
		Threads:    in.Threads,
		KeyLen:     in.KeyLen,
		BcryptCost: in.BcryptCost,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"hash":   encoded,
		"parsed": parsed,
	})
}

func handlePassVerify(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Password     string `json:"password"`
		PasswordEnv  string `json:"password_env"`
		PasswordFile string `json:"password_file"`
		Hash         string `json:"hash"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Hash, "hash"); err != nil {
		return mcp.CallResult{}, err
	}
	secret, err := sb.ResolveSecret(in.Password, in.PasswordEnv, in.PasswordFile)
	if err != nil {
		return mcp.CallResult{}, err
	}
	matched, parsed, err := passhash.Verify(secret, in.Hash)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"matched": matched,
		"parsed":  parsed,
	})
}

func handlePassParse(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Hash string `json:"hash"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	parsed, err := passhash.ParseHash(in.Hash)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("hash")
	}
	return mcp.SuccessResult(parsed)
}

func handlePasswordGen(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Length           *int  `json:"length"`
		Uppercase        *bool `json:"uppercase"`
		Lowercase        *bool `json:"lowercase"`
		Digits           *bool `json:"digits"`
		Symbols          *bool `json:"symbols"`
		ExcludeAmbiguous bool  `json:"exclude_ambiguous"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	opts := password.PasswordOptions{
		Length:           intOrDefault(in.Length, 20),
		Uppercase:        boolOrDefaultTrue(in.Uppercase),
		Lowercase:        boolOrDefaultTrue(in.Lowercase),
		Digits:           boolOrDefaultTrue(in.Digits),
		Symbols:          boolOrDefaultTrue(in.Symbols),
		ExcludeAmbiguous: in.ExcludeAmbiguous,
	}
	val, err := password.GeneratePassword(opts)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	ent, _ := password.EstimatePasswordEntropy(opts)
	return mcp.SuccessResult(map[string]any{
		"password": val,
		"entropy":  ent,
	})
}

func handlePassphraseGen(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Words         *int   `json:"words"`
		Separator     string `json:"separator"`
		Capitalize    bool   `json:"capitalize"`
		IncludeNumber bool   `json:"include_number"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	opts := password.PassphraseOptions{
		Words:         intOrDefault(in.Words, 6),
		Separator:     in.Separator,
		Capitalize:    in.Capitalize,
		IncludeNumber: in.IncludeNumber,
	}
	val, err := password.GeneratePassphrase(opts)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	ent, _ := password.EstimatePassphraseEntropy(opts)
	return mcp.SuccessResult(map[string]any{
		"passphrase": val,
		"entropy":    ent,
	})
}

func handleTOTP(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Secret    string `json:"secret"`
		UnixSec   *int64 `json:"unix_sec"`
		Period    int64  `json:"period"`
		Digits    int    `json:"digits"`
		Algorithm string `json:"algorithm"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	sec, _, err := totptool.DecodeSecret(in.Secret)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("secret")
	}
	unixSec := time.Now().Unix()
	if in.UnixSec != nil {
		unixSec = *in.UnixSec
	}
	period := in.Period
	if period <= 0 {
		period = totptool.DefaultPeriod
	}
	digits := in.Digits
	if digits <= 0 {
		digits = 6
	}
	alg := stringOrDefault(in.Algorithm, totptool.AlgSHA1)
	win, err := totptool.TOTPWindow(sec, unixSec, period, digits, alg)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(win)
}

func handleHOTP(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Secret    string  `json:"secret"`
		Counter   *uint64 `json:"counter"`
		Digits    int     `json:"digits"`
		Algorithm string  `json:"algorithm"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if in.Counter == nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput("counter is required").WithPath("counter")
	}
	sec, _, err := totptool.DecodeSecret(in.Secret)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("secret")
	}
	digits := in.Digits
	if digits <= 0 {
		digits = 6
	}
	alg := stringOrDefault(in.Algorithm, totptool.AlgSHA1)
	code, err := totptool.HOTP(sec, *in.Counter, digits, alg)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"code":      code,
		"formatted": totptool.FormatCode(code),
		"counter":   *in.Counter,
	})
}

func handleOTPParseURI(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		URI string `json:"uri"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := totptool.ParseURI(in.URI)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("uri")
	}
	return mcp.SuccessResult(res)
}

func handleOTPBuildURI(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Type      string `json:"type"`
		Issuer    string `json:"issuer"`
		Account   string `json:"account"`
		Secret    string `json:"secret"`
		Algorithm string `json:"algorithm"`
		Digits    int    `json:"digits"`
		Period    int64  `json:"period"`
		Counter   uint64 `json:"counter"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	uri, err := totptool.BuildURI(totptool.OTPAuth{
		Type:      stringOrDefault(in.Type, totptool.TypeTOTP),
		Issuer:    in.Issuer,
		Account:   in.Account,
		Secret:    in.Secret,
		Algorithm: stringOrDefault(in.Algorithm, totptool.AlgSHA1),
		Digits:    in.Digits,
		Period:    in.Period,
		Counter:   in.Counter,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{"uri": uri})
}

func handleChecksumHash(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text        *string  `json:"text"`
		InputPath   string   `json:"input_path"`
		InputBase64 string   `json:"input_base64"`
		Algorithms  []string `json:"algorithms"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	algos := in.Algorithms
	if len(algos) == 0 {
		algos = checksum.Defaults()
	}

	sources := 0
	if in.Text != nil {
		sources++
	}
	if in.InputPath != "" {
		sources++
	}
	if in.InputBase64 != "" {
		sources++
	}
	if sources != 1 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("provide exactly one of text, input_path, or input_base64")
	}

	if in.InputPath != "" {
		f, size, err := sb.OpenRead(in.InputPath)
		if err != nil {
			return mcp.CallResult{}, err
		}
		defer func() { _ = f.Close() }()
		if size > sb.MaxInputBytes {
			return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("file %q is %d bytes, exceeding the %d byte limit", in.InputPath, size, sb.MaxInputBytes))
		}
		sums, err := checksum.HashMultiReader(f, algos...)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
		return mcp.SuccessResult(map[string]any{
			"path":       in.InputPath,
			"bytes":      size,
			"algorithms": algos,
			"hashes":     sums,
		})
	}

	var data []byte
	if in.Text != nil {
		data = []byte(*in.Text)
	} else {
		var err error
		data, _, err = sb.ReadInputBytes("", in.InputBase64, 0)
		if err != nil {
			return mcp.CallResult{}, err
		}
	}
	mh, err := checksum.NewMulti(algos...)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("algorithms")
	}
	_, _ = mh.Write(data)
	return mcp.SuccessResult(map[string]any{
		"bytes":      len(data),
		"algorithms": mh.Algorithms(),
		"hashes":     mh.Sums(),
	})
}

func handleChecksumVerify(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text        *string `json:"text"`
		InputPath   string  `json:"input_path"`
		InputBase64 string  `json:"input_base64"`
		Algorithm   string  `json:"algorithm"`
		Expected    string  `json:"expected"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Algorithm, "algorithm"); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Expected, "expected"); err != nil {
		return mcp.CallResult{}, err
	}
	sources := 0
	if in.Text != nil {
		sources++
	}
	if in.InputPath != "" {
		sources++
	}
	if in.InputBase64 != "" {
		sources++
	}
	if sources != 1 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("provide exactly one of text, input_path, or input_base64")
	}

	var actual string
	var matched bool
	if in.InputPath != "" {
		f, size, err := sb.OpenRead(in.InputPath)
		if err != nil {
			return mcp.CallResult{}, err
		}
		defer func() { _ = f.Close() }()
		if size > sb.MaxInputBytes {
			return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("file %q exceeds limit", in.InputPath))
		}
		var err2 error
		actual, err2 = checksum.HashReader(in.Algorithm, f)
		if err2 != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err2.Error())
		}
		matched = checksum.Equal(actual, in.Expected)
	} else {
		var data []byte
		if in.Text != nil {
			data = []byte(*in.Text)
		} else {
			var err error
			data, _, err = sb.ReadInputBytes("", in.InputBase64, 0)
			if err != nil {
				return mcp.CallResult{}, err
			}
		}
		var err error
		matched, actual, err = checksum.Verify(in.Algorithm, data, in.Expected)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	}
	canon, _ := checksum.Canonical(in.Algorithm)
	return mcp.SuccessResult(map[string]any{
		"algorithm": canon,
		"matched":   matched,
		"actual":    actual,
		"expected":  strings.TrimSpace(in.Expected),
	})
}

func handleEncrypt(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text         *string `json:"text"`
		InputPath    string  `json:"input_path"`
		InputBase64  string  `json:"input_base64"`
		OutputPath   string  `json:"output_path"`
		Overwrite    bool    `json:"overwrite"`
		CreateDirs   bool    `json:"create_dirs"`
		Password     string  `json:"password"`
		PasswordEnv  string  `json:"password_env"`
		PasswordFile string  `json:"password_file"`
		Cipher       string  `json:"cipher"`
		KDF          string  `json:"kdf"`
		OutputFormat string  `json:"output_format"`
		AAD          string  `json:"aad"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	pass, err := sb.ResolveSecret(in.Password, in.PasswordEnv, in.PasswordFile)
	if err != nil {
		return mcp.CallResult{}, err
	}

	sources := 0
	if in.Text != nil {
		sources++
	}
	if in.InputPath != "" {
		sources++
	}
	if in.InputBase64 != "" {
		sources++
	}
	if sources != 1 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("provide exactly one of text, input_path, or input_base64")
	}

	var plain []byte
	isFile := false
	if in.Text != nil {
		plain = []byte(*in.Text)
	} else {
		isFile = in.InputPath != ""
		plain, _, err = sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
		if err != nil {
			return mcp.CallResult{}, err
		}
	}

	cipher := envelopev2.CipherAES256GCM
	if in.Cipher != "" {
		cipher, err = envelopev2.ParseCipher(in.Cipher)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("cipher")
		}
	}
	kdf := envelopev2.KDFArgon2id
	if in.KDF != "" {
		kdf, err = envelopev2.ParseKDF(in.KDF)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("kdf")
		}
	}

	envBytes, meta, err := envelopev2.EncryptV2(plain, envelopev2.EncryptV2Options{
		Cipher:   cipher,
		KeyMode:  envelopev2.KeyModePassword,
		KDF:      kdf,
		Password: pass,
		AAD:      []byte(in.AAD),
		IsFile:   isFile,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	outFmt := stringOrDefault(strings.ToLower(in.OutputFormat), "base64")
	if in.OutputPath != "" || outFmt == "binary" {
		outInfo, err := sb.WriteOutputBytes(in.OutputPath, envBytes, mcp.WriteOptions{
			Overwrite:  in.Overwrite,
			CreateDirs: in.CreateDirs,
		})
		if err != nil {
			return mcp.CallResult{}, err
		}
		return mcp.SuccessResult(map[string]any{
			"metadata": meta,
			"output":   outInfo,
		})
	}

	formatted, err := envelopev2.FormatEnvelope(envBytes, envelopev2.OutputFormat(outFmt))
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("output_format")
	}
	return mcp.SuccessResult(map[string]any{
		"format":     outFmt,
		"ciphertext": formatted,
		"metadata":   meta,
	})
}

func readEnvelopeInput(sb *mcp.Sandbox, text, inputPath, inputBase64 string) ([]byte, error) {
	sources := 0
	if text != "" {
		sources++
	}
	if inputPath != "" {
		sources++
	}
	if inputBase64 != "" {
		sources++
	}
	if sources != 1 {
		return nil, mcp.ErrInvalidInput("provide exactly one of text, input_path, or input_base64")
	}
	if text != "" {
		if b, _, err := envelopev2.ParseEnvelopeText(text); err == nil {
			return b, nil
		}
		return []byte(text), nil
	}
	data, _, err := sb.ReadInputBytes(inputPath, inputBase64, 0)
	if err != nil {
		return nil, err
	}
	// If a text-armored envelope was stored in a file, unwrap it transparently.
	if !envelopev2.IsEnvelopeV2(data) && utf8.Valid(data) {
		if b, _, parseErr := envelopev2.ParseEnvelopeText(string(data)); parseErr == nil {
			return b, nil
		}
	}
	return data, nil
}

func handleDecrypt(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text         string `json:"text"`
		InputPath    string `json:"input_path"`
		InputBase64  string `json:"input_base64"`
		OutputPath   string `json:"output_path"`
		Overwrite    bool   `json:"overwrite"`
		CreateDirs   bool   `json:"create_dirs"`
		Password     string `json:"password"`
		PasswordEnv  string `json:"password_env"`
		PasswordFile string `json:"password_file"`
		AAD          string `json:"aad"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	pass, err := sb.ResolveSecret(in.Password, in.PasswordEnv, in.PasswordFile)
	if err != nil {
		return mcp.CallResult{}, err
	}
	envBytes, err := readEnvelopeInput(sb, in.Text, in.InputPath, in.InputBase64)
	if err != nil {
		return mcp.CallResult{}, err
	}
	res, err := envelopev2.DecryptAuto(envBytes, envelopev2.DecryptV2Options{
		Password: pass,
		AAD:      []byte(in.AAD),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	if in.OutputPath != "" {
		outInfo, err := sb.WriteOutputBytes(in.OutputPath, res.Plaintext, mcp.WriteOptions{
			Overwrite:  in.Overwrite,
			CreateDirs: in.CreateDirs,
		})
		if err != nil {
			return mcp.CallResult{}, err
		}
		return mcp.SuccessResult(map[string]any{
			"metadata": res.Meta,
			"output":   outInfo,
		})
	}

	if utf8.Valid(res.Plaintext) && int64(len(res.Plaintext)) <= sb.InlineMaxBytes {
		return mcp.SuccessResult(map[string]any{
			"plaintext": string(res.Plaintext),
			"bytes":     len(res.Plaintext),
			"metadata":  res.Meta,
		})
	}
	outInfo, err := sb.WriteOutputBytes("", res.Plaintext, mcp.WriteOptions{})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"metadata": res.Meta,
		"output":   outInfo,
	})
}

func handleEncryptInspect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text        string `json:"text"`
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	envBytes, err := readEnvelopeInput(sb, in.Text, in.InputPath, in.InputBase64)
	if err != nil {
		return mcp.CallResult{}, err
	}
	meta, err := envelopev2.Inspect(envBytes)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(meta)
}
