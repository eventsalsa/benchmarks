package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
)

func main() {
	if len(os.Args) < 2 {
		die("usage: tools <mint-keys|nats-pub|nats-scan>")
	}
	switch os.Args[1] {
	case "mint-keys":
		mintKeys(os.Args[2:])
	case "nats-pub":
		natsPub(os.Args[2:])
	case "nats-scan":
		natsScan(os.Args[2:])
	default:
		die("unknown subcommand %q", os.Args[1])
	}
}

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func mintKeys(args []string) {
	if len(args) < 2 {
		die("usage: mint-keys <issuer> <audience>")
	}
	issuer, audience := args[0], args[1]
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		die("gen ed25519: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		die("marshal pubkey: %v", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))

	sign := func(sub, role string) string {
		hdr, _ := json.Marshal(map[string]string{"alg": "EdDSA", "typ": "JWT"})
		now := time.Now().UTC()
		pay, _ := json.Marshal(map[string]any{
			"sub":  sub,
			"role": role,
			"iss":  issuer,
			"aud":  []string{audience},
			"iat":  now.Unix(),
			"exp":  now.Add(time.Hour).Unix(),
		})
		signingInput := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pay)
		sig := ed25519.Sign(priv, []byte(signingInput))
		return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	}

	kek := make([]byte, 32)
	bidx := make([]byte, 32)
	pepper := make([]byte, 32)
	_, _ = rand.Read(kek)
	_, _ = rand.Read(bidx)
	_, _ = rand.Read(pepper)
	kekRing, _ := json.Marshal(map[string]string{"k1": base64.StdEncoding.EncodeToString(kek)})

	out := map[string]string{
		"AUTH_PUBLIC_KEY_PEM":     pubPEM,
		"RECEPTIONIST_TOKEN":      sign("rec-e2e", "receptionist"),
		"KIOSK_TOKEN":             sign("kiosk-e2e", "kiosk"),
		"CLINICIAN_TOKEN":         sign("clinician-e2e", "clinician"),
		"PRIVACY_OFFICER_TOKEN":   sign("po-e2e", "privacy_officer"),
		"KEK_RING_JSON":           string(kekRing),
		"BLIND_INDEX_HMAC_KEY":    base64.StdEncoding.EncodeToString(bidx),
		"KIOSK_CREDENTIAL_PEPPER": base64.StdEncoding.EncodeToString(pepper),
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		die("encode output: %v", err)
	}
}

func natsPub(args []string) {
	if len(args) < 3 {
		die("usage: nats-pub <url> <subject> <payload>")
	}
	nc, err := nats.Connect(args[0], nats.Timeout(5*time.Second))
	if err != nil {
		die("connect nats: %v", err)
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		die("jetstream: %v", err)
	}
	if _, err := js.Publish(args[1], []byte(args[2])); err != nil {
		die("publish: %v", err)
	}
	fmt.Println("published")
}

func natsScan(args []string) {
	if len(args) < 2 {
		die("usage: nats-scan <url> <canary1> [canary2...]")
	}
	nc, err := nats.Connect(args[0], nats.Timeout(5*time.Second))
	if err != nil {
		die("connect nats: %v", err)
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		die("jetstream: %v", err)
	}
	canaries := args[1:]
	for _, stream := range []string{"RECEPTION_EVENTS", "CONSULTATIONS_EVENTS"} {
		info, err := js.StreamInfo(stream)
		if err != nil {
			die("stream info %s: %v", stream, err)
		}
		for seq := uint64(1); seq <= info.State.LastSeq; seq++ {
			msg, err := js.GetMsg(stream, seq)
			if err != nil {
				continue
			}
			body := string(msg.Data)
			hdrs := fmt.Sprintf("%v", msg.Header)
			for _, c := range canaries {
				if strings.Contains(body, c) || strings.Contains(hdrs, c) {
					die("LEAK: canary %q found in stream %s seq %d", c, stream, seq)
				}
			}
		}
	}
	fmt.Println("ok: zero canaries in JetStream streams")
}
