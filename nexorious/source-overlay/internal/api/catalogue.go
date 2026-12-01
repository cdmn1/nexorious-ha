package api

import (
 "context"
 "database/sql"
 "errors"
 "encoding/json"
 "fmt"
 "io"
 "golang.org/x/net/html"
 "net/http"
 "net/url"
 "os"
 "strconv"
 "strings"
 "sync"
 "time"

 "github.com/labstack/echo/v5"
 "github.com/drzero42/nexorious/internal/auth"
 "github.com/uptrace/bun"
)

type CatalogueHandler struct { client *http.Client; db *bun.DB }
func NewCatalogueHandler(db *bun.DB) *CatalogueHandler { return &CatalogueHandler{client:&http.Client{Timeout:15*time.Second},db:db} }

type catalogueProvider struct { ID string `json:"id"`; Name string `json:"name"`; Configured bool `json:"configured"` }
type catalogueRelease struct {
 ID string `json:"id"`; Platform string `json:"platform,omitempty"`; Region string `json:"region,omitempty"`
 Country string `json:"country,omitempty"`; ReleaseDate *string `json:"release_date,omitempty"`; ProductCode string `json:"product_code,omitempty"`
 Barcode string `json:"barcode,omitempty"`; ArtworkURL string `json:"artwork_url,omitempty"`; Label string `json:"label,omitempty"`
}
type catalogueCandidate struct {
 Provider string `json:"provider"`; ExternalID string `json:"external_id"`; Title string `json:"title"`
 Description string `json:"description,omitempty"`; Genre string `json:"genre,omitempty"`; Developer string `json:"developer,omitempty"`; Publisher string `json:"publisher,omitempty"`; ReleaseDate *string `json:"release_date,omitempty"`
 ArtworkURL string `json:"artwork_url,omitempty"`; SourceURL string `json:"source_url,omitempty"`
 Platforms []string `json:"platforms,omitempty"`; Releases []catalogueRelease `json:"releases,omitempty"`
}
type catalogueSearchRequest struct { Provider string `json:"provider"`; Query string `json:"query"`; Limit int `json:"limit"` }

func (h *CatalogueHandler) HandleProviders(c *echo.Context) error {
 providers:=[]catalogueProvider{
  {ID:"igdb",Name:"IGDB",Configured:true},
  {ID:"thegamesdb",Name:"TheGamesDB",Configured:os.Getenv("THEGAMESDB_API_KEY")!=""},
  {ID:"mobygames",Name:"MobyGames",Configured:os.Getenv("MOBYGAMES_API_KEY")!=""},
  {ID:"pricecharting",Name:"PriceCharting",Configured:true},
 }
 return c.JSON(http.StatusOK,map[string]any{"providers":providers})
}
func (h *CatalogueHandler) HandleSearch(c *echo.Context) error {
 var req catalogueSearchRequest
 if err:=c.Bind(&req); err!=nil{return c.JSON(http.StatusBadRequest,map[string]string{"error":"invalid request body"})}
 req.Provider=strings.ToLower(strings.TrimSpace(req.Provider)); req.Query=strings.TrimSpace(req.Query)
 if req.Query=="" {return c.JSON(http.StatusBadRequest,map[string]string{"error":"query is required"})}
 if len(req.Query)>160{return c.JSON(http.StatusBadRequest,map[string]string{"error":"query is too long"})}
 if req.Limit<1||req.Limit>30{req.Limit=20}
 var results []catalogueCandidate; var err error
 switch req.Provider {
 case "thegamesdb": results,err=h.searchTheGamesDB(c.Request().Context(),req.Query,req.Limit)
 case "mobygames": results,err=h.searchMobyGames(c.Request().Context(),req.Query,req.Limit)
 case "pricecharting": results,err=h.searchPriceCharting(c.Request().Context(),req.Query,req.Limit)
 case "igdb": return c.JSON(http.StatusBadRequest,map[string]string{"error":"Use the existing IGDB search endpoint"})
 default: return c.JSON(http.StatusBadRequest,map[string]string{"error":"unknown catalogue provider"})
 }
 if err!=nil {
  if strings.Contains(err.Error(),"API key is not configured"){return c.JSON(http.StatusServiceUnavailable,map[string]string{"error":err.Error()})}
  return c.JSON(http.StatusBadGateway,map[string]string{"error":"catalogue provider request failed: "+err.Error()})
 }
 return c.JSON(http.StatusOK,map[string]any{"provider":req.Provider,"results":results})
}
var catalogueLimiter=struct{sync.Mutex; last map[string]time.Time}{last:map[string]time.Time{}}
func (h *CatalogueHandler) getJSON(ctx context.Context,provider,endpoint string,p url.Values)(map[string]any,error){
 catalogueLimiter.Lock(); now:=time.Now(); wait:=time.Until(catalogueLimiter.last[provider].Add(time.Second)); if wait<0{wait=0}; catalogueLimiter.last[provider]=now.Add(wait); catalogueLimiter.Unlock()
 if wait>0 {t:=time.NewTimer(wait);defer t.Stop();select{case <-ctx.Done():return nil,ctx.Err();case <-t.C:}}
 u,err:=url.Parse(endpoint);if err!=nil{return nil,err};u.RawQuery=p.Encode()
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,u.String(),nil);if err!=nil{return nil,err};req.Header.Set("Accept","application/json")
 resp,err:=h.client.Do(req);if err!=nil{return nil,err};defer resp.Body.Close()
 body,err:=io.ReadAll(io.LimitReader(resp.Body,4<<20));if err!=nil{return nil,err}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,fmt.Errorf("%s returned HTTP %d",provider,resp.StatusCode)}
 var out map[string]any;if err:=json.Unmarshal(body,&out);err!=nil{return nil,err};return out,nil
}
func mval(v any)map[string]any{m,_:=v.(map[string]any);return m}
func sval(v any)string{switch x:=v.(type){case string:return x;case float64:return strconv.FormatInt(int64(x),10);default:return ""}}
func field(m map[string]any,k string)string{return strings.TrimSpace(sval(m[k]))}
func ptr(s string)*string{if s==""{return nil};return &s}
func platforms(s string)[]string{if s==""{return nil};return []string{s}}

