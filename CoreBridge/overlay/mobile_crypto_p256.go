package plugin

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strings"

	"github.com/MoeForge/moejs"
)

const mobileP256PEMLimit = 16 << 10

func mobileP256Generate() (string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", errMobile
	}
	defer key.D.SetInt64(0)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", errMobile
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", errMobile
	}
	defer clear(privateDER)
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})
	if len(publicPEM) == 0 || len(privatePEM) == 0 || len(privatePEM) > mobileP256PEMLimit {
		return "", errMobile
	}
	value, err := json.Marshal(struct {
		PublicKeyPEM  string `json:"publicKeyPem"`
		PrivateKeyPEM string `json:"privateKeyPem"`
	}{string(publicPEM), string(privatePEM)})
	if err != nil {
		return "", errMobile
	}
	return string(value), nil
}

func mobileP256PEM(raw, expected string, parse func([]byte) error) error {
	if len(raw) == 0 || len(raw) > mobileP256PEMLimit {
		return errMobile
	}
	input := []byte(raw)
	defer clear(input)
	trimmed := bytes.TrimSpace(input)
	if !bytes.HasPrefix(trimmed, []byte("-----BEGIN "+expected+"-----")) {
		return errMobile
	}
	block, rest := pem.Decode(trimmed)
	if block == nil || block.Type != expected || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return errMobile
	}
	defer clear(block.Bytes)
	return parse(block.Bytes)
}

func mobileP256Curve(curve elliptic.Curve) bool {
	return curve != nil && curve.Params().Name == elliptic.P256().Params().Name
}

func mobileP256PublicValid(key *ecdsa.PublicKey) bool {
	return key != nil && mobileP256Curve(key.Curve) && key.X != nil && key.Y != nil && key.Curve.IsOnCurve(key.X, key.Y)
}

func mobileP256PrivateValid(key *ecdsa.PrivateKey) bool {
	if key == nil || !mobileP256Curve(key.Curve) || key.D == nil || key.X == nil || key.Y == nil {
		return false
	}
	order := key.Curve.Params().N
	if order == nil || key.D.Sign() <= 0 || key.D.Cmp(order) >= 0 || !key.Curve.IsOnCurve(key.X, key.Y) {
		return false
	}
	x, y := key.Curve.ScalarBaseMult(key.D.Bytes())
	return x != nil && y != nil && x.Cmp(key.X) == 0 && y.Cmp(key.Y) == 0
}

func mobileP256PrivateKey(raw string) (*ecdsa.PrivateKey, error) {
	var key *ecdsa.PrivateKey
	err := mobileP256PEM(raw, "PRIVATE KEY", func(der []byte) error {
		parsed, err := x509.ParsePKCS8PrivateKey(der)
		if err != nil {
			return errMobile
		}
		value, ok := parsed.(*ecdsa.PrivateKey)
		if !ok || !mobileP256PrivateValid(value) {
			if ok && value.D != nil {
				value.D.SetInt64(0)
			}
			return errMobile
		}
		key = value
		return nil
	})
	if err != nil {
		return nil, errMobile
	}
	return key, nil
}

func mobileP256PublicKey(raw string) (*ecdsa.PublicKey, error) {
	var key *ecdsa.PublicKey
	err := mobileP256PEM(raw, "PUBLIC KEY", func(der []byte) error {
		parsed, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			return errMobile
		}
		value, ok := parsed.(*ecdsa.PublicKey)
		if !ok || !mobileP256PublicValid(value) {
			return errMobile
		}
		key = value
		return nil
	})
	if err != nil {
		return nil, errMobile
	}
	return key, nil
}

func mobileP256Digest(digest string, message []byte) ([]byte, error) {
	if strings.ToLower(strings.TrimSpace(digest)) != "sha256" || len(message) > mobileLimit {
		return nil, errMobile
	}
	sum := sha256.Sum256(message)
	return sum[:], nil
}

func mobileP256Sign(digest, privatePEM string, message []byte) ([]byte, error) {
	key, err := mobileP256PrivateKey(privatePEM)
	if err != nil {
		return nil, errMobile
	}
	defer key.D.SetInt64(0)
	hash, err := mobileP256Digest(digest, message)
	if err != nil {
		return nil, errMobile
	}
	signature, err := ecdsa.SignASN1(rand.Reader, key, hash)
	if err != nil || len(signature) > 128 {
		return nil, errMobile
	}
	return signature, nil
}

func mobileP256Verify(digest, keyPEM string, message, signature []byte) (bool, error) {
	if len(signature) == 0 || len(signature) > 128 {
		return false, nil
	}
	var public *ecdsa.PublicKey
	var private *ecdsa.PrivateKey
	if len(keyPEM) <= mobileP256PEMLimit && strings.HasPrefix(strings.TrimSpace(keyPEM), "-----BEGIN PRIVATE KEY-----") {
		key, err := mobileP256PrivateKey(keyPEM)
		if err != nil {
			return false, errMobile
		}
		private = key
		public = &key.PublicKey
		defer private.D.SetInt64(0)
	} else {
		key, err := mobileP256PublicKey(keyPEM)
		if err != nil {
			return false, errMobile
		}
		public = key
	}
	hash, err := mobileP256Digest(digest, message)
	if err != nil {
		return false, errMobile
	}
	return ecdsa.VerifyASN1(public, hash, signature), nil
}

func (vm *mobileVM) mobileP256CryptoIO(op string, arg func(int) string) (moejs.Value, error) {
	if vm.validationOnly {
		return moejs.Undefined(), errMobile
	}
	switch op {
	case "p256Generate":
		raw, err := mobileP256Generate()
		if err != nil {
			return moejs.Undefined(), errMobile
		}
		return moejs.String(raw), nil
	case "p256Sign":
		message, err := mobileDecodeHex(arg(3), mobileLimit)
		if err != nil {
			return moejs.Undefined(), errMobile
		}
		signature, err := mobileP256Sign(arg(1), arg(2), message)
		if err != nil {
			return moejs.Undefined(), errMobile
		}
		return moejs.String(hex.EncodeToString(signature)), nil
	case "p256Verify":
		message, err := mobileDecodeHex(arg(3), mobileLimit)
		if err != nil {
			return moejs.Undefined(), errMobile
		}
		signature, err := mobileDecodeHex(arg(4), 128)
		if err != nil {
			return moejs.Bool(false), nil
		}
		verified, err := mobileP256Verify(arg(1), arg(2), message, signature)
		if err != nil {
			return moejs.Undefined(), errMobile
		}
		return moejs.Bool(verified), nil
	default:
		return moejs.Undefined(), errMobile
	}
}
