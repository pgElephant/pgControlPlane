package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

var demoSecret = []byte("dev-secret-change-me")

// LoginHandler implements a tiny demo login that returns a very simple
// unsigned (HMAC) JWT-like token. This is explicitly a prototype helper —
// replace with a proper JWT library and secure key management for prod.
func LoginHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if req.Username != "admin" || req.Password != "admin" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// Create a minimal token: base64(header).base64(payload).base64(sig)
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := fmt.Sprintf(`{"sub":"%s","iat":%d,"exp":%d}`, req.Username, time.Now().Unix(), time.Now().Add(time.Hour).Unix())
	payloadEnc := base64.RawURLEncoding.EncodeToString([]byte(payload))
	signingInput := header + "." + payloadEnc
	mac := hmac.New(sha256.New, demoSecret)
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	token := signingInput + "." + sig

	json.NewEncoder(w).Encode(map[string]string{"token": token})
}

// validateSimpleToken is a minimal HMAC-SHA256 based check for tokens we
// mint in LoginHandler. Again, this is prototype code.
func validateSimpleToken(token string) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return fmt.Errorf("invalid token format")
	}
	signingInput := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, demoSecret)
	mac.Write([]byte(signingInput))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(parts[2])) {
		return fmt.Errorf("invalid signature")
	}
	// quick exp check
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("invalid payload")
	}
	var p struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payloadBytes, &p); err != nil {
		return fmt.Errorf("invalid payload json")
	}
	if time.Now().Unix() > p.Exp {
		return fmt.Errorf("token expired")
	}
	return nil
}

func JWTMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if h == "" {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		var token string
		if _, err := fmt.Sscanf(h, "Bearer %s", &token); err != nil {
			http.Error(w, "invalid auth header", http.StatusUnauthorized)
			return
		}
		if err := validateSimpleToken(token); err != nil {
			http.Error(w, "invalid token: "+err.Error(), http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
