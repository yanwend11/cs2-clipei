package main

// Downloads FACEIT — Fase A (caminho limpo, sem aprovação especial).
//
// A Data API v4 oficial lista as partidas do usuário com a API key
// client-side DELE (criada no Developer Portal; fica só nas settings
// locais, nunca no repo nem em log). A demo em si é baixada pelo
// próprio usuário no navegador, logado normalmente na sala da
// partida ("Watch demo") — o app nunca automatiza login, guarda
// senha ou reusa cookie de sessão.
//
// Por que o clique em "Watch demo" continua manual: os Termos da
// FACEIT (User conduct) proíbem "use automated scripts to collect
// information from or otherwise interact with the Service or the
// Site" — automatizar o clique (WebView embutida, CDP ou extensão)
// colocaria a conta do usuário em risco, além de esbarrar em
// CAPTCHA/Cloudflare. O caminho de 1 clique de verdade é a
// Downloads API oficial aprovada (ver abaixo). Até lá, o app deixa
// tudo pronto para um único clique manual: abre a sala, monitora as
// pastas de download (inclusive o arquivo parcial do navegador,
// com progresso), descompacta, valida e importa sozinho.
// Alternativa: colar a URL assinada copiada do navegador.
//
// A Downloads API oficial (download em 1 clique) exige aplicação
// aprovada pela FACEIT; o texto do caso de uso está em
// docs/FACEIT-DOWNLOADS-API.md para o usuário colar no formulário.

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// var (não const) para os testes apontarem para um servidor local.
var faceitAPIBase = "https://open.faceit.com/data/v4"

// Demos da FACEIT ficam disponíveis por 30 dias após a partida.
const faceitDemoRetention = 30 * 24 * time.Hour

type FaceitMatch struct {
	MatchID    string `json:"matchId"`
	Map        string `json:"map"`
	Score      string `json:"score"` // "13 : 9" (faction1 : faction2)
	Winner     string `json:"winner"`
	Team1      string `json:"team1"`
	Team2      string `json:"team2"`
	StartedAt  int64  `json:"startedAt"`  // unix
	FinishedAt int64  `json:"finishedAt"` // unix
	Status     string `json:"status"`
	FaceitURL  string `json:"faceitUrl"`
	// DemoState: "available" | "expired" | "processing" | "imported"
	DemoState string `json:"demoState"`
	// Kills/Deaths do jogador na partida, quando as stats vierem.
	Kills  int `json:"kills"`
	Deaths int `json:"deaths"`
	// Placar estruturado e lado do jogador, para o card visual
	// (vitória/derrota). PlayerFaction: "faction1"|"faction2"|"".
	Score1        int    `json:"score1"`
	Score2        int    `json:"score2"`
	PlayerFaction string `json:"playerFaction"`
}

// FaceitPlayerStats: linha de um jogador nas estatísticas da
// partida (Data API /matches/{id}/stats). Campos que a API não
// trouxer ficam zerados e a UI omite.
type FaceitPlayerStats struct {
	Nickname  string  `json:"nickname"`
	Kills     int     `json:"kills"`
	Deaths    int     `json:"deaths"`
	Assists   int     `json:"assists"`
	ADR       float64 `json:"adr"`
	HSPercent float64 `json:"hsPercent"`
	MVPs      int     `json:"mvps"`
	IsPlayer  bool    `json:"isPlayer"`
}

type FaceitTeamStats struct {
	Name    string              `json:"name"`
	Players []FaceitPlayerStats `json:"players"`
}

// FaceitMatchStats alimenta o "ver mais estatísticas" do card de
// Downloads, sem mudar o layout aprovado do card.
type FaceitMatchStats struct {
	MatchID    string             `json:"matchId"`
	Map        string             `json:"map"`
	Score      string             `json:"score"`
	FirstHalf  string             `json:"firstHalf"`
	SecondHalf string             `json:"secondHalf"`
	Player     *FaceitPlayerStats `json:"player,omitempty"`
	Teams      []FaceitTeamStats  `json:"teams"`
}

type FaceitListResult struct {
	Nickname string        `json:"nickname"`
	Matches  []FaceitMatch `json:"matches"`
	Cached   bool          `json:"cached"`
}

// --- respostas da Data API v4 (só os campos que usamos) ---

type faceitPlayerResp struct {
	PlayerID string `json:"player_id"`
	Nickname string `json:"nickname"`
}

