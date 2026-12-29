// RadonXbox-Setup — the single-file installer for Radon Xbox.
//
// Double-click it (Windows) and it does everything:
//  1. Elevates itself (UAC) — hosts file / package registration need admin.
//  2. Downloads the project from the published GitHub repository
//     (release asset "Radon-Xbox-Launcher.zip" first, the branch archive
//     as fallback) into the install folder.
//  3. Downloads the Xbox client and RCCService zips when missing
//     (GitHub release assets first, Google Drive as fallback).
//  4. Installs Node.js LTS silently when it is absent (nodejs.org).
//  5. Runs the project's own one-click setup (xbox\install-all.ps1):
//     extracts Client\ and Server\, redirects roblox.com to this PC,
//     registers the Xbox UWP client, allows loopback, pins BaseUrl to
//     Radon, and creates the "Radon Xbox" desktop shortcut.
//  6. Launches RadonXbox.exe (the dashboard) when asked.
//
// The repository URL is baked in at build time:
//
//	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
//	  -ldflags "-s -w -X main.defaultRepoURL=https://github.com/YOU/Radon-Xbox-Launcher" \
//	  -o RadonXbox-Setup.exe .
//
// At runtime it can be overridden:  RadonXbox-Setup.exe --repo <url>
// or the RADONXBOX_REPO environment variable. Install dir likewise:
// --dir <path> / RADONXBOX_DIR (default %LOCALAPPDATA%\RadonXbox).
//
// Flags: --repo URL, --dir PATH, --yes (no launch prompt), --no-launch,
// --skip-node, --help. Stdlib only.
package main

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Baked in at build time with -X main.defaultRepoURL=... (see PUBLISHING.md).
var defaultRepoURL = "https://github.com/YOURNAME/Radon-Xbox-Launcher"

// Google Drive fallbacks for the vendor zips (ReleaseTesting folder).
var driveIDs = map[string]string{
	"XboxClient2016.zip": "18SXEEWfnwz-qrPzHVNuiFDksfAlq6a1P",
	"RCCService.zip":     "1KV34uejYQhIIHnAOUKbgvaiUwY17zSN6",
}

var httpClient = &http.Client{}

func main() { os.Exit(run()) }

