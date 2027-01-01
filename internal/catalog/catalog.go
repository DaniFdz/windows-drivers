// Package catalog talks to the Microsoft Update Catalog
// (catalog.update.microsoft.com): per-device driver search, the official
// download dialog, and update selection for the running Windows version.
package catalog

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DaniFdz/windows-drivers/internal/model"
	"github.com/DaniFdz/windows-drivers/internal/vercmp"
)

const (
	SearchURL   = "https://www.catalog.update.microsoft.com/Search.aspx"
	DownloadURL = "https://www.catalog.update.microsoft.com/DownloadDialog.aspx"
	UserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) windows-drivers/1.1"
)

// DefaultBaseURL is the origin used for catalog requests. Tests point it at a
// local httptest server; production keeps the Microsoft Update Catalog.
var DefaultBaseURL = "https://www.catalog.update.microsoft.com"

// Row is one driver update entry in a catalog search result.
type Row struct {
	GUID           string `json:"guid"`
	Title          string `json:"title"`
	Products       string `json:"products"`
	Classification string `json:"classification"`
	Date           string `json:"date"` // YYYY-MM-DD
	Version        string `json:"version"`
	SizeBytes      int64  `json:"size"`
}

// File is one downloadable file from the catalog download dialog.
type File struct {
	URL    string
	Digest string // base64 SHA-1 as published by the catalog
	Name   string
}

var (
	win10VibraniumRe = regexp.MustCompile(`windows 10,\s*vibranium[^,]*`)
	rowStartRe       = regexp.MustCompile(`(?is)<tr[^>]*\bid="([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})_R\d+"`)
	tagRe            = regexp.MustCompile(`(?s)<[^>]+>`)
	spaceRe          = regexp.MustCompile(`\s+`)
	originalSize     = regexp.MustCompile(`originalSize"[^>]*>\s*(\d+)`)
	win11VerRe       = regexp.MustCompile(`version\s+(\d{1,2})\s*h\s*(\d)`)
	dlURLRe          = regexp.MustCompile(`downloadInformation\[(\d+)\]\.files\[(\d+)\]\.url\s*=\s*'([^']+)'`)
	dlDigestRe       = regexp.MustCompile(`downloadInformation\[(\d+)\]\.files\[(\d+)\]\.digest\s*=\s*'([^']+)'`)
	dlNameRe         = regexp.MustCompile(`downloadInformation\[(\d+)\]\.files\[(\d+)\]\.(?:name|fileName)\s*=\s*'([^']+)'`)
)

