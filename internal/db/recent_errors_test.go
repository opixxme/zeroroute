package db

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestGatewayRecentErrors(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	_, err := r.db.Exec(`INSERT INTO providerNodes(id,name,data,createdAt,updatedAt) VALUES
 ('openai-compatible-chat-Wildy','Wildy.ai','{}','','');
 INSERT INTO requestDetails(id,timestamp,provider,model,connectionId,status,data) VALUES
 ('a','2026-12-27T12:01:00Z','openai-compatible-chat-wildy','M','1','error','{"response":{"status":429}}'),
 ('b','2026-12-27T12:02:00Z','openai-compatible-chat-wildy','M','2','error','{"attempts":[{"statusCode":429}]}'),
 ('c','2026-12-27T12:03:00Z','openai-compatible-chat-wildy','M','1','error','{"response":{"status":401}}'),
 ('d','2026-12-27T12:04:00Z','deleted','M','1','error','broken'),
 ('e','2026-12-27T12:05:00Z','openai-compatible-chat-wildy','M','1','error','{"connName":"Primary","response":{"status":429,"error":"SECRET"}}'),
 ('f','2026-12-27T12:06:00Z','other','M','1','success','{}'),
 ('g','2026-12-25T12:06:00Z','other','M','1','error','{}')`)
	if err != nil {
		t.Fatal(err)
	}
	activity, err := r.GetGatewayActivity(t.Context(), time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC), 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rows := activity.RecentErrors
	if len(rows) != 4 || rows[0].ID != "e" || rows[0].Count != 2 || rows[0].StatusCode != 429 || rows[0].ProviderName != "Wildy.ai" || rows[0].ProviderID != "openai-compatible-chat-Wildy" || rows[0].ConnectionName != "Primary" || rows[1].ProviderID != "" || rows[2].StatusCode != 401 || rows[3].StatusCode != 429 {
		t.Fatalf("unexpected groups: %+v", rows)
	}
	b, err := json.Marshal(rows)
	if err != nil || strings.Contains(string(b), "SECRET") {
		t.Fatal("unexpected error payload")
	}
}

func TestGatewayRecentErrorsWindow(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	now := time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC)
	for _, age := range []int{0, 15, 16, 60, 360, 1440, 1441} {
		stamp := now.Add(-time.Duration(age) * time.Minute).Format(gatewayTimestampLayout)
		if _, err := r.db.Exec(`INSERT INTO requestDetails(id,timestamp,provider,model,connectionId,status,data)
		 VALUES(?,?,'p','m','c','error','{}')`, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	for minutes, want := range map[int]int{15: 1, 60: 3, 360: 4, 1440: 5} {
		a, err := r.GetGatewayActivity(t.Context(), now, time.Duration(minutes)*time.Minute)
		if err != nil || len(a.RecentErrors) != 1 || a.RecentErrors[0].Count != want || len(a.Traffic) != 24 {
			t.Fatalf("%dm: expected %d grouped failures, got %+v (%v)", minutes, want, a.RecentErrors, err)
		}
	}
}

func TestGatewayRecentErrorsQueryPlan(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	plan := strings.Join(explainQueryPlan(t, r.db, recentErrorQuery, "a", "b"), "\n")
	if !strings.Contains(plan, "idx_rd_errors_ts") || !strings.Contains(plan, "idx_pn_folded_id") || strings.Contains(plan, "SCAN requestDetails") || strings.Contains(plan, "SCAN providerNodes") {
		t.Fatal(plan)
	}
}

func TestGatewayRecentErrorsSample(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	_, err := r.db.Exec(`INSERT INTO providerNodes(id,name,data,createdAt,updatedAt) VALUES
 ('custom-A','First','{}','',''),('custom-a','Second','{}','','');
 INSERT INTO providerConnections(id,provider,name,authType,data,createdAt,updatedAt)
 VALUES ('c','custom-A','Production','apikey','{}','','');
 WITH RECURSIVE numbers(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM numbers WHERE i<101)
 INSERT INTO requestDetails(id,timestamp,provider,model,connectionId,status,data)
 SELECT printf('%03d',i),'2026-12-27T12:00:00Z','CUSTOM-A','M','c','error','{}' FROM numbers;
 INSERT INTO requestDetails(id,timestamp,provider,model,connectionId,status,data)
 VALUES ('102','2026-12-27T12:01:00Z','CUSTOM-A','M',NULL,'error','{}')`)
	if err != nil {
		t.Fatal(err)
	}
	activity, err := r.GetGatewayActivity(t.Context(), time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC), 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rows := activity.RecentErrors
	if len(rows) != 2 || rows[0].ProviderID != "" || rows[1].Count != 99 || rows[1].ID != "101" ||
		rows[1].ConnectionName != "Production" || rows[1].ProviderName != "First" {
		t.Fatalf("unexpected sample: %+v", rows)
	}
}
