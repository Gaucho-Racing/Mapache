package service

import "testing"

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := VerifyPassword("correct horse", h); !ok {
		t.Fatal("correct password rejected")
	}
	if ok, _ := VerifyPassword("wrong horse", h); ok {
		t.Fatal("wrong password accepted")
	}
	if _, err := VerifyPassword("x", "plaintext"); err == nil {
		t.Fatal("malformed hash accepted")
	}
	if h2, _ := HashPassword("correct horse"); h2 == h {
		t.Fatal("two hashes of the same password share a salt")
	}
}