var tgdbLookups = struct {
 sync.Once
 regions map[string]string
 countries map[string]string
}{regions: map[string]string{}, countries: map[string]string{}}

func lookupNames(data map[string]any, collection string) map[string]string {
 out := map[string]string{}
 records := mval(mval(data["data"])[collection])
 for id, raw := range records {
  item := mval(raw)
  name := field(item, "name")
  if name == "" { name = field(item, "region_name") }
  if name == "" { name = field(item, "country_name") }
  if name != "" { out[id] = name }
 }
 return out
}
func (h *CatalogueHandler) loadTheGamesDBLookups(ctx context.Context, key string) {
 tgdbLookups.Do(func() {
  regionData, regionErr := h.getJSON(ctx, "thegamesdb", "https://api.thegamesdb.net/v1/Regions", url.Values{"apikey": {key}})
  if regionErr == nil { tgdbLookups.regions = lookupNames(regionData, "regions") }
  countryData, countryErr := h.getJSON(ctx, "thegamesdb", "https://api.thegamesdb.net/v1/Countries", url.Values{"apikey": {key}})
  if countryErr == nil { tgdbLookups.countries = lookupNames(countryData, "countries") }
 })
}

func (h *CatalogueHandler) searchTheGamesDB(ctx context.Context, q string, limit int) ([]catalogueCandidate, error) {
 key := strings.TrimSpace(os.Getenv("THEGAMESDB_API_KEY"))
 if key == "" { return nil, fmt.Errorf("TheGamesDB API key is not configured") }
 p := url.Values{
  "apikey": {key},
  "name": {q},
  "fields": {"overview,publishers,genres,platform"},
  "include": {"platform,boxart"},
 }
 data, err := h.getJSON(ctx, "thegamesdb", "https://api.thegamesdb.net/v1.1/Games/ByGameName", p)
 if err != nil { return nil, err }
 if code := sval(data["code"]); code != "" && code != "200" {
  status := field(data, "status")
  if status == "" { status = "provider rejected the request" }
  return nil, fmt.Errorf("TheGamesDB API error %s: %s", code, status)
 }

 h.loadTheGamesDBLookups(ctx, key)
 games, _ := mval(data["data"])["games"].([]any)
 platformData := mval(mval(mval(data["include"])["platform"])["data"])
 boxart := mval(mval(data["include"])["boxart"])
 boxartBase := mval(boxart["base_url"])
 imageBase := field(boxartBase, "medium")
 if imageBase == "" { imageBase = field(boxartBase, "original") }
 boxartData := mval(boxart["data"])

 out := make([]catalogueCandidate, 0, len(games))
 for _, raw := range games {
  g := mval(raw)
  id := field(g, "id")
  title := field(g, "game_title")
  if id == "" || title == "" { continue }

  platformID := field(g, "platform")
  platform := field(mval(platformData[platformID]), "name")
  if platform == "" { platform = platformID }

  date := field(g, "release_date")
  regionID := field(g, "region_id")
  countryID := field(g, "country_id")
  region := tgdbLookups.regions[regionID]
  country := tgdbLookups.countries[countryID]
  if region == "" && regionID != "" { region = "Region " + regionID }
  if country == "" && countryID != "" { country = "Country " + countryID }

  releases := []catalogueRelease{}
  if platform != "" || date != "" || region != "" || country != "" {
   releases = append(releases, catalogueRelease{
    ID: id + ":" + platformID + ":" + regionID + ":" + countryID,
    Platform: platform, Region: region, Country: country,
    ReleaseDate: ptr(date),
    Label: strings.TrimSpace(strings.Join([]string{region, country, platform, date}, " ")),
   })
  }

  artworkURL := ""
  images, _ := boxartData[id].([]any)
  for _, image := range images {
   item := mval(image)
   if field(item, "side") == "front" || artworkURL == "" {
    filename := field(item, "filename")
    if filename != "" && imageBase != "" {
     artworkURL = strings.TrimRight(imageBase, "/") + "/" + strings.TrimLeft(filename, "/")
     if field(item, "side") == "front" { break }
    }
   }
  }

  out = append(out, catalogueCandidate{
   Provider: "thegamesdb", ExternalID: id, Title: title,
   Description: field(g, "overview"), ReleaseDate: ptr(date),
   ArtworkURL: artworkURL,
   SourceURL: "https://thegamesdb.net/game.php?id=" + url.QueryEscape(id),
   Platforms: platforms(platform), Releases: releases,
  })
  if len(out) >= limit { break }
 }
 return out, nil
}

