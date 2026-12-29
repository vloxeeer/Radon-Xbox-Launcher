// RadonXbox — a small English desktop app (single Windows .exe, stdlib only)
// that puts the Xbox One Roblox client on Radon servers in one click.
//
// Double-clicking RadonXbox.exe opens a local dashboard (in the default
// browser) with Install / Play / Stop / Remove buttons and live status:
//   - Xbox client installed?  Radon servers running?  hosts redirect set?
//
// The same binary works from the command line / shortcuts:
//
//	RadonXbox.exe --play        start Radon servers if needed, open the client
//	RadonXbox.exe --stop        stop Radon's servers
//	RadonXbox.exe --install     run the elevated one-click installer
//	RadonXbox.exe --remove      undo the setup
//	RadonXbox.exe --status      print setup status
//
// It expects to live in the project root (next to the xbox\ folder and
// startServer.bat). All heavy lifting stays in the PowerShell scripts in
// xbox\; this app is the friendly English front-end over them.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// tiny logger shared by the console and the dashboard log pane
// ---------------------------------------------------------------------------

type logger struct {
	mu    sync.Mutex
	lines []string
}

func (l *logger) logf(format string, args ...interface{}) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	fmt.Println(line)
	l.mu.Lock()
	l.lines = append(l.lines, line)
	if len(l.lines) > 400 {
		l.lines = l.lines[len(l.lines)-400:]
	}
	l.mu.Unlock()
}

func (l *logger) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

var log = &logger{}

// logWriter forwards child-process output into the log line by line.
type logWriter struct{ buf []string }

func (w *logWriter) Write(p []byte) (int, error) {
	s := strings.ReplaceAll(string(p), "\r\n", "\n")
	parts := strings.Split(s, "\n")
	for _, part := range parts {
		if part != "" {
			log.logf("%s", part)
		}
	}
	return len(p), nil
}

// ---------------------------------------------------------------------------
// busy flag: one action at a time
// ---------------------------------------------------------------------------

var (
	busyMu     sync.Mutex
	busyAction string
)

func setBusy(action string) bool {
	busyMu.Lock()
	defer busyMu.Unlock()
	if busyAction != "" {
		return false
	}
	busyAction = action
	return true
}

func clearBusy() {
	busyMu.Lock()
	busyAction = ""
	busyMu.Unlock()
}

func currentBusy() string {
	busyMu.Lock()
	defer busyMu.Unlock()
	return busyAction
}

// ---------------------------------------------------------------------------
// setup facts
// ---------------------------------------------------------------------------

var rootDir string

func readPidFile(rel string) int {
	b, err := os.ReadFile(filepath.Join(rootDir, rel))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return n
}

// pidIsNode reports whether a PID currently belongs to a node.exe process
// (Windows tasklist; false elsewhere / when nothing is running).
func pidIsNode(pid int) bool {
	if pid <= 0 {
		return false
	}
	out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH").Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), "node.exe")
}

func clientInstalled() bool {
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command",
		"(Get-AppxPackage -Name roblox -ErrorAction SilentlyContinue | Select-Object -First 1).PackageFamilyName").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

func hostsRedirect() bool {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	b, err := os.ReadFile(filepath.Join(root, "System32", "drivers", "etc", "hosts"))
	return err == nil && strings.Contains(string(b), "api.roblox.com")
}

func webResponds(timeout time.Duration) bool {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get("http://127.0.0.1/")
	if err != nil {
		return false
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return true
}

type status struct {
	ClientInstalled bool   `json:"clientInstalled"`
	ServersRunning  bool   `json:"serversRunning"`
	HostsRedirect   bool   `json:"hostsRedirect"`
	Busy            string `json:"busy"`
}

var (
	statusMu    sync.Mutex
	statusCache status
	statusAt    time.Time
)

func getStatus() status {
	statusMu.Lock()
	defer statusMu.Unlock()
	if time.Since(statusAt) < 4*time.Second && !statusAt.IsZero() {
		statusCache.Busy = currentBusy()
		return statusCache
	}
	st := status{
		ClientInstalled: clientInstalled(),
		ServersRunning:  webResponds(1200 * time.Millisecond),
		HostsRedirect:   hostsRedirect(),
		Busy:            currentBusy(),
	}
	statusCache = st
	statusAt = time.Now()
	return st
}

// ---------------------------------------------------------------------------
// actions
// ---------------------------------------------------------------------------

func runLogged(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = rootDir
	w := &logWriter{}
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}

// elevatePowerShellFile starts a PowerShell script in a new elevated
// (UAC-approved) console window and streams a note into the log.
func elevatePowerShellFile(script string, extraArgs ...string) error {
	argLine := "-NoProfile -ExecutionPolicy Bypass -File \"" + script + "\""
	for _, a := range extraArgs {
		argLine += " " + a
	}
	psCmd := "Start-Process powershell.exe -Verb RunAs -ArgumentList '" + argLine + "'"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psCmd)
	cmd.Dir = rootDir
	w := &logWriter{}
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}