func run() int {
	repoURL := defaultRepoURL
	if v := strings.TrimSpace(os.Getenv("RADONXBOX_REPO")); v != "" {
		repoURL = v
	}
	installDir := ""
	if v := strings.TrimSpace(os.Getenv("RADONXBOX_DIR")); v != "" {
		installDir = v
	}
	yes := false
	noLaunch := false
	skipNode := false

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			printUsage()
			return 0
		case "--repo":
			if i+1 < len(args) {
				repoURL = strings.TrimSpace(args[i+1])
				i++
			}
		case "--dir":
			if i+1 < len(args) {
				installDir = args[i+1]
				i++
			}
		case "--yes":
			yes = true
		case "--no-launch":
			noLaunch = true
		case "--skip-node":
			skipNode = true
		default:
			fmt.Printf("Unknown option: %s (try --help)\n", args[i])
			return 2
		}
	}
	repoURL = strings.TrimRight(repoURL, "/")
	if installDir == "" {
		installDir = defaultInstallDir()
	}

	fmt.Println("Radon Xbox — Setup")
	fmt.Println("==================")
	fmt.Println("Repository: " + repoURL)
	fmt.Println("Install to: " + installDir)
	fmt.Println()

	if !ensureElevated(args) {
		return 1
	}

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		fmt.Println("Cannot create the install folder:", err)
		return 1
	}

	// --- 1. Project code from GitHub -------------------------------------------
	section("1/4 Downloading the project from GitHub")
	tmp, err := os.MkdirTemp("", "radonxbox-*")
	if err != nil {
		fmt.Println("Cannot create a temp folder:", err)
		return 1
	}
	defer os.RemoveAll(tmp)

	codeZip := filepath.Join(tmp, "project.zip")
	codeURLs := []string{
		repoURL + "/releases/latest/download/Radon-Xbox-Launcher.zip",
		repoURL + "/archive/refs/heads/main.zip",
		repoURL + "/archive/refs/heads/master.zip",
	}
	if _, err := downloadFirst(codeURLs, codeZip); err != nil {
		fmt.Println()
		fmt.Println("Download failed. Is the repository published at this URL?")
		fmt.Println("  " + repoURL)
		fmt.Println("Publish it (see PUBLISHING.md) or re-run with --repo <your-repo-url>.")
		pause()
		return 1
	}
	fmt.Println("Extracting to " + installDir + " ...")
	if err := extractZip(codeZip, installDir); err != nil {
		fmt.Println("Extracting the project failed:", err)
		pause()
		return 1
	}
	if !fileExists(filepath.Join(installDir, "xbox", "install-all.ps1")) {
		fmt.Println("The downloaded archive does not look like the Radon Xbox project (xbox\\install-all.ps1 is missing).")
		fmt.Println("Make sure the release asset Radon-Xbox-Launcher.zip is the full project zip.")
		pause()
		return 1
	}

	// --- 2. Vendor zips (Xbox client + RCC) --------------------------------------
	section("2/4 Xbox client + game server (vendor zips)")
	vendorDir := filepath.Join(installDir, "vendor")
	_ = os.MkdirAll(vendorDir, 0o755)
	for _, name := range []string{"XboxClient2016.zip", "RCCService.zip"} {
		dest := filepath.Join(vendorDir, name)
		if isRealZip(dest, 5<<20) {
			fmt.Printf("%s: already present, skipping download.\n", name)
			continue
		}
		urls := []string{repoURL + "/releases/latest/download/" + name}
		if _, err := downloadFirst(urls, dest); err == nil && isRealZip(dest, 5<<20) {
			fmt.Printf("%s: downloaded from the GitHub release.\n", name)
			continue
		}
		fmt.Printf("%s: downloading from Google Drive...\n", name)
		if err := driveDownload(driveIDs[name], dest); err != nil {
			fmt.Printf("%s: download failed: %v\n", name, err)
			fmt.Println("Check your internet connection and try again.")
			pause()
			return 1
		}
		fmt.Printf("%s: downloaded.\n", name)
	}

	// --- 3. Node.js ----------------------------------------------------------------
	if !skipNode {
		section("3/4 Node.js (required by the Radon server)")
		if err := ensureNode(tmp); err != nil {
			fmt.Println("Node.js setup failed:", err)
			fmt.Println("Install it manually from https://nodejs.org/en/download and run the setup again.")
			pause()
			return 1
		}
	} else {
		section("3/4 Node.js (skipped with --skip-node)")
	}

	// --- 4. Project setup -----------------------------------------------------------
	section("4/4 Setting everything up (client, redirect, shortcuts)")
	setupScript := filepath.Join(installDir, "xbox", "install-all.ps1")
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass",
		"-File", setupScript, "-NoLaunch")
	cmd.Dir = installDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		fmt.Println()
		fmt.Println("The final setup step reported a problem (see the error above).")
		fmt.Println("Common causes: Windows Developer Mode is off (Settings -> Update & Security -> For developers),")
		fmt.Println("or the hosts file was locked for a moment by antivirus/another program.")
		fmt.Println("Fix the cause and run this installer again — downloads are cached in " + installDir + ", so a re-run is fast.")
		pause()
		return 1
	}

	fmt.Println()
	fmt.Println("Setup complete!")
	fmt.Println("You can play any time from the 'Radon Xbox' shortcut on your Desktop")
	fmt.Println("(it starts the Radon servers and opens the Xbox client).")

	if noLaunch {
		pause()
		return 0
	}
	appExe := filepath.Join(installDir, "RadonXbox.exe")
	if fileExists(appExe) {
		if yes || promptYes("Launch Radon Xbox now? [Y/n] ") {
			fmt.Println("Launching Radon Xbox...")
			c := exec.Command(appExe)
			c.Dir = installDir
			if err := c.Start(); err != nil {
				fmt.Println("Could not launch the app:", err)
				fmt.Println("Just open the 'Radon Xbox' shortcut on your Desktop.")
			}
		} else {
			fmt.Println("OK — open 'Radon Xbox' on your Desktop whenever you are ready to play.")
		}
	} else {
		fmt.Println("Open the 'Radon Xbox' shortcut on your Desktop to play.")
	}
	return 0
}

