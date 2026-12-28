package detect

import "testing"

func TestContentDetector_SSN(t *testing.T) {
	d := NewContentDetector()
	signals := d.Scan(map[string]any{
		"data": "Patient SSN is 987-65-4321",
	})
	if len(signals) == 0 {
		t.Fatal("expected SSN signal")
	}
	found := false
	for _, s := range signals {
		if s.Name == "ssn" {
			found = true
			if s.Severity != "critical" {
				t.Errorf("severity = %q, want critical", s.Severity)
			}
		}
	}
	if !found {
		t.Error("ssn pattern not matched")
	}
}

func TestContentDetector_CreditCard(t *testing.T) {
	d := NewContentDetector()
	// Using valid Visa test card not in KnownTestValues
	signals := d.Scan(map[string]any{
		"card": "4532015112830366",
	})
	found := false
	for _, s := range signals {
		if s.Name == "credit_card" {
			found = true
		}
	}
	if !found {
		t.Error("credit card pattern not matched")
	}
}

func TestContentDetector_AWSKey(t *testing.T) {
	d := NewContentDetector()
	// Using valid AWS key format not in KnownTestValues
	signals := d.Scan(map[string]any{
		"config": "AKIAT7VV7CZRPQX5EXXA",
	})
	found := false
	for _, s := range signals {
		if s.Name == "aws_key" {
			found = true
		}
	}
	if !found {
		t.Error("AWS key pattern not matched")
	}
}

func TestContentDetector_DestructiveSQL(t *testing.T) {
	d := NewContentDetector()
	signals := d.Scan(map[string]any{
		"sql": "DELETE FROM users WHERE id = 1",
	})
	found := false
	for _, s := range signals {
		if s.Name == "destructive_sql" {
			found = true
		}
	}
	if !found {
		t.Error("destructive SQL pattern not matched")
	}
}

func TestContentDetector_SensitivePath(t *testing.T) {
	d := NewContentDetector()
	signals := d.Scan(map[string]any{
		"path": "/etc/passwd",
	})
	found := false
	for _, s := range signals {
		if s.Name == "system_file" {
			found = true
		}
	}
	if !found {
		t.Error("system file pattern not matched")
	}
}

func TestContentDetector_Clean(t *testing.T) {
	d := NewContentDetector()
	signals := d.Scan(map[string]any{
		"name": "John",
		"age":  30,
	})
	if len(signals) != 0 {
		t.Errorf("expected 0 signals, got %d", len(signals))
	}
}

func TestContentDetector_NestedMap(t *testing.T) {
	d := NewContentDetector()
	// GitHub token format: ghp_ prefix + 36 alphanumeric characters (with word boundary)
	signals := d.Scan(map[string]any{
		"nested": map[string]any{
			"secret": "token: ghp_abcdefghijklmnopqrstuvwxyz1234567890 ",
		},
	})
	found := false
	for _, s := range signals {
		if s.Name == "github_token" {
			found = true
		}
	}
	if !found {
		t.Error("GitHub token in nested map not detected")
	}
}

func TestContentDetector_PrivateKey(t *testing.T) {
	d := NewContentDetector()
	signals := d.Scan(map[string]any{
		"key": "-----BEGIN RSA PRIVATE KEY-----\nMIIE...",
	})
	found := false
	for _, s := range signals {
		if s.Name == "private_key" {
			found = true
		}
	}
	if !found {
		t.Error("private key pattern not matched")
	}
}
