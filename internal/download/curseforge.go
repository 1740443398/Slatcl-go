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
const curseforgeAPI = "https://api.curseforge.com/v1"

// MCGameID 是 Minecraft 在 CurseForge 的游戏 ID。
const MCGameID = 432

// DefaultCurseForgeKey 是内置访问 Key。CurseForge 的 Key 与账号绑定，
// 不能内置他人的，所以默认为空——用户没填时该搜索源自动跳过，不影响 Modrinth。
const DefaultCurseForgeKey = ""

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
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	q := url.Values{}
	q.Set("gameId", strconv.Itoa(MCGameID))
	q.Set("searchFilter", query)
	q.Set("index", strconv.Itoa(offset))
	q.Set("pageSize", strconv.Itoa(limit))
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
		hits   []SearchHit
		err    error
		source string
	}
	ch := make(chan res, 2)
	go func() {
		r, err := Search(ctx, query, projectType, loader, gameVer, limit, offset)
		if r != nil {
			ch <- res{r.Hits, err, "Modrinth"}
		} else {
			ch <- res{nil, err, "Modrinth"}
		}
	}()
	go func() {
		r, err := CurseForgeSearch(ctx, apiKey, query, projectType, loader, gameVer, limit, offset)
		if r != nil {
			ch <- res{r.Hits, err, "CurseForge"}
		} else {
			ch <- res{nil, err, "CurseForge"}
		}
	}()

	var firstErr error
	seen := make(map[string]bool)
	for i := 0; i < 2; i++ {
		r := <-ch
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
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
	combined.TotalHits = len(combined.Hits)
	return &combined, nil
}
