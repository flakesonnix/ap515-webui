package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
	"github.com/flakesonnix/ap515-webui/internal/config"
	"github.com/flakesonnix/ap515-webui/internal/store"
)

// Version is the server version. It is a var so builds can override it
// with -ldflags "-X github.com/flakesonnix/ap515-webui/internal/server.Version=x.y.z".
var Version = "0.1.0"

// Server holds the dependencies shared by the HTTP handlers.
type Server struct {
	Cfg     config.Config
	AP      ap515.APClient
	Store   *store.Store
	Hub     *Hub
	WebFS   fs.FS
	Secrets func() ap515.Secrets
}

// New builds a Server with a fresh event Hub. Secrets are read from cfg
// at call time (cfg.Secrets reads the environment).
func New(cfg config.Config, ap ap515.APClient, st *store.Store, webFS fs.FS) *Server {
	return &Server{
		Cfg:     cfg,
		AP:      ap,
		Store:   st,
		Hub:     NewHub(),
		WebFS:   webFS,
		Secrets: cfg.Secrets,
	}
}

// Handler returns the root HTTP handler: unauthenticated /healthz and
// static UI, plus the token-guarded /api/ mux. API patterns carry the
// /api prefix, so the API mux is mounted as-is (no prefix stripping).
func (s *Server) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/status", s.handleStatus)
	api.HandleFunc("GET /api/config", s.handleGetConfig)
	api.HandleFunc("PUT /api/config", s.handlePutConfig)
	api.HandleFunc("POST /api/render", s.handleRender)
	api.HandleFunc("POST /api/apply", s.handleApply)
	api.HandleFunc("GET /api/history", s.handleHistory)
	api.HandleFunc("POST /api/show", s.handleShow)
	api.HandleFunc("GET /api/events", s.handleEvents)

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"mock":    s.Cfg.Mock,
			"version": Version,
		})
	})
	root.Handle("/api/", RequireToken(api, s.Cfg.Token))
	root.HandleFunc("GET /{$}", s.serveIndex)
	if s.WebFS != nil {
		root.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(s.WebFS)))
	} else {
		root.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}
	return root
}

