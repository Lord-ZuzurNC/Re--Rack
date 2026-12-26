package report

import (
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TestSummaryDayBoundaries: the summary compares calendar days (UTC), so
// "Next 14 days" includes today+14 but not today+15, a reservation ending
// earlier today is still under way while one that ended yesterday is gone,
// and one starting earlier today is under way ("now"), not ahead.
func TestSummaryDayBoundaries(t *testing.T) {
	w := newWorld(t)
	set := func(name string, f map[string]any) {
		if err := w.db.Model(&models.Server{}).Where("name = ?", name).Updates(f).Error; err != nil {
			t.Fatal(err)
		}
	}
	midnight := now.Truncate(24 * time.Hour)
	set("a-db", map[string]any{"reservation_from": midnight, "reservation_to": now.AddDate(0, 0, 14)})                // from today, released on the horizon
	set("vm-host", map[string]any{"reservation_from": now.AddDate(0, 0, 1), "reservation_to": now.AddDate(0, 0, 15)}) // ahead, released past the horizon
	set("b-app", map[string]any{"reservation_to": now.Add(-2 * time.Hour)})                                           // ends today, before now
	set("c-box", map[string]any{"reservation_to": now.AddDate(0, 0, -1)})                                             // ended yesterday
	d, err := Build(w.db, now, 0, nil, "x")
	if err != nil {
		t.Fatal(err)
	}
	want(t, "lines", d.Lines[2:], []string{"3 racks in scope: 26U free of 30U.", "2 reservations under way, 1 ahead; 9 dates in the next 14 days."})
	want(t, "next 14 days: today+14 in, today+15 out", rows(d.Tables[2]), []string{
		"30 Nov 2026|Reserved from|a-db|A",
		"30 Nov 2026|Released|b-app|B",
		"30 Nov 2026|Milestone starts|install|A",
		"1 Dec 2026|Reserved from|vm-host|Internal",
		"1 Dec 2026|Milestone starts|handover|A",
		"1 Dec 2026|Milestone starts|b-only|B",
		"2 Dec 2026|Milestone ends|b-only|B",
		"5 Dec 2026|Milestone ends|handover|A",
		"14 Dec 2026|Released|a-db|A",
	})
	want(t, "reservations: ending today kept, ended yesterday dropped, starting today now", rows(d.Tables[3]), []string{
		"a-db|Server|ra|now|14 Dec 2026|A",
		"vm-host|Server|ri|1 Dec 2026|15 Dec 2026|Internal",
		"b-app|Server|ri|now|30 Nov 2026|B",
	})
}
