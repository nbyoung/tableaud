package web_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nbyoung/tablo/view"

	"github.com/nbyoung/tableaud/internal/web"
)

// fieldsLegend is a legend whose gates state fields of language 0.5.0 in the
// four forms of the corpus entry gate-conditions: a risk alone, the criteria
// alone, all three fields, and conditions alone. withDefined gives the
// definition gate a risk and a condition.
func fieldsLegend(withDefined bool) view.Legend {
	defined := view.Gate{Key: "defined", Symbol: "📝", Name: "Defined", Criteria: "Title and assignee define the outcome"}
	if withDefined {
		defined.Risk = "An outcome that none can review"
		defined.Conditions = []string{"The title names the outcome"}
	}
	return view.Legend{Gates: []view.Gate{
		{Key: "undefined", Symbol: "❔", Name: "Undefined", Criteria: "No one has started", Risk: "None"},
		defined,
		{
			Key: "design", Symbol: "✏️", Name: "Design", Criteria: "A design exists",
			Risk: "A design that < the code & the plan disagree on", Conditions: []string{"Cites a reference", "Names a test & a <check>", "Ends with a colon:"},
			Guidance: []string{"Keep it short"},
		},
		{Key: "release", Symbol: "🚀", Name: "Release", Criteria: "Shipped", Conditions: []string{"Tagged"}},
	}}
}

// TestGateFieldsOfTheLegend covers T1: GateFrom sets Fields on the gates' rows
// alone, nil for a gate that states none, each field a gate states in file
// order, and never shares a slice with tablo's data.
func TestGateFieldsOfTheLegend(t *testing.T) {
	l := fieldsLegend(false)
	g := &view.Gates{Legend: l}
	m := web.GateFrom(g, web.EnvOf(pageOf(web.View{Name: "gates"}, nil), web.Document))
	if len(m.Gates) != 4 {
		t.Fatalf("%d gates", len(m.Gates))
	}
	want := []*web.GateFields{
		{Risk: "None"},
		nil,
		{Risk: l.Gates[2].Risk, Conditions: []string{"Cites a reference", "Names a test & a <check>", "Ends with a colon:"}, Guidance: []string{"Keep it short"}},
		{Conditions: []string{"Tagged"}},
	}
	for i, row := range m.Gates {
		if !reflect.DeepEqual(row.Fields, want[i]) {
			t.Errorf("%s: Fields %+v, want %+v", row.Key, row.Fields, want[i])
		}
	}
	for _, rows := range [][]web.LegendRow{m.States, m.Reasons, m.Marks} {
		for _, row := range rows {
			if row.Fields != nil {
				t.Errorf("%s carries fields", row.Anchor)
			}
		}
	}
	l.Gates[2].Conditions[0], l.Gates[2].Guidance[0] = "changed", "changed"
	if f := m.Gates[2].Fields; f.Conditions[0] != "Cites a reference" || f.Guidance[0] != "Keep it short" {
		t.Errorf("the model shares a slice with tablo's data: %+v", f)
	}
}

// queueBodies adapts a queue over legend l with one item of each kind below
// and returns the body of each by its anchor. The adapter draws every detail
// as a part does, open.
func queueBodies(t *testing.T, l view.Legend, items []view.QueueItem) map[string]*web.ItemBody {
	t.Helper()
	v, _ := web.Lookup("queue")
	p := pageOf(v, nil)
	p.Params.Person = "olive@example.org"
	q := &view.Queue{Legend: l, Items: items}
	m := web.QueueFrom(q, web.EnvOf(p, web.Part))
	out := map[string]*web.ItemBody{}
	for _, k := range m.Kinds {
		for _, r := range k.Items {
			for _, it := range append(append([]web.QueueItem(nil), r.Shown...), r.Rest...) {
				if it.Body == nil {
					t.Fatalf("%s has no body", it.Anchor)
				}
				out[it.Anchor] = it.Body
			}
		}
	}
	return out
}