type faceitHistoryResp struct {
	Items []struct {
		MatchID    string                    `json:"match_id"`
		Status     string                    `json:"status"`
		StartedAt  int64                     `json:"started_at"`
		FinishedAt int64                     `json:"finished_at"`
		FaceitURL  string                    `json:"faceit_url"`
		Teams      map[string]faceitTeamResp `json:"teams"`
		Results    struct {
			Winner string         `json:"winner"`
			Score  map[string]int `json:"score"`
		} `json:"results"`
	} `json:"items"`
}

type faceitMatchResp struct {
	MatchID    string   `json:"match_id"`
	Status     string   `json:"status"`
	StartedAt  int64    `json:"started_at"`
	FinishedAt int64    `json:"finished_at"`
	FaceitURL  string   `json:"faceit_url"`
	DemoURL    []string `json:"demo_url"`
	Voting     struct {
		Map struct {
			Pick []string `json:"pick"`
		} `json:"map"`
	} `json:"voting"`
	Teams   map[string]faceitTeamResp `json:"teams"`
	Results struct {
		Winner string         `json:"winner"`
		Score  map[string]int `json:"score"`
	} `json:"results"`
}

// Time numa resposta da API: no histórico o nome vem em
// "nickname" (com players), no detalhe da partida em "name"
// (com roster). Aceitar os dois — era a origem dos "?" na tela.
type faceitTeamResp struct {
	Name     string `json:"name"`
	Nickname string `json:"nickname"`
	Players  []struct {
		PlayerID string `json:"player_id"`
	} `json:"players"`
	Roster []struct {
		PlayerID string `json:"player_id"`
	} `json:"roster"`
}

func (t faceitTeamResp) displayName() string {
	if t.Name != "" {
		return t.Name
	}
	return t.Nickname
}

func (t faceitTeamResp) hasPlayer(playerID string) bool {
	for _, p := range t.Players {
		if p.PlayerID == playerID {
			return true
		}
	}
	for _, p := range t.Roster {
		if p.PlayerID == playerID {
			return true
		}
	}
	return false
}

// playerFaction diz em qual faction o jogador estava ("" se a
// resposta não trouxer os elencos).
func playerFaction(teams map[string]faceitTeamResp, playerID string) string {
	for _, f := range []string{"faction1", "faction2"} {
		if teams[f].hasPlayer(playerID) {
			return f
		}
	}
	return ""
}

type faceitStatsResp struct {
	Rounds []struct {
		RoundStats map[string]string `json:"round_stats"`
		Teams      []struct {
			TeamID    string            `json:"team_id"`
			TeamStats map[string]string `json:"team_stats"`
			Players   []struct {
				PlayerID    string            `json:"player_id"`
				Nickname    string            `json:"nickname"`
				PlayerStats map[string]string `json:"player_stats"`
			} `json:"players"`
		} `json:"teams"`
	} `json:"rounds"`
}

// --- cache local (lista + detalhes + importadas) ---

type faceitCache struct {
	Nickname  string                      `json:"nickname"`
	FetchedAt int64                       `json:"fetchedAt"`
	Matches   []FaceitMatch               `json:"matches"`
	Imported  map[string]string           `json:"imported"` // matchId -> demoPath
	Details   map[string]FaceitMatch      `json:"details"`  // matchId -> detalhe (mapa/demo)
	Stats     map[string]FaceitMatchStats `json:"stats"`    // matchId -> estatísticas (imutáveis)
}

func faceitCachePath() string { return filepath.Join(dataDir(), "faceit-cache.json") }