func actionInstall() {
	if !setBusy("install") {
		return
	}
	defer clearBusy()
	log.logf("Starting the installer in a new administrator window...")
	log.logf("Approve the UAC prompt if Windows asks. The installer window shows progress.")
	err := elevatePowerShellFile(filepath.Join(rootDir, "xbox", "install-all.ps1"), "-NoLaunch")
	if err != nil {
		log.logf("Could not start the installer (%v). You can also double-click INSTALL-RadonXbox.bat in the project folder.", err)
		return
	}
	log.logf("Installer started. When it finishes, refresh the status or just press PLAY.")
}

func actionRemove() {
	if !setBusy("remove") {
		return
	}
	defer clearBusy()
	log.logf("Starting removal in a new administrator window...")
	err := elevatePowerShellFile(filepath.Join(rootDir, "xbox", "remove-radon-xbox.ps1"))
	if err != nil {
		log.logf("Could not start removal (%v).", err)
		return
	}
	log.logf("Removal started in the administrator window.")
}

func killPidFile(rel, label string) {
	pid := readPidFile(rel)
	if pid <= 0 {
		return
	}
	runLogged("taskkill.exe", "/PID", strconv.Itoa(pid), "/T", "/F")
	log.logf("Stopped: %s (PID %d)", label, pid)
}

func actionStop() {
	if !setBusy("stop") {
		return
	}
	defer clearBusy()
	log.logf("Stopping Radon servers...")
	// Dedicated first: its tree takes the web server and games with it.
	killPidFile(filepath.Join("Webserver", "node", "dedicated.pid"), "Radon game server")
	killPidFile(filepath.Join("Webserver", "node", "server.pid"), "Radon web server")
	log.logf("Radon servers stopped.")
}

func actionPlay() {
	if !setBusy("play") {
		return
	}
	defer clearBusy()

	if !clientInstalled() {
		log.logf("The Xbox client is not installed yet — click INSTALL first (or run INSTALL-RadonXbox.bat).")
		return
	}
	if !hostsRedirect() {
		log.logf("Warning: hosts redirect (roblox.com -> Radon) is not set. If the client cannot connect, run INSTALL.")
	}

	pid := readPidFile(filepath.Join("Webserver", "node", "dedicated.pid"))
	if pidIsNode(pid) || webResponds(1200*time.Millisecond) {
		log.logf("Radon servers are already running.")
	} else {
		log.logf("Starting Radon servers in the background (minimized window)...")
		cmd := exec.Command("cmd.exe", "/c", "start", "Radon Xbox server", "/min", "startServer.bat")
		cmd.Dir = rootDir
		if err := cmd.Start(); err != nil {
			log.logf("Could not start startServer.bat: %v", err)
			return
		}
	}

	log.logf("Waiting for the Radon web server...")
	deadline := time.Now().Add(30 * time.Second)
	up := false
	for time.Now().Before(deadline) {
		if webResponds(2 * time.Second) {
			up = true
			break
		}
		time.Sleep(1 * time.Second)
	}
	if !up {
		log.logf("Radon web server did not answer within 30 seconds.")
		log.logf("Check: Node.js installed? Port 80 free (run killWeb.bat)? Log: Webserver\\node\\logs\\dedicated.log")
		return
	}

	log.logf("Radon is up. Opening the Xbox client — you are on Radon servers!")
	if err := exec.Command("explorer.exe", `shell:appsFolder\roblox!RobloxClient0`).Run(); err != nil {
		log.logf("Could not launch the Xbox client: %v", err)
		return
	}
	log.logf("Done! The game opens in the Xbox client. Radon servers keep running in the minimized window.")
}

