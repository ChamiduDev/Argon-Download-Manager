//go:build windows

package system

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// SendNativeNotification displays a Windows 10/11 toast notification with an optional
// interactive action button, invoking req.OnAction if the user clicks it.
// Returns true if the native toast dispatch was initiated.
func SendNativeNotification(ctx context.Context, req NotificationRequest) bool {
	if strings.TrimSpace(req.Title) == "" && strings.TrimSpace(req.Message) == "" {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()

		escXML := func(s string) string {
			r := strings.NewReplacer(
				"&", "&amp;",
				"<", "&lt;",
				">", "&gt;",
				"\"", "&quot;",
				"'", "&apos;",
			)
			return r.Replace(s)
		}

		actionXML := ""
		if req.IncludeActions && req.ActionLabel != "" && req.ActionID != "" {
			actionXML = fmt.Sprintf(
				`<actions><action content="%s" arguments="%s" activationType="foreground"/></actions>`,
				escXML(req.ActionLabel),
				escXML(req.ActionID),
			)
		}

		toastXML := fmt.Sprintf(
			`<toast><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual>%s</toast>`,
			escXML(req.Title),
			escXML(req.Message),
			actionXML,
		)

		psEscape := func(s string) string {
			return strings.ReplaceAll(s, "'", "''")
		}

		script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml('%s')
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
$done = [System.Threading.ManualResetEventSlim]::new($false)
$script:act = ''
$onAct = Register-ObjectEvent -InputObject $toast -EventName Activated -Action {
  try { $script:act = $EventArgs.Arguments } catch {}
  $done.Set()
}
$onDis = Register-ObjectEvent -InputObject $toast -EventName Dismissed -Action { $done.Set() }
$onFail = Register-ObjectEvent -InputObject $toast -EventName Failed -Action { $done.Set() }
try {
  $notifier = [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('Argon Download Manager')
  $notifier.Show($toast)
  if (%s) {
    [void]$done.Wait(40000)
    if ($script:act) { Write-Output ('ACTIVATED:' + $script:act) }
  }
} finally {
  Unregister-Event -SourceIdentifier $onAct.Name -ErrorAction SilentlyContinue
  Unregister-Event -SourceIdentifier $onDis.Name -ErrorAction SilentlyContinue
  Unregister-Event -SourceIdentifier $onFail.Name -ErrorAction SilentlyContinue
}
`, psEscape(toastXML), map[bool]string{true: "$true", false: "$false"}[req.IncludeActions && req.OnAction != nil])

		cmd := exec.CommandContext(runCtx, "powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return
		}
		if err := cmd.Start(); err != nil {
			return
		}
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "ACTIVATED:") && req.OnAction != nil {
				act := strings.TrimPrefix(line, "ACTIVATED:")
				req.OnAction(act)
			}
		}
		_ = cmd.Wait()
	}()
	return true
}
