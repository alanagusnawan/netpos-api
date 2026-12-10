package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/getlantern/systray"
)

var (
	baseDir string
	apiCmd  *exec.Cmd
	mu      sync.Mutex
	logFile *os.File
)

func main() {
	exe, err := os.Executable()
	if err == nil {
		baseDir = filepath.Dir(filepath.Dir(exe))
	} else {
		baseDir, _ = os.Getwd()
	}
	systray.Run(onReady, onExit)
}

func onReady() {
	systray.SetTitle("KasirPOS")
	systray.SetTooltip("KasirPOS API Server")

	mStatus := systray.AddMenuItem("Status: Starting...", "Server status")
	mStatus.Disable()
	systray.AddSeparator()

	mEditConfig := systray.AddMenuItem("Edit Config (.env)", "Open .env configuration file")
	mOpenLog := systray.AddMenuItem("Open Log", "Open server log file")
	mRestart := systray.AddMenuItem("Restart Server", "Restart KasirPOS API")
	systray.AddSeparator()
	mExit := systray.AddMenuItem("Exit", "Stop server and quit")

	if err := startServer(); err != nil {
		mStatus.SetTitle("Status: Error")
	} else {
		mStatus.SetTitle("Status: Running")
	}

	go func() {
		for {
			select {
			case <-mEditConfig.ClickedCh:
				openFile(filepath.Join(baseDir, ".env"))
			case <-mOpenLog.ClickedCh:
				openFile(filepath.Join(baseDir, "logs", "kasir-api.log"))
			case <-mRestart.ClickedCh:
				mStatus.SetTitle("Status: Restarting...")
				stopServer()
				if err := startServer(); err != nil {
					mStatus.SetTitle("Status: Error")
				} else {
					mStatus.SetTitle("Status: Running")
				}
			case <-mExit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	stopServer()
}

func startServer() error {
	mu.Lock()
	defer mu.Unlock()

	binName := "kasir-api"
	if runtime.GOOS == "windows" {
		binName = "kasir-api.exe"
	}
	binPath := filepath.Join(baseDir, "bin", binName)

	logDir := filepath.Join(baseDir, "logs")
	_ = os.MkdirAll(logDir, 0755)
	lf, err := os.OpenFile(filepath.Join(logDir, "kasir-api.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		logFile = lf
	}

	cmd := exec.Command(binPath)
	cmd.Dir = baseDir
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start server: %w", err)
	}
	apiCmd = cmd
	return nil
}

func stopServer() {
	mu.Lock()
	defer mu.Unlock()
	if apiCmd != nil && apiCmd.Process != nil {
		_ = apiCmd.Process.Kill()
		_, _ = apiCmd.Process.Wait()
		apiCmd = nil
	}
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}

func openFile(path string) {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", path).Start()
	case "windows":
		_ = exec.Command("notepad.exe", path).Start()
	default:
		_ = exec.Command("xdg-open", path).Start()
	}
}
