package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// A gateway refreshes the rows of routes that have clients, so a stale row has none.
// The margin is short because a poll with no clients costs as much as the fetch it can save.
const (
	LiveDataSubscriptionRefreshInterval = 15 * time.Second
	LiveDataSubscriptionStaleAfter      = LiveDataSubscriptionRefreshInterval + 5*time.Second
)

type LiveDataSubscription struct {
	bun.BaseModel `bun:"table:live_data_subscriptions"`

	ID uuid.UUID `bun:"id,type:uuid,pk,default:uuidv7()"`

	RouteID       uuid.UUID `bun:"routeId,type:uuid,notnull,unique:route_client_uq"`
	ClientID      uuid.UUID `bun:"clientId,type:uuid,notnull,unique:route_client_uq"`
	LastUpdatedAt time.Time `bun:"lastUpdatedAt,type:timestamp,notnull,default:current_timestamp"`

	Route *Route `bun:"rel:belongs-to,join:routeId=id,on_delete:CASCADE"`
}
