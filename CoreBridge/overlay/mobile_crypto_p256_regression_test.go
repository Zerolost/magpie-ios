package plugin

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIOSVMTraeP256GenerationPEMPersistenceSigning(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := mobileProviderFixture(t, `export default function Plugin(){return {}}`)
	entry := filepath.Join(root, "bundle.js")
	vm, err := mobileLoadScoped(ctx, `const c=require('node:crypto')
module.exports.onRequest=async()=>{
  const pair=c.generateKeyPairSync('ec',{namedCurve:'prime256v1'})
  const publicPem=pair.publicKey.export({type:'spki',format:'pem'})
  const privatePem=pair.privateKey.export({type:'pkcs8',format:'pem'})
  const publicDer=pair.publicKey.export({type:'spki',format:'der'})
  const privateDer=pair.privateKey.export({type:'pkcs8',format:'der'})
  const saved=JSON.parse(JSON.stringify({publicPem,privatePem}))
  const message=Buffer.from('trae-p256-json-roundtrip','utf8')
  const signature=c.sign('sha256',message,saved.privatePem)
  const signatureFromBuffer=c.sign('sha256',message,Buffer.from(saved.privatePem,'utf8'))
  const tampered=Buffer.from(signature)
  tampered[tampered.length-1]^=1
  const encoded=c.generateKeyPairSync('ec',{namedCurve:'prime256v1',publicKeyEncoding:{type:'spki',format:'pem'},privateKeyEncoding:{type:'pkcs8',format:'pem'}})
  let invalidCurve=false, invalidDigest=false, publicSignRejected=false, cipherRejected=false
  try{c.generateKeyPairSync('ec',{namedCurve:'secp384r1'})}catch{invalidCurve=true}
  try{c.sign('sha1',message,saved.privatePem)}catch{invalidDigest=true}
  try{c.sign('sha256',message,pair.publicKey)}catch{publicSignRejected=true}
  try{c.generateKeyPairSync('ec',{namedCurve:'prime256v1',privateKeyEncoding:{type:'pkcs8',format:'pem',cipher:'aes-256-cbc',passphrase:'blocked'}})}catch{cipherRejected=true}
  return {
    publicPem,
    signatureHex:signature.toString('hex'),
    pemExportTypes:typeof publicPem==='string'&&typeof privatePem==='string',
    pemHeaders:publicPem.startsWith('-----BEGIN PUBLIC KEY-----')&&privatePem.startsWith('-----BEGIN PRIVATE KEY-----'),
    derExportBuffers:Buffer.isBuffer(publicDer)&&Buffer.isBuffer(privateDer),
    keyTypes:pair.publicKey.type==='public'&&pair.privateKey.type==='private'&&pair.privateKey.asymmetricKeyType==='ec',
    jsonRoundTripVerify:c.verify('sha256',message,saved.publicPem,signature),
    privatePemVerify:c.verify('sha256',message,saved.privatePem,signature),
    bufferPemSignVerify:c.verify('sha256',message,saved.publicPem,signatureFromBuffer),
    changedMessageRejected:!c.verify('sha256',Buffer.from('changed'),saved.publicPem,signature),
    changedSignatureRejected:!c.verify('sha256',message,saved.publicPem,tampered),
    encodedPemTypes:typeof encoded.publicKey==='string'&&typeof encoded.privateKey==='string',
    invalidCurve,invalidDigest,publicSignRejected,cipherRejected,
    derSignature:Buffer.isBuffer(signature)&&signature[0]===0x30
  }
}`, entry, root)
	if err != nil {
		t.Fatal(err)
	}
	if vm.worker != nil {
		t.Fatal("P-256 fixture unexpectedly has worker access")
	}
	var result struct {
		Body struct {
			PEMExportTypes           bool   `json:"pemExportTypes"`
			PEMHeaders               bool   `json:"pemHeaders"`
			DERExportBuffers         bool   `json:"derExportBuffers"`
			KeyTypes                 bool   `json:"keyTypes"`
			JSONRoundTripVerify      bool   `json:"jsonRoundTripVerify"`
			PrivatePEMVerify         bool   `json:"privatePemVerify"`
			BufferPEMSignVerify      bool   `json:"bufferPemSignVerify"`
			ChangedMessageRejected   bool   `json:"changedMessageRejected"`
			ChangedSignatureRejected bool   `json:"changedSignatureRejected"`
			EncodedPEMTypes          bool   `json:"encodedPemTypes"`
			InvalidCurve             bool   `json:"invalidCurve"`
			InvalidDigest            bool   `json:"invalidDigest"`
			PublicSignRejected       bool   `json:"publicSignRejected"`
			CipherRejected           bool   `json:"cipherRejected"`
			DERSignature             bool   `json:"derSignature"`
			PublicPEM                string `json:"publicPem"`
			SignatureHex             string `json:"signatureHex"`
		} `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatal(err)
	}
	body := result.Body
	if !body.PEMExportTypes || !body.PEMHeaders || !body.DERExportBuffers || !body.KeyTypes || !body.JSONRoundTripVerify || !body.PrivatePEMVerify || !body.BufferPEMSignVerify || !body.ChangedMessageRejected || !body.ChangedSignatureRejected || !body.EncodedPEMTypes || !body.InvalidCurve || !body.InvalidDigest || !body.PublicSignRejected || !body.CipherRejected || !body.DERSignature {
		t.Fatalf("Trae P-256 mobile runtime result = %+v", body)
	}
	oracleDir := t.TempDir()
	oracleData, err := json.Marshal(struct {
		PublicPEM string `json:"publicPem"`
		Signature string `json:"signatureHex"`
	}{body.PublicPEM, body.SignatureHex})
	if err != nil {
		t.Fatal(err)
	}
	oraclePath := filepath.Join(oracleDir, "signature.json")
	if err := os.WriteFile(oraclePath, oracleData, 0600); err != nil {
		t.Fatal(err)
	}
	verifiedByNode := iosNode22Strict(t, oracleDir, "-e", `const c=require('node:crypto'),v=JSON.parse(require('node:fs').readFileSync(process.argv[1],'utf8'));process.stdout.write(String(c.verify('sha256',Buffer.from('trae-p256-json-roundtrip'),v.publicPem,Buffer.from(v.signatureHex,'hex'))))`, oraclePath)
	if verifiedByNode != "true" {
		t.Fatalf("Node 22 rejected P-256 signature from mobile VM: %s", verifiedByNode)
	}
	generated, err := mobileP256Generate()
	if err != nil {
		t.Fatal(err)
	}
	var keys struct {
		PublicKeyPEM  string `json:"publicKeyPem"`
		PrivateKeyPEM string `json:"privateKeyPem"`
	}
	if err := json.Unmarshal([]byte(generated), &keys); err != nil {
		t.Fatal(err)
	}
	message := []byte("validation-only-p256")
	signature, err := mobileP256Sign("sha256", keys.PrivateKeyPEM, message)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := mobileP256Verify("sha256", keys.PublicKeyPEM, message, signature)
	if err != nil || !verified {
		t.Fatalf("P-256 validation-only probe setup: verified=%t err=%v", verified, err)
	}
	validationSource := `const c=require('node:crypto')
module.exports.onRequest=({publicPem,privatePem,signatureHex})=>{
  const message=Buffer.from('validation-only-p256','utf8')
  let generateRejected=false,signRejected=false,verifyRejected=false
  try{c.generateKeyPairSync('ec',{namedCurve:'prime256v1'})}catch{generateRejected=true}
  try{c.sign('sha256',message,privatePem)}catch{signRejected=true}
  try{c.verify('sha256',message,publicPem,Buffer.from(signatureHex,'hex'))}catch{verifyRejected=true}
  return {generateRejected,signRejected,verifyRejected}
}`
	validationVM, err := mobileLoadScoped(ctx, validationSource, "", root)
	if err != nil {
		t.Fatal(err)
	}
	if !validationVM.validationOnly {
		t.Fatal("P-256 validation fixture unexpectedly allows native operations")
	}
	var validationResult struct {
		Body struct {
			GenerateRejected bool `json:"generateRejected"`
			SignRejected     bool `json:"signRejected"`
			VerifyRejected   bool `json:"verifyRejected"`
		} `json:"body"`
	}
	if err := validationVM.call(ctx, "onRequest", map[string]any{
		"publicPem":    keys.PublicKeyPEM,
		"privatePem":   keys.PrivateKeyPEM,
		"signatureHex": hex.EncodeToString(signature),
	}, &validationResult); err != nil {
		t.Fatal(err)
	}
	if !validationResult.Body.GenerateRejected || !validationResult.Body.SignRejected || !validationResult.Body.VerifyRejected {
		t.Fatalf("P-256 validation-only native operations were not all rejected: %+v", validationResult.Body)
	}
}
