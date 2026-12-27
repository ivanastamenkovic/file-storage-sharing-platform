package service

import (
	"log"
	"time"
)

func logAccessDenied(userID, action, item, itemID string) {
	log.Printf("event=access_denied reason=not_owner at=%s user_id=%q action=%s item=%s item_id=%q",
		time.Now().UTC().Format(time.RFC3339), userID, action, item, itemID)
}
