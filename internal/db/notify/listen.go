package notify

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/uptrace/bun"
)

// Handlers maps a channel to the function that receives its payloads.
type Handlers map[string]func(ctx context.Context, payload string) error

// Listen holds one connection listening on every channel in handlers until ctx ends or the connection fails.
func Listen(ctx context.Context, db *bun.DB, handlers Handlers) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Close()

	return conn.Raw(func(driverConn any) error {
		pg := driverConn.(*stdlib.Conn).Conn()
		defer unlisten(pg.PgConn())

		for channel := range handlers {
			if _, err := pg.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
				return fmt.Errorf("listen on %s: %w", channel, err)
			}
		}

		for {
			n, err := pg.WaitForNotification(ctx)
			if err != nil {
				return fmt.Errorf("wait for notification: %w", err)
			}
			if err := handlers[n.Channel](ctx, n.Payload); err != nil {
				slog.Error("Failed to handle notification", "channel", n.Channel, "payload", n.Payload, "error", err)
			}
		}
	})
}

// The connection goes back to the pool, so it must stop receiving notifications.
func unlisten(pg *pgconn.PgConn) {
	if pg.IsClosed() {
		return
	}
	if err := pg.Exec(context.Background(), "UNLISTEN *").Close(); err != nil {
		slog.Error("Failed to unlisten", "error", err)
	}
}
