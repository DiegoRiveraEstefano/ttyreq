package assertions

import (
	"testing"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/template"
)

func TestEvaluateAssertions(t *testing.T) {
	res := &domain.Response{
		StatusCode: 200,
		Duration:   120 * time.Millisecond,
		SizeBytes:  64,
		Headers: map[string][]string{
			"Content-Type": {"application/json; charset=utf-8"},
			"X-Env":        {"dev"},
		},
		Body: []byte(`{"ok":true,"id":42,"name":"Ada","items":["a","b"],"nested":{"role":"admin"}}`),
	}

	ev := NewEvaluator(template.NewResolver())
	assertions := []domain.Assertion{
		{Expression: `res.status == 200`, Enabled: true},
		{Expression: `res.body == {"ok": true, "id": 42, "name": "Ada", "items": ["a", "b"], "nested": {"role": "admin"}}`, Enabled: true},
		{Expression: `res.body.nested.role == "{{expected_role}}"`, Enabled: true},
		{Expression: `res.body.items[1] == "b"`, Enabled: true},
		{Expression: `len(res.body.items) >= 2`, Enabled: true},
		{Expression: `res.headers["Content-Type"] contains "application/json"`, Enabled: true},
		{Expression: `res.headers.X-Env == "dev"`, Enabled: true},
		{Expression: `res.body.name matches "^A.*a$"`, Enabled: true},
		{Expression: `res.body.id exists`, Enabled: true},
		{Expression: `res.body.id is_number`, Enabled: true},
		{Expression: `res.body.missing !exists`, Enabled: true},
		{Expression: `res.time < 500`, Enabled: true},
		{Expression: `res.status == 500`, Enabled: false}, // disabled -> skipped
		{Expression: `res.status == 404`, Enabled: true},  // intentional failure
	}

	results := ev.Evaluate(assertions, res, map[string]string{"expected_role": "admin"})
	if len(results) != 13 {
		t.Fatalf("expected 13 evaluated assertions (1 disabled skipped), got %d", len(results))
	}
	for i := 0; i < 12; i++ {
		if !results[i].Passed {
			t.Errorf("assertion %d (%s) failed: %s (expected=%s actual=%s)",
				i, results[i].Expression, results[i].Message, results[i].Expected, results[i].Actual)
		}
	}
	if results[12].Passed {
		t.Errorf("expected last assertion to fail, got passed")
	}
}
