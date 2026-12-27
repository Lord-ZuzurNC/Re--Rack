package models

import "time"

// SNMPEpisode is one scheduler alert currently true, as announced to SNMP:
// created when the alert becomes true, deleted when it ends (its object
// deleted included). It holds no recipient and no object reference, so it
// outlives both. Its ID is the episode id carried by both notifications.
type SNMPEpisode struct {
	ID         uint   `gorm:"primaryKey"`
	Trigger    string `gorm:"not null;uniqueIndex:snmp_episode_key,priority:1"`
	ObjectKind Kind   `gorm:"not null;uniqueIndex:snmp_episode_key,priority:2"`
	ObjectID   uint   `gorm:"not null;uniqueIndex:snmp_episode_key,priority:3"`
}

// SNMPTrap is one outgoing SNMP notification waiting for delivery: the open
// (Active) or the close of an episode, written in the scheduler's transaction
// and deleted once sent or abandoned. A close is never sent before its open.
type SNMPTrap struct {
	ID            uint      `gorm:"primaryKey"`
	EpisodeID     uint      `gorm:"not null;uniqueIndex:snmp_trap_key,priority:1"`
	Active        bool      `gorm:"not null;uniqueIndex:snmp_trap_key,priority:2"`
	Trigger       string    `gorm:"not null"`
	ObjectKind    Kind      `gorm:"not null"`
	ObjectID      uint      `gorm:"not null"`
	Attempts      int       `gorm:"not null;default:0"`
	NextAttemptAt time.Time `gorm:"not null;index"`
	CreatedAt     time.Time
}

// WebhookEpisode and WebhookTrap are the webhook channel's own SNMPEpisode
// and SNMPTrap: same columns and meaning, separate tables, so each channel
// keeps its episodes and queue apart. Index names differ because PostgreSQL
// index names are unique per schema.
type WebhookEpisode struct {
	ID         uint   `gorm:"primaryKey"`
	Trigger    string `gorm:"not null;uniqueIndex:webhook_episode_key,priority:1"`
	ObjectKind Kind   `gorm:"not null;uniqueIndex:webhook_episode_key,priority:2"`
	ObjectID   uint   `gorm:"not null;uniqueIndex:webhook_episode_key,priority:3"`
}

// WebhookTrap: see WebhookEpisode.
type WebhookTrap struct {
	ID            uint      `gorm:"primaryKey"`
	EpisodeID     uint      `gorm:"not null;uniqueIndex:webhook_trap_key,priority:1"`
	Active        bool      `gorm:"not null;uniqueIndex:webhook_trap_key,priority:2"`
	Trigger       string    `gorm:"not null"`
	ObjectKind    Kind      `gorm:"not null"`
	ObjectID      uint      `gorm:"not null"`
	Attempts      int       `gorm:"not null;default:0"`
	NextAttemptAt time.Time `gorm:"not null;index"`
	CreatedAt     time.Time
}