func loadFaceitCache() faceitCache {
	c := faceitCache{Imported: map[string]string{}, Details: map[string]FaceitMatch{},
		Stats: map[string]FaceitMatchStats{}}
	if b, err := os.ReadFile(faceitCachePath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Imported == nil {
		c.Imported = map[string]string{}
	}
	if c.Details == nil {
		c.Details = map[string]FaceitMatch{}
	}
	if c.Stats == nil {
		c.Stats = map[string]FaceitMatchStats{}
	}
	return c
}

func saveFaceitCache(c faceitCache) {
	_ = os.MkdirAll(dataDir(), 0o755)
	_ = writeJSON(faceitCachePath(), c)
}

// --- cliente HTTP ---

var faceitHTTPClient = &http.Client{Timeout: 30 * time.Second}

func faceitGet(apiKey, path string, out any) error {
	req, err := http.NewRequest(http.MethodGet, faceitAPIBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := faceitHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("sem conexão com a API da FACEIT: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("resposta inesperada da API da FACEIT")
		}
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("API key inválida ou sem permissão — confira a chave client-side no Developer Portal da FACEIT")
	case http.StatusNotFound:
		return fmt.Errorf("não encontrado na FACEIT (nickname é case-sensitive: maiúsculas/minúsculas importam)")
	case http.StatusTooManyRequests:
		return fmt.Errorf("limite de requisições da FACEIT atingido (429) — espere um pouco e tente de novo")
	default:
		return fmt.Errorf("API da FACEIT respondeu %d", resp.StatusCode)
	}
}

// demoState classifica a demo pela retenção de 30 dias e pela
// presença de demo_url nos detalhes da partida.
func demoState(finishedAt int64, hasDemoURL, imported bool, now time.Time) string {
	if imported {
		return "imported"
	}
	if finishedAt > 0 && now.After(time.Unix(finishedAt, 0).Add(faceitDemoRetention)) {
		return "expired"
	}
	if !hasDemoURL {
		return "processing"
	}
	return "available"
}

func faceitScore(score map[string]int) string {
	if len(score) == 0 {
		return ""
	}
	return fmt.Sprintf("%d : %d", score["faction1"], score["faction2"])
}

// ListFaceitMatches lista as partidas recentes de CS2 do nickname.
// Salva nickname+chave nas settings locais e usa cache de detalhes
// por match_id para não repetir chamadas.
func (a *App) ListFaceitMatches(nickname, apiKey string) (FaceitListResult, error) {
	nickname = strings.TrimSpace(nickname)
	apiKey = strings.TrimSpace(apiKey)
	if nickname == "" {
		return FaceitListResult{}, fmt.Errorf("informe seu nickname da FACEIT")
	}
	if apiKey == "" {
		return FaceitListResult{}, fmt.Errorf("informe sua API key client-side da FACEIT (grátis no Developer Portal)")
	}
	// Persiste só localmente; a chave nunca vai para log/repo.
	a.store.settings.FaceitNickname = nickname
	a.store.settings.FaceitAPIKey = apiKey
	_ = a.store.saveSettings()

	var player faceitPlayerResp
	if err := faceitGet(apiKey, "/players?nickname="+url.QueryEscape(nickname)+"&game=cs2", &player); err != nil {
		return FaceitListResult{}, err
	}
	var hist faceitHistoryResp
	histPath := fmt.Sprintf("/players/%s/history?game=cs2&offset=0&limit=20", url.PathEscape(player.PlayerID))
	if err := faceitGet(apiKey, histPath, &hist); err != nil {
		return FaceitListResult{}, err
	}

	cache := loadFaceitCache()
	now := time.Now()
	matches := make([]FaceitMatch, 0, len(hist.Items))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	var mu sync.Mutex
	for _, it := range hist.Items {
		m := FaceitMatch{
			MatchID: it.MatchID, Status: it.Status,
			StartedAt: it.StartedAt, FinishedAt: it.FinishedAt,
			FaceitURL: normalizeFaceitURL(it.FaceitURL), Winner: it.Results.Winner,
			Score:  faceitScore(it.Results.Score),
			Score1: it.Results.Score["faction1"], Score2: it.Results.Score["faction2"],
			Team1: it.Teams["faction1"].displayName(), Team2: it.Teams["faction2"].displayName(),
			PlayerFaction: playerFaction(it.Teams, player.PlayerID),
		}
		if det, ok := cache.Details[it.MatchID]; ok && det.Map != "" {
			m.Map = det.Map
			m.Kills, m.Deaths = det.Kills, det.Deaths
			m.DemoState = demoState(m.FinishedAt, det.DemoState == "available" || det.DemoState == "imported",
				cache.Imported[it.MatchID] != "", now)
			matches = append(matches, m)
			continue
		}
		matches = append(matches, m)
		idx := len(matches) - 1
		wg.Add(1)
		go func(idx int, matchID string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var det faceitMatchResp
			if err := faceitGet(apiKey, "/matches/"+url.PathEscape(matchID), &det); err != nil {
				return // detalhe é enriquecimento; a lista segue sem mapa
			}
			mu.Lock()
			if len(det.Voting.Map.Pick) > 0 {
				matches[idx].Map = det.Voting.Map.Pick[0]
			}
			if matches[idx].FaceitURL == "" {
				matches[idx].FaceitURL = normalizeFaceitURL(det.FaceitURL)
			}
			if matches[idx].Team1 == "" {
				matches[idx].Team1 = det.Teams["faction1"].displayName()
			}
			if matches[idx].Team2 == "" {
				matches[idx].Team2 = det.Teams["faction2"].displayName()
			}
			if matches[idx].PlayerFaction == "" {
				matches[idx].PlayerFaction = playerFaction(det.Teams, player.PlayerID)
			}
			if matches[idx].Winner == "" {
				matches[idx].Winner = det.Results.Winner
			}
			matches[idx].DemoState = demoState(matches[idx].FinishedAt, len(det.DemoURL) > 0,
				cache.Imported[matchID] != "", now)
			mu.Unlock()
			// K/D do jogador (stats é chamada separada; falha = sem K/D).
			var stats faceitStatsResp
			if err := faceitGet(apiKey, "/matches/"+url.PathEscape(matchID)+"/stats", &stats); err == nil {
				k, d := faceitPlayerKD(stats, player.PlayerID)
				mu.Lock()
				matches[idx].Kills, matches[idx].Deaths = k, d
				mu.Unlock()
			}
			mu.Lock()
			cache.Details[matchID] = matches[idx]
			mu.Unlock()
		}(idx, it.MatchID)
	}
	wg.Wait()
	for i := range matches {
		if matches[i].DemoState == "" {
			matches[i].DemoState = demoState(matches[i].FinishedAt, false,
				cache.Imported[matches[i].MatchID] != "", now)
		}
		if cache.Imported[matches[i].MatchID] != "" {
			matches[i].DemoState = "imported"
		}
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].FinishedAt > matches[j].FinishedAt })
	cache.Nickname = nickname
	cache.FetchedAt = now.Unix()
	cache.Matches = matches
	saveFaceitCache(cache)
	return FaceitListResult{Nickname: player.Nickname, Matches: matches}, nil
}

