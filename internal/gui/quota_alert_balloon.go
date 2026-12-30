//go:build !nogui

package gui

import (
	"context"
	"os"
	"os/exec"
	"time"

	"github.com/yetone/magpie/internal/proc"
)

func showWindowsBalloon(title, body string) error {
	if title == "" && body == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return windowsBalloonCommand(ctx, title, body).Run()
}

func windowsBalloonCommand(ctx context.Context, title, body string) *exec.Cmd {
	// PowerShell joins the arguments after -Command into code. Keep the
	// notification words in the environment instead. A balloon needs text,
	// so append a space even when only the title is set.
	const script = `Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Information; $n.BalloonTipTitle = $env:MAGPIE_NOTIFY_TITLE; $n.BalloonTipText = $env:MAGPIE_NOTIFY_BODY + ' '; $n.Visible = $true; $n.ShowBalloonTip(4000); Start-Sleep -Milliseconds 4200; $n.Dispose()`
	cmd := proc.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.Env = append(os.Environ(), "MAGPIE_NOTIFY_TITLE="+title, "MAGPIE_NOTIFY_BODY="+body)
	return cmd
}
