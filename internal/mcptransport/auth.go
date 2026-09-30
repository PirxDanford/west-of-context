package mcptransport

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

func RequireBearerToken(token string, next http.Handler) http.Handler {
	return RequireBearerTokenFunc(func() string { return token }, next)
}

func RequireBearerTokenFunc(token func() string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization := request.Header.Get("Authorization")
		if len(authorization) < len("Bearer ") || !strings.EqualFold(authorization[:len("Bearer ")], "Bearer ") {
			writeUnauthorized(writer)
			return
		}
		currentToken := token()
		expected := []byte(currentToken)
		provided := authorization[len("Bearer "):]
		if currentToken == "" || len(provided) != len(expected) || subtle.ConstantTimeCompare([]byte(provided), expected) != 1 {
			writeUnauthorized(writer)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func writeUnauthorized(writer http.ResponseWriter) {
	writer.Header().Set("WWW-Authenticate", `Bearer realm="West of Context"`)
	writer.Header().Set("Cache-Control", "no-store")
	http.Error(writer, "authentication required", http.StatusUnauthorized)
}
