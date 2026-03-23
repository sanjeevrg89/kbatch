//go:build ignore

package orchestration

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewMultiCloudController_Simple(t *testing.T) {
	t.Run("create with all nil clients", func(t *testing.T) {
		controller := NewMultiCloudController(nil, nil, nil, nil, nil, nil)
		assert.NotNil(t, controller)
		assert.NotNil(t, controller.Controller)
		assert.Nil(t, controller.oracleClient)
		assert.Nil(t, controller.gcpClient)
		assert.NotNil(t, controller.cloudSelector)
		assert.Nil(t, controller.routingRepo)
	})

	t.Run("create with nil config", func(t *testing.T) {
		controller := NewMultiCloudController(nil, nil, nil, nil, nil, nil)
		assert.NotNil(t, controller)
		assert.NotNil(t, controller.Controller)
	})
}
