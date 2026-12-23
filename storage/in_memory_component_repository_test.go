package storage_test

import (
	"context"
	"testing"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/storage"
)

func newComponent(t *testing.T, name string) *components.Component {
	t.Helper()
	c, err := components.FromValues(map[string]any{
		"name": name, "match": "any", "action": "deny",
		"conditions": []any{map[string]any{"field": "path", "operator": "prefix", "value": "/" + name}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestInMemoryComponentRepositoryKeepsTheComponents(t *testing.T) {
	ctx := context.Background()
	r := storage.NewInMemoryComponentRepository()
	empty, _ := r.Version(ctx)
	a, _ := r.Add(ctx, newComponent(t, "a"))
	b, _ := r.Add(ctx, newComponent(t, "b"))
	if a.ID() != 1 || b.ID() != 2 {
		t.Fatalf("ids %d %d", a.ID(), b.ID())
	}
	if all, _ := r.All(ctx); len(all) != 2 || all[0].ID() != 1 || all[1].ID() != 2 {
		t.Errorf("all %v", all)
	}
	if only, _ := r.Only(ctx, []int64{2, 9}); len(only) != 1 || only[0].ID() != 2 {
		t.Errorf("only %v", only)
	}
	if fit, broken, _ := r.Survey(ctx); len(fit) != 2 || len(broken) != 0 {
		t.Errorf("survey %v %v", fit, broken)
	}
	if found, _ := r.Find(ctx, 1); found == nil || found.Name() != "a" {
		t.Errorf("find %v", found)
	}
	if found, _ := r.Find(ctx, 3); found != nil {
		t.Errorf("find 3 %v", found)
	}
	before, _ := r.Version(ctx)
	if before == empty {
		t.Error("the version did not change")
	}
	changed, _ := newComponent(t, "c").WithID(1)
	if ok, _ := r.Update(ctx, changed); !ok {
		t.Error("update")
	}
	missing, _ := newComponent(t, "d").WithID(7)
	if ok, _ := r.Update(ctx, missing); ok {
		t.Error("update of a missing one")
	}
	if after, _ := r.Version(ctx); after == before {
		t.Error("the version did not change with the update")
	}
	if ok, _ := r.Delete(ctx, 2); !ok {
		t.Error("delete")
	}
	if ok, _ := r.Delete(ctx, 2); ok {
		t.Error("delete twice")
	}
	if n, _ := r.Count(ctx); n != 1 {
		t.Errorf("count %d", n)
	}
	if c, _ := r.Add(ctx, newComponent(t, "e")); c.ID() != 3 {
		t.Errorf("an id given twice: %d", c.ID())
	}
}
