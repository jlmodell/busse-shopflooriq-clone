// Command sfiq runs the shop floor server, or imports a Shop Floor IQ export.
//
//	sfiq                      serve (reads env, see .env.example)
//	sfiq -mem                 serve with in-memory storage (dev; data lost on exit)
//	sfiq import -dir ./export [-dry]
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/activity"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // plant time zone works on minimal VMs / Windows

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/app"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/govee"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/httpapi"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/importer"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/opsalert"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
)

func main() {
	loadDotEnv(".env")
	if len(os.Args) > 1 && os.Args[1] == "health" {
		os.Exit(healthcheck()) // container healthcheck: the image has no shell or curl
	}
	if len(os.Args) > 1 && os.Args[1] == "import" {
		if err := runImport(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "import:", err)
			os.Exit(1)
		}
		return
	}
	mem := flag.Bool("mem", false, "in-memory storage (dev only)")
	seed := flag.String("seed", "", "with -mem: load this sfiq-export directory at startup")
	flag.Parse()
	if err := serve(*mem, *seed); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func openStore(ctx context.Context, mem bool) (*store.Store, error) {
	if mem {
		slog.Warn("using in-memory storage: data is lost on exit")
		return store.NewMemory(), nil
	}
	return store.NewMongo(ctx, env("MONGO_URI", "mongodb://localhost:27017"), env("MONGO_DB", "sfiq"))
}

// version is set at build time: -ldflags "-X main.version=v1.2.3"
var version = "dev"

func serve(mem bool, seed string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := openStore(ctx, mem)
	if err != nil {
		return err
	}
	defer st.Close(context.Background())
	if mem && seed != "" {
		if err := importInto(ctx, st, seed); err != nil {
			return err
		}
	}

	var mailer mail.Mailer = mail.Log{}
	if h := os.Getenv("SMTP_HOST"); h != "" {
		mailer = mail.SMTP{Host: h, Port: env("SMTP_PORT", "587"), User: os.Getenv("SMTP_USER"), Pass: os.Getenv("SMTP_PASS"), From: env("SMTP_FROM", "it@busseinc.com")}
	} else {
		slog.Warn("SMTP_HOST not set: emails (including login codes) are only logged")
	}
	ops := opsalert.New(os.Getenv("OPS_WEBHOOK_URL"), env("OPS_WEBHOOK_KIND", "discord"))
	var lights app.Lights
	if k := os.Getenv("GOVEE_API_KEY"); k != "" {
		lights = govee.New(k, govee.WithBaseURL(env("GOVEE_BASE_URL", govee.DefaultBaseURL)))
	} else {
		slog.Warn("GOVEE_API_KEY not set: andons are virtual only")
	}
	a := &app.App{
		Cfg: app.Config{
			EmailDomain:     env("ALLOWED_EMAIL_DOMAIN", "busseinc.com"),
			AdminEmails:     split(os.Getenv("ADMIN_EMAILS")),
			AutoCreateUsers: os.Getenv("AUTO_CREATE_USERS") == "true",
			SessionTTL:      30 * 24 * time.Hour,
			KioskTTL:        365 * 24 * time.Hour,
			PublicURL:       strings.TrimRight(env("PUBLIC_URL", "http://localhost:3000"), "/"),
			CodeResendGap:   30 * time.Second,
			IdleGreen:       os.Getenv("ANDON_IDLE_GREEN") == "true",
			Loc:             mustLoc(env("PLANT_TZ", "America/New_York")),
			Secret:          secret(),
			// request log + up/down notices; defaults to the IT ops channel
			ActivityWebhook: env("DISCORD_ACTIVITY_WEBHOOK", os.Getenv("OPS_WEBHOOK_URL")),
		},
		Store: st, Mail: mailer, Hub: hub.New(), Lights: lights, Ops: ops, Now: time.Now,
	}
	a.LoadSettings(ctx)
	a.Activity = activity.New(a.ActivityURL)
	started := time.Now()
	if err := a.AnnounceUp(version); err != nil {
		slog.Warn("startup notice to Discord failed", "err", err)
	}
	go a.RunScheduler(ctx, 15*time.Second)
	a.RefreshAndons(ctx)

	f := httpapi.New(a, httpapi.Options{SecureCookies: os.Getenv("SECURE_COOKIES") == "true"})
	go func() {
		<-ctx.Done()
		if err := a.AnnounceDown("Shut down (service stop, restart or update).", time.Since(started)); err != nil {
			slog.Warn("shutdown notice to Discord failed", "err", err)
		}
		_ = f.ShutdownWithTimeout(5 * time.Second)
	}()
	addr := env("HTTP_ADDR", "127.0.0.1:8080") // local only by default; the web app / reverse proxy sits in front
	slog.Info("listening", "addr", addr)
	return f.Listen(addr)
}

func runImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	dir := fs.String("dir", "./export", "sfiq-export output directory")
	dry := fs.Bool("dry", false, "print what would be imported, write nothing")
	history := fs.Bool("history", true, "also import timer history (timer_runs)")
	_ = fs.Parse(args)
	r, err := importer.Load(*dir, split(os.Getenv("ADMIN_EMAILS")), time.Now().UTC())
	if err != nil {
		return err
	}
	var timers []model.Timer
	var runs []model.TimerRun
	if *history {
		timers, runs, err = importer.LoadTimers(*dir, r, mustLoc(env("PLANT_TZ", "America/New_York")), time.Now().UTC())
		if err != nil {
			fmt.Println("warning: timers not imported:", err)
		}
		printRunSummary(timers, runs)
	}
	var hist importer.History
	if *history {
		hist, err = importer.LoadRequests(*dir, r, mustLoc(env("PLANT_TZ", "America/New_York")))
		if err != nil {
			fmt.Println("warning: request history not imported:", err)
		}
		applyResults(&r, hist)
		fmt.Printf("request history: %d closed tickets, %d events\n", len(hist.Tickets), len(hist.Events))
		for _, q := range r.Queues {
			if len(q.Results) > 0 {
				fmt.Printf("  results %-36s %v\n", q.Name, q.Results)
			}
		}
	}
	fmt.Printf("hunt groups %d, lines %d, channels %d, ", len(r.Groups), len(r.Lines), len(r.Channels))
	fmt.Printf("queues %d, stations %d, andons %d, users %d, shifts %d, break calendars %d\n", len(r.Queues), len(r.Stations), len(r.Andons), len(r.Users), len(r.Shifts), len(r.Calendars))
	for _, w := range r.Warnings {
		fmt.Println("warning:", w)
	}
	if *dry {
		for _, q := range r.Queues {
			fmt.Printf("  queue %-36s warn %4ds/%4ds  escalate %5ds  notify %v\n", q.Name, q.WaitingWarnAfter, q.AssignedWarnAfter, q.AutoEscalateAfter, q.Notify["0"])
		}
		for _, l := range r.Lines {
			fmt.Printf("  line %-30s %d stations\n", l.Name, len(l.StationIDs))
		}
		for _, c := range r.Channels {
			fmt.Printf("  channel %-22s %d stations\n", c.Name, len(c.StationIDs))
		}
		for _, sh := range r.Shifts {
			fmt.Printf("  shift %-14s %s +%dm days %v\n", sh.Name, sh.Start, sh.Minutes, sh.Days)
		}
		for _, c := range r.Calendars {
			fmt.Printf("  breaks %-20s %v\n", c.Name, c.Breaks)
		}
		for _, a := range r.Andons {
			fmt.Printf("  andon %-22s %-24s queues %v\n", a.Name, a.GoveeDevice, a.QueueIDs)
		}
		return nil
	}
	ctx := context.Background()
	st, err := openStore(ctx, false)
	if err != nil {
		return err
	}
	defer st.Close(ctx)
	fmt.Println("writing config (queues, stations, lines, lights, users)...")
	if err := writeImport(ctx, st, r); err != nil {
		return err
	}
	fmt.Printf("writing %d timer runs (takes a minute)...\n", len(runs))
	if err := writeTimers(ctx, st, timers, runs); err != nil {
		return err
	}
	fmt.Printf("writing %d past requests...\n", len(hist.Tickets))
	if err := writeHistory(ctx, st, hist); err != nil {
		return err
	}
	fmt.Println("import complete")
	return nil
}

func importInto(ctx context.Context, st *store.Store, dir string) error {
	r, err := importer.Load(dir, split(os.Getenv("ADMIN_EMAILS")), time.Now().UTC())
	if err != nil {
		return err
	}
	slog.Info("seeded from export", "queues", len(r.Queues), "stations", len(r.Stations), "andons", len(r.Andons), "users", len(r.Users))
	hist, herr := importer.LoadRequests(dir, r, mustLoc(env("PLANT_TZ", "America/New_York")))
	if herr == nil {
		applyResults(&r, hist)
		slog.Info("seeded request history", "tickets", len(hist.Tickets), "events", len(hist.Events))
		if err := writeHistory(ctx, st, hist); err != nil {
			return err
		}
	}
	if err := writeImport(ctx, st, r); err != nil {
		return err
	}
	timers, runs, err := importer.LoadTimers(dir, r, mustLoc(env("PLANT_TZ", "America/New_York")), time.Now().UTC())
	if err != nil {
		slog.Warn("timers not seeded", "err", err)
		return nil
	}
	slog.Info("seeded timer history", "timers", len(timers), "runs", len(runs))
	return writeTimers(ctx, st, timers, runs)
}

