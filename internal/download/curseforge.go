package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CurseForge 是 CurseForge 第三方 API 的最小封装。
// 只用到搜索一个端点，结果转成与 Modrinth 统一的 SearchHit，前端无需分支。
var curseforgeAPI = "https://api.curseforge.com/v1"

// MCGameID 是 Minecraft 在 CurseForge 的游戏 ID。
const MCGameID = 432

// DefaultCurseForgeKey 是内置访问 Key。
//
// 原版 PCL2 在 ModSecret.cs 里内置了一个公共代理 Key，让所有用户开箱即用
// CurseForge 搜索，无需自己申请。这里沿用同一做法。
//
// 注意：这是 PCL2 公开的社区代理 Key，不是用户私有的账号 Key；
// 用户在设置里填了自己的 Key 时优先用自己的（见 CurseForgeKeyOf）。
const DefaultCurseForgeKey = "$2a$10$7WWV1WELcwX8Xp7d68MHs.5grTyZVa6SynyeSyMh1rsE89nIa09zO"

type cfMod struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Summary       string `json:"summary"`
	DownloadCount int64  `json:"downloadCount"`
	ThumbsUpCount int64  `json:"thumbsUpCount"`
	ClassID       int    `json:"classId"`
	DateCreated   string `json:"dateCreated"`
	Logo          struct {
		ThumbnailURL string `json:"thumbnailUrl"`
		URL          string `json:"url"`
	} `json:"logo"`
	Authors []struct {
		Name string `json:"name"`
	} `json:"authors"`
	Categories []struct {
		Name string `json:"name"`
	} `json:"categories"`
	LatestFilesIndexes []struct {
		GameVersion string `json:"gameVersion"`
		ModLoader   int    `json:"modLoader"`
	} `json:"latestFilesIndexes"`
}

type cfResponse struct {
	Data       []cfMod `json:"data"`
	Pagination struct {
		TotalCount int `json:"totalCount"`
	} `json:"pagination"`
}

// CurseForgeKeyOf 取生效的 Key：用户填了就用用户的，否则用内置。
func CurseForgeKeyOf(userKey string) string {
	if strings.TrimSpace(userKey) != "" {
		return strings.TrimSpace(userKey)
	}
	return DefaultCurseForgeKey
}

// CurseForgeSearch 检索 CurseForge 并转成统一结果。
// projectType 用 classId 映射：mod=6、modpack=4471、resourcepack=12、shader=4546、datapack=6945。
// 不支持的类型直接返回空，不报错。
func CurseForgeSearch(ctx context.Context, apiKey, query, projectType, loader, gameVer string, limit, offset int) (*SearchResult, error) {
	key := CurseForgeKeyOf(apiKey)
	if key == "" {
		return nil, errors.New("还没有 CurseForge API Key")
	}
	classID := map[string]string{
		"mod": "6", "modpack": "4471", "resourcepack": "12",
		"shader": "4546", "datapack": "6945",
	}[projectType]
	if projectType != "" && classID == "" {
		return &SearchResult{Hits: []SearchHit{}}, nil
	}
	// CurseForge 的 pageSize 上限是 50，超了会被服务端拒绝。
	cfLimit := limit
	if cfLimit <= 0 || cfLimit > 50 {
		cfLimit = 50
	}

	q := url.Values{}
	q.Set("gameId", strconv.Itoa(MCGameID))
	q.Set("searchFilter", query)
	// CurseForge 的 index 是「跳过的记录数」，不是页号。
	//
	// 实测（pageSize=5）：
	//   index=0 → 第 1~5 条
	//   index=1 → 第 2~6 条
	//   index=2 → 第 3~7 条
	// 所以这里直接传 offset，不能传 offset/pageSize——
	// 传页号会让相邻两页重叠近一半，看起来就像「翻页翻不出新东西」。
	q.Set("index", strconv.Itoa(offset))
	q.Set("pageSize", strconv.Itoa(cfLimit))
	if classID != "" {
		q.Set("classId", classID)
	}
	if gameVer != "" {
		q.Set("gameVersion", gameVer)
	}
	if loader != "" {
		// CurseForge 加载器枚举：Forge=1、Fabric=4、NeoForge=12。
		lid := map[string]string{"forge": "1", "fabric": "4", "neoforge": "12"}[strings.ToLower(loader)]
		if lid != "" {
			q.Set("modLoaderType", lid)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, curseforgeAPI+"/mods/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", key)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 CurseForge 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("CurseForge 返回 %d", resp.StatusCode)
	}

	var cf cfResponse
	if err := json.NewDecoder(resp.Body).Decode(&cf); err != nil {
		return nil, fmt.Errorf("解析 CurseForge 响应失败：%w", err)
	}

	hits := make([]SearchHit, 0, len(cf.Data))
	for _, m := range cf.Data {
		author := ""
		if len(m.Authors) > 0 {
			author = m.Authors[0].Name
		}
		cats := make([]string, 0, len(m.Categories))
		for _, c := range m.Categories {
			cats = append(cats, c.Name)
		}
		versions := make([]string, 0, len(m.LatestFilesIndexes))
		for _, f := range m.LatestFilesIndexes {
			versions = append(versions, f.GameVersion)
		}
		created, _ := time.Parse(time.RFC3339, m.DateCreated)
		icon := m.Logo.ThumbnailURL
		if icon == "" {
			icon = m.Logo.URL
		}
		hits = append(hits, SearchHit{
			ProjectID:   strconv.FormatInt(m.ID, 10),
			Slug:        m.Slug,
			Title:       m.Name,
			Description: m.Summary,
			IconURL:     icon,
			Downloads:   m.DownloadCount,
			Follows:     m.ThumbsUpCount,
			Author:      author,
			Categories:  cats,
			Versions:    versions,
			ProjectType: projectType,
			DateCreated: created,
			License:     "CurseForge",
		})
	}
	return &SearchResult{
		Hits:      hits,
		Offset:    offset,
		Limit:     limit,
		TotalHits: cf.Pagination.TotalCount,
	}, nil
}

