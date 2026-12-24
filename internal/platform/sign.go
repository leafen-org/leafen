package platform

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
)

// A package's signature: Ed25519 over signatureMessage and the package's
// digest, with a key in the form Leafen's signing keys take (leafen app key),
// so a developer signs their apps of both kinds with one key. The
// fingerprint a manifest names is the SHA-256 of the public key.

type signatureFile struct {
	Algorithm string `json:"algorithm"`
	PublicKey string `json:"publicKey"`
	Signature string `json:"signature"`
}

type keyFile struct {
	Algorithm  string `json:"algorithm"`
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

// verifySignature checks a signature over a digest and answers its key's
// fingerprint.
func verifySignature(raw []byte, digest string) (string, error) {
	signature := signatureFile{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&signature) != nil || signature.Algorithm != "ed25519" {
		return "", errors.New(SignatureName + " isn't an ed25519 signature")
	}
	key, keyErr := base64.StdEncoding.DecodeString(signature.PublicKey)
	signed, signedErr := base64.StdEncoding.DecodeString(signature.Signature)
	if keyErr != nil || signedErr != nil || len(key) != ed25519.PublicKeySize || len(signed) != ed25519.SignatureSize {
		return "", errors.New(SignatureName + " has a malformed key or signature")
	}
	if !ed25519.Verify(ed25519.PublicKey(key), []byte(signatureMessage+digest), signed) {
		return "", errors.New("the signature doesn't match the package's files")
	}
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:]), nil
}

// ErrNotSigningKey is a key file that isn't an ed25519 signing key: the
// command that signs says which of its program's commands makes one.
var ErrNotSigningKey = errors.New("the key file isn't an ed25519 signing key")

// SignPackage signs a package with a signing key file and answers the
// signed package — its files with signature.json in place of any it had —
// and the key's fingerprint. The manifest must name that fingerprint.
func SignPackage(data, key []byte) ([]byte, string, error) {
	files, _, err := unpack(data)
	if err != nil {
		return nil, "", err
	}
	manifest, _, err := readManifest(files)
	if err != nil {
		return nil, "", err
	}
	signing := keyFile{}
	if json.Unmarshal(key, &signing) != nil || signing.Algorithm != "ed25519" {
		return nil, "", ErrNotSigningKey
	}
	seed, err := base64.StdEncoding.DecodeString(signing.PrivateKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, "", errors.New("the key file's private key is malformed")
	}
	private := ed25519.NewKeyFromSeed(seed)
	public := private.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(public)
	fingerprint := hex.EncodeToString(sum[:])
	if manifest.Developer == nil || manifest.Developer.KeyFingerprint != fingerprint {
		return nil, fingerprint, errors.New("the manifest's developer.keyFingerprint must name this key: " + fingerprint)
	}
	signature, _ := json.MarshalIndent(signatureFile{Algorithm: "ed25519", PublicKey: base64.StdEncoding.EncodeToString(public),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(private, []byte(signatureMessage+digest(files))))}, "", "  ")
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	out := bytes.Buffer{}
	archive := zip.NewWriter(&out)
	for _, name := range append(names, SignatureName) {
		content := files[name]
		if name == SignatureName {
			content = signature
		}
		writer, err := archive.Create(name)
		if err == nil {
			_, err = writer.Write(content)
		}
		if err != nil {
			return nil, "", err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, "", err
	}
	if _, err := readPackage(out.Bytes()); err != nil {
		return nil, "", err
	}
	return out.Bytes(), fingerprint, nil
}
