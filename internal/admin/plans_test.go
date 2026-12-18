package admin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/admin"
)

func TestSLAPlans(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	if _, err := svc.SaveOrganization(ctx, tenant, "x", admin.Organization{Name: "Rossi Srl", Active: true}); err != nil {
		t.Fatal(err)
	}
	hours := admin.Hours{Timezone: "Europe/Rome", Start: "08:00", End: "20:00", Workdays: []int{1, 2, 3, 4, 5, 6}, NationalHolidays: true}
	var ve admin.ValidationError
	if _, err := svc.SaveSLAPlan(ctx, tenant, "x", admin.SLAPlan{Name: "Gold", Hours: hours, Targets: admin.SLATargets{P1: 60, P2: 30, P3: 90, P4: 120}}); !errors.As(err, &ve) {
		t.Fatalf("targets out of order: %v", err)
	}
	if _, err := svc.SaveSLAPlan(ctx, tenant, "x", admin.SLAPlan{Name: "Gold", Hours: hours, Targets: admin.SLATargets{P1: 60, P2: 120, P3: 240, P4: 480},
		Organizations: []string{"Nessuna Spa"}}); !errors.As(err, &ve) {
		t.Fatalf("an unknown company: %v", err)
	}
	p, err := svc.SaveSLAPlan(ctx, tenant, "x", admin.SLAPlan{Name: "Gold", Contract: "C-2026-14", Hours: hours,
		Targets: admin.SLATargets{P1: 60, P2: 120, P3: 240, P4: 480}, ClosedDates: []string{"2026-12-24", "2026-12-24"}, Organizations: []string{"Rossi Srl"}})
	if err != nil || len(p.ClosedDates) != 1 {
		t.Fatalf("save: %+v %v", p, err)
	}
	orgs, _ := svc.Organizations(ctx, tenant)
	if orgs[0].SLAPlan != "Gold" {
		t.Fatalf("company plan: %q", orgs[0].SLAPlan)
	}
	byOrg, err := svc.PlansByOrganization(ctx, tenant, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || byOrg["rossi srl"].Name != "Gold" {
		t.Fatalf("by company: %+v %v", byOrg, err)
	}
	cal := byOrg["rossi srl"].Calendar()
	if !cal.Holidays(2026, 12, 24) || cal.Holidays(2026, 12, 23) || !cal.Holidays(2026, 12, 25) {
		t.Fatal("closing days of the plan")
	}
	// An expired plan no longer applies.
	p.ValidUntil = "2026-11-30"
	if _, err := svc.SaveSLAPlan(ctx, tenant, "x", p); err != nil {
		t.Fatal(err)
	}
	if byOrg, _ := svc.PlansByOrganization(ctx, tenant, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); len(byOrg) != 0 {
		t.Fatalf("expired plan in force: %+v", byOrg)
	}
	if err := svc.DeleteSLAPlan(ctx, tenant, "x", p.ID); err != nil {
		t.Fatal(err)
	}
	if orgs, _ := svc.Organizations(ctx, tenant); orgs[0].SLAPlan != "" {
		t.Fatal("the company kept a deleted plan")
	}
}
