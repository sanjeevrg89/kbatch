package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Test ReadinessCheck
func TestReadinessCheck(t *testing.T) {
	t.Run("no components configured", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/readyz", nil)

		handler.ReadinessCheck(w, r)

		// Should return 503 since no components are set
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})
}

// Test LivenessCheck
func TestLivenessCheck(t *testing.T) {
	t.Run("always returns alive", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/livez", nil)

		handler.LivenessCheck(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"alive":true`)
	})
}