// TestQueueFieldsByKind covers T4: QueueFrom gives each body its Fields and
// Authorises by the item's kind, the definition gate's for an authorisation
// owed whatever gate its status names, and draws the definition gate under its
// own line only where the item's gate is another.
func TestQueueFieldsByKind(t *testing.T) {
	task := func(id string) view.TaskRef { return view.TaskRef{ID: id, Title: id} }
	items := []view.QueueItem{
		{Kind: "review", Task: task("r001"), Gate: "design"},
		{Kind: "authorisation", Task: task("a001"), Gate: "undefined"},
		{Kind: "authorisation", Task: task("a002"), Gate: "defined"},
		{Kind: "authorisation", Task: task("a003"), Gate: "design"},
		{Kind: "ready", Task: task("y001"), Gate: "design"},
		{Kind: "reaffirmation", Task: task("f001"), Gate: "design"},
		{Kind: "waiting", Task: task("w001"), Gate: "release"},
	}
	l := fieldsLegend(true)
	bodies := queueBodies(t, l, items)
	design, defined := web.GateFrom(&view.Gates{Legend: l}, web.EnvOf(pageOf(web.View{Name: "gates"}, nil), web.Document)).Gates[2].Fields, &web.GateFields{
		Risk: "An outcome that none can review", Conditions: []string{"The title names the outcome"},
	}
	cases := []struct {
		anchor     string
		fields     *web.GateFields
		authorises bool
	}{
		{"review-r001", design, false},
		{"auth-a001", defined, true},
		{"auth-a002", defined, false}, // the item's gate is the definition gate: its Gate line is that line
		{"auth-a003", defined, true},
		{"ready-y001", design, false},
		{"reaff-f001", nil, false},
		{"waiting-w001", &web.GateFields{Conditions: []string{"Tagged"}}, false},
	}
	for _, c := range cases {
		b := bodies[c.anchor]
		if b == nil {
			t.Errorf("no body for %s", c.anchor)
			continue
		}
		if !reflect.DeepEqual(b.Fields, c.fields) {
			t.Errorf("%s: Fields %+v, want %+v", c.anchor, b.Fields, c.fields)
		}
		if (b.Authorises != nil) != c.authorises {
			t.Errorf("%s: Authorises %+v, want set %v", c.anchor, b.Authorises, c.authorises)
		}
	}
	if a := bodies["auth-a001"].Authorises; a == nil || a.Name != "Defined" || a.Gate.Name != "defined" || a.Criteria != l.Gates[1].Criteria {
		t.Errorf("Authorises is %+v", a)
	}

	// A definition gate that states no field adds nothing.
	for anchor, b := range queueBodies(t, fieldsLegend(false), items) {
		if strings.HasPrefix(anchor, "auth-") && (b.Fields != nil || b.Authorises != nil) {
			t.Errorf("%s: fields %+v and line %+v from a definition gate that states none", anchor, b.Fields, b.Authorises)
		}
	}

	// A legend of one gate gives an authorisation nothing, and no panic.
	one := view.Legend{Gates: l.Gates[:1]}
	for anchor, b := range queueBodies(t, one, items[1:2]) {
		if b.Fields != nil || b.Authorises != nil {
			t.Errorf("%s: fields from a legend of one gate", anchor)
		}
	}
}

// TestGateFieldsEscape covers the end of T4: a condition that holds < and &
// renders escaped, in the list of conditions.
func TestGateFieldsEscape(t *testing.T) {
	v, _ := web.Lookup("gates")
	p := pageOf(v, nil)
	p.Data = &view.Gates{Legend: fieldsLegend(false)}
	p.Params.Level = "detail"
	m := web.GateFrom(&view.Gates{Legend: fieldsLegend(false)}, web.EnvOf(pageOf(v, nil), web.Document))
	p.Body = m
	out := render(t, web.Document, p)
	if !strings.Contains(out, "<li>Names a test &amp; a &lt;check&gt;</li>") || strings.Contains(out, "a <check>") {
		t.Errorf("a condition is not escaped in\n%.2000s", out)
	}
}