func (h *CatalogueHandler) searchMobyGames(ctx context.Context,q string,limit int)([]catalogueCandidate,error){
 key:=strings.TrimSpace(os.Getenv("MOBYGAMES_API_KEY"));if key==""{return nil,fmt.Errorf("MobyGames API key is not configured")}
 p:=url.Values{"api_key":{key},"title":{q},"limit":{strconv.Itoa(limit)},"format":{"normal"},"fuzzy":{"true"}}
 data,err:=h.getJSON(ctx,"mobygames","https://api.mobygames.com/v2/games",p);if err!=nil{return nil,err}
 games,_:=data["games"].([]any);out:=[]catalogueCandidate{}
 for _,raw:=range games{g:=mval(raw);id:=field(g,"game_id");title:=field(g,"title");if id==""||title==""{continue}
  names:=[]string{};rels:=[]catalogueRelease{};ps,_:=g["platforms"].([]any)
  for _,rp:=range ps{pm:=mval(rp);platform:=field(pm,"platform_name");if platform==""{continue};names=append(names,platform);date:=field(pm,"first_release_date");rels=append(rels,catalogueRelease{ID:id+":"+field(pm,"platform_id"),Platform:platform,ReleaseDate:ptr(date),Label:strings.TrimSpace(platform+" "+date)})}
  cover:=field(mval(g["sample_cover"]),"image");out=append(out,catalogueCandidate{Provider:"mobygames",ExternalID:id,Title:title,Description:field(g,"description"),ArtworkURL:cover,SourceURL:"https://www.mobygames.com/game/"+id+"/",Platforms:names,Releases:rels})}
 return out,nil
}
func waitCatalogueProvider(ctx context.Context, provider string) error {
 catalogueLimiter.Lock()
 now := time.Now()
 wait := time.Until(catalogueLimiter.last[provider].Add(time.Second))
 if wait < 0 { wait = 0 }
 catalogueLimiter.last[provider] = now.Add(wait)
 catalogueLimiter.Unlock()
 if wait == 0 { return nil }
 timer := time.NewTimer(wait)
 defer timer.Stop()
 select { case <-ctx.Done(): return ctx.Err(); case <-timer.C: return nil }
}

