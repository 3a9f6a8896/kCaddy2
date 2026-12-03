package audit

import "testing"

func TestRedactPayload(t *testing.T) {
	in := map[string]any{"alias": "admin", "password": "secret"}
	out := RedactPayload(in)
	if out["alias"] != "admin" {
		t.Fatal("expected alias preserved")
	}
	if out["password"] != "[redacted]" {
		t.Fatal("expected password redacted")
	}
}

func TestRedactPayload_SensitiveKeys(t *testing.T) {
	keys := []string{"dkim_key", "value_encrypted", "enc_secret", "private_key", "signing_key"}
	for _, k := range keys {
		in := map[string]any{k: "super-secret-value", "alias": "admin"}
		out := RedactPayload(in)
		if out[k] != "[redacted]" {
			t.Fatalf("expected %s redacted, got %v", k, out[k])
		}
		if out["alias"] != "admin" {
			t.Fatal("expected alias preserved")
		}
	}
}