func cleanText(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

// ParseSearch extracts the update rows from a catalog search result page.
// A page with no results yields an empty slice and no error.
func ParseSearch(page string) ([]Row, error) {
	if !strings.Contains(page, "resultsbottomBorder") && !strings.Contains(page, "updateMatches") && !strings.Contains(page, "No results") && !strings.Contains(page, "Search.aspx") {
		return nil, errors.New("unexpected response from Microsoft Update Catalog")
	}
	locs := rowStartRe.FindAllStringSubmatchIndex(page, -1)
	rows := make([]Row, 0, len(locs))
	for i, loc := range locs {
		guid := page[loc[2]:loc[3]]
		end := len(page)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		seg := page[loc[0]:end]
		// Cells are addressed by id="<guid>_C<n>_R<m>".
		cells := make(map[string]string, 8)
		cellRe := regexp.MustCompile(`(?is)<td[^>]*\bid="` + regexp.QuoteMeta(guid) + `_C(\d+)_R\d+"[^>]*>(.*?)</td>`)
		for _, m := range cellRe.FindAllStringSubmatch(seg, -1) {
			cells[m[1]] = cleanText(m[2])
		}
		title := cells["1"]
		if title == "" {
			continue
		}
		r := Row{
			GUID:           guid,
			Title:          title,
			Products:       cells["2"],
			Classification: cells["3"],
			Date:           vercmp.FormatDate(cells["4"]),
			Version:        strings.TrimSpace(cells["5"]),
		}
		if m := originalSize.FindStringSubmatch(seg); m != nil {
			r.SizeBytes, _ = strconv.ParseInt(m[1], 10, 64)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

// ParseDownloadDialog extracts the direct download files from the catalog's
// DownloadDialog.aspx response.
func ParseDownloadDialog(page string) []File {
	type key struct{ i, j string }
	files := map[key]*File{}
	order := []key{}
	get := func(i, j string) *File {
		k := key{i, j}
		if f, ok := files[k]; ok {
			return f
		}
		f := &File{}
		files[k] = f
		order = append(order, k)
		return f
	}
	for _, m := range dlURLRe.FindAllStringSubmatch(page, -1) {
		get(m[1], m[2]).URL = html.UnescapeString(m[3])
	}
	for _, m := range dlDigestRe.FindAllStringSubmatch(page, -1) {
		get(m[1], m[2]).Digest = m[3]
	}
	for _, m := range dlNameRe.FindAllStringSubmatch(page, -1) {
		get(m[1], m[2]).Name = m[3]
	}
	out := make([]File, 0, len(order))
	for _, k := range order {
		f := files[k]
		if f.URL == "" {
			continue
		}
		if f.Name == "" {
			if u, err := url.Parse(f.URL); err == nil {
				f.Name = filepath.Base(u.Path)
			}
		}
		out = append(out, *f)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

// IsCab reports whether the file is a Windows cabinet that can be expanded and
// installed with pnputil.
func (f File) IsCab() bool {
	u := f.URL
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	return strings.HasSuffix(strings.ToLower(u), ".cab")
}

// win10BuildForMarketing maps a Windows 10 marketing version to the minimum
// build, only used for rough applicability matching on Windows 10.
func parseWinVersion(products string) (hasWin11 bool, win11Reqs []int, hasWinClient bool, winClientReqs []int, hasWin10Vibranium bool, hasWin10 bool, hasServerOnly bool) {
	low := strings.ToLower(products)
	if strings.Contains(low, "windows server") && !strings.Contains(low, "windows 11") && !strings.Contains(low, "windows 10") {
		hasServerOnly = true
	}
	// Walk occurrences of the family keywords and look ahead for a version.
	scan := func(keyword string) []int {
		var reqs []int
		idx := 0
		for {
			p := strings.Index(low[idx:], keyword)
			if p < 0 {
				break
			}
			start := idx + p
			window := low[start : start+min(len(low)-start, len(keyword)+45)]
			if m := win11VerRe.FindStringSubmatch(window); m != nil {
				maj, _ := strconv.Atoi(m[1])
				minor, _ := strconv.Atoi(m[2])
				reqs = append(reqs, maj*10+minor)
			} else {
				reqs = append(reqs, 0)
			}
			idx = start + len(keyword)
		}
		return reqs
	}
	win11Reqs = append(scan("windows 11 client"), scan("windows 11")...)
	winClientReqs = scan("windows - client")
	// "Windows 10, Vibranium and later" is the 24H2+ platform family.
	if strings.Contains(low, "vibranium") {
		hasWin10Vibranium = true
	}
	if strings.Contains(low, "windows 10") {
		hasWin10 = true
	}
	return win11Reqs != nil, win11Reqs, winClientReqs != nil, winClientReqs, hasWin10Vibranium, hasWin10, hasServerOnly
}

// requirementFor returns whether a product string applies to the running
// Windows and, if so, the marketing version it requires (0 = any). The second
// result is the specificity used to pick the most tailored row when several
// rows of the same driver version exist.
func requirementFor(products string, os model.OSInfo) (ok bool, req int) {
	if strings.TrimSpace(products) == "" {
		return false, 0
	}
	low := strings.ToLower(products)
	hasWin11, win11Reqs, hasClient, clientReqs, hasVibranium, hasWin10, _ := parseWinVersion(products)
	cur := os.MarketingVersion()
	check := func(reqs []int) (bool, int) {
		best := -1
		for _, r := range reqs {
			if cur > 0 && r > cur {
				continue
			}
			if r > best {
				best = r
			}
		}
		return best >= 0, best
	}
	if os.IsWindows11() && os.BuildNumber() > 0 {
		if hasWin11 {
			if ok, r := check(win11Reqs); ok {
				return true, r
			}
		}
		if hasClient {
			if ok, r := check(clientReqs); ok {
				return true, r
			}
		}
		if hasVibranium && (os.BuildNumber() >= 26100 || cur >= 240) {
			return true, 240
		}
		return false, 0
	}
	// Windows 10 and unknown. "Windows 10, Vibranium and later" is the 24H2+
	// family (Windows 11 26100+) and must not apply to classic Windows 10. A
	// row may list both families, so strip the Vibranium entry and see whether
	// a plain Windows 10 entry remains.
	if hasVibranium && (os.BuildNumber() >= 26100 || cur >= 240) {
		return true, 240
	}
	plainWin10 := strings.Contains(win10VibraniumRe.ReplaceAllString(low, " "), "windows 10")
	if plainWin10 {
		return true, 0
	}
	if hasClient {
		if ok, r := check(clientReqs); ok {
			return true, r
		}
	}
	if !hasWin11 && !hasWin10 && !hasVibranium && strings.Contains(low, "windows") && !strings.Contains(low, "server") {
		return true, 0
	}
	return false, 0
}

// Applicable reports whether a catalog row applies to the given OS and
// architecture. Driver catalog entries are x64/arm64-neutral in the listing,
// so only the Windows version is checked here; the downloaded package is
// validated again (INF hardware ID + signature) before installation.
func Applicable(r Row, os model.OSInfo) bool {
	ok, _ := requirementFor(r.Products, os)
	return ok
}

var titleTailVersionRe = regexp.MustCompile(`(?i)\s-\s(\d+(?:\.\d+){1,3})\s*$`)

// EffectiveVersion returns the driver version of a catalog row. Some entries
// leave the version column as "n/a" and carry the version at the end of the
// title instead, e.g. "Micro-Star INT'L CO., LTD. - System - 1.0.0.13".
func EffectiveVersion(r Row) string {
	if vercmp.Parsable(r.Version) {
		return r.Version
	}
	if m := titleTailVersionRe.FindStringSubmatch(r.Title); m != nil && vercmp.Parsable(m[1]) {
		return m[1]
	}
	return ""
}

// betterRow reports whether a should be preferred over b as "the latest".
func betterRow(a, b Row) bool {
	va, vb := EffectiveVersion(a), EffectiveVersion(b)
	if vercmp.SchemeDiffers(va, vb) {
		// Different numbering schemes: trust the release date.
		if d := vercmp.DaysNewer(b.Date, a.Date); d != 0 {
			return d > 0
		}
		return va > vb
	}
	if c := vercmp.Compare(va, vb); c != 0 {
		return c > 0
	}
	if d := vercmp.DaysNewer(b.Date, a.Date); d != 0 {
		return d > 0
	}
	return false
}

// SelectBest picks the newest catalog driver row applicable to os and reports
// whether it supersedes the installed driver. It returns the chosen row when
// one applies, even if it is not newer.
func SelectBest(rows []Row, os model.OSInfo, installedVersion, installedDate string) (best *Row, newer bool, reason string) {
	if len(rows) == 0 {
		return nil, false, ""
	}
	type cand struct {
		row Row
		req int
	}
	var cands []cand
	for _, r := range rows {
		if EffectiveVersion(r) == "" {
			continue // no usable version to compare
		}
		if ok, req := requirementFor(r.Products, os); ok {
			cands = append(cands, cand{r, req})
		}
	}
	if len(cands) == 0 {
		return nil, false, ""
	}
	top := cands[0]
	for _, c := range cands[1:] {
		if betterRow(c.row, top.row) {
			top = c
		}
	}
	// Among rows carrying the same version and date, prefer the one written
	// for the most specific (highest, but <= running) Windows version.
	for _, c := range cands {
		if vercmp.Compare(EffectiveVersion(c.row), EffectiveVersion(top.row)) == 0 && c.row.Date == top.row.Date && c.req > top.req {
			top = c
		}
	}
	r := top.row
	r.Version = EffectiveVersion(r)
	newer, why := vercmp.IsNewer(installedVersion, installedDate, r.Version, r.Date)
	if !newer {
		return &r, false, why
	}
	if strings.TrimSpace(installedVersion) == "" {
		reason = "No driver is installed; the catalog offers " + r.Version + " (" + r.Date + ")"
	} else {
		reason = "Installed " + installedVersion + " (" + vercmp.FormatDate(installedDate) + ") → available " + r.Version + " (" + r.Date + ")"
		if strings.Contains(why, "numbering scheme") {
			reason += " · selected by release date (different version numbering scheme)"
		}
	}
	return &r, true, reason
}

// Client fetches and caches catalog searches.
type Client struct {
	HTTP      *http.Client
	CacheDir  string
	TTL       time.Duration
	UserAgent string
	Now       func() time.Time
	// BaseURL overrides DefaultBaseURL when non-empty.
	BaseURL string

	mu     sync.Mutex
	loaded bool
	cache  map[string]cacheEntry
}

type cacheEntry struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Rows      []Row     `json:"rows"`
}

// New returns a client with a 12-hour on-disk cache in cacheDir. cacheDir may
// be empty to disable disk caching.
func New(cacheDir string) *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 25 * time.Second},
		CacheDir:  cacheDir,
		TTL:       12 * time.Hour,
		UserAgent: UserAgent,
		Now:       time.Now,
		BaseURL:   DefaultBaseURL,
		cache:     map[string]cacheEntry{},
	}
}

func (c *Client) origin() string {
	b := c.BaseURL
	if b == "" {
		b = DefaultBaseURL
	}
	return strings.TrimRight(b, "/")
}

func (c *Client) cachePath() string {
	if c.CacheDir == "" {
		return ""
	}
	return filepath.Join(c.CacheDir, "catalog-cache.json")
}

func (c *Client) loadCache() {
	if c.loaded {
		return
	}
	c.loaded = true
	p := c.cachePath()
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var disk map[string]cacheEntry
	if json.Unmarshal(b, &disk) == nil && disk != nil {
		c.cache = disk
	}
}

func (c *Client) saveCache() {
	p := c.cachePath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	b, err := json.MarshalIndent(c.cache, "", " ")
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, p)
	}
}