func (h *CatalogueHandler) getHTML(ctx context.Context, provider, target string) (*html.Node, error) {
 if err := waitCatalogueProvider(ctx, provider); err != nil { return nil, err }
 req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
 if err != nil { return nil, err }
 req.Header.Set("Accept", "text/html,application/xhtml+xml")
 req.Header.Set("Accept-Language", "en-US,en;q=0.8")
 req.Header.Set("User-Agent", "Nexorious-HA catalogue lookup (https://github.com/cdmn1/nexorious-ha)")
 resp, err := h.client.Do(req)
 if err != nil { return nil, err }
 defer resp.Body.Close()
 if resp.StatusCode < 200 || resp.StatusCode >= 300 { return nil, fmt.Errorf("PriceCharting returned HTTP %d", resp.StatusCode) }
 body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
 if err != nil { return nil, err }
 return html.Parse(strings.NewReader(string(body)))
}

func htmlAttr(n *html.Node, key string) string {
 for _, a := range n.Attr { if strings.EqualFold(a.Key, key) { return a.Val } }
 return ""
}
func htmlText(n *html.Node) string {
 var b strings.Builder
 var walk func(*html.Node)
 walk = func(cur *html.Node) {
  if cur.Type == html.TextNode { b.WriteString(cur.Data); b.WriteByte(' ') }
  for child := cur.FirstChild; child != nil; child = child.NextSibling { walk(child) }
 }
 walk(n)
 return strings.Join(strings.Fields(b.String()), " ")
}
func priceChartingPlatform(slug string) (string, string) {
 platform := strings.ReplaceAll(slug, "-", " ")
 platform = strings.ToUpper(platform[:1]) + platform[1:]
 lower := strings.ToLower(slug)
 region := ""
 if strings.HasPrefix(lower, "pal-") {
  region = "PAL"
  platform = strings.TrimSpace(strings.TrimPrefix(platform, "Pal "))
 } else if strings.HasPrefix(lower, "jp-") {
  region = "Japan"
  platform = strings.TrimSpace(strings.TrimPrefix(platform, "Jp "))
 } else if strings.HasPrefix(lower, "japan-") {
  region = "Japan"
  platform = strings.TrimSpace(strings.TrimPrefix(platform, "Japan "))
 } else if strings.HasPrefix(lower, "japanese-") {
  region = "Japan"
  platform = strings.TrimSpace(strings.TrimPrefix(platform, "Japanese "))
 } else if strings.Contains(lower, "famicom") {
  region = "Japan"
 }
 return platform, region
}

