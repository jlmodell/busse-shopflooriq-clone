//go:build windows

// Busse Shop Floor for Windows (NOTES 3.7 + 4.1).
//
// One program that (a) opens the whole site in a WebView2 window and
// (b) sits in the system tray and pops up Windows notifications when a
// request is waiting on you. It is only a client of the central server:
// nothing runs locally (no scheduler, no email, no lights).
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/getlantern/systray"
	"github.com/go-toast/toast"
	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Set at build time: -ldflags "-X main.defaultServer=https://... -X main.version=v1.2.3"
var (
	defaultServer = "https://sf.bhd-ny.com"
	version       = "dev"
)

//go:embed assets/busse.ico
var icon []byte

const appName = "Busse Shop Floor"

// Toasts post under our own app id, registered per user at startup
// (HKCU\Software\Classes\AppUserModelId\Busse.ShopFloor with a display name
// and icon), so the header reads "Busse Shop Floor". If that ever fails we
// fall back to PowerShell's id so alerts still show.
const ourAppID = "Busse.ShopFloor"
const psAppID = `{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe`

var toastAppID = psAppID

// registerAppID writes the per-user AUMID registration and the icon it points at.
func registerAppID() {
	iconPath := filepath.Join(appDir(), "busse.ico")
	_ = os.MkdirAll(appDir(), 0o700)
	_ = os.WriteFile(iconPath, icon, 0o600)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\AppUserModelId\`+ourAppID, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if k.SetStringValue("DisplayName", appName) != nil || k.SetStringValue("IconUri", iconPath) != nil {
		return
	}
	_ = k.SetStringValue("IconBackgroundColor", "FFFFFFFF")
	toastAppID = ourAppID
}

// push sends a toast, falling back to PowerShell's id if ours is refused.
func push(n toast.Notification) error {
	n.AppID = toastAppID
	err := n.Push()
	if err != nil && toastAppID != psAppID {
		n.AppID = psAppID
		err = n.Push()
	}
	return err
}

type config struct {
	Server   string `json:"server"`
	Token    string `json:"token"`
	UserName string `json:"userName"`
	NoAlerts bool   `json:"noAlerts"`
}

var (
	cfgMu sync.Mutex
	cfg   config
)

func appDir() string {
	d, _ := os.UserConfigDir() // %APPDATA%
	return filepath.Join(d, "BusseShopFloor")
}

func loadConfig() {
	b, err := os.ReadFile(filepath.Join(appDir(), "config.json"))
	if err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	// Addresses earlier builds saved as their default (not typed by anyone)
	// move to the current default, so new releases take effect.
	switch strings.TrimRight(cfg.Server, "/") {
	case "", "https://shopfloor.bhd-ny.com", "http://localhost:3000":
		if cfg.Server != "" && cfg.Server != defaultServer {
			cfg.Token, cfg.UserName = "", "" // token belonged to the old server
		}
		cfg.Server = defaultServer
	}
}

func saveConfig() {
	_ = os.MkdirAll(appDir(), 0o700)
	b, _ := json.MarshalIndent(cfg, "", "  ")
	_ = os.WriteFile(filepath.Join(appDir(), "config.json"), b, 0o600)
}

func get() config { cfgMu.Lock(); defer cfgMu.Unlock(); return cfg }

func update(f func(*config)) { cfgMu.Lock(); f(&cfg); saveConfig(); cfgMu.Unlock() }

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	hidden := flag.Bool("tray", false, "start in the tray without opening the window")
	flag.Parse()
	if *showVersion {
		fmt.Printf("%s %s %s/%s server=%s\n", appName, version, runtime.GOOS, runtime.GOARCH, defaultServer)
		return
	}
	loadConfig()
	registerAppID()
	if !*hidden {
		go openWindow("/")
	}
	systray.Run(onReady, func() {})
}

// ---------- window ----------

var (
	winMu sync.Mutex
	win   webview2.WebView
)

// openWindow shows the site; if a window is already open it navigates it.
func openWindow(path string) {
	winMu.Lock()
	if win != nil {
		w := win
		winMu.Unlock()
		w.Dispatch(func() { w.Navigate(strings.TrimRight(get().Server, "/") + path) })
		return
	}
	runtime.LockOSThread() // WebView2 needs its own thread + message loop
	defer runtime.UnlockOSThread()
	local, _ := os.UserCacheDir() // %LOCALAPPDATA%: keeps sign-in between runs
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(local, "BusseShopFloor", "WebView2"),
		WindowOptions: webview2.WindowOptions{
			Title: appName, Width: 1400, Height: 900, Center: true,
		},
	})
	if w == nil {
		winMu.Unlock()
		notify("WebView2 is missing", "Install the Microsoft Edge WebView2 Runtime, then try again.", "")
		return
	}
	win = w
	winMu.Unlock()
	_ = w.Bind("sfiqLink", func(token, name string) {
		update(func(c *config) { c.Token, c.UserName = token, name })
		go refreshMenu()
	})
	w.Navigate(strings.TrimRight(get().Server, "/") + path)
	w.Run() // returns when the window is closed; the tray keeps running
	w.Destroy()
	winMu.Lock()
	win = nil
	winMu.Unlock()
}

// settingsWindow is a local page (works even when the server address is wrong).
func settingsWindow() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := webview2.NewWithOptions(webview2.WebViewOptions{WindowOptions: webview2.WindowOptions{Title: appName + " — Server address", Width: 520, Height: 260, Center: true}})
	if w == nil {
		return
	}
	defer w.Destroy()
	_ = w.Bind("save", func(s string) string {
		s = strings.TrimRight(strings.TrimSpace(s), "/")
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "Enter a full address, like http://shopfloor.busseinc.local"
		}
		update(func(c *config) {
			if c.Server != s {
				c.Token, c.UserName = "", "" // tokens belong to one server
			}
			c.Server = s
		})
		go refreshMenu()
		go reloadMain() // show the new server right away
		closeWindow(w)
		return ""
	})
	b, _ := json.Marshal(get().Server)
	def, _ := json.Marshal(defaultServer)
	w.SetHtml(`<!doctype html><meta charset=utf-8><body style="font:15px Segoe UI,sans-serif;margin:20px">
<label>Server address<br><input id=s style="width:100%;font:inherit;padding:6px;margin-top:4px"></label>
<p id=e style="color:#b00;min-height:1em"></p>
<button onclick="go()" style="font:inherit;padding:6px 16px">Save</button>
<button onclick="s.value=` + string(def) + `" style="font:inherit;padding:6px 16px">Reset to default</button>
<script>s.value=` + string(b) + `;async function go(){e.textContent=await save(s.value)}</script>`)
	w.Run()
}

// ---------- tray ----------

var (
	mUser, mLink, mStartup, mAlerts *systray.MenuItem
)

func onReady() {
	systray.SetIcon(icon)
	systray.SetTitle(appName)
	systray.SetTooltip(appName)
	mOpen := systray.AddMenuItem("Open Shop Floor", "")
	mBoard := systray.AddMenuItem("Open responder board", "")
	systray.AddSeparator()
	mUser = systray.AddMenuItem("", "")
	mUser.Disable()
	mLink = systray.AddMenuItem("Sign in for alerts…", "")
	mAlerts = systray.AddMenuItemCheckbox("Pop-up alerts", "", !get().NoAlerts)
	mStartup = systray.AddMenuItemCheckbox("Start with Windows", "", startupEnabled())
	mServer := systray.AddMenuItem("Server address…", "")
	systray.AddSeparator()
	mAbout := systray.AddMenuItem(appName+" "+version, "")
	mAbout.Disable()
	mQuit := systray.AddMenuItem("Quit", "")
	if firstRun() {
		setStartup(true) // default on; the menu can turn it off
		mStartup.Check()
	}
	refreshMenu()
	go pollLoop()
	go func() {
		for {
			select {
			case <-mOpen.ClickedCh:
				go openWindow("/")
			case <-mBoard.ClickedCh:
				go openWindow("/board")
			case <-mLink.ClickedCh:
				if get().Token != "" {
					go openWindow("/desktop/link?switch=1") // sign the window out, then pick who
				} else {
					go openWindow("/desktop/link")
				}
			case <-mAlerts.ClickedCh:
				on := !mAlerts.Checked()
				update(func(c *config) { c.NoAlerts = !on })
				if on {
					mAlerts.Check()
				} else {
					mAlerts.Uncheck()
				}
			case <-mStartup.ClickedCh:
				on := !mStartup.Checked()
				setStartup(on)
				if on {
					mStartup.Check()
				} else {
					mStartup.Uncheck()
				}
			case <-mServer.ClickedCh:
				go settingsWindow()
			case <-mQuit.ClickedCh:
				winMu.Lock()
				if win != nil {
					w := win
					closeWindow(w)
				}
				winMu.Unlock()
				systray.Quit()
				return
			}
		}
	}()
}

func refreshMenu() {
	c := get()
	if c.Token == "" {
		mUser.SetTitle("Not signed in for alerts")
		mLink.SetTitle("Sign in for alerts…")
	} else {
		mUser.SetTitle("Alerts for " + c.UserName)
		mLink.SetTitle("Sign in as someone else…")
	}
}

// ---------- start with Windows ----------

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func firstRun() bool {
	p := filepath.Join(appDir(), ".installed")
	if _, err := os.Stat(p); err == nil {
		return false
	}
	_ = os.MkdirAll(appDir(), 0o700)
	_ = os.WriteFile(p, []byte(version), 0o600)
	return true
}

func startupEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("BusseShopFloor")
	return err == nil
}

func setStartup(on bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if !on {
		_ = k.DeleteValue("BusseShopFloor")
		return
	}
	exe, _ := os.Executable()
	_ = k.SetStringValue("BusseShopFloor", `"`+exe+`" -tray`)
}

// ---------- alerts ----------

type alert struct {
	Kind     string    `json:"kind"` // "request" | "doc"
	TicketID string    `json:"ticketId"`
	Queue    string    `json:"queue"`
	Station  string    `json:"station"`
	Level    int       `json:"level"`
	Rung     string    `json:"rung"`
	Since    time.Time `json:"since"`
	Reason   string    `json:"reason"`
	Note     string    `json:"note"`
	ActURL   string    `json:"actUrl"`
}

var client = &http.Client{Timeout: 10 * time.Second}

// pollLoop checks every 5 s and pops a notification for each new request,
// and again when one climbs a rung. Outages just skip a beat.
func pollLoop() {
	seen := map[string]int{} // ticket → level already shown
	first := true
	for ; ; time.Sleep(5 * time.Second) {
		c := get()
		if c.Token == "" || c.NoAlerts {
			continue
		}
		alerts, unauthorized, err := fetchAlerts(c)
		if unauthorized {
			update(func(c *config) { c.Token, c.UserName = "", "" })
			refreshMenu()
			notify("Sign in again for alerts", "Your alert sign-in on this PC ended. Right-click the tray icon → Sign in for alerts.", "")
			continue
		}
		if err != nil {
			continue
		}
		open := map[string]bool{}
		for _, a := range alerts {
			open[a.TicketID] = true
			lvl, ok := seen[a.TicketID]
			if ok && lvl >= a.Level {
				continue
			}
			seen[a.TicketID] = a.Level
			if first && time.Since(a.Since) > 30*time.Minute {
				continue // don't flood on login with old requests
			}
			if a.Kind == "test" {
				notifyTest(a.Station+" "+a.Queue, a.Reason)
				continue
			}
			if a.Kind == "doc" {
				title := "Approval needed: " + a.Station
				if a.Level > 0 {
					title = "Reminder: " + a.Station
				}
				notifyDoc(title, a.Queue+" · "+a.Rung+" · "+a.Reason, a.ActURL)
				continue
			}
			title := a.Station + " · " + a.Queue
			if a.Level > 0 && a.Rung != "" {
				title = a.Rung + ": " + title
			}
			msg := a.Reason
			if a.Note != "" {
				msg = strings.TrimSpace(msg + " — " + a.Note)
			}
			if msg == "" {
				msg = "Waiting " + time.Since(a.Since).Round(time.Minute).String()
			}
			notify(title, msg, a.ActURL)
		}
		for id := range seen {
			if !open[id] {
				delete(seen, id)
			}
		}
		first = false
	}
}

func fetchAlerts(c config) ([]alert, bool, error) {
	req, _ := http.NewRequest("GET", strings.TrimRight(c.Server, "/")+"/api/v1/me/alerts", nil)
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return nil, true, nil
	}
	if res.StatusCode != 200 {
		return nil, false, fmt.Errorf("status %d", res.StatusCode)
	}
	var out struct {
		Alerts []alert `json:"alerts"`
	}
	return out.Alerts, false, json.NewDecoder(res.Body).Decode(&out)
}

// notify shows a Windows notification. Buttons open the one-tap page, which
// acts right away (?do=) and shows the result.
func notify(title, msg, actURL string) {
	n := toast.Notification{AppID: toastAppID, Title: title, Message: msg, Audio: toast.Default}
	if actURL != "" {
		n.Duration = toast.Long
		n.ActivationType = "protocol"
		n.ActivationArguments = actURL
		n.Actions = []toast.Action{
			{Type: "protocol", Label: "On my way", Arguments: actURL + "?do=onmyway"},
			{Type: "protocol", Label: "Accept", Arguments: actURL + "?do=accept"},
			{Type: "protocol", Label: "Open board", Arguments: strings.TrimRight(get().Server, "/") + "/board"},
		}
	}
	if err := push(n); err != nil {
		_ = exec.Command("msg", "*", title+"\n"+msg).Start() // last resort
	}
}

var postMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")

// closeWindow closes a webview window the same way its X button does
// (WM_CLOSE → destroy → message loop ends). Terminate() alone only stops the
// loop and leaves a frozen window behind.
func closeWindow(w webview2.WebView) {
	const wmClose = 0x0010
	_, _, _ = postMessage.Call(uintptr(w.Window()), wmClose, 0, 0)
}

// reloadMain points an open main window at the current server.
func reloadMain() {
	winMu.Lock()
	m := win
	winMu.Unlock()
	if m != nil {
		m.Dispatch(func() { m.Navigate(strings.TrimRight(get().Server, "/") + "/") })
	}
}

// notifyDoc: routed-document pop-up (no accept buttons; it opens the document).
func notifyDoc(title, msg, url string) {
	n := toast.Notification{AppID: toastAppID, Title: title, Message: msg, Audio: toast.Default, Duration: toast.Long,
		ActivationType: "protocol", ActivationArguments: url,
		Actions: []toast.Action{
			{Type: "protocol", Label: "Open document", Arguments: url},
			{Type: "protocol", Label: "Open inbox", Arguments: strings.TrimRight(get().Server, "/") + "/docs"},
		}}
	if err := push(n); err != nil {
		_ = exec.Command("msg", "*", title+"\n"+msg).Start()
	}
}

func notifyTest(title, msg string) {
	n := toast.Notification{AppID: toastAppID, Title: title, Message: msg + "\nIf you see this, desktop alerts work.", Audio: toast.Default,
		Actions: []toast.Action{{Type: "protocol", Label: "Open board", Arguments: strings.TrimRight(get().Server, "/") + "/board"}}}
	if err := push(n); err != nil {
		_ = exec.Command("msg", "*", title+"\n"+msg).Start()
	}
}