// serveIndex serves index.html from WebFS at the root path.
func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	if s.WebFS == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ap515-webui dev (no embedded UI)")
		return
	}
	data, err := fs.ReadFile(s.WebFS, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decodeBody decodes a required JSON body (max 1 MiB) into v. On failure
// it writes a 400 response and returns false.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Body == nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: empty body")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

// decodeOptionalDesired decodes an optional DesiredConfig body. An empty
// body (or EOF) reports explicit=false with ok=true; so does `{}` (the
// zero config) so curl-style `POST -d '{}'` applies the stored/default
// config. Invalid JSON writes a 400 and reports ok=false.
func decodeOptionalDesired(w http.ResponseWriter, r *http.Request) (cfg ap515.DesiredConfig, explicit bool, ok bool) {
	if r.Body == nil {
		return cfg, false, true
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&cfg); err != nil {
		if err == io.EOF {
			return cfg, false, true
		}
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return cfg, false, false
	}
	if reflect.DeepEqual(cfg, ap515.DesiredConfig{}) {
		return ap515.DesiredConfig{}, false, true
	}
	return cfg, true, true
}

// desiredOrDefault returns the stored desired config, or the default
// when none is stored (or the store errors / is absent).
func (s *Server) desiredOrDefault() ap515.DesiredConfig {
	if s.Store == nil {
		return ap515.DefaultDesired()
	}
	cfg, found, err := s.Store.Desired()
	if err != nil || !found {
		return ap515.DefaultDesired()
	}
	return cfg
}

// getSecrets returns the current secrets, falling back to Cfg.Secrets
// when the Secrets func is unset (e.g. struct-literal Server).
func (s *Server) getSecrets() ap515.Secrets {
	if s.Secrets != nil {
		return s.Secrets()
	}
	return s.Cfg.Secrets()
}

// requestTimeout is the per-call AP timeout, defaulting when unset.
func (s *Server) requestTimeout() time.Duration {
	if s.Cfg.Timeout <= 0 {
		return 20 * time.Second
	}
	return s.Cfg.Timeout
}

// applyTimeout is max(6*Timeout, 60s), capped at 300s: apply does a
// login + config upload + verification show, so it needs more room
// than a single show call.
func (s *Server) applyTimeout() time.Duration {
	d := s.Cfg.Timeout * 6
	if d < time.Minute {
		d = time.Minute
	}
	if d > 5*time.Minute {
		d = 5 * time.Minute
	}
	return d
}

func essidsOf(cfg ap515.DesiredConfig) []string {
	out := make([]string, 0, len(cfg.SSIDs))
	for _, ss := range cfg.SSIDs {
		out = append(out, ss.ESSID)
	}
	return out
}

func (s *Server) broadcast(v map[string]any) {
	if s.Hub != nil {
		s.Hub.Broadcast(v)
	}
}

func (s *Server) appendHistory(e store.HistoryEntry) {
	if s.Store != nil {
		_ = s.Store.AppendHistory(e)
	}
}

// ---------- handlers ----------

// handleStatus reports AP reachability plus desired-vs-running drift.
// Always HTTP 200: an unreachable AP is a state, not an HTTP error.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.requestTimeout())
	defer cancel()
	sec := s.getSecrets()

	var networkText, runningText string
	var nErr, rErr error
	if s.AP == nil {
		nErr = fmt.Errorf("ap515: no AP client configured")
		rErr = nErr
	} else {
		networkText, nErr = s.AP.Show(ctx, "show network", sec)
		runningText, rErr = s.AP.Show(ctx, "show running-config", sec)
	}

	running := ap515.RunningConfig{}
	if rErr == nil {
		running = ap515.ParseRunningConfig(runningText)
	}
	network := []ap515.SSIDStatus{}
	if nErr == nil {
		if parsed := ap515.ParseShowNetwork(networkText); parsed != nil {
			network = parsed
		}
	}

	desired := s.desiredOrDefault()
	var drift []string
	if rErr == nil {
		drift = diffDesired(desired, running)
	}

	firstErr := ""
	if nErr != nil {
		firstErr = ap515.RedactSecrets(nErr.Error(), sec)
	} else if rErr != nil {
		firstErr = ap515.RedactSecrets(rErr.Error(), sec)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"reachable":   nErr == nil && rErr == nil,
		"mock":        s.Cfg.Mock,
		"apUrl":       s.Cfg.APURL,
		"checkedAt":   time.Now().UTC().Format(time.RFC3339),
		"error":       firstErr,
		"network":     network,
		"running":     running,
		"desired":     desired,
		"drift":       drift,
		"showNetwork": ap515.RedactSecrets(networkText, sec),
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	desired := ap515.DefaultDesired()
	stored := false
	if s.Store != nil {
		cfg, found, err := s.Store.Desired()
		if err == nil && found {
			desired, stored = cfg, true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"desired": desired,
		"stored":  stored,
	})
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg ap515.DesiredConfig
	if !decodeBody(w, r, &cfg) {
		return
	}
	if err := ap515.Validate(cfg); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if s.Store != nil {
		if err := s.Store.SaveDesired(cfg); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	s.appendHistory(store.HistoryEntry{
		Action:  "config.save",
		OK:      true,
		Message: "desired config saved",
		ESSIDs:  essidsOf(cfg),
	})
	s.broadcast(map[string]any{"type": "config"})
	writeJSON(w, http.StatusOK, map[string]any{"desired": cfg})
}

func (s *Server) handleRender(w http.ResponseWriter, r *http.Request) {
	cfg, explicit, ok := decodeOptionalDesired(w, r)
	if !ok {
		return
	}
	if !explicit {
		cfg = s.desiredOrDefault()
	}
	if err := ap515.Validate(cfg); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cli": ap515.Render(cfg)})
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	cfg, explicit, ok := decodeOptionalDesired(w, r)
	if !ok {
		return
	}
	if !explicit {
		cfg = s.desiredOrDefault()
	}
	if err := ap515.Validate(cfg); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.applyTimeout())
	defer cancel()
	sec := s.getSecrets()

	var res ap515.ApplyResult
	var err error
	if s.AP == nil {
		err = fmt.Errorf("ap515: no AP client configured")
	} else {
		res, err = s.AP.Apply(ctx, cfg, sec)
	}
	if err != nil {
		msg := ap515.RedactSecrets(err.Error(), sec)
		s.appendHistory(store.HistoryEntry{
			Action:  "apply",
			OK:      false,
			Message: msg,
			ESSIDs:  essidsOf(cfg),
		})
		s.broadcast(map[string]any{"type": "applied", "ok": false, "message": msg})
		writeErr(w, http.StatusBadGateway, msg)
		return
	}

	// The AP state is truth: a failed save after a successful apply must
	// not turn the apply into an error.
	if s.Store != nil {
		_ = s.Store.SaveDesired(cfg)
	}
	s.appendHistory(store.HistoryEntry{
		Action:  "apply",
		OK:      true,
		Message: res.Message,
		ESSIDs:  essidsOf(cfg),
	})
	s.broadcast(map[string]any{"type": "applied", "ok": true, "message": res.Message})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"message":     res.Message,
		"cli":         res.CLI,
		"showNetwork": res.ShowNetwork,
	})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if q := r.URL.Query().Get("limit"); q != "" {
		var v int
		if _, err := fmt.Sscanf(q, "%d", &v); err == nil {
			limit = v
		} // invalid -> keep default 100
	}
	if limit < 1 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	entries := []store.HistoryEntry{}
	if s.Store != nil {
		got, err := s.Store.History(limit)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		entries = got
	}
	if entries == nil {
		entries = []store.HistoryEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// showAllowlist is the set of AP show commands exposed over HTTP.
var showAllowlist = map[string]bool{
	"show network":        true,
	"show running-config": true,
	"show version":        true,
	"show clients list":   true,
}

func (s *Server) handleShow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cmd string `json:"cmd"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	cmd := strings.TrimSpace(req.Cmd)
	if !showAllowlist[cmd] {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf(
			"unsupported command %q (allowlist: show network, show running-config, show version, show clients list)", cmd))
		return
	}
	if s.AP == nil {
		writeErr(w, http.StatusBadGateway, "ap515: no AP client configured")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.requestTimeout())
	defer cancel()
	sec := s.getSecrets()

	out, err := s.AP.Show(ctx, cmd, sec)
	if err != nil {
		writeErr(w, http.StatusBadGateway, ap515.RedactSecrets(err.Error(), sec))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": ap515.RedactSecrets(out, sec)})
}

// handleEvents streams hub broadcasts as Server-Sent Events, with a
// comment ping every 25s to keep proxies from closing the connection.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")

	hub := s.Hub
	if hub == nil {
		hub = NewHub()
	}
	ch, unsub := hub.Subscribe()
	defer unsub()

	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "data: {\"type\":\"hello\"}\n\n")
	fl.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
			fl.Flush()
		case <-ticker.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// ---------- drift ----------

// diffDesired returns human-readable differences between desired and the
// running AP config. The result is always non-nil (empty when no drift).
func diffDesired(desired ap515.DesiredConfig, running ap515.RunningConfig) []string {
	diffs := []string{}

	// RADIUS server.
	d := desired.RadiusServer
	if running.RadiusServer == nil {
		diffs = append(diffs, "radius: missing on AP")
	} else {
		a := running.RadiusServer
		if d.Name != a.Name {
			diffs = append(diffs, fmt.Sprintf("radiusServer.name: desired %q, AP %q", d.Name, a.Name))
		}
		if d.Host != a.Host {
			diffs = append(diffs, fmt.Sprintf("radiusServer.host: desired %q, AP %q", d.Host, a.Host))
		}
		if d.Port != a.Port {
			diffs = append(diffs, fmt.Sprintf("radiusServer.port: desired %d, AP %d", d.Port, a.Port))
		}
		if d.AcctPort != a.AcctPort {
			diffs = append(diffs, fmt.Sprintf("radiusServer.acctPort: desired %d, AP %d", d.AcctPort, a.AcctPort))
		}
		if d.Timeout != a.Timeout {
			diffs = append(diffs, fmt.Sprintf("radiusServer.timeout: desired %d, AP %d", d.Timeout, a.Timeout))
		}
		if d.RetryCount != a.RetryCount {
			diffs = append(diffs, fmt.Sprintf("radiusServer.retryCount: desired %d, AP %d", d.RetryCount, a.RetryCount))
		}
	}

	// SSIDs, matched by profile.
	runningByProfile := make(map[string]ap515.SSID, len(running.SSIDs))
	for _, ss := range running.SSIDs {
		if _, ok := runningByProfile[ss.Profile]; !ok {
			runningByProfile[ss.Profile] = ss
		}
	}
	desiredProfiles := make(map[string]bool, len(desired.SSIDs))
	for _, ds := range desired.SSIDs {
		desiredProfiles[ds.Profile] = true
		as, ok := runningByProfile[ds.Profile]
		if !ok {
			diffs = append(diffs, fmt.Sprintf("ssid %s: missing on AP", ds.Profile))
			continue
		}
		p := "ssid " + ds.Profile + "."
		if ds.ESSID != as.ESSID {
			diffs = append(diffs, fmt.Sprintf("%sessid: desired %q, AP %q", p, ds.ESSID, as.ESSID))
		}
		if ds.Enable != as.Enable {
			diffs = append(diffs, fmt.Sprintf("%senable: desired %t, AP %t", p, ds.Enable, as.Enable))
		}
		if ds.Type != as.Type {
			diffs = append(diffs, fmt.Sprintf("%stype: desired %q, AP %q", p, ds.Type, as.Type))
		}
		if ds.AuthServer != as.AuthServer {
			diffs = append(diffs, fmt.Sprintf("%sauthServer: desired %q, AP %q", p, ds.AuthServer, as.AuthServer))
		}
		if ds.RFBand != as.RFBand {
			diffs = append(diffs, fmt.Sprintf("%srfBand: desired %q, AP %q", p, ds.RFBand, as.RFBand))
		}
		if ds.Dot11k != as.Dot11k {
			diffs = append(diffs, fmt.Sprintf("%sdot11k: desired %t, AP %t", p, ds.Dot11k, as.Dot11k))
		}
		if ds.Dot11v != as.Dot11v {
			diffs = append(diffs, fmt.Sprintf("%sdot11v: desired %t, AP %t", p, ds.Dot11v, as.Dot11v))
		}
		if ds.Dot11r != as.Dot11r {
			diffs = append(diffs, fmt.Sprintf("%sdot11r: desired %t, AP %t", p, ds.Dot11r, as.Dot11r))
		}
		if ds.Dot11r && ds.MDID != as.MDID {
			diffs = append(diffs, fmt.Sprintf("%smdid: desired %d, AP %d", p, ds.MDID, as.MDID))
		}
	}
	seenExtra := make(map[string]bool)
	for _, as := range running.SSIDs {
		if !desiredProfiles[as.Profile] && !seenExtra[as.Profile] {
			seenExtra[as.Profile] = true
			diffs = append(diffs, fmt.Sprintf("ssid %s: present on AP but not desired", as.Profile))
		}
	}

	// Radio (only when the running config carried an ARM block).
	// Support80/160 are compared raw (desired vs parsed AP), not via
	// the renderer's wide-bands gating.
	if running.HasRadio {
		dr, ar := desired.Radio, running.Radio
		if !equalStringMultiset(dr.WideBands, ar.WideBands) {
			diffs = append(diffs, fmt.Sprintf("radio.wideBands: desired %v, AP %v", dr.WideBands, ar.WideBands))
		}
		if dr.Support80MHz != ar.Support80MHz {
			diffs = append(diffs, fmt.Sprintf("radio.support80mhz: desired %t, AP %t", dr.Support80MHz, ar.Support80MHz))
		}
		if dr.Support160MHz != ar.Support160MHz {
			diffs = append(diffs, fmt.Sprintf("radio.support160mhz: desired %t, AP %t", dr.Support160MHz, ar.Support160MHz))
		}
		if dr.BandSteering != ar.BandSteering {
			diffs = append(diffs, fmt.Sprintf("radio.bandSteering: desired %q, AP %q", dr.BandSteering, ar.BandSteering))
		}
		if dr.AirTimeFairness != ar.AirTimeFairness {
			diffs = append(diffs, fmt.Sprintf("radio.airTimeFairness: desired %q, AP %q", dr.AirTimeFairness, ar.AirTimeFairness))
		}
		if dr.MinTxPower != ar.MinTxPower {
			diffs = append(diffs, fmt.Sprintf("radio.minTxPower: desired %d, AP %d", dr.MinTxPower, ar.MinTxPower))
		}
		if dr.MaxTxPower != ar.MaxTxPower {
			diffs = append(diffs, fmt.Sprintf("radio.maxTxPower: desired %d, AP %d", dr.MaxTxPower, ar.MaxTxPower))
		}
		if dr.ClientAware != ar.ClientAware {
			diffs = append(diffs, fmt.Sprintf("radio.clientAware: desired %t, AP %t", dr.ClientAware, ar.ClientAware))
		}
		if dr.Scanning != ar.Scanning {
			diffs = append(diffs, fmt.Sprintf("radio.scanning: desired %t, AP %t", dr.Scanning, ar.Scanning))
		}
		if (dr.GChannels == nil) != (ar.GChannels == nil) || !equalInts(dr.GChannels, ar.GChannels) {
			diffs = append(diffs, fmt.Sprintf("radio.gChannels: desired %s, AP %s", chanString(dr.GChannels), chanString(ar.GChannels)))
		}
		if (dr.AChannels == nil) != (ar.AChannels == nil) || !equalInts(dr.AChannels, ar.AChannels) {
			diffs = append(diffs, fmt.Sprintf("radio.aChannels: desired %s, AP %s", chanString(dr.AChannels), chanString(ar.AChannels)))
		}
	}

	return diffs
}

// equalStringMultiset reports whether a and b hold the same strings with
// the same multiplicities, regardless of order.
func equalStringMultiset(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, s := range a {
		counts[s]++
	}
	for _, s := range b {
		counts[s]--
		if counts[s] < 0 {
			return false
		}
	}
	return true
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// chanString renders a channel list, distinguishing nil (unset/auto)
// from an explicit empty list.
func chanString(xs []int) string {
	if xs == nil {
		return "<unset>"
	}
	return fmt.Sprintf("%v", xs)
}