func priceChartingRowValue(doc *html.Node, wanted ...string) string {
 wantedSet := map[string]bool{}
 for _, key := range wanted { wantedSet[strings.ToLower(strings.TrimSpace(key))] = true }
 var value string
 var walk func(*html.Node)
 walk = func(n *html.Node) {
  if value != "" { return }
  if n.Type == html.ElementNode && n.Data == "tr" {
   cells := []string{}
   for child := n.FirstChild; child != nil; child = child.NextSibling {
    if child.Type == html.ElementNode && (child.Data == "th" || child.Data == "td") { cells = append(cells, htmlText(child)) }
   }
   if len(cells) >= 2 {
    key := strings.TrimSpace(strings.TrimSuffix(cells[0], ":"))
    if wantedSet[strings.ToLower(key)] { value = strings.TrimSpace(cells[1]); return }
   }
  }
  for child := n.FirstChild; child != nil && value == ""; child = child.NextSibling { walk(child) }
 }
 walk(doc)
 if value != "" { return value }
 var fallbackWalk func(*html.Node)
 fallbackWalk = func(n *html.Node) {
  if value != "" { return }
  if n.Type == html.ElementNode {
   text := htmlText(n)
   lower := strings.ToLower(text)
   for key := range wantedSet {
    prefix := key + ":"
    if strings.HasPrefix(lower, prefix) {
     candidate := strings.TrimSpace(text[len(prefix):])
     if candidate != "" && len(candidate) < 500 { value = candidate; return }
    }
   }
  }
  for child := n.FirstChild; child != nil && value == ""; child = child.NextSibling { fallbackWalk(child) }
 }
 fallbackWalk(doc)
 return value
}
func priceChartingDate(value string) *string {
 value = strings.TrimSpace(value)
 for _, layout := range []string{"January 2, 2006", "Jan 2, 2006", "2006-01-02"} {
  if parsed, err := time.Parse(layout, value); err == nil {
   result := parsed.Format("2006-01-02")
   return &result
  }
 }
 return nil
}
func (h *CatalogueHandler) enrichPriceChartingCandidate(ctx context.Context, candidate *catalogueCandidate) {
 doc, err := h.getHTML(ctx, "pricecharting", candidate.SourceURL)
 if err != nil { return }
 var walk func(*html.Node)
 walk = func(n *html.Node) {
  if n.Type == html.ElementNode && n.Data == "meta" && strings.EqualFold(htmlAttr(n, "property"), "og:image") {
   candidate.ArtworkURL = htmlAttr(n, "content")
  }
  for child := n.FirstChild; child != nil; child = child.NextSibling { walk(child) }
 }
 walk(doc)
 candidate.Genre = priceChartingRowValue(doc, "Genre")
 candidate.Publisher = priceChartingRowValue(doc, "Publisher")
 candidate.Developer = priceChartingRowValue(doc, "Developer")
 candidate.Description = priceChartingRowValue(doc, "Description")
 date := priceChartingDate(priceChartingRowValue(doc, "Release Date"))
 candidate.ReleaseDate = date
 if len(candidate.Releases) > 0 {
  candidate.Releases[0].ReleaseDate = date
  candidate.Releases[0].ArtworkURL = candidate.ArtworkURL
  candidate.Releases[0].ProductCode = priceChartingRowValue(doc, "Model Number")
  candidate.Releases[0].Barcode = priceChartingRowValue(doc, "UPC", "EAN / GTIN", "EAN")
 }
}

func (h *CatalogueHandler) searchPriceCharting(ctx context.Context, q string, limit int) ([]catalogueCandidate, error) {
 target := "https://www.pricecharting.com/search-products?" + url.Values{"q": {q}, "type": {"videogames"}}.Encode()
 doc, err := h.getHTML(ctx, "pricecharting", target)
 if err != nil { return nil, err }
 out := make([]catalogueCandidate, 0, limit)
 seen := map[string]bool{}
 var walk func(*html.Node)
 walk = func(n *html.Node) {
  if len(out) >= limit { return }
  if n.Type == html.ElementNode && n.Data == "a" {
   href := htmlAttr(n, "href")
   parsed, parseErr := url.Parse(href)
   if parseErr == nil && strings.HasPrefix(parsed.Path, "/game/") {
    parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
    if len(parts) == 3 && !seen[parsed.Path] {
     title := htmlText(n)
     if title == "" { title = htmlAttr(n, "title") }
     if title != "" && !strings.Contains(strings.ToLower(title), "wishlist") {
      seen[parsed.Path] = true
      platform, region := priceChartingPlatform(parts[1])
      fullURL := "https://www.pricecharting.com" + parsed.Path
      release := catalogueRelease{ID: parsed.Path, Platform: platform, Region: region, Label: strings.TrimSpace(strings.Join([]string{region, platform, title}, " "))}
      out = append(out, catalogueCandidate{Provider: "pricecharting", ExternalID: parsed.Path, Title: title, SourceURL: fullURL, Platforms: platforms(platform), Releases: []catalogueRelease{release}})
     }
    }
   }
  }
  for child := n.FirstChild; child != nil && len(out) < limit; child = child.NextSibling { walk(child) }
 }
 walk(doc)
 for i := range out {
  if i >= 6 { break }
  h.enrichPriceChartingCandidate(ctx, &out[i])
 }
 return out, nil
}