func faceitStatInt(stats map[string]string, keys ...string) int {
	for _, k := range keys {
		if v, ok := stats[k]; ok {
			var n int
			if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
				return n
			}
		}
	}
	return 0
}

func faceitStatFloat(stats map[string]string, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := stats[k]; ok {
			var f float64
			if _, err := fmt.Sscanf(strings.TrimSuffix(v, "%"), "%g", &f); err == nil {
				return f
			}
		}
	}
	return 0
}

func faceitPlayerKD(stats faceitStatsResp, playerID string) (kills, deaths int) {
	for _, r := range stats.Rounds {
		for _, t := range r.Teams {
			for _, p := range t.Players {
				if p.PlayerID == playerID {
					return faceitStatInt(p.PlayerStats, "Kills"),
						faceitStatInt(p.PlayerStats, "Deaths")
				}
			}
		}
	}
	return 0, 0
}

// parseFaceitStats converte a resposta de /matches/{id}/stats.
// teamNames/faction vêm do cache da lista (nome do time do jogador
// e do adversário); sem eles, usa o nome que vier nas stats ou
// omite. Jogadores ordenados por kills.
func parseFaceitStats(matchID string, stats faceitStatsResp, playerID, myTeam, otherTeam string) FaceitMatchStats {
	out := FaceitMatchStats{MatchID: matchID, Teams: []FaceitTeamStats{}}
	if len(stats.Rounds) == 0 {
		return out
	}
	r := stats.Rounds[0]
	out.Map = r.RoundStats["Map"]
	out.Score = r.RoundStats["Score"]
	out.FirstHalf = r.RoundStats["First Half Score"]
	out.SecondHalf = r.RoundStats["Second Half Score"]
	for _, t := range r.Teams {
		team := FaceitTeamStats{Name: t.TeamStats["Team"], Players: []FaceitPlayerStats{}}
		mine := false
		for _, p := range t.Players {
			ps := FaceitPlayerStats{
				Nickname:  p.Nickname,
				Kills:     faceitStatInt(p.PlayerStats, "Kills"),
				Deaths:    faceitStatInt(p.PlayerStats, "Deaths"),
				Assists:   faceitStatInt(p.PlayerStats, "Assists"),
				ADR:       faceitStatFloat(p.PlayerStats, "ADR", "Average Damage per Round"),
				HSPercent: faceitStatFloat(p.PlayerStats, "Headshots %", "Headshot %"),
				MVPs:      faceitStatInt(p.PlayerStats, "MVPs"),
				IsPlayer:  p.PlayerID == playerID && playerID != "",
			}
			if ps.IsPlayer {
				mine = true
				cp := ps
				out.Player = &cp
			}
			team.Players = append(team.Players, ps)
		}
		sort.Slice(team.Players, func(i, j int) bool {
			return team.Players[i].Kills > team.Players[j].Kills
		})
		if team.Name == "" {
			if mine {
				team.Name = myTeam
			} else {
				team.Name = otherTeam
			}
		}
		// Time do jogador primeiro.
		if mine {
			out.Teams = append([]FaceitTeamStats{team}, out.Teams...)
		} else {
			out.Teams = append(out.Teams, team)
		}
	}
	return out
}

