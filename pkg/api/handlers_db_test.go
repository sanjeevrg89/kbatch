package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Test NewAPIHandlerWithDB
func TestNewAPIHandlerWithDB(t *testing.T) {
	t.Run("creates handler with all components", func(t *testing.T) {
		// Just test that the function doesn't panic
		// We can't easily mock the interfaces
		handler := NewAPIHandlerWithDB(nil, nil, nil, nil, "1.0.0")

		assert.NotNil(t, handler)
		assert.Equal(t, "1.0.0", handler.version)
		assert.Nil(t, handler.k8sClient)
		assert.Nil(t, handler.scheduler)
		assert.Nil(t, handler.tracker)
		assert.Nil(t, handler.dbHealth)
	})
}