func sortHits(hits []SearchHit) {
	sort.SliceStable(hits, func(i, j int) bool {
		return hits[i].Downloads > hits[j].Downloads
	})
}

// SearchBoth 同时查 Modrinth 与 CurseForge，合并去重并按下载量排序。
// 任一源失败不影响另一个；两个都失败才返回错误。
func SearchBoth(ctx context.Context, apiKey, query, projectType, loader, gameVer string, limit, offset int) (*SearchResult, error) {
	var combined SearchResult
	combined.Hits = []SearchHit{}
	combined.Limit = limit
	combined.Offset = offset

	type res struct {
		hits      []SearchHit
		totalHits int
		err       error
		source    string
	}
	ch := make(chan res, 2)

	// 两源各分一半额度，合并后正好凑满调用方要的 limit 条。
	// 这样前端翻页的 offset 语义在两源之间保持一致，不会漏结果。
	// CurseForge 的 pageSize 上限 50，分给它一半时不会超限。
	mrLimit := limit
	cfLimit := limit
	if limit > 0 {
		mrLimit = (limit + 1) / 2
		cfLimit = limit / 2
		if cfLimit > 50 {
			cfLimit = 50
			mrLimit = limit - cfLimit
		}
	}

	go func() {
		r, err := Search(ctx, query, projectType, loader, gameVer, mrLimit, offset)
		if r != nil {
			ch <- res{r.Hits, r.TotalHits, err, "Modrinth"}
		} else {
			ch <- res{nil, 0, err, "Modrinth"}
		}
	}()
	go func() {
		r, err := CurseForgeSearch(ctx, apiKey, query, projectType, loader, gameVer, cfLimit, offset)
		if r != nil {
			ch <- res{r.Hits, r.TotalHits, err, "CurseForge"}
		} else {
			ch <- res{nil, 0, err, "CurseForge"}
		}
	}()

	var firstErr error
	seen := make(map[string]bool)
	// 各源的真实总数累加。两源有同名项目时会重复计数，
	// 但这只会让总数略微偏大，不会像「共 60 个」那样把用户误导到以为只有一页。
	totalHits := 0
	for i := 0; i < 2; i++ {
		r := <-ch
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
		totalHits += r.totalHits
		for _, h := range r.hits {
			key := strings.ToLower(strings.TrimSpace(h.Title))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			h.Source = r.source
			combined.Hits = append(combined.Hits, h)
		}
	}
	if len(combined.Hits) == 0 && firstErr != nil {
		return nil, firstErr
	}
	// 按下载量降序，热门在前
	sortHits(combined.Hits)
	// 严格截断到调用方要的条数。
	// 两源各取到的条数加起来可能超过 limit（Modrinth 60 + CF 50 = 110），
	// 不截断的话前端翻页的 offset 会错位，中间会漏掉一批结果。
	if limit > 0 && len(combined.Hits) > limit {
		combined.Hits = combined.Hits[:limit]
	}
	combined.TotalHits = totalHits
	return &combined, nil
}

// ResourceCounts 是各社区资源类型的可用条目总数。
type ResourceCounts struct {
	Mod          int `json:"mod"`
	Modpack      int `json:"modpack"`
	Resourcepack int `json:"resourcepack"`
	Shader       int `json:"shader"`
	Datapack     int `json:"datapack"`
}

// Counts 取各社区资源类型的条目总数。
//
// 只取 total_hits 不取列表，单次请求代价很小；用于侧栏直接显示
// 「这个分类下到底有多少东西」，避免用户以为资源很少。
func Counts(ctx context.Context, apiKey string) ResourceCounts {
	var out ResourceCounts
	types := []struct {
		key   string
		typ   string
		store *int
	}{
		{"mod", "mod", &out.Mod},
		{"modpack", "modpack", &out.Modpack},
		{"resourcepack", "resourcepack", &out.Resourcepack},
		{"shader", "shader", &out.Shader},
		{"datapack", "datapack", &out.Datapack},
	}
	for _, t := range types {
		total := 0
		if r, err := Search(ctx, "", t.typ, "", "", 1, 0); err == nil && r != nil {
			total += r.TotalHits
		}
		if r, err := CurseForgeSearch(ctx, apiKey, "", t.typ, "", "", 1, 0); err == nil && r != nil {
			total += r.TotalHits
		}
		*t.store = total
	}
	return out
}