// GetFaceitMatchStats busca (ou lê do cache) as estatísticas
// completas de uma partida para o "ver mais estatísticas" dos
// Downloads. Stats de partida encerrada não mudam: cache local
// por match_id evita repetir a chamada.
func (a *App) GetFaceitMatchStats(matchID, nickname, apiKey string) (FaceitMatchStats, error) {
	matchID = strings.TrimSpace(matchID)
	nickname = strings.TrimSpace(nickname)
	apiKey = strings.TrimSpace(apiKey)
	if matchID == "" {
		return FaceitMatchStats{}, fmt.Errorf("partida não informada")
	}
	cache := loadFaceitCache()
	if st, ok := cache.Stats[matchID]; ok && len(st.Teams) > 0 {
		return st, nil
	}
	if apiKey == "" {
		return FaceitMatchStats{}, fmt.Errorf("informe sua API key client-side da FACEIT (grátis no Developer Portal)")
	}
	playerID := ""
	if nickname != "" {
		var player faceitPlayerResp
		if err := faceitGet(apiKey, "/players?nickname="+url.QueryEscape(nickname)+"&game=cs2", &player); err == nil {
			playerID = player.PlayerID
		}
	}
	var stats faceitStatsResp
	if err := faceitGet(apiKey, "/matches/"+url.PathEscape(matchID)+"/stats", &stats); err != nil {
		return FaceitMatchStats{}, err
	}
	// Nomes dos times a partir da lista em cache, quando houver.
	myTeam, otherTeam := "", ""
	for _, m := range cache.Matches {
		if m.MatchID != matchID {
			continue
		}
		if m.PlayerFaction == "faction2" {
			myTeam, otherTeam = m.Team2, m.Team1
		} else {
			myTeam, otherTeam = m.Team1, m.Team2
		}
		break
	}
	out := parseFaceitStats(matchID, stats, playerID, myTeam, otherTeam)
	if len(out.Teams) == 0 {
		return out, fmt.Errorf("estatísticas ainda não disponíveis para esta partida")
	}
	cache.Stats[matchID] = out
	saveFaceitCache(cache)
	return out, nil
}

// normalizeFaceitURL corrige o placeholder {lang} que a Data API
// devolve no faceit_url (ex.: /en/{lang}/cs2/room/...), que vira
// %7Blang%7D no navegador e dá 404. O formato real da sala é
// /en/cs2/room/<match_id>.
func normalizeFaceitURL(raw string) string {
	u := strings.TrimSpace(raw)
	u = strings.ReplaceAll(u, "{lang}", "en")
	u = strings.ReplaceAll(u, "%7Blang%7D", "en")
	u = strings.ReplaceAll(u, "%7blang%7d", "en")
	// /en/en/ (placeholder depois do idioma) colapsa para /en/.
	for strings.Contains(u, "/en/en/") {
		u = strings.ReplaceAll(u, "/en/en/", "/en/")
	}
	return u
}

// OpenFaceitMatch abre a sala da partida no navegador padrão para o
// usuário baixar a demo logado normalmente ("Watch demo").
func (a *App) OpenFaceitMatch(faceitURL string) error {
	u, err := url.Parse(normalizeFaceitURL(faceitURL))
	if err != nil || u.Scheme != "https" ||
		!(u.Host == "faceit.com" || strings.HasSuffix(u.Host, ".faceit.com")) {
		return fmt.Errorf("URL da partida inválida")
	}
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, u.String())
	}
	return nil
}

// OpenFaceitDevPortal abre a página de criar a API key.
func (a *App) OpenFaceitDevPortal() {
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, "https://developers.faceit.com/")
	}
}

// ChooseFaceitDownloadDir escolhe a pasta monitorada para o download.
func (a *App) ChooseFaceitDownloadDir() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Pasta onde o navegador baixa as demos",
	})
	if err != nil || dir == "" {
		return a.faceitDownloadDir(), err
	}
	a.store.settings.FaceitDownloadDir = dir
	return dir, a.store.saveSettings()
}

func (a *App) faceitDownloadDir() string {
	if d := a.store.settings.FaceitDownloadDir; d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads")
}

// --- importação automática ---

type faceitWatchState struct {
	cancel context.CancelFunc
}

var faceitWatch *faceitWatchState
var faceitWatchMu sync.Mutex

