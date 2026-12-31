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
		if !validBearerToken(request, token()) {
			writeUnauthorized(writer)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func validBearerToken(request *http.Request, token string) bool {
	authorization := request.Header.Get("Authorization")
	if len(authorization) < len("Bearer ") || !strings.EqualFold(authorization[:len("Bearer ")], "Bearer ") {
		return false
	}
	provided := authorization[len("Bearer "):]
	return token != "" && len(provided) == len(token) && subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}

func writeUnauthorized(writer http.ResponseWriter) {
	writer.Header().Set("WWW-Authenticate", `Bearer realm="West of Context"`)
	writer.Header().Set("Cache-Control", "no-store")
	http.Error(writer, "authentication required", http.StatusUnauthorized)
}
