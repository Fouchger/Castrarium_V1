package auth

import (
	"strings"
	"testing"
)

func TestPasswordResetEmailBody_WithAppURL(t *testing.T) {
	body := passwordResetEmailBody("https://castrarium.example", "tok123")
	want := "https://castrarium.example/resetpassword/tok123"
	if !strings.Contains(body, want) {
		t.Errorf("body missing link %q:\n%s", want, body)
	}
}

func TestPasswordResetEmailBody_WithoutAppURL(t *testing.T) {
	body := passwordResetEmailBody("", "tok123")
	if !strings.Contains(body, "tok123") {
		t.Errorf("body missing raw token:\n%s", body)
	}
	if strings.Contains(body, "resetpassword") {
		t.Errorf("body should not contain a link path with no appURL configured:\n%s", body)
	}
}