// faceitWatchDirs são as pastas monitoradas: a escolhida pelo
// usuário e a Downloads padrão do sistema (o navegador pode baixar
// numa delas mesmo com a outra configurada), sem duplicar.
func (a *App) faceitWatchDirs() []string {
	home, _ := os.UserHomeDir()
	return dedupeExistingDirs([]string{
		a.faceitDownloadDir(),
		filepath.Join(home, "Downloads"),
	})
}

func dedupeExistingDirs(dirs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		key := strings.ToLower(filepath.Clean(d))
		if seen[key] {
			continue
		}
		seen[key] = true
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

// StartFaceitWatch monitora as pastas de downloads por uma demo
// nova (.dem.zst/.dem.gz/.dem), descompacta, valida e importa
// sozinho. Enquanto o navegador baixa, o arquivo parcial
// (.crdownload/.part) vira progresso visível na UI.
func (a *App) StartFaceitWatch(matchID string) error {
	dirs := a.faceitWatchDirs()
	if len(dirs) == 0 {
		return fmt.Errorf("pasta de downloads não encontrada: %s", a.faceitDownloadDir())
	}
	seen := snapshotDemoFiles(dirs)
	seenPartial := snapshotPartialDownloads(dirs)
	ctx, cancel := context.WithCancel(context.Background())
	faceitWatchMu.Lock()
	if faceitWatch != nil {
		faceitWatch.cancel()
	}
	faceitWatch = &faceitWatchState{cancel: cancel}
	faceitWatchMu.Unlock()
	a.emit("faceit:progress", map[string]any{
		"matchId": matchID, "status": "watching",
		"message": "Sala da partida aberta no navegador — clique em \"Watch demo\" (é o único clique manual; o app não clica por você). O resto é automático: detecto o download, descompacto e importo para a Biblioteca.",
	})
	go func() {
		deadline := time.Now().Add(15 * time.Minute)
		lastPartialEmit := time.Time{}
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			// Progresso do download em curso (arquivo parcial do
			// navegador crescendo), no máximo a cada ~4 s.
			if time.Since(lastPartialEmit) > 4*time.Second {
				for path, size := range snapshotPartialDownloads(dirs) {
					if old, ok := seenPartial[path]; ok && old >= size {
						continue
					}
					seenPartial[path] = size
					lastPartialEmit = time.Now()
					a.emit("faceit:progress", map[string]any{
						"matchId": matchID, "status": "downloading",
						"message": fmt.Sprintf("Baixando a demo no navegador… %.0f MB recebidos. Não feche a aba; ao terminar, descompacto e importo sozinho.", float64(size)/(1<<20)),
					})
					break
				}
			}
			for path, size := range snapshotDemoFiles(dirs) {
				if old, ok := seen[path]; ok && old == size {
					continue
				}
				// Espera o arquivo parar de crescer (download em curso
				// e arquivos .crdownload/.part são ignorados pelo nome).
				if !waitFileStable(ctx, path) {
					return
				}
				a.importFaceitFile(path, matchID)
				return
			}
		}
		a.emit("faceit:progress", map[string]any{
			"matchId": matchID, "status": "error",
			"message": "Nenhuma demo nova apareceu nas pastas de downloads em 15 min. Confira se você está logado na FACEIT no navegador, se algum CAPTCHA ficou esperando e se o navegador não perguntou onde salvar o arquivo — depois clique em Baixar demo de novo.",
		})
	}()
	return nil
}

func (a *App) CancelFaceitWatch() {
	faceitWatchMu.Lock()
	defer faceitWatchMu.Unlock()
	if faceitWatch != nil {
		faceitWatch.cancel()
		faceitWatch = nil
	}
}

func snapshotDemoFiles(dirs []string) map[string]int64 {
	return snapshotFiles(dirs, isDemoArchive)
}

// snapshotPartialDownloads lista os arquivos parciais de demo que o
// navegador mantém durante o download (Chrome/Edge: .crdownload,
// Firefox: .part), para mostrar progresso antes do arquivo final.
func snapshotPartialDownloads(dirs []string) map[string]int64 {
	return snapshotFiles(dirs, isPartialDemoDownload)
}

func snapshotFiles(dirs []string, match func(string) bool) map[string]int64 {
	out := map[string]int64{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !match(e.Name()) {
				continue
			}
			if info, err := e.Info(); err == nil {
				out[filepath.Join(dir, e.Name())] = info.Size()
			}
		}
	}
	return out
}