func printUsage() {
	fmt.Println("RadonXbox-Setup — single-file installer (downloads everything from the internet)")
	fmt.Println("")
	fmt.Println("Usage: RadonXbox-Setup.exe [--repo URL] [--dir PATH] [--yes] [--no-launch] [--skip-node]")
	fmt.Println("  --repo URL    GitHub repository URL (default: baked in at build time)")
	fmt.Println("  --dir PATH    install folder (default: %LOCALAPPDATA%\\RadonXbox)")
	fmt.Println("  --yes         launch the app afterwards without asking")
	fmt.Println("  --no-launch   do not launch the app at the end")
	fmt.Println("  --skip-node   do not check/install Node.js")
	fmt.Println("Environment: RADONXBOX_REPO, RADONXBOX_DIR")
}

func section(s string) {
	fmt.Println()
	fmt.Println("=== " + s + " ===")
}

func pause() {
	fmt.Print("\nPress Enter to close...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

func promptYes(q string) bool {
	fmt.Print(q)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return true // EOF (non-interactive): default yes
	}
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "" || line == "y" || line == "yes"
}

func defaultInstallDir() string {
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return filepath.Join(v, "RadonXbox")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "RadonXbox")
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// ---------------------------------------------------------------------------
// elevation (UAC)
// ---------------------------------------------------------------------------

func isAdmin() bool {
	out, err := exec.Command("whoami", "/groups").Output()
	return err == nil && strings.Contains(string(out), "S-1-16-12288")
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func ensureElevated(origArgs []string) bool {
	if os.Getenv("RADONXBOX_SKIP_ELEVATION") == "1" {
		return true
	}
	if isAdmin() {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Println("Administrator rights are required. Right-click the installer and choose 'Run as administrator'.")
		pause()
		return false
	}
	quoted := make([]string, len(origArgs))
	for i, a := range origArgs {
		quoted[i] = psQuote(a)
	}
	psCmd := fmt.Sprintf("Start-Process -FilePath %s -Verb RunAs -ArgumentList @(%s)",
		psQuote(exe), strings.Join(quoted, ","))
	fmt.Println("Requesting administrator rights (approve the UAC prompt)...")
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psCmd)
	cmd.Env = append(os.Environ(), "RADONXBOX_ELEVATED=1")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Println("Elevation failed:", err)
		fmt.Println("Right-click the installer and choose 'Run as administrator'.")
		pause()
		return false
	}
	return false // the elevated twin does the work; this instance exits
}

// ---------------------------------------------------------------------------
// downloading
// ---------------------------------------------------------------------------

func downloadFirst(urls []string, dest string) (string, error) {
	var lastErr error
	for _, u := range urls {
		fmt.Println("Trying " + u)
		if err := downloadFile(u, dest); err == nil {
			return u, nil
		} else {
			lastErr = err
			_ = os.Remove(dest)
		}
	}
	return "", lastErr
}

