package install

import "testing"

func validInput() Input {
	return Input{
		SiteTitle:   "Situs Saya",
		Username:    "admin",
		Email:       "admin@example.com",
		DisplayName: "Admin",
		Password:    "sandi-kuat-123",
	}.Normalized()
}

func TestValidateOK(t *testing.T) {
	in := validInput()
	if errs := in.Validate(in.Password); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestNormalized(t *testing.T) {
	in := Input{
		SiteTitle: "  Judul  ",
		Username:  "  Admin ",
		Email:     " Admin@Example.COM ",
	}.Normalized()
	if in.SiteTitle != "Judul" || in.Username != "admin" || in.Email != "admin@example.com" {
		t.Fatalf("unexpected normalization: %+v", in)
	}
	if in.DisplayName != "admin" {
		t.Fatalf("display name should default to username, got %q", in.DisplayName)
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Input)
		confirm string
		field   string
	}{
		{"empty title", func(in *Input) { in.SiteTitle = "" }, "", "site_title"},
		{"short username", func(in *Input) { in.Username = "ab" }, "", "username"},
		{"bad username chars", func(in *Input) { in.Username = "Admin User" }, "", "username"},
		{"bad email", func(in *Input) { in.Email = "bukan-email" }, "", "email"},
		{"short password", func(in *Input) { in.Password = "pendek" }, "pendek", "password"},
		{"password equals username", func(in *Input) { in.Username = "adminadmin1"; in.Password = "adminadmin1" }, "adminadmin1", "password"},
		{"confirm mismatch", func(in *Input) {}, "beda-sandi-123", "password_confirm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := validInput()
			tt.mutate(&in)
			confirm := tt.confirm
			if confirm == "" {
				confirm = in.Password
			}
			errs := in.Validate(confirm)
			if _, ok := errs[tt.field]; !ok {
				t.Fatalf("expected error for %q, got %v", tt.field, errs)
			}
		})
	}
}