func isPartialDemoDownload(name string) bool {
	lower := strings.ToLower(name)
	for _, suffix := range []string{".crdownload", ".part", ".download"} {
		if strings.HasSuffix(lower, suffix) {
			return isDemoArchive(strings.TrimSuffix(lower, suffix))
		}
	}
	return false
}

func isDemoArchive(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".dem.zst") ||
		strings.HasSuffix(lower, ".dem.gz") ||
		strings.HasSuffix(lower, ".dem")
}

func waitFileStable(ctx context.Context, path string) bool {
	var last int64 = -1
	stable := 0
	for stable < 2 {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(1500 * time.Millisecond):
		}
		info, err := os.Stat(path)
		if err != nil {
			return false
		}
		if info.Size() == last && info.Size() > 0 {
			stable++
		} else {
			stable = 0
			last = info.Size()
		}
	}
	return true
}

// importFaceitFile descompacta (se preciso), valida o header e
// importa para a Biblioteca, registrando o match_id no cache.
func (a *App) importFaceitFile(path, matchID string) {
	emit := func(status, msg string) {
		a.emit("faceit:progress", map[string]any{"matchId": matchID, "status": status, "message": msg})
	}
	cache := loadFaceitCache()
	if matchID != "" {
		if prev, ok := cache.Imported[matchID]; ok && prev != "" {
			if _, err := os.Stat(prev); err == nil {
				emit("imported", "Essa partida já estava importada: "+filepath.Base(prev))
				return
			}
		}
	}
	emit("importing", "Demo detectada: "+filepath.Base(path)+" — descompactando e importando…")
	dest, err := extractDemo(path, matchID)
	if err != nil {
		emit("error", "Não consegui preparar a demo: "+err.Error())
		return
	}
	entry, err := a.ImportDemoPath(dest)
	if err != nil {
		emit("error", "Demo baixada mas a importação falhou: "+err.Error())
		return
	}
	if matchID != "" {
		cache.Imported[matchID] = dest
		saveFaceitCache(cache)
	}
	emit("imported", fmt.Sprintf("Demo importada: %s (%s, %d rounds). Já está na Biblioteca.",
		entry.Name, entry.Summary.Map, len(entry.Summary.Rounds)))
}

// extractDemo grava a demo descompactada em dataDir/demos e valida
// o header PBDEMS2 do CS2.
func extractDemo(src, matchID string) (string, error) {
	name := "faceit-" + sanitizeFileName(matchID) + ".dem"
	if matchID == "" {
		base := filepath.Base(src)
		base = strings.TrimSuffix(strings.TrimSuffix(base, ".zst"), ".gz")
		name = sanitizeFileName(base)
		if !strings.HasSuffix(strings.ToLower(name), ".dem") {
			name += ".dem"
		}
	}
	destDir := filepath.Join(dataDir(), "demos")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, name)
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	var reader io.Reader = in
	lower := strings.ToLower(src)
	switch {
	case strings.HasSuffix(lower, ".zst"):
		zr, err := zstd.NewReader(in)
		if err != nil {
			return "", fmt.Errorf("arquivo .zst inválido: %w", err)
		}
		defer zr.Close()
		reader = zr
	case strings.HasSuffix(lower, ".gz"):
		gr, err := gzip.NewReader(in)
		if err != nil {
			return "", fmt.Errorf("arquivo .gz inválido: %w", err)
		}
		defer gr.Close()
		reader = gr
	}
	tmp := dest + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := copyLimited(out, reader, maxDemoBytes, "demo descompactada"); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return "", fmt.Errorf("falha ao descompactar: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := validateDemoHeader(tmp); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return dest, nil
}

func validateDemoHeader(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 8)
	if _, err := io.ReadFull(f, head); err != nil {
		return fmt.Errorf("arquivo pequeno demais para ser uma demo do CS2")
	}
	if string(head[:6]) != "PBDEMS" {
		return fmt.Errorf("header inválido — não parece uma demo do CS2 (esperado PBDEMS2)")
	}
	return nil
}

func sanitizeFileName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	out := b.String()
	if out == "" || out == ".dem" {
		out = "demo"
	}
	return out
}

// --- download direto por URL assinada colada ---

var faceitDownloadCancel context.CancelFunc
var faceitDownloadMu sync.Mutex

