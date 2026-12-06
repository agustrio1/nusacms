package security

import "testing"

func TestPasswordHashAndVerify(t *testing.T) {
	h, err := NewPasswordHasher(PasswordParams{Memory: 8 * 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	enc, err := h.Hash("kata-sandi-panjang-123")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := h.Verify("kata-sandi-panjang-123", enc); !ok {
		t.Fatal("password benar harus lolos")
	}
	if ok, _ := h.Verify("salah", enc); ok {
		t.Fatal("password salah harus ditolak")
	}
	if _, err := h.Verify("x", "bukan-hash"); err == nil {
		t.Fatal("hash rusak harus error")
	}
	if err := ValidatePassword("pendek"); err == nil {
		t.Fatal("password pendek harus ditolak")
	}
}
