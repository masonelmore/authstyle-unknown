package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"

	"golang.org/x/oauth2"
)

func main() {
	headerAuth := flag.Bool("header-auth", false, "send credentials in Authorization header only (no probe)")
	flag.Parse()

	tenantID := requireEnv("ENTRA_TENANT_ID")
	clientID := requireEnv("ENTRA_CLIENT_ID")
	clientSecret := requireEnv("ENTRA_CLIENT_SECRET")

	cfg := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://login.microsoftonline.com/" + tenantID + "/oauth2/v2.0/authorize",
			TokenURL: "https://login.microsoftonline.com/" + tenantID + "/oauth2/v2.0/token",
			// Do NOT use the golang.org/x/oauth2/microsoft endpoint here.
			// It sets AuthStyle: AuthStyleInParams, which bypasses the probe
			// and defeats the purpose of this test.
		},
		RedirectURL: "http://localhost:8080/callback",
		Scopes:      []string{"openid"},
	}

	if *headerAuth {
		cfg.Endpoint.AuthStyle = oauth2.AuthStyleInHeader
		fmt.Println("Mode: AuthStyleInHeader (no probe, reveals the real error)")
	} else {
		fmt.Println("Mode: AuthStyleUnknown (two-pass probe, may swallow the real error)")
	}

	fmt.Printf("\nOpen this URL in your browser:\n\n  %s\n\n", cfg.AuthCodeURL("state"))

	done := make(chan struct{}, 1)
	srv := &http.Server{Addr: ":8080"}
	defer srv.Shutdown(context.Background())

	http.HandleFunc("/callback", handleCallback(cfg, *headerAuth, done))

	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "HTTP server error: %v\n", err)
			os.Exit(1)
		}
	}()

	fmt.Println("Waiting for callback on http://localhost:8080/callback ...")
	<-done
}

func handleCallback(cfg *oauth2.Config, headerAuth bool, done chan<- struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() { done <- struct{}{} }()

		if errMsg := r.URL.Query().Get("error"); errMsg != "" {
			desc := r.URL.Query().Get("error_description")
			fmt.Fprintf(w, "Authorization failed: %s\n%s", errMsg, desc)
			fmt.Fprintf(os.Stderr, "Authorization failed: %s: %s\n", errMsg, desc)
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "missing code", http.StatusBadRequest)
			fmt.Fprintln(os.Stderr, "Callback missing code parameter")
			return
		}
		fmt.Fprint(w, "Got authorization code. Check your terminal for results.")

		fmt.Println("\nExchanging authorization code for token...")
		_, err := cfg.Exchange(r.Context(), code)
		if err != nil {
			fmt.Fprintf(os.Stderr, "\nExchange error: %v\n", err)

			var re *oauth2.RetrieveError
			if errors.As(err, &re) {
				fmt.Fprintf(os.Stderr, "\nResponse body:\n%s\n", re.Body)
				printDiagnosis(re.Body, headerAuth)
			}
			return
		}

		fmt.Println("Token exchange succeeded (unexpected for a misconfigured app)")
	}
}

func printDiagnosis(body []byte, headerAuth bool) {
	var resp struct {
		ErrorCodes []int `json:"error_codes"`
	}
	if json.Unmarshal(body, &resp) != nil || len(resp.ErrorCodes) == 0 {
		return
	}
	code := resp.ErrorCodes[0]

	fmt.Fprintln(os.Stderr, "\n---")
	switch {
	case code == 54005 && !headerAuth:
		fmt.Fprintln(os.Stderr, "Got:      AADSTS54005 (authorization code already redeemed)")
		fmt.Fprintln(os.Stderr, "Expected: the real configuration error (hidden by the probe)")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "The two-pass auth style probe consumed the code on its first")
		fmt.Fprintln(os.Stderr, "request, then discarded that error. Re-run with -header-auth")
		fmt.Fprintln(os.Stderr, "to see the real error.")
	case code == 54005 && headerAuth:
		fmt.Fprintln(os.Stderr, "Got: AADSTS54005 (authorization code already redeemed)")
		fmt.Fprintln(os.Stderr, "The code was already used. Try again with a fresh authorization.")
	case headerAuth:
		fmt.Fprintf(os.Stderr, "Got: AADSTS%d (this is the real error from Entra ID)\n", code)
	default:
		fmt.Fprintf(os.Stderr, "Got: AADSTS%d\n", code)
	}
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "Required environment variable %s is not set\n", key)
		os.Exit(1)
	}
	return v
}
