package main

import (
	"github.com/bwees/gusset"

	"github.com/MaroonRides/api/apps/requester/app"
)

func main() { gusset.Main(app.New) }
