package main

import (
	"github.com/bwees/gusset"

	"github.com/MaroonRides/api/apps/gateway/app"
)

func main() { gusset.Main(app.New) }