type catalogueImportRequest struct { Candidate catalogueCandidate `json:"candidate"` }
func (h *CatalogueHandler) HandleImport(c *echo.Context) error {
 var req catalogueImportRequest
 if err:=c.Bind(&req);err!=nil{return c.JSON(http.StatusBadRequest,map[string]string{"error":"invalid request body"})}
 g:=req.Candidate
 g.Provider=strings.ToLower(strings.TrimSpace(g.Provider));g.ExternalID=strings.TrimSpace(g.ExternalID);g.Title=strings.TrimSpace(g.Title)
 if g.Title==""||g.ExternalID==""||(g.Provider!="thegamesdb"&&g.Provider!="mobygames"&&g.Provider!="pricecharting"){return c.JSON(http.StatusBadRequest,map[string]string{"error":"invalid catalogue candidate"})}
 if g.Provider != "pricecharting" {
  keyEnv:=map[string]string{"thegamesdb":"THEGAMESDB_API_KEY","mobygames":"MOBYGAMES_API_KEY"}[g.Provider]
  if strings.TrimSpace(os.Getenv(keyEnv))=="" { return c.JSON(http.StatusServiceUnavailable,map[string]string{"error":g.Provider+" API key is not configured"}) }
 }
 ctx:=c.Request().Context()
 var gameID int32
 err:=h.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  err:=tx.NewRaw("SELECT game_id FROM game_catalogue_sources WHERE provider = ? AND external_id = ?",g.Provider,g.ExternalID).Scan(ctx,&gameID)
  if err==nil{return nil}
  if !errors.Is(err,sql.ErrNoRows) { return err }
  var date any
  if g.ReleaseDate!=nil && len(*g.ReleaseDate)>=10 {date=(*g.ReleaseDate)[:10]}
  if err:=tx.NewRaw("INSERT INTO games (id,title,description,genre,developer,publisher,release_date,cover_art_url,last_updated,created_at) VALUES (nextval('games_catalogue_id_seq')::integer,?,?,?,?,?,?,?,now(),now()) RETURNING id",g.Title,nullIfEmpty(g.Description),nullIfEmpty(g.Genre),nullIfEmpty(g.Developer),nullIfEmpty(g.Publisher),date,nullIfEmpty(g.ArtworkURL)).Scan(ctx,&gameID);err!=nil{return err}
  if _,err:=tx.NewRaw("INSERT INTO game_catalogue_sources (game_id,provider,external_id,source_url) VALUES (?,?,?,?)",gameID,g.Provider,g.ExternalID,nullIfEmpty(g.SourceURL)).Exec(ctx);err!=nil{return err}
  for _,r:=range g.Releases{
   var rd any;if r.ReleaseDate!=nil&&len(*r.ReleaseDate)>=10{rd=(*r.ReleaseDate)[:10]}
   if _,err:=tx.NewRaw("INSERT INTO game_releases (game_id,provider,external_release_id,platform,region,country,release_date,product_code,barcode,artwork_url,label) VALUES (?,?,?,?,?,?,?, ?,?,?,?) ON CONFLICT (game_id,provider,external_release_id) DO NOTHING",gameID,g.Provider,r.ID,nullIfEmpty(r.Platform),nullIfEmpty(r.Region),nullIfEmpty(r.Country),rd,nullIfEmpty(r.ProductCode),nullIfEmpty(r.Barcode),nullIfEmpty(r.ArtworkURL),nullIfEmpty(r.Label)).Exec(ctx);err!=nil{return err}
  }
  return nil
 })
 if err!=nil{return c.JSON(http.StatusInternalServerError,map[string]string{"error":"catalogue import failed"})}
 return c.JSON(http.StatusOK,map[string]any{"game_id":gameID,"provider":g.Provider,"external_id":g.ExternalID})
}

type catalogueCollectionReleaseResponse struct {
 Provider string `json:"provider" bun:"provider"`
 Platform *string `json:"platform,omitempty" bun:"platform"`
 Region *string `json:"region,omitempty" bun:"region"`
 Country *string `json:"country,omitempty" bun:"country"`
 ReleaseDate *string `json:"release_date,omitempty" bun:"release_date"`
 ProductCode *string `json:"product_code,omitempty" bun:"product_code"`
 Barcode *string `json:"barcode,omitempty" bun:"barcode"`
 ArtworkURL *string `json:"artwork_url,omitempty" bun:"artwork_url"`
 Label *string `json:"label,omitempty" bun:"label"`
 SourceURL *string `json:"source_url,omitempty" bun:"source_url"`
}

