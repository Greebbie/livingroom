package main

import (
	"context"
	"log"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/Greebbie/livingroom/internal/host"
)

var bell struct {
	once sync.Once
	ns   *notifications.NotificationService // nil if the owner or the system said no
}

// startBell is started by hand and not as a Wails service: there, a system that
// refuses notifications would keep the whole app from starting.
func (s *shell) startBell() {
	ns := notifications.New()
	if err := ns.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		log.Print("notifications: ", err)
		return
	}
	ns.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error != nil {
			return
		}
		s.show()
		if id, _ := r.Response.UserInfo["resident"].(string); id != "" {
			s.exec("visit", id)
		}
	})
	bell.ns = ns
}

func (s *shell) notify(n host.Notice) {
	bell.once.Do(func() { // asked when there is first something to say
		if bell.ns == nil {
			return
		}
		ok, err := bell.ns.RequestNotificationAuthorization()
		if err != nil {
			log.Print("notifications: ", err)
		}
		if !ok {
			bell.ns = nil
		}
	})
	if bell.ns == nil {
		return
	}
	id := n.MessageID
	if id == "" {
		id = n.ResidentID + "." + n.Kind
	}
	if err := bell.ns.SendNotification(notifications.NotificationOptions{ID: id, Title: n.Title, Body: n.Body, ThreadID: n.ResidentID,
		Data: map[string]any{"resident": n.ResidentID}}); err != nil {
		log.Print("notifications: ", err)
	}
}
