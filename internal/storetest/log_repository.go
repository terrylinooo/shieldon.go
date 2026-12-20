package storetest

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/logs"
)

type logRow struct {
	IP     string
	At     int64
	Action enums.Action
}

func withoutIDs(entries []logs.Entry) []logRow {
	rows := []logRow{}
	for _, e := range entries {
		rows = append(rows, logRow{e.IP(), e.OccurredAt().Unix(), e.Action()})
	}
	return rows
}

// LogRepository runs the LogRepository contract (PHP logRepositoryContract).
// invalidArgument is the error the repository's refusals wrap.
func LogRepository(t *testing.T, invalidArgument error, newRepo func(t *testing.T) logs.Repository) {
	entry := func(t *testing.T, ip string, offset int64, action enums.Action, reason enums.Reason) logs.Entry {
		return must[logs.Entry](t)(logs.NewEntry(ip, action, reason, at(offset),
			logs.WithDetail("detail"), logs.WithMethod("GET"), logs.WithPath("/page"), logs.WithUserAgent("Mozilla/5.0")))
	}
	query := func(t *testing.T, opts ...logs.QueryOption) logs.Query {
		return must[logs.Query](t)(logs.NewQuery(opts...))
	}
	challenge := func(ip string, ts int64) logRow { return logRow{ip, ts, enums.ActionChallenge} }

	// Go only: PHP cannot build an entry without an address and action.
	t.Run("refuses the zero entry", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		fails(t, "append", r.Append(ctx, logs.Entry{}), invalidArgument)
		want(t, "count", 0)(r.Count(ctx, query(t)))
	})

	t.Run("reads nothing from an empty log", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		want(t, "query", []logs.Entry{})(r.Query(ctx, query(t)))
		want(t, "count", 0)(r.Count(ctx, query(t)))
	})

	t.Run("stores an entry exactly as given and assigns it an id", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		given := must[logs.Entry](t)(logs.NewEntry("2001:db8::1", enums.ActionDeny, enums.ReasonUserAgentDenied, at(0),
			logs.WithDetail(`matched "Ahrefs"`), logs.WithMethod("post"), logs.WithPath("/search?q=日本語"),
			logs.WithUserAgent("AhrefsBot/7.0 (+http://ahrefs.com/robot/)")))
		ok(t, r.Append(ctx, given))
		ok(t, r.Append(ctx, must[logs.Entry](t)(logs.NewEntry("192.0.2.1", enums.ActionAllow, "", at(0)))))
		stored := must[[]logs.Entry](t)(r.Query(ctx, query(t)))
		eq(t, "entries", len(stored), 2)
		second, first := stored[0], stored[1]
		eq(t, "first", first, given.WithID(first.ID()))
		eq(t, "method", first.Method(), "POST")
		eq(t, "second reason", second.Reason(), enums.Reason(""))
		eq(t, "second detail", second.Detail(), "")
		eq(t, "ids grow", second.ID() > first.ID() && first.ID() > 0, true)
	})

	t.Run("stores visitor-controlled text that is too long or not UTF-8", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		ok(t, r.Append(ctx, must[logs.Entry](t)(logs.NewEntry("192.0.2.1", enums.ActionDeny, enums.ReasonHeaderDenied, at(0),
			logs.WithDetail(strings.Repeat("d", 300)), logs.WithPath("/"+strings.Repeat("p", 3000)),
			logs.WithUserAgent("bad \xC3\x28 bytes "+strings.Repeat("é", 400))))))
		stored := must[[]logs.Entry](t)(r.Query(ctx, query(t)))[0]
		eq(t, "detail", len(stored.Detail()), logs.MaxDetail)
		eq(t, "path", len(stored.Path()), logs.MaxPath)
		eq(t, "user agent fits", len(stored.UserAgent()) <= logs.MaxUserAgent, true)
		eq(t, "user agent valid", utf8.ValidString(stored.UserAgent()), true)
		eq(t, "user agent start", strings.HasPrefix(stored.UserAgent(), "bad \uFFFD( bytes é"), true)
	})

	t.Run("reads entries newest first and pages through them", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		ok(t, r.Append(ctx, entry(t, "192.0.2.1", 0, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		ok(t, r.Append(ctx, entry(t, "192.0.2.2", 10, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		ok(t, r.Append(ctx, entry(t, "192.0.2.3", 10, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		ok(t, r.Append(ctx, entry(t, "192.0.2.4", 5, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		eq(t, "all", withoutIDs(must[[]logs.Entry](t)(r.Query(ctx, query(t)))), []logRow{
			challenge("192.0.2.3", Start+10), challenge("192.0.2.2", Start+10),
			challenge("192.0.2.4", Start+5), challenge("192.0.2.1", Start),
		})
		eq(t, "page", withoutIDs(must[[]logs.Entry](t)(r.Query(ctx, query(t, logs.Limit(2), logs.Offset(1))))), []logRow{
			challenge("192.0.2.2", Start+10), challenge("192.0.2.4", Start+5),
		})
		want(t, "count ignores the page", 4)(r.Count(ctx, query(t, logs.Limit(1))))
		want(t, "past the end", []logs.Entry{})(r.Query(ctx, query(t, logs.Offset(10))))
	})

	t.Run("filters by address, action, reason and time", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		ok(t, r.Append(ctx, entry(t, "192.0.2.1", 0, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		ok(t, r.Append(ctx, entry(t, "192.0.2.1", 10, enums.ActionDeny, enums.ReasonIPDenied)))
		ok(t, r.Append(ctx, entry(t, "2001:db8::1", 20, enums.ActionQueue, enums.ReasonOnlineLimitReached)))
		ok(t, r.Append(ctx, entry(t, "192.0.2.2", 30, enums.ActionChallenge, enums.ReasonDailyLimit)))
		cases := []struct {
			query logs.Query
			want  []logRow
		}{
			{query(t, logs.ForIP("192.0.2.1")), []logRow{{"192.0.2.1", Start + 10, enums.ActionDeny}, challenge("192.0.2.1", Start)}},
			{query(t, logs.ForIP("2001:DB8:0::1")), []logRow{{"2001:db8::1", Start + 20, enums.ActionQueue}}},
			{query(t, logs.ForAction(enums.ActionChallenge)), []logRow{challenge("192.0.2.2", Start+30), challenge("192.0.2.1", Start)}},
			{query(t, logs.ForReason(enums.ReasonIPDenied)), []logRow{{"192.0.2.1", Start + 10, enums.ActionDeny}}},
			{query(t, logs.Since(at(10)), logs.Until(at(30))), []logRow{{"2001:db8::1", Start + 20, enums.ActionQueue}, {"192.0.2.1", Start + 10, enums.ActionDeny}}},
			{query(t, logs.ForIP("192.0.2.1"), logs.ForAction(enums.ActionChallenge), logs.Since(at(1))), []logRow{}},
		}
		for _, c := range cases {
			eq(t, "query", withoutIDs(must[[]logs.Entry](t)(r.Query(ctx, c.query))), c.want)
			want(t, "count", len(c.want))(r.Count(ctx, c.query))
		}
	})

	t.Run("prunes entries older than a cutoff", func(t *testing.T) {
		r := newRepo(t)
		ctx := t.Context()
		ok(t, r.Append(ctx, entry(t, "192.0.2.1", -10, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		ok(t, r.Append(ctx, entry(t, "192.0.2.2", -1, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		ok(t, r.Append(ctx, entry(t, "192.0.2.3", 0, enums.ActionChallenge, enums.ReasonMinutelyLimit)))
		want(t, "prune", 2)(r.Prune(ctx, at(0)))
		want(t, "prune again", 0)(r.Prune(ctx, at(0)))
		eq(t, "left", withoutIDs(must[[]logs.Entry](t)(r.Query(ctx, query(t)))), []logRow{challenge("192.0.2.3", Start)})
	})
}