// writeImport upserts imported config. Imported values overwrite admin edits
// for the same ids (MVP); users already in the DB keep their id.
func writeTimers(ctx context.Context, st *store.Store, timers []model.Timer, runs []model.TimerRun) error {
	for _, t := range timers {
		if err := st.Timers.Put(ctx, t); err != nil {
			return err
		}
	}
	for i, r := range runs {
		if err := st.TimerRuns.Put(ctx, r); err != nil {
			return err
		}
		if (i+1)%2000 == 0 {
			fmt.Printf("  timer runs %d/%d\n", i+1, len(runs))
		}
	}
	return nil
}

// applyResults fills queue.Results quick-picks from historical result codes.
func applyResults(r *importer.Result, h importer.History) {
	for i := range r.Queues {
		if res := h.QueueResults[r.Queues[i].ID]; len(res) > 0 {
			r.Queues[i].Results = res
		}
	}
}

func writeHistory(ctx context.Context, st *store.Store, h importer.History) error {
	for _, t := range h.Tickets {
		if err := st.Tickets.Put(ctx, t); err != nil {
			return err
		}
	}
	for _, e := range h.Events {
		if err := st.TicketEvents.Put(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

func printRunSummary(timers []model.Timer, runs []model.TimerRun) {
	parsed := 0
	var worked, wall int
	for _, r := range runs {
		if r.Item != "" {
			parsed++
		}
		worked += r.WorkedSeconds
		wall += r.WallSeconds
	}
	fmt.Printf("timers %d, timer runs %d (%d with item-lot-qty parsed)", len(timers), len(runs), parsed)
	if wall > 0 {
		fmt.Printf(", worked/wall time %.0f%%", 100*float64(worked)/float64(wall))
	}
	fmt.Println()
	for _, t := range timers {
		fmt.Printf("  timer %-28s active=%-5v stations %v calendar %q\n", t.Name, t.Active, t.StationIDs, t.CalendarID)
	}
}

// secret signs one-tap links. Without SESSION_SECRET a random one is used,
// so links in already-sent emails stop working after a restart.
func secret() []byte {
	if v := os.Getenv("SESSION_SECRET"); v != "" && v != "change-me" {
		return []byte(v)
	}
	slog.Warn("SESSION_SECRET not set: one-tap links in alerts will stop working when the server restarts")
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}

func mustLoc(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		slog.Error("bad PLANT_TZ, using UTC", "tz", name, "err", err)
		return time.UTC
	}
	return loc
}

func writeImport(ctx context.Context, st *store.Store, r importer.Result) error {
	// Users first: someone who already signed in keeps their id, so remap
	// hunt-group members to the stored ids.
	idMap := map[string]string{}
	for _, u := range r.Users {
		orig := u.ID
		if existing, err := store.One(ctx, st.Users, store.Filter{"email": {u.Email}}); err == nil {
			u.ID, u.CreatedAt = existing.ID, existing.CreatedAt
			u.Department, u.Title, u.ManagerID, u.Phone = existing.Department, existing.Title, existing.ManagerID, existing.Phone
		}
		idMap[orig] = u.ID
		if err := st.Users.Put(ctx, u); err != nil {
			return err
		}
	}
	for _, x := range r.Groups {
		for i, m := range x.MemberIDs {
			if v, ok := idMap[m]; ok {
				x.MemberIDs[i] = v
			}
		}
		if err := st.Groups.Put(ctx, x); err != nil {
			return err
		}
	}
	for _, x := range r.Lines {
		if err := st.Lines.Put(ctx, x); err != nil {
			return err
		}
	}
	for _, x := range r.Channels {
		if err := st.Channels.Put(ctx, x); err != nil {
			return err
		}
	}
	for _, x := range r.Shifts {
		if err := st.Shifts.Put(ctx, x); err != nil {
			return err
		}
	}
	for _, x := range r.Calendars {
		if err := st.Calendars.Put(ctx, x); err != nil {
			return err
		}
	}
	for _, q := range r.Queues {
		if err := st.Queues.Put(ctx, q); err != nil {
			return err
		}
	}
	for _, s := range r.Stations {
		if err := st.Stations.Put(ctx, s); err != nil {
			return err
		}
	}
	for _, a := range r.Andons {
		if err := st.Andons.Put(ctx, a); err != nil {
			return err
		}
	}
	return nil
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// loadDotEnv sets KEY=VALUE lines from path for keys not already set.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}

// healthcheck GETs /healthz on this machine; exit code 0 = healthy.
func healthcheck() int {
	_, port, err := net.SplitHostPort(env("HTTP_ADDR", "127.0.0.1:8080"))
	if err != nil {
		port = "8080"
	}
	c := http.Client{Timeout: 4 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthz status", resp.StatusCode)
		return 1
	}
	return 0
}
