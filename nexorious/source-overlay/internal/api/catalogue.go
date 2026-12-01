package api

import (
 "context"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "strconv"
 "strings"
 "sync"
 "time"

 "github.com/labstack/echo/v5"
)

type CatalogueHandler struct { client *http.Client }
func NewCatalogueHandler() *CatalogueHandler { return &CatalogueHandler{client:&http.Client{Timeout:15*time.Second}} }

type catalogueProvider struct { ID string `json:"id"`; Name string `json:"name"`; Configured bool `json:"configured"` }
type catalogueRelease struct {
 ID string `json:"id"`; Platform string `json:"platform,omitempty"`; Region string `json:"region,omitempty"`
 Country string `json:"country,omitempty"`; ReleaseDate *string `json:"release_date,omitempty"`; ProductCode string `json:"product_code,omitempty"`
 Barcode string `json:"barcode,omitempty"`; ArtworkURL string `json:"artwork_url,omitempty"`; Label string `json:"label,omitempty"`
}
type catalogueCandidate struct {
 Provider string `json:"provider"`; ExternalID string `json:"external_id"`; Title string `json:"title"`
 Description string `json:"description,omitempty"`; ReleaseDate *string `json:"release_date,omitempty"`
 ArtworkURL string `json:"artwork_url,omitempty"`; SourceURL string `json:"source_url,omitempty"`
 Platforms []string `json:"platforms,omitempty"`; Releases []catalogueRelease `json:"releases,omitempty"`
}
type catalogueSearchRequest struct { Provider string `json:"provider"`; Query string `json:"query"`; Limit int `json:"limit"` }

func (h *CatalogueHandler) HandleProviders(c *echo.Context) error {
 providers:=[]catalogueProvider{
  {ID:"igdb",Name:"IGDB",Configured:true},
  {ID:"thegamesdb",Name:"TheGamesDB",Configured:os.Getenv("THEGAMESDB_API_KEY")!=""},
  {ID:"mobygames",Name:"MobyGames",Configured:os.Getenv("MOBYGAMES_API_KEY")!=""},
  {ID:"pricecharting",Name:"PriceCharting",Configured:os.Getenv("PRICECHARTING_API_KEY")!=""},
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

func (h *CatalogueHandler) searchTheGamesDB(ctx context.Context,q string,limit int)([]catalogueCandidate,error){
 key:=strings.TrimSpace(os.Getenv("THEGAMESDB_API_KEY"));if key==""{return nil,fmt.Errorf("TheGamesDB API key is not configured")}
 p:=url.Values{"apikey":{key},"name":{q},"fields":{"overview,publishers,genres,platform"},"include":{"platform,boxart"}}
 data,err:=h.getJSON(ctx,"thegamesdb","https://api.thegamesdb.net/v1.1/Games/ByGameName",p);if err!=nil{return nil,err}
 games:=mval(mval(data["data"])["games"]); plat:=mval(mval(mval(data["include"])["platform"])["data"])
 out:=[]catalogueCandidate{}
 for id,raw:=range games{g:=mval(raw);title:=field(g,"game_title");if title==""{continue};pid:=field(g,"platform");platform:=field(mval(plat[pid]),"name");if platform==""{platform=pid}
 date:=field(g,"release_date");rel:=[]catalogueRelease{};if platform!=""||date!=""{rel=append(rel,catalogueRelease{ID:id+":"+pid,Platform:platform,ReleaseDate:ptr(date),Label:strings.TrimSpace(platform+" "+date)})}
 out=append(out,catalogueCandidate{Provider:"thegamesdb",ExternalID:id,Title:title,Description:field(g,"overview"),ReleaseDate:ptr(date),SourceURL:"https://thegamesdb.net/game.php?id="+url.QueryEscape(id),Platforms:platforms(platform),Releases:rel});if len(out)>=limit{break}}
 return out,nil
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
func (h *CatalogueHandler) searchPriceCharting(ctx context.Context,q string,limit int)([]catalogueCandidate,error){
 key:=strings.TrimSpace(os.Getenv("PRICECHARTING_API_KEY"));if key==""{return nil,fmt.Errorf("PriceCharting API key is not configured")}
 p:=url.Values{"t":{key},"q":{q}};data,err:=h.getJSON(ctx,"pricecharting","https://www.pricecharting.com/api/products",p);if err!=nil{return nil,err}
 products,_:=data["products"].([]any);out:=[]catalogueCandidate{}
 for _,raw:=range products{g:=mval(raw);id:=field(g,"id");title:=field(g,"product-name");console:=field(g,"console-name");if id==""||title==""{continue}
  release:=catalogueRelease{ID:id,Platform:console,Label:strings.TrimSpace(console+" — "+title)}
  out=append(out,catalogueCandidate{Provider:"pricecharting",ExternalID:id,Title:title,SourceURL:"https://www.pricecharting.com/",Platforms:platforms(console),Releases:[]catalogueRelease{release}});if len(out)>=limit{break}}
 return out,nil
}
