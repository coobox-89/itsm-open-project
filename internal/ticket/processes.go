package ticket

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// loadProcesses reads the processes the tenant drew for a model.
func (s *Service) loadProcesses(ctx context.Context, tenantID, mode string) (map[string]ProcessGraph, error) {
	out := map[string]ProcessGraph{}
	if s.Pool == nil {
		return out, nil
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT type, graph FROM processes WHERE mode = $1`, mode)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var typ string
			var raw []byte
			if err := rows.Scan(&typ, &raw); err != nil {
				return err
			}
			var g ProcessGraph
			if err := json.Unmarshal(raw, &g); err != nil {
				return err
			}
			out[typ] = g
		}
		return rows.Err()
	})
	return out, err
}

func compileFor(typ, mode string, custom map[string]ProcessGraph) Workflow {
	if !ValidMode(mode) {
		mode = ModeITIL
	}
	if g, ok := custom[typ]; ok && ValidateProcess(typ, g) == nil {
		w := Compile(typ, mode, g)
		w.Custom = true
		return w
	}
	return WorkflowFor(typ, mode)
}

// ModeWorkflows returns the tenant's workflows of a model, its own
// processes where it drew them and the ready ones elsewhere.
func (s *Service) ModeWorkflows(ctx context.Context, tenantID, mode string) ([]Workflow, error) {
	if !ValidMode(mode) {
		mode = ModeITIL
	}
	custom, err := s.loadProcesses(ctx, tenantID, mode)
	if err != nil {
		return nil, err
	}
	extra, err := s.activeCustomFields(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]Workflow, len(Types))
	for i, t := range Types {
		out[i] = withCustom(compileFor(t, mode, custom), extra, t)
	}
	return out, nil
}

// TenantWorkflow returns the workflow a ticket type follows now.
func (s *Service) TenantWorkflow(ctx context.Context, tenantID, typ string) (Workflow, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Workflow{}, err
	}
	return cfg.workflow(typ), nil
}

// Process returns the process of a ticket type in a model.
func (s *Service) Process(ctx context.Context, tenantID, typ, mode string) (Workflow, error) {
	if _, ok := typePrefix[typ]; !ok || !ValidMode(mode) {
		return Workflow{}, ErrNotFound
	}
	custom, err := s.loadProcesses(ctx, tenantID, mode)
	if err != nil {
		return Workflow{}, err
	}
	return compileFor(typ, mode, custom), nil
}

// SaveProcess validates and stores the process of a ticket type. Tickets
// already open keep their stage when it still exists, otherwise they move
// to the first stage with the same lifecycle status.
func (s *Service) SaveProcess(ctx context.Context, tenantID, actor, typ, mode string, g ProcessGraph) (Workflow, error) {
	if _, ok := typePrefix[typ]; !ok || !ValidMode(mode) {
		return Workflow{}, ErrNotFound
	}
	if g.Nodes == nil {
		g.Nodes = []PNode{}
	}
	if g.Edges == nil {
		g.Edges = []PEdge{}
	}
	if err := ValidateProcess(typ, g); err != nil {
		return Workflow{}, err
	}
	raw, err := json.Marshal(g)
	if err != nil {
		return Workflow{}, err
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO processes (tenant_id, type, mode, graph, updated_by, updated_at) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (tenant_id, type, mode) DO UPDATE SET graph = EXCLUDED.graph, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
			tenantID, typ, mode, raw, actor, s.Now()); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "process.saved", "process", typ+"/"+mode, map[string]any{"nodes": len(g.Nodes), "edges": len(g.Edges)})
	})
	if err != nil {
		return Workflow{}, err
	}
	w := Compile(typ, mode, g)
	w.Custom = true
	return w, nil
}

// ResetProcess goes back to the ready process of a ticket type.
func (s *Service) ResetProcess(ctx context.Context, tenantID, actor, typ, mode string) (Workflow, error) {
	if _, ok := typePrefix[typ]; !ok || !ValidMode(mode) {
		return Workflow{}, ErrNotFound
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM processes WHERE type = $1 AND mode = $2`, typ, mode)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "process.reset", "process", typ+"/"+mode, map[string]any{})
	})
	if err != nil {
		return Workflow{}, err
	}
	return WorkflowFor(typ, mode), nil
}