// ---------------------------------------------------------------------------
// dashboard page
// ---------------------------------------------------------------------------

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Radon Xbox</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body { margin:0; font-family: "Segoe UI", system-ui, sans-serif; background:#0e1116; color:#e6e9ee; }
  .wrap { max-width: 860px; margin: 0 auto; padding: 28px 20px 40px; }
  h1 { margin: 4px 0 2px; font-size: 30px; }
  .sub { color:#9aa4b2; margin-bottom: 22px; }
  .cards { display:grid; grid-template-columns: repeat(auto-fit,minmax(210px,1fr)); gap:12px; margin-bottom:22px; }
  .card { background:#171c24; border:1px solid #26303f; border-radius:12px; padding:14px 16px; }
  .card .t { color:#9aa4b2; font-size:13px; text-transform:uppercase; letter-spacing:.06em; }
  .card .v { margin-top:8px; font-size:16px; font-weight:600; display:flex; align-items:center; gap:8px; }
  .dot { width:11px; height:11px; border-radius:50%; background:#5b6572; flex:none; }
  .dot.on { background:#3ecf6f; box-shadow:0 0 8px #3ecf6f88; }
  .dot.off { background:#e5534b; }
  .btns { display:flex; gap:12px; flex-wrap:wrap; margin-bottom:8px; }
  button { font: inherit; font-weight:600; border-radius:10px; border:1px solid #33404f; background:#1c242f; color:#e6e9ee; padding:12px 18px; cursor:pointer; }
  button:hover { background:#242f3d; }
  button:disabled { opacity:.45; cursor:default; }
  #play { background:#1f7a3d; border-color:#2ea355; font-size:17px; padding:14px 24px; }
  #play:hover { background:#268549; }
  .hint { color:#9aa4b2; font-size:14px; margin: 6px 0 20px; max-width: 640px; }
  h2 { font-size:15px; color:#9aa4b2; text-transform:uppercase; letter-spacing:.06em; margin: 18px 0 8px; }
  #log { background:#0a0d11; border:1px solid #26303f; border-radius:12px; padding:12px 14px; height:260px; overflow:auto; white-space:pre-wrap; font-family: Consolas, "Cascadia Mono", monospace; font-size:13px; line-height:1.45; }
</style>
</head>
<body>
<div class="wrap">
  <h1>Radon Xbox</h1>
  <div class="sub">Xbox One client on Radon servers — one click to play.</div>

  <div class="cards">
    <div class="card"><div class="t">Xbox client</div><div class="v"><span class="dot" id="d-client"></span><span id="v-client">checking…</span></div></div>
    <div class="card"><div class="t">Radon servers</div><div class="v"><span class="dot" id="d-servers"></span><span id="v-servers">checking…</span></div></div>
    <div class="card"><div class="t">Redirect to Radon</div><div class="v"><span class="dot" id="d-hosts"></span><span id="v-hosts">checking…</span></div></div>
  </div>

  <div class="btns">
    <button id="play">▶ Play</button>
    <button id="install">Install / repair setup</button>
    <button id="stop">Stop servers</button>
    <button id="remove">Remove setup</button>
  </div>
  <div class="hint">First time? Click <b>Install</b> once (approve the admin prompt), then Play.
  Play starts Radon's servers if needed and opens the Xbox client — already pointed at Radon only, so you always land on Radon-hosted games.</div>

  <h2>Log</h2>
  <div id="log">Starting…</div>
</div>
<script>
function setBadge(id, on, text) {
  document.getElementById('d-' + id).className = 'dot ' + (on === null ? '' : on ? 'on' : 'off');
  document.getElementById('v-' + id).textContent = text;
}
async function refresh() {
  try {
    const s = await (await fetch('/api/status')).json();
    setBadge('client', s.clientInstalled, s.clientInstalled ? 'Installed' : 'Not installed');
    setBadge('servers', s.serversRunning, s.serversRunning ? 'Running' : 'Stopped');
    setBadge('hosts', s.hostsRedirect, s.hostsRedirect ? 'Set (hosts)' : 'Not set');
    const busy = !!s.busy;
    ['play','install','stop','remove'].forEach(function(i){ document.getElementById(i).disabled = busy; });
    if (busy) document.getElementById('play').textContent = 'Working…';
    else document.getElementById('play').textContent = '▶ Play';
  } catch (e) { /* dashboard restarting */ }
}
async function pollLog() {
  try {
    const t = await (await fetch('/api/log')).text();
    const el = document.getElementById('log');
    el.textContent = t || '—';
    el.scrollTop = el.scrollHeight;
  } catch (e) {}
}
async function act(name) {
  try { await fetch('/api/' + name, { method: 'POST' }); } catch (e) {}
  refresh(); pollLog();
}
document.getElementById('play').onclick = function(){ act('play'); };
document.getElementById('install').onclick = function(){ act('install'); };
document.getElementById('stop').onclick = function(){ act('stop'); };
document.getElementById('remove').onclick = function(){ act('remove'); };
refresh(); pollLog();
setInterval(refresh, 2000);
setInterval(pollLog, 1500);
</script>
</body>
</html>`

// ---------------------------------------------------------------------------
// http dashboard
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func dashboard() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, dashboardHTML)
	})
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, getStatus())
	})
	mux.HandleFunc("/api/log", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, log.text())
	})
	post := func(fn func()) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			go fn()
			writeJSON(w, map[string]bool{"ok": true})
		}
	}
	mux.HandleFunc("/api/play", post(actionPlay))
	mux.HandleFunc("/api/install", post(actionInstall))
	mux.HandleFunc("/api/stop", post(actionStop))
	mux.HandleFunc("/api/remove", post(actionRemove))
	return mux
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// ---------------------------------------------------------------------------
// main
// ---------------------------------------------------------------------------

func printUsage() {
	fmt.Println("Radon Xbox — Xbox One client on Radon servers")
	fmt.Println("")
	fmt.Println("Usage:")
	fmt.Println("  RadonXbox.exe            open the dashboard (default)")
	fmt.Println("  RadonXbox.exe --play     start Radon servers if needed, open the Xbox client")
	fmt.Println("  RadonXbox.exe --stop     stop Radon's servers")
	fmt.Println("  RadonXbox.exe --install  run the one-click installer (admin window)")
	fmt.Println("  RadonXbox.exe --remove   undo the setup (admin window)")
	fmt.Println("  RadonXbox.exe --status   print setup status")
	fmt.Println("")
	fmt.Println("Put RadonXbox.exe in the project root (next to the xbox\\ folder).")
}

func main() {
	if exe, err := os.Executable(); err == nil {
		rootDir = filepath.Dir(exe)
	} else {
		rootDir, _ = os.Getwd()
	}

	args := os.Args[1:]
	has := func(flag string) bool {
		for _, a := range args {
			if a == flag {
				return true
			}
		}
		return false
	}

	switch {
	case has("--help") || has("-h"):
		printUsage()
		return
	case has("--status"):
		st := getStatus()
		fmt.Printf("Xbox client installed : %v\n", st.ClientInstalled)
		fmt.Printf("Radon servers running : %v\n", st.ServersRunning)
		fmt.Printf("Hosts redirect set    : %v\n", st.HostsRedirect)
		return
	case has("--play"):
		actionPlay()
		return
	case has("--stop"):
		actionStop()
		return
	case has("--install"):
		actionInstall()
		return
	case has("--remove"):
		actionRemove()
		return
	}

	// Dashboard mode: find a free local port, serve, open the browser.
	var ln net.Listener
	var port int
	for p := 47821; p <= 47840 && ln == nil; p++ {
		l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
		if err == nil {
			ln, port = l, p
		}
	}
	if ln == nil {
		fmt.Println("Radon Xbox: could not find a free local port. Is the dashboard already open?")
		fmt.Println("Press Enter to exit.")
		_, _ = fmt.Scanln()
		return
	}

	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	srv := &http.Server{Handler: dashboard()}
	go func() { _ = srv.Serve(ln) }()

	fmt.Println("Radon Xbox")
	fmt.Println("Dashboard: " + url)
	fmt.Println("Keep this window open while playing; close it (or Ctrl+C) to quit the app.")
	fmt.Println("Radon's game servers, once started, keep running in their own minimized window.")
	openBrowser(url)
	log.logf("Dashboard ready. Press PLAY — or INSTALL first if the Xbox client is not installed yet.")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
	fmt.Println("\nRadon Xbox closed.")
}
