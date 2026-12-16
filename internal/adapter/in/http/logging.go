package httpadapter

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const ctxRequestID = "request_id"
const ctxRequestError = "request_error"
const ctxErrorRedactor = "error_redactor"

func RedactErrors(redact func(error) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(ctxErrorRedactor, redact)
		c.Next()
		if err := c.Errors.Last(); err != nil {
			c.Set(ctxRequestError, redact(err.Err))
		}
	}
}

func requestLogging() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		id, err := uuid.Parse(c.GetHeader("X-Request-ID"))
		if err != nil || id == uuid.Nil {
			id = uuid.New()
		}
		requestID := id.String()
		c.Set(ctxRequestID, requestID)
		c.Header("X-Request-ID", requestID)

		c.Next()

		status := c.Writer.Status()
		level := slog.LevelInfo
		switch {
		case status >= http.StatusInternalServerError:
			level = slog.LevelError
		case status >= http.StatusBadRequest:
			level = slog.LevelWarn
		}

		attributes := []any{
			"request_id", requestID,
			"method", c.Request.Method,
			"route", c.FullPath(),
			"status", status,
			"duration_ms", float64(time.Since(start)) / float64(time.Millisecond),
		}
		if err := c.GetString(ctxRequestError); err != "" {
			attributes = append(attributes, "error", err)
		}
		slog.Log(c.Request.Context(), level, "http request", attributes...)
	}
}

func recoverPanic(c *gin.Context, recovered any) {
	message := fmt.Sprint(recovered)
	stack := string(debug.Stack())
	redactor, _ := c.Get(ctxErrorRedactor)
	if redact, ok := redactor.(func(error) string); ok {
		message = redact(errors.New(message))
		stack = redact(errors.New(stack))
	}
	slog.Error("http panic",
		"request_id", c.GetString(ctxRequestID),
		"method", c.Request.Method,
		"route", c.FullPath(),
		"panic", message,
		"stack", stack,
	)
	c.AbortWithStatus(http.StatusInternalServerError)
}
