package devices

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/dbtest"
	"rcagentx/packages/common/page"
)

func addDevice(t *testing.T, pool *pgxpool.Pool, user, name string, created time.Time) {
	t.Helper()
	hash := make([]byte, 32)
	_, _ = rand.Read(hash)
	if _, err := pool.Exec(context.Background(),
		`insert into public.devices (user_id, name, platform, token_hash, created_at) values ($1::uuid, $2, 'linux', $3, $4)`,
		user, name, hash, created); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationListPagesThroughEveryDeviceOnce(t *testing.T) {
	pool := dbtest.Open(t)
	svc := NewService(NewStore(pool))
	ctx := context.Background()
	me, someoneElse := dbtest.NewUser(t, pool), dbtest.NewUser(t, pool)

	base := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	for i := range 5 {
		// Two share a timestamp, so the id has to break the tie.
		at := base.Add(time.Duration(i/2) * time.Minute)
		addDevice(t, pool, me, fmt.Sprintf("laptop-%d", i), at)
	}
	addDevice(t, pool, someoneElse, "not-mine", base)

	seen := map[string]bool{}
	var names []string
	req := page.Request{Limit: 2}
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("paging never ended")
		}
		list, next, err := svc.List(ctx, me, req)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list {
			if seen[d.ID] {
				t.Fatalf("%s was returned twice", d.Name)
			}
			seen[d.ID] = true
			names = append(names, d.Name)
		}
		if next == nil {
			break
		}
		if len(list) != 2 {
			t.Fatalf("a page before the last had %d devices, want 2", len(list))
		}
		after, err := page.Decode(*next)
		if err != nil {
			t.Fatal(err)
		}
		req.After = after
	}
	if len(names) != 5 {
		t.Fatalf("saw %v, want my 5 devices and nobody else's", names)
	}
}

func TestIntegrationRevokedDevicesAreNotListed(t *testing.T) {
	pool := dbtest.Open(t)
	svc := NewService(NewStore(pool))
	ctx := context.Background()
	me := dbtest.NewUser(t, pool)
	addDevice(t, pool, me, "kept", time.Now())
	addDevice(t, pool, me, "gone", time.Now())
	if _, err := pool.Exec(ctx, `update public.devices set revoked_at = now() where user_id = $1::uuid and name = 'gone'`, me); err != nil {
		t.Fatal(err)
	}
	list, next, err := svc.List(ctx, me, page.Request{Limit: 50})
	if err != nil || next != nil || len(list) != 1 || list[0].Name != "kept" {
		t.Fatalf("list=%+v next=%v err=%v", list, next, err)
	}
}
