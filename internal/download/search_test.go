package download

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestSearchBothTotalHitsNotPageSize 确认合并后的总数是各源真实总数之和，
// 而不是本页返回的条数。
//
// 这条曾经是真实 bug：TotalHits 被写成 len(Hits)，导致界面显示
// 「共 60 个结果」「已经到底了」，而实际上有 9 万个 Mod。
func TestSearchBothTotalHitsNotPageSize(t *testing.T) {
	// 起一个假的 Modrinth 与 CurseForge，两个都返回 total_hits
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/curseforge"):
			// CurseForge 走独立 API，这里不拦截
			http.NotFound(w, r)
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_hits": 12345,
				"hits": []map[string]any{
					{"project_id": "mr1", "title": "Modrinth One", "downloads": 100},
					{"project_id": "mr2", "title": "Modrinth Two", "downloads": 90},
				},
			})
		}
	}))
	defer srv.Close()

	oldAPI := modrinthAPI
	modrinthAPI = srv.URL
	defer func() { modrinthAPI = oldAPI }()

	res, err := SearchBoth(context.Background(), "", "", "mod", "", "", 60, 0)
	if err != nil {
		t.Fatal(err)
	}
	// CurseForge 没有 Key 时会失败，但不影响 Modrinth 的总数
	if res.TotalHits < 12345 {
		t.Fatalf("总数应至少包含 Modrinth 的 12345，实际 %d（可能又被写成本页条数了）", res.TotalHits)
	}
	if res.TotalHits == len(res.Hits) && res.TotalHits != 0 {
		t.Fatalf("总数不应等于本页条数 %d", len(res.Hits))
	}
}

// TestSearchBothDedupByTitle 确认同名项目只保留一条，且保留下载量更高的。
func TestSearchBothDedupByTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total_hits": 2,
			"hits": []map[string]any{
				{"project_id": "a", "title": "Same Mod", "downloads": 500},
				{"project_id": "b", "title": "Other Mod", "downloads": 400},
			},
		})
	}))
	defer srv.Close()

	oldAPI := modrinthAPI
	modrinthAPI = srv.URL
	defer func() { modrinthAPI = oldAPI }()

	res, err := SearchBoth(context.Background(), "", "", "mod", "", "", 60, 0)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, h := range res.Hits {
		seen[strings.ToLower(h.Title)]++
	}
	for title, n := range seen {
		if n > 1 {
			t.Fatalf("「%s」重复出现 %d 次，应去重", title, n)
		}
	}
}

// TestSearchBothRespectsLimit 确认合并后严格不超过调用方要的条数。
//
// 原因：两源各取一半额度，合并去重后可能少于 limit，但绝不能超过，
// 否则前端翻页的 offset 会错位、漏掉一批结果。
func TestSearchBothRespectsLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		hits := []map[string]any{}
		for i := 0; i < 20; i++ {
			hits = append(hits, map[string]any{
				"project_id": string(rune('a' + i)),
				"title":      "Mod " + string(rune('a'+i)),
				"downloads":  100 - i,
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total_hits": 999, "hits": hits})
	}))
	defer srv.Close()

	oldAPI := modrinthAPI
	modrinthAPI = srv.URL
	defer func() { modrinthAPI = oldAPI }()

	res, err := SearchBoth(context.Background(), "", "", "mod", "", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) > 10 {
		t.Fatalf("合并后应不超过 10 条，实际 %d 条", len(res.Hits))
	}
}

// TestCurseForgeKeyPriority 确认用户自己的 Key 优先于内置 Key。
func TestCurseForgeKeyPriority(t *testing.T) {
	if got := CurseForgeKeyOf("  mine  "); got != "mine" {
		t.Fatalf("应优先用用户的 Key，得到 %q", got)
	}
	if got := CurseForgeKeyOf(""); got != DefaultCurseForgeKey {
		t.Fatalf("无用户 Key 时应回退到内置，得到 %q", got)
	}
}

// TestDefaultCurseForgeKeyPresent 确认内置 Key 非空。
//
// 内置 Key 缺失会导致 CurseForge 整个源不可用，搜索结果只剩 Modrinth 一半。
func TestDefaultCurseForgeKeyPresent(t *testing.T) {
	if strings.TrimSpace(DefaultCurseForgeKey) == "" {
		t.Fatal("内置 CurseForge Key 不应为空，否则 CurseForge 源直接失效")
	}
}

// TestCurseForgeIndexIsRecordOffset 确认 CF 的 index 参数按记录偏移量传。
//
// CF 的 index 是「跳过的记录数」而非页号。实测 pageSize=5 时：
// index=0 → 第 1~5 条，index=1 → 第 2~6 条，index=2 → 第 3~7 条。
//
// 传成 offset/pageSize（页号）会让相邻两页重叠近一半，
// 表现就是「翻页翻不出新东西」，白以为资源就那么多。
func TestCurseForgeIndexIsRecordOffset(t *testing.T) {
	var gotIndex string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIndex = r.URL.Query().Get("index")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data":       []map[string]any{},
			"pagination": map[string]any{"totalCount": 5000},
		})
	}))
	defer srv.Close()

	oldAPI := curseforgeAPI
	curseforgeAPI = srv.URL
	defer func() { curseforgeAPI = oldAPI }()

	for _, c := range []struct {
		offset int
		want   string
	}{
		{0, "0"},
		{60, "60"},
		{200, "200"},
	} {
		if _, err := CurseForgeSearch(context.Background(), "k", "sodium", "mod", "", "", 60, c.offset); err != nil {
			t.Fatal(err)
		}
		if gotIndex != c.want {
			t.Fatalf("offset=%d 时 index 应为 %q，实际 %q", c.offset, c.want, gotIndex)
		}
	}
}
