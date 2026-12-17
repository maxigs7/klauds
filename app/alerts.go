package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/maxigs7/klauds/internal/tray"
)

// notifier sends the limit alerts. It is not an application service: those start with the app, and one that fails (no
// bundle on macOS, no session bus on Linux) stops it. This one starts when the alerts are first used.
type notifier struct {
	mu      sync.Mutex // one check at a time, so an alert is not sent twice
	service *notifications.NotificationService
	file    string // where the sent alerts are kept
	sent    tray.Alerts
}

// start connects to the OS notifications; n.mu must be held.
func (n *notifier) start(p *Panel) error {
	if n.service != nil {
		return nil
	}

	s := notifications.New()
	startup := func() error { return s.ServiceStartup(context.Background(), application.ServiceOptions{}) }

	var err error
	if runtime.GOOS == windowsOS {
		// It registers a COM class, whose calls arrive on the thread that did it: the one with the message loop.
		err = application.InvokeSyncWithError(startup)
	} else {
		err = startup()
	}

	if err != nil {
		return fmt.Errorf("notifications are not available here: %w", err)
	}

	s.OnNotificationResponse(func(r notifications.NotificationResult) {
		if account, ok := r.Response.UserInfo["account"].(string); ok && r.Error == nil {
			go p.OpenWindow(viewAccount + account)
		}
	})

	if n.sent, err = tray.LoadAlerts(n.file); err != nil {
		log.Printf("sent alerts %s: %v (starting over)", n.file, err)
	}

	n.service = s

	return nil
}

// AllowNotifications asks the OS for permission to notify, which macOS asks the user once; after that it only says
// whether they are allowed.
func (p *Panel) AllowNotifications() error {
	n := &p.alerts

	n.mu.Lock()
	err := n.start(p)
	n.mu.Unlock()

	if err != nil {
		return err
	}

	// Not under the lock: it waits for the user.
	allowed, err := n.service.RequestNotificationAuthorization()
	if err != nil || !allowed {
		if err != nil {
			log.Printf("notification permission: %v", err)
		}

		return errors.New("Klauds is not allowed to send notifications. Allow it in System Settings > Notifications.") //nolint:staticcheck,revive // shown as is
	}

	return nil
}

// alert notifies the limits of o that passed tray.AlertAt, once per window, when the settings ask for it.
func (p *Panel) alert(o tray.Overview) {
	if !p.Settings().AlertLimits {
		return
	}

	n := &p.alerts

	n.mu.Lock()
	defer n.mu.Unlock()

	if err := n.start(p); err != nil {
		log.Printf("limit alerts: %v", err)

		return
	}

	for _, a := range n.sent.Due(o) {
		err := n.service.SendNotification(notifications.NotificationOptions{
			ID: a.ID, Title: a.Title, Body: a.Body, Data: map[string]any{"account": a.Account},
		})
		if err != nil {
			log.Printf("limit alert: %v", err)

			continue
		}

		n.sent.Sent(a)

		if err := n.sent.Save(n.file); err != nil {
			log.Printf("saving the sent alerts: %v", err)
		}
	}
}
