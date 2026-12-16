package httpadapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	httpadapter "github.com/filimonq/wishlist-service/internal/adapter/in/http"
	"github.com/filimonq/wishlist-service/internal/app"
	"github.com/filimonq/wishlist-service/internal/service"
	"github.com/stretchr/testify/require"
)

type failedLogin struct {
	service.AuthService
	err error
}

func (s failedLogin) Login(context.Context, string, string) (string, error) {
	return "", s.err
}

func TestInternalErrorLoggingRedactsSecrets(t *testing.T) {
	previousLogger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	var output bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))

	cfg := &app.Config{
		DBConn:    "postgres://wishlist:private-db-password@postgres/wishlist",
		JWTSecret: "private-jwt-secret",
	}
	auth := failedLogin{err: errors.New("connect " + cfg.DBConn + ": private-db-password; key=" + cfg.JWTSecret)}
	router := httpadapter.NewServer(auth, nil, nil, cfg.JWTSecret, nil).Router(httpadapter.RedactErrors(cfg.RedactError))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"user@example.com","password":"input-password"}`))
	request.Header.Set("Content-Type", "application/json")
	const requestID = "bcd8597f-b2bd-44b7-b880-aae78d49f80a"
	request.Header.Set("X-Request-ID", requestID)
	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error":"internal server error"}`, response.Body.String())
	require.Equal(t, requestID, response.Header().Get("X-Request-ID"))
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	require.Len(t, lines, 1)
	var record map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &record))
	require.Equal(t, "http request", record["msg"])
	require.Equal(t, "ERROR", record["level"])
	require.Equal(t, requestID, record["request_id"])
	require.Equal(t, "/api/v1/auth/login", record["route"])
	require.Equal(t, "connect [redacted]: [redacted]; key=[redacted]", record["error"])
	for _, secret := range []string{cfg.DBConn, "private-db-password", cfg.JWTSecret, "input-password"} {
		require.NotContains(t, output.String(), secret)
	}
}

func TestPanicLoggingRedactsSecrets(t *testing.T) {
	previousLogger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	var output bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))

	cfg := &app.Config{
		DBConn:    "postgres://wishlist:private-db-password@postgres/wishlist",
		JWTSecret: "panicWithSecretInStack",
	}
	router := httpadapter.NewServer(nil, nil, nil, cfg.JWTSecret, nil).Router(httpadapter.RedactErrors(cfg.RedactError))
	router.GET("/panic", func(_ *gin.Context) {
		panicWithSecretInStack("failed " + cfg.DBConn + ": private-db-password; key=" + cfg.JWTSecret)
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/panic", nil))

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Empty(t, response.Body.String())
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	require.Len(t, lines, 2)
	var panicRecord map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &panicRecord))
	require.Equal(t, "http panic", panicRecord["msg"])
	require.Equal(t, "failed [redacted]: [redacted]; key=[redacted]", panicRecord["panic"])
	require.Contains(t, panicRecord["stack"], "recoverPanic")
	require.Contains(t, panicRecord["stack"], "[redacted]")
	require.Equal(t, response.Header().Get("X-Request-ID"), panicRecord["request_id"])
	for _, secret := range []string{cfg.DBConn, "private-db-password", cfg.JWTSecret} {
		require.NotContains(t, output.String(), secret)
	}
}

func panicWithSecretInStack(message string) {
	panic(message)
}
