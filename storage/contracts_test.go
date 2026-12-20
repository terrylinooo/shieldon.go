package storage_test

import (
	"testing"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/storetest"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

// tests/Core/Storage/InMemoryStoresTest.php and the contract part of
// InMemoryCounterStoreTest.php.

func TestInMemoryCounterStoreContract(t *testing.T) {
	storetest.CounterStore(t, storage.ErrInvalidArgument, func(*testing.T) (contracts.CounterStore, *clock.Frozen) {
		c := clock.NewFrozenAt(storetest.Start)
		return storage.NewInMemoryCounterStore(c), c
	})
}

func TestInMemoryStores(t *testing.T) {
	t.Run("rules", func(t *testing.T) {
		storetest.RuleRepository(t, storage.ErrInvalidArgument, func(*testing.T) (rules.RuleRepository, *clock.Frozen) {
			c := clock.NewFrozenAt(storetest.Start)
			return storage.NewInMemoryRuleRepository(c), c
		})
	})
	t.Run("logs", func(t *testing.T) {
		storetest.LogRepository(t, storage.ErrInvalidArgument, func(*testing.T) logs.Repository { return storage.NewInMemoryLogRepository() })
	})
	t.Run("settings", func(t *testing.T) {
		storetest.SettingsRepository(t, storage.ErrInvalidArgument, func(*testing.T) contracts.SettingsRepository {
			return storage.NewInMemorySettingsRepository()
		})
	})
	t.Run("edge state", func(t *testing.T) {
		storetest.EdgeStateRepository(t, func(*testing.T) edge.StateRepository { return storage.NewInMemoryEdgeStateRepository() })
	})
}