// Search returns the catalog rows for a hardware-ID query, using the cache
// when it is fresh.
func (c *Client) Search(ctx context.Context, query string) ([]Row, error) {
	key := strings.ToLower(strings.TrimSpace(query))
	now := c.Now()

	c.mu.Lock()
	c.loadCache()
	if e, ok := c.cache[key]; ok && now.Sub(e.FetchedAt) < c.TTL {
		rows := append([]Row(nil), e.Rows...)
		c.mu.Unlock()
		return rows, nil
	}
	c.mu.Unlock()

	u := c.origin() + "/Search.aspx?q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.headers(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Microsoft Update Catalog returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	rows, err := ParseSearch(string(body))
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.loadCache()
	c.cache[key] = cacheEntry{FetchedAt: now, Rows: rows}
	c.saveCache()
	c.mu.Unlock()
	return rows, nil
}

func (c *Client) headers(req *http.Request) {
	ua := c.UserAgent
	if ua == "" {
		ua = UserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
}

// DownloadInfo asks the catalog's download dialog for the direct file links of
// one update ID.
func (c *Client) DownloadInfo(ctx context.Context, updateID string) ([]File, error) {
	ids, _ := json.Marshal([]map[string]any{{
		"size": 0, "languages": "", "uidInfo": updateID, "updateID": updateID,
	}})
	form := url.Values{}
	form.Set("updateIDs", string(ids))
	form.Set("updateIDsBlockedForInstall", "[]")
	form.Set("wsusApiPresent", "")
	form.Set("contentImport", "")
	form.Set("sku", "")
	form.Set("serverName", "")
	form.Set("ssl", "")
	form.Set("portNumber", "")
	form.Set("version", "")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin()+"/DownloadDialog.aspx", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	c.headers(req)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", "https://www.catalog.update.microsoft.com/Search.aspx")
	req.Header.Set("Origin", "https://www.catalog.update.microsoft.com")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog download dialog returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	files := ParseDownloadDialog(string(body))
	if len(files) == 0 {
		return nil, errors.New("the catalog did not return a download link for this update")
	}
	return files, nil
}

// Download fetches a catalog file to dest and verifies it against the digest
// published by the catalog (base64 SHA-1). It returns the number of bytes
// written. On a digest mismatch the file is removed.
func (c *Client) Download(ctx context.Context, fileURL, digest, dest string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return 0, err
	}
	c.headers(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, err
	}
	f, err := os.Create(dest)
	if err != nil {
		return 0, err
	}
	h := sha1.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 2<<30))
	cerr := f.Close()
	if err != nil {
		os.Remove(dest)
		return 0, err
	}
	if cerr != nil {
		os.Remove(dest)
		return 0, cerr
	}
	if digest != "" {
		got := base64.StdEncoding.EncodeToString(h.Sum(nil))
		if got != digest {
			os.Remove(dest)
			return 0, fmt.Errorf("downloaded file failed its integrity check (expected %s, got %s)", digest, got)
		}
	}
	return n, nil
}
