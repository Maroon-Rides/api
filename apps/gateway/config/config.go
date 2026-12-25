package config

import (
	"time"

	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/internal/db"
)

type Config struct {
	Web web.Config `envPrefix:"WEB_"`
	DB  db.Config  `envPrefix:"DATABASE_"`
}

const DefaultPort = 3000

// A Socket.IO client finds a dead connection after the sum of both.
const (
	LivePingInterval = 15 * time.Second
	LivePingTimeout  = 10 * time.Second
)

const MinimumSupportedVersion = "3.0.0"