func downloadFile(url, dest string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "RadonXbox-Setup/1.0")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	total := resp.ContentLength
	var done int64
	lastPct := -1
	buf := make([]byte, 1<<20)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if total > 0 {
				pct := int(done * 100 / total)
				if pct >= lastPct+10 {
					fmt.Printf("\r  %d%% (%d MB)", pct, done>>20)
					lastPct = pct
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if total > 0 {
		fmt.Printf("\r  100%% (%d MB)\n", done>>20)
	}
	return nil
}

// driveDownload fetches a public Google Drive file, handling Drive's
// virus-scan confirmation form for larger files.
func driveDownload(id, dest string) error {
	u := "https://drive.google.com/uc?export=download&id=" + id
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	ctype := resp.Header.Get("Content-Type")
	if !strings.Contains(ctype, "text/html") {
		return streamToFile(resp.Body, dest, resp.ContentLength)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	page := string(body)
	if !strings.Contains(page, "download") {
		return fmt.Errorf("unexpected Drive response")
	}
	// Virus-scan form: action + hidden inputs (id, export, confirm, uuid...).
	action := "https://drive.usercontent.google.com/download"
	if m := regexp.MustCompile(`(?i)action="([^"]+)"`).FindStringSubmatch(page); m != nil {
		action = html.UnescapeString(m[1])
		if strings.HasPrefix(action, "/") {
			action = "https://drive.usercontent.google.com" + action
		}
	}
	params := map[string]string{"id": id, "export": "download"}
	for _, m := range regexp.MustCompile(`(?i)<input[^>]*name="([^"]+)"[^>]*value="([^"]*)"`).FindAllStringSubmatch(page, -1) {
		params[m[1]] = html.UnescapeString(m[2])
	}
	if _, ok := params["confirm"]; !ok {
		// Older style: /download?id=...&confirm=...
		if m := regexp.MustCompile(`/download\?id=[^"'&]+(?:&amp;|&)confirm=[^"'& ]+`).FindString(page); m != "" {
			params["confirm"] = "t"
		}
	}
	full := action + "?"
	first := true
	for k, v := range params {
		if !first {
			full += "&"
		}
		first = false
		full += k + "=" + v
	}
	req2, _ := http.NewRequest(http.MethodGet, full, nil)
	req2.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
	resp2, err := httpClient.Do(req2)
	if err != nil {
		return err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return fmt.Errorf("Drive download URL returned HTTP %d", resp2.StatusCode)
	}
	return streamToFile(resp2.Body, dest, resp2.ContentLength)
}

// progressReader counts downloaded bytes and redraws a one-line bar:
//
//	[████████░░░░░░░░░░░░]  42%  (53/117 MB)
type progressReader struct {
	r        io.Reader
	total    int64
	done     int64
	lastPct  int
	lastShow time.Time
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 {
		pr.done += int64(n)
		pr.show()
	}
	return n, err
}

func (pr *progressReader) show() {
	if pr.total > 0 {
		pct := int(pr.done * 100 / pr.total)
		if pct > 100 {
			pct = 100
		}
		now := time.Now()
		if pct != pr.lastPct && (pct == 100 || now.Sub(pr.lastShow) >= 100*time.Millisecond) {
			pr.lastPct = pct
			pr.lastShow = now
			filled := pct / 5
			bar := strings.Repeat("█", filled) + strings.Repeat("░", 20-filled)
			fmt.Printf("\r  [%s] %3d%%  (%d/%d MB)      ", bar, pct, pr.done>>20, pr.total>>20)
		}
		return
	}
	mb := pr.done >> 20
	if mb != int64(pr.lastPct) {
		pr.lastPct = int(mb)
		fmt.Printf("\r  downloading... (%d MB)      ", mb)
	}
}

func (pr *progressReader) finish() {
	if pr.total > 0 {
		fmt.Printf("\r  [%s] 100%%  (%d/%d MB)\n", strings.Repeat("█", 20), pr.done>>20, pr.total>>20)
	} else {
		fmt.Printf("\r  done (%d MB)\n", pr.done>>20)
	}
}

func copyWithProgress(dst io.Writer, src io.Reader, total int64) error {
	pr := &progressReader{r: src, total: total, lastPct: -1}
	if _, err := io.Copy(dst, pr); err != nil {
		fmt.Println()
		return err
	}
	pr.finish()
	return nil
}

func streamToFile(r io.Reader, dest string, total int64) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	return copyWithProgress(f, r, total)
}

func isRealZip(path string, minBytes int64) bool {
	st, err := os.Stat(path)
	if err != nil || st.Size() < minBytes {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return false
	}
	return hdr[0] == 'P' && hdr[1] == 'K'
}

// ---------------------------------------------------------------------------
// zip extraction (strips a single common top folder, guards zip-slip)
// ---------------------------------------------------------------------------

func extractZip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	// Detect a single common top-level folder and strip it.
	tops := map[string]bool{}
	for _, f := range r.File {
		name := filepath.ToSlash(f.Name)
		if i := strings.Index(name, "/"); i >= 0 {
			tops[name[:i]] = true
		} else {
			tops[""] = true
		}
	}
	prefix := ""
	if len(tops) == 1 {
		for t := range tops {
			if t != "" {
				prefix = t + "/"
			}
		}
	}

	destAbs, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	for _, f := range r.File {
		name := filepath.ToSlash(f.Name)
		name = strings.TrimPrefix(name, prefix)
		if name == "" {
			continue
		}
		target := filepath.Join(destAbs, filepath.FromSlash(name))
		if target != destAbs && !strings.HasPrefix(target, destAbs+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in archive: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		out.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Node.js (download the LTS MSI from nodejs.org and install silently)
// ---------------------------------------------------------------------------

func findNode() string {
	if out, err := exec.Command("where", "node").Output(); err == nil {
		line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
		if line != "" {
			return line
		}
	}
	for _, c := range []string{
		filepath.Join(os.Getenv("ProgramFiles"), "nodejs", "node.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "nodejs", "node.exe"),
	} {
		if c != "" && fileExists(c) {
			return c
		}
	}
	return ""
}

func nodeMajor(exe string) int {
	out, err := exec.Command(exe, "--version").Output()
	if err != nil {
		return 0
	}
	s := strings.TrimSpace(string(out))
	s = strings.TrimPrefix(s, "v")
	if i := strings.Index(s, "."); i >= 0 {
		if n, err := strconv.Atoi(s[:i]); err == nil {
			return n
		}
	}
	return 0
}

type nodeIndexEntry struct {
	Version string          `json:"version"`
	LTS     json.RawMessage `json:"lts"`
	Files   []string        `json:"files"`
}

func ensureNode(tmp string) error {
	node := findNode()
	if node != "" && nodeMajor(node) >= 18 {
		fmt.Println("Node.js found: " + node)
		return nil
	}
	fmt.Println("Node.js not found — downloading the LTS installer from nodejs.org...")
	resp, err := httpClient.Get("https://nodejs.org/dist/index.json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var index []nodeIndexEntry
	if err := json.NewDecoder(resp.Body).Decode(&index); err != nil {
		return err
	}
	version := ""
	for _, e := range index {
		if strings.Trim(string(e.LTS), `"`) == "false" || len(e.LTS) == 0 {
			continue
		}
		hasMSI := false
		for _, f := range e.Files {
			if f == "win-x64-msi" {
				hasMSI = true
			}
		}
		if hasMSI {
			version = e.Version
			break
		}
	}
	if version == "" {
		return fmt.Errorf("no suitable Node.js LTS build found")
	}
	url := "https://nodejs.org/dist/" + version + "/node-" + version + "-x64.msi"
	msi := filepath.Join(tmp, "node.msi")
	fmt.Println("Downloading " + url)
	if err := downloadFile(url, msi); err != nil {
		return err
	}
	fmt.Println("Installing Node.js silently (this can take a minute)...")
	cmd := exec.Command("msiexec.exe", "/i", msi, "/qn", "/norestart")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 3010 {
			return nil // installed, reboot recommended but not required
		}
		return err
	}
	fmt.Println("Node.js installed.")
	return nil
}
