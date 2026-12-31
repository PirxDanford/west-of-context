package gameui

import (
	"errors"
	"fmt"
	goruntime "runtime"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/pkg/browser"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const issueFormURL = "https://github.com/PirxDanford/west-of-context/issues/new?template=bug-report.yml"

func (w *WailsWindow) BeginDiagnosticReport() uint64 {
	w.reportMu.Lock()
	defer w.reportMu.Unlock()
	w.nextReportSession++
	if w.nextReportSession == 0 {
		w.nextReportSession++
	}
	w.reportSession = w.nextReportSession
	w.diagnosticReport = ""
	return w.reportSession
}

func (w *WailsWindow) GetDiagnosticReport(session uint64) (string, error) {
	w.reportMu.Lock()
	if session == 0 || w.reportSession != session {
		w.reportMu.Unlock()
		return "", errors.New("diagnostic report review is no longer active")
	}
	w.reportMu.Unlock()

	listener := "unavailable"
	category := "unavailable"
	if w.connection.Status != nil {
		status := w.connection.Status()
		if status.Listening {
			listener = "running"
			category = "none"
		} else {
			listener = "stopped"
			switch status.ErrorCategory {
			case ConnectionErrorCredentialStore, ConnectionErrorListenerStart, ConnectionErrorListenerStopped:
				category = string(status.ErrorCategory)
			}
		}
	}
	report := fmt.Sprintf("Report schema: 1\nProduct version: %s\nOperating system: %s\nMCP listener: %s\nConnection issue: %s",
		game.CurrentGameVersion, goruntime.GOOS, listener, category)
	w.reportMu.Lock()
	defer w.reportMu.Unlock()
	if w.reportSession != session {
		return "", errors.New("diagnostic report review was closed")
	}
	w.diagnosticReport = report
	return report, nil
}

func (w *WailsWindow) CloseDiagnosticReport(session uint64) {
	w.reportMu.Lock()
	if w.reportSession == session {
		w.reportSession = 0
		w.diagnosticReport = ""
	}
	w.reportMu.Unlock()
}

func (w *WailsWindow) CopyDiagnosticReport(session uint64, report string) error {
	w.reportMu.Lock()
	defer w.reportMu.Unlock()
	if session == 0 || session != w.reportSession || report == "" || report != w.diagnosticReport {
		return errors.New("report is unavailable or does not match the reviewed report")
	}
	if w.ctx == nil {
		return errors.New("clipboard is unavailable")
	}
	if err := runtime.ClipboardSetText(w.ctx, report); err != nil {
		return errors.New("could not copy the report to the clipboard")
	}
	return nil
}

func (w *WailsWindow) OpenIssueForm(session uint64) error {
	w.reportMu.Lock()
	reportAvailable := session != 0 && session == w.reportSession && w.diagnosticReport != ""
	w.reportMu.Unlock()
	if !reportAvailable {
		return errors.New("prepare and review a diagnostic report before opening the issue form")
	}
	if err := browser.OpenURL(issueFormURL); err != nil {
		return errors.New("could not open the GitHub issue form in your browser")
	}
	return nil
}
