package middleware

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/nikhilsaxena04/omni-router/demo"
)

func writeAuthError(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": msg,
			"type":    "authentication_error",
			"code":    "invalid_api_key",
		},
	})
}

func Auth(expectedKey string, demoMgr *demo.Manager, next http.Handler) http.Handler {
	expectedBytes := []byte(expectedKey)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(expectedBytes) == 0 {
			next.ServeHTTP(w, r)
			return
		}

		token := ""
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if authHeader != "" {
			parts := strings.Fields(authHeader)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
				writeAuthError(w, "Invalid Authorization header format (expected 'Bearer <GATEWAY_API_KEY>')")
				return
			}
			token = parts[1]
		} else if xKey := strings.TrimSpace(r.Header.Get("x-api-key")); xKey != "" {
			token = xKey
		}

		if token == "" {
			if demoMgr != nil && demoMgr.DemoMode && demoMgr.HasValidSessionCookie(r) {
				next.ServeHTTP(w, r)
				return
			}
			writeAuthError(w, "Missing Authorization header")
			return
		}

		if subtle.ConstantTimeCompare([]byte(token), expectedBytes) != 1 {
			writeAuthError(w, "Invalid API key")
			return
		}

		next.ServeHTTP(w, r)
	})
}