// DownloadFaceitURL baixa a URL assinada que o usuário copiou do
// navegador, com progresso/cancelamento, e importa ao terminar.
func (a *App) DownloadFaceitURL(rawURL, matchID string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("cole a URL assinada completa (https://…) copiada do navegador")
	}
	ctx, cancel := context.WithCancel(context.Background())
	faceitDownloadMu.Lock()
	if faceitDownloadCancel != nil {
		faceitDownloadCancel()
	}
	faceitDownloadCancel = cancel
	faceitDownloadMu.Unlock()

	go func() {
		defer cancel()
		emit := func(status, msg string, pct float64) {
			a.emit("faceit:progress", map[string]any{
				"matchId": matchID, "status": status, "message": msg, "percent": pct,
			})
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			emit("error", err.Error(), 0)
			return
		}
		// Cliente próprio (não DefaultClient): timeouts de conexão/
		// header + watchdog de inatividade abaixo, como no download
		// de ferramentas. Sem timeout total: demo grande em conexão
		// lenta pode demorar, desde que esteja andando.
		transport := &http.Transport{
			ResponseHeaderTimeout: 30 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
		}
		resp, err := (&http.Client{Transport: transport}).Do(req)
		if err != nil {
			emit("error", "Download falhou (a URL assinada expira rápido — copie de novo): "+err.Error(), 0)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			emit("error", fmt.Sprintf("Download respondeu %d — a URL assinada pode ter expirado, copie de novo.", resp.StatusCode), 0)
			return
		}
		ext := ".dem.zst"
		lowerPath := strings.ToLower(u.Path)
		switch {
		case strings.HasSuffix(lowerPath, ".dem.gz"):
			ext = ".dem.gz"
		case strings.HasSuffix(lowerPath, ".dem"):
			ext = ".dem"
		}
		tmpDir := filepath.Join(dataDir(), "demos")
		_ = os.MkdirAll(tmpDir, 0o755)
		tmp := filepath.Join(tmpDir, "faceit-download"+ext+".part")
		out, err := os.Create(tmp)
		if err != nil {
			emit("error", err.Error(), 0)
			return
		}
		if resp.ContentLength > maxFaceitDownloadBytes {
			out.Close()
			_ = os.Remove(tmp)
			emit("error", fmt.Sprintf("Arquivo maior que o limite de %d MB; download descartado.", maxFaceitDownloadBytes>>20), 0)
			return
		}
		total := resp.ContentLength
		var done int64
		var lastActivity atomic.Int64
		lastActivity.Store(time.Now().UnixNano())
		stopWatchdog := make(chan struct{})
		defer close(stopWatchdog)
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-stopWatchdog:
					return
				case now := <-ticker.C:
					if now.Sub(time.Unix(0, lastActivity.Load())) > downloadInactivityTimeout {
						cancel()
						return
					}
				}
			}
		}()
		buf := make([]byte, 256<<10)
		lastEmit := time.Now()
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				lastActivity.Store(time.Now().UnixNano())
				if _, werr := out.Write(buf[:n]); werr != nil {
					out.Close()
					_ = os.Remove(tmp)
					emit("error", werr.Error(), 0)
					return
				}
				done += int64(n)
				if done > maxFaceitDownloadBytes {
					out.Close()
					_ = os.Remove(tmp)
					emit("error", fmt.Sprintf("Download excedeu o limite de %d MB; arquivo descartado.", maxFaceitDownloadBytes>>20), 0)
					return
				}
				if time.Since(lastEmit) > 300*time.Millisecond {
					lastEmit = time.Now()
					pct := 0.0
					if total > 0 {
						pct = float64(done) / float64(total) * 100
					}
					emit("downloading", fmt.Sprintf("Baixando demo… %.0f MB", float64(done)/(1<<20)), pct)
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				out.Close()
				_ = os.Remove(tmp)
				if ctx.Err() != nil {
					emit("error", "Download cancelado ou parado (timeout de inatividade).", 0)
				} else {
					emit("error", "Download interrompido: "+rerr.Error(), 0)
				}
				return
			}
		}
		if err := out.Close(); err != nil {
			_ = os.Remove(tmp)
			emit("error", "Falha ao fechar o arquivo baixado: "+err.Error(), 0)
			return
		}
		final := strings.TrimSuffix(tmp, ".part")
		if err := os.Rename(tmp, final); err != nil {
			_ = os.Remove(tmp)
			emit("error", "Falha ao preparar a demo baixada: "+err.Error(), 0)
			return
		}
		a.importFaceitFile(final, matchID)
	}()
	return nil
}

func (a *App) CancelFaceitDownload() {
	faceitDownloadMu.Lock()
	defer faceitDownloadMu.Unlock()
	if faceitDownloadCancel != nil {
		faceitDownloadCancel()
		faceitDownloadCancel = nil
	}
}
