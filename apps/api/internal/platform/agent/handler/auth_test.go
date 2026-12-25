package handler

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http/httptest"
	"testing"

	"api/pkg/oidctoken"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

type noKeys struct{}

func (noKeys) Key(context.Context, string) (crypto.PublicKey, error) {
	return nil, oidctoken.ErrKeyUnavailable
}

func TestAnUnreachableKeyServerIsNotABadToken(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"sub": "1"})
	tok.Header["kid"] = "k"
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	app.Use(authenticate(oidctoken.NewVerifier("", noKeys{}), nil, nil, true))
	for token, want := range map[string]int{raw: fiber.StatusServiceUnavailable, "garbage": fiber.StatusUnauthorized} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Errorf("%.8s…: %d, want %d", token, resp.StatusCode, want)
		}
	}
}
