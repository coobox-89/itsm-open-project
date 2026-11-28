package main

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// seed creates the demo tenant with a few realistic tickets (fictional data).
func seed(ctx context.Context, pool *pgxpool.Pool, svc *ticket.Service) error {
	if err := db.CreateTenant(ctx, pool, DemoTenantID, "Demo MSP"); err != nil {
		return err
	}
	existing, err := svc.List(ctx, DemoTenantID, 1)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		slog.Info("demo tenant already seeded")
		return nil
	}
	samples := []ticket.CreateInput{
		{Type: "incident", Title: "La VPN non si connette da stamattina", Requester: "Anna Rossi",
			Description: "Buongiorno, da stamattina io e due colleghi non riusciamo a collegarci alla VPN: errore di autenticazione. Ieri sera abbiamo cambiato la password. Potete aiutarci? Urgente, grazie."},
		{Type: "request", Title: "Nuovo laptop per assunzione del 2 dicembre", Requester: "Marco Verdi",
			Description: "Vorrei richiedere un portatile per la nuova collega che inizia il 2 dicembre, con Office e accesso al gestionale."},
		{Type: "incident", Title: "La stampante del secondo piano stampa pagine bianche", Requester: "Luigi Neri",
			Description: "Dopo aver cambiato il toner la stampante esce solo bianca."},
	}
	for _, in := range samples {
		if _, err := svc.Create(ctx, DemoTenantID, "seed", in); err != nil {
			return err
		}
	}
	slog.Info("demo tenant seeded", "tenant", DemoTenantID, "tickets", len(samples))
	return nil
}
