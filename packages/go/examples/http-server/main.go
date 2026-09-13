package main

import (
	"fmt"
	"net/http"
	"os"

	authmw "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/middleware"
	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/tokenverify"
)

func main() {
	verifier, err := tokenverify.New(tokenverify.Config{
		HMACSecret:      os.Getenv("SECRET_KEY"),
		StaticPublicJWK: os.Getenv("AUTH_JWT_PUBLIC_JWK"),
		StaticPublicPEM: os.Getenv("AUTH_JWT_PUBLIC_PEM"),
		JWKSURL:         os.Getenv("AUTH_JWKS_URL"),
		Issuer:          os.Getenv("AUTH_JWT_ISSUER"),
		Audience:        os.Getenv("AUTH_JWT_AUDIENCE"),
	})
	if err != nil {
		panic(err)
	}
	handler := authmw.RequireAuth(verifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := authmw.FromContext(r.Context())
		_, _ = fmt.Fprintf(w, "hello %s\n", id.Subject)
	}))
	if err := http.ListenAndServe(":8080", handler); err != nil {
		panic(err)
	}
}
