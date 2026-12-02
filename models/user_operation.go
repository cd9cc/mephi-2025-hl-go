package models

import "time"

type UserOperation struct {
	Action    string    `json:"action"`
	UserID    int       `json:"user_id"`
	Timestamp time.Time `json:"timestamp"`
}
