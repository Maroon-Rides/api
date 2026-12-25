package config

import (
	"github.com/bwees/gusset/web"

	"github.com/MaroonRides/api/internal/db"
)

type Config struct {
	Web web.Config `envPrefix:"WEB_"`
	DB  db.Config  `envPrefix:"DATABASE_"`
}

const DefaultPort = 3000

const MinimumSupportedVersion = "3.0.0"