func (h *CatalogueHandler) HandleListCollectionReleases(c *echo.Context) error {
 userID := auth.UserIDFromContext(c)
 if userID == "" { return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized") }
 userGameID := strings.TrimSpace(c.QueryParam("user_game_id"))
 if userGameID == "" { return echo.NewHTTPError(http.StatusBadRequest, "user_game_id is required") }
 ctx := c.Request().Context()
 var exists bool
 if err := h.db.NewRaw("SELECT EXISTS(SELECT 1 FROM user_games WHERE id = ? AND user_id = ?)", userGameID, userID).Scan(ctx, &exists); err != nil {
  return c.JSON(http.StatusInternalServerError, map[string]string{"error":"could not verify collection entry"})
 }
 if !exists { return echo.NewHTTPError(http.StatusNotFound, "collection entry not found") }
 releases := []catalogueCollectionReleaseResponse{}
 err := h.db.NewRaw(`SELECT gr.provider, gr.platform, gr.region, gr.country,
  to_char(gr.release_date, 'YYYY-MM-DD') AS release_date,
  gr.product_code, gr.barcode, gr.artwork_url, gr.label, gcs.source_url
 FROM user_game_releases AS ugr
 JOIN user_games AS ug ON ug.id = ugr.user_game_id
 JOIN game_releases AS gr ON gr.id = ugr.game_release_id
 LEFT JOIN game_catalogue_sources AS gcs
  ON gcs.game_id = gr.game_id AND gcs.provider = gr.provider
 WHERE ug.id = ? AND ug.user_id = ?
 ORDER BY gr.region NULLS LAST, gr.country NULLS LAST, gr.platform NULLS LAST`, userGameID, userID).Scan(ctx, &releases)
 if err != nil { return c.JSON(http.StatusInternalServerError, map[string]string{"error":"could not load collection editions"}) }
 return c.JSON(http.StatusOK, map[string]any{"releases": releases})
}

type catalogueAttachReleaseRequest struct {
 UserGameID string `json:"user_game_id"`
 GameID int32 `json:"game_id"`
 Provider string `json:"provider"`
 ExternalReleaseID string `json:"external_release_id"`
}

func (h *CatalogueHandler) HandleAttachRelease(c *echo.Context) error {
 userID := auth.UserIDFromContext(c)
 if userID == "" { return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized") }
 var req catalogueAttachReleaseRequest
 if err := c.Bind(&req); err != nil { return echo.NewHTTPError(http.StatusBadRequest, "invalid request body") }
 req.UserGameID = strings.TrimSpace(req.UserGameID)
 req.Provider = strings.ToLower(strings.TrimSpace(req.Provider))
 req.ExternalReleaseID = strings.TrimSpace(req.ExternalReleaseID)
 if req.UserGameID == "" || req.GameID <= 0 || req.Provider == "" || req.ExternalReleaseID == "" {
  return echo.NewHTTPError(http.StatusBadRequest, "user game and release are required")
 }
 ctx := c.Request().Context()
 var ownedGameID int32
 if err := h.db.NewRaw("SELECT game_id FROM user_games WHERE id = ? AND user_id = ?", req.UserGameID, userID).Scan(ctx, &ownedGameID); err != nil {
  if errors.Is(err, sql.ErrNoRows) { return echo.NewHTTPError(http.StatusNotFound, "collection entry not found") }
  return c.JSON(http.StatusInternalServerError, map[string]string{"error":"could not verify collection entry"})
 }
 if ownedGameID != req.GameID { return echo.NewHTTPError(http.StatusBadRequest, "release does not belong to this game") }
 var releaseID int64
 if err := h.db.NewRaw("SELECT id FROM game_releases WHERE game_id = ? AND provider = ? AND external_release_id = ?", req.GameID, req.Provider, req.ExternalReleaseID).Scan(ctx, &releaseID); err != nil {
  if errors.Is(err, sql.ErrNoRows) { return echo.NewHTTPError(http.StatusNotFound, "catalogue release not found") }
  return c.JSON(http.StatusInternalServerError, map[string]string{"error":"could not find catalogue release"})
 }
 if _, err := h.db.NewRaw("INSERT INTO user_game_releases (user_game_id, game_release_id) VALUES (?, ?) ON CONFLICT DO NOTHING", req.UserGameID, releaseID).Exec(ctx); err != nil {
  return c.JSON(http.StatusInternalServerError, map[string]string{"error":"could not attach catalogue release"})
 }
 return c.JSON(http.StatusOK, map[string]any{"user_game_id":req.UserGameID,"release_id":releaseID})
}

func nullIfEmpty(s string)any{if strings.TrimSpace(s)==""{return nil};return s}
