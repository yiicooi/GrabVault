package history

import (
	"context"
	"fmt"
	"testing"
)

func TestPositionMatchesPinnedOrderingAndLatestUse(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	var ids []int64
	for i := 0; i < 9; i++ {
		e, err := s.Add(ctx, Content{Kind: Text, Data: []byte(fmt.Sprintf("定位记录%d", i))})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ID)
		_, err = s.db.Execute(ctx, "UPDATE entries SET pinned=?,favorite=?,used=? WHERE id=?", i%2, i%3 == 0, 1000+i, e.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []Query{{Limit: 100}, {Favorite: true, Limit: 100}, {Search: "定位记录", Limit: 100}, {Category: Pictures, Limit: 100}} {
		rows, err := s.List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for index, e := range rows {
			position, err := s.Position(ctx, q, e.ID)
			if err != nil || position != index {
				t.Fatalf("position=%d, want %d: %v", position, index, err)
			}
		}
	}
	position, err := s.Position(ctx, Query{}, 0)
	rows, _ := s.List(ctx, Query{Limit: 100})
	if err != nil || position < 0 || rows[position].ID != ids[8] || position == 0 {
		t.Fatal("latest lookup selected a pinned item instead of the most recently copied", position, err)
	}
	position, err = s.Position(ctx, Query{Favorite: true}, ids[8])
	if err != nil || position != -1 {
		t.Fatal("filtered-out entry was reported as visible", position, err)
	}
	position, err = s.Position(ctx, Query{}, 99999)
	if err != nil || position != -1 {
		t.Fatal("missing entry has a position", position, err)
	}
}
