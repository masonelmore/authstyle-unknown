package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"

	"golang.org/x/oauth2"
)

func main() {
	mock := httptest.NewServer(http.HandlerFunc(tokenHandler))
	defer mock.Close()

	cfg := &oauth2.Config{
		ClientID:     "test-client-id",
		ClientSecret: "test-client-secret",
		Endpoint: oauth2.Endpoint{
			TokenURL: mock.URL + "/token",
			// AuthStyle is unset, so it defaults to AuthStyleAutoDetect
			// (same value as AuthStyleUnknown). This triggers the two-pass
			// probe in RetrieveToken.
		},
	}

	_, err := cfg.Exchange(context.Background(), "fake-auth-code")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Exchange error: %v\n", err)
		os.Exit(1)
	}
}

// tokenHandler mocks the scenario where the bug surfaces:
// the correct auth style (header) fails due to a configuration error
// and consumes the authorization code. The probe retries with params,
// but gets a different error because the code is already used.
func tokenHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)

	_, _, hasHeader := r.BasicAuth()
	if hasHeader {
		fmt.Fprintln(os.Stderr, "-> Request 1: credentials in Authorization header")
		json.NewEncoder(w).Encode(map[string]string{
			"error":             "invalid_grant",
			"error_description": "Application requires a specific signing key that is not configured",
		})
		return
	}

	fmt.Fprintln(os.Stderr, "-> Request 2: credentials in form params (probe fallback)")
	json.NewEncoder(w).Encode(map[string]string{
		"error":             "invalid_grant",
		"error_description": "Authorization code has already been redeemed",
	})
}
