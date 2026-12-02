package notifications

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"os/exec"
	"strings"
	"testing"
)

func TestSubscriptionDraftWebCryptoInteroperability(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the browser cryptography fixture")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(spki)
	const browser = `
		import { sealSubscriptionDraft } from "../../telegram/pilot/mini-app/subscription-envelope.js";
		const spki = Uint8Array.from(Buffer.from(process.argv[1], "base64"));
		const plaintext = new Uint8Array(4608).fill(0xa6);
		try {
			await sealSubscriptionDraft(spki, "0".repeat(64), plaintext);
			throw new Error("Unpinned public key accepted");
		} catch (error) {
			if (error.message !== "Router encryption key did not match the enrollment") throw error;
		}
		process.stdout.write(await sealSubscriptionDraft(spki, process.argv[2], plaintext));
	`
	cmd := exec.Command(node, "--input-type=module", "--eval", browser,
		base64.StdEncoding.EncodeToString(spki), hex.EncodeToString(digest[:]))
	wire, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser crypto fixture failed: %v: %s", err, wire)
	}
	envelope := string(wire)
	plaintext, err := openSubscriptionDraft(key, envelope)
	if err != nil || !bytes.Equal(plaintext, bytes.Repeat([]byte{0xa6}, subscriptionDraftMaxPlaintext)) {
		t.Fatalf("browser ciphertext did not open: %v", err)
	}
	parts := strings.Split(envelope, ".")
	for i := range parts {
		changed := append([]string(nil), parts...)
		replacement := "A"
		if strings.HasPrefix(changed[i], replacement) {
			replacement = "B"
		}
		changed[i] = replacement + changed[i][1:]
		if _, err := openSubscriptionDraft(key, strings.Join(changed, ".")); err == nil {
			t.Errorf("accepted altered field %d", i)
		}
	}
	if _, err := openSubscriptionDraft(key, envelope+"."); err == nil {
		t.Error("accepted trailing field")
	}
}
