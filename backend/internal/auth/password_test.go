package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "" || hash[:10] != "$argon2id$" {
		t.Fatalf("unexpected hash format: %q", hash)
	}

	valid, err := VerifyPassword(hash, "correct horse battery staple")
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !valid {
		t.Fatal("expected password to verify")
	}

	valid, err = VerifyPassword(hash, "wrong password entirely")
	if err != nil {
		t.Fatalf("VerifyPassword wrong: %v", err)
	}
	if valid {
		t.Fatal("wrong password verified")
	}
}

func TestHashIsSalted(t *testing.T) {
	first, err := HashPassword("same password value")
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword("same password value")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two hashes of the same password are identical; salt is not random")
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	cases := []string{
		"",
		"not-a-hash",
		"$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=0,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$!!!$aGFzaA",
	}
	for _, input := range cases {
		if _, err := VerifyPassword(input, "anything"); err == nil {
			t.Fatalf("expected error for %q", input)
		}
	}
}
