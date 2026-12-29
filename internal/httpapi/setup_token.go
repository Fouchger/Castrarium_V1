package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"sync"

	"github.com/Fouchger/Castrarium/internal/db"
)

// setupTokenHeader carries the setup token on the first sign-in.
const setupTokenHeader = "X-Setup-Token"

// SetupToken proves that whoever claims a new install can read its log. It is
// SETUP_TOKEN when set, and otherwise new at each start.
var SetupToken = sync.OnceValue(func() string {
	if token := os.Getenv("SETUP_TOKEN"); token != "" {
		return token
	}
	b := make([]byte, 8)
	rand.Read(b) // never fails
	return hex.EncodeToString(b)
})

// setupAllowed refuses a first sign-in without the setup token. Call it, while
// there is no account yet, before acting on anything the request names.
func setupAllowed(w http.ResponseWriter, r *http.Request) bool {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(setupTokenHeader)), []byte(SetupToken())) == 1 {
		return true
	}
	writeError(w, http.StatusForbidden, "Enter the setup token from the Castrarium log.")
	return false
}

// createOwnerError answers a first sign-in that could not create the owner.
func createOwnerError(w http.ResponseWriter, err error) {
	if errors.Is(err, db.ErrOwnerExists) {
		writeError(w, http.StatusConflict, "Castrarium has just been set up by another sign-in. Sign in again.")
		return
	}
	writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
}
