package curriculum

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Fixtures here are synthetic and invented for this repository.

func goodLocation() *LocationAnchor {
	return &LocationAnchor{SectionID: "sec-1", Locator: "p. 12", PassageAnchor: "sec-1-0004"}
}

// docCatalog is goodCatalog plus one document material on lesson les-2 whose
// location is complete. Material index 0 of lesson 1 (les-2) is the document.
func docCatalog() Catalog {
	c := goodCatalog()
	c.Areas[0].Lessons[1].Materials = []Material{{
		ID: "mat-doc", Kind: KindDocument, Title: "Reading", URI: "d/sec-1", Location: goodLocation(),
	}}
	return c
}

func sections(ids ...ID) map[ID]bool {
	m := map[ID]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func fullOpts() Options {
	o := chapters("ch1")
	o.KnownSections = sections("sec-1")
	return o
}

func docMat(c *Catalog) *Material { return &c.Areas[0].Lessons[1].Materials[0] }

// ORACLE (T002/T003): the JSON wire shape named in contracts/location-anchor.md
// is exactly {"sectionId","locator","passageAnchor"} under key "location".
func TestLocationAnchorWireShape(t *testing.T) {
	m := Material{ID: "m", Kind: KindDocument, Title: "t", URI: "u", Location: goodLocation()}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	want := `"location":{"sectionId":"sec-1","locator":"p. 12","passageAnchor":"sec-1-0004"}`
	if !strings.Contains(string(b), want) {
		t.Fatalf("wire shape %s lacks %s", b, want)
	}
	// Absent location is omitted (omitempty), like video.
	b, _ = json.Marshal(Material{ID: "m", Kind: KindDiagram, Title: "t", URI: "u"})
	if strings.Contains(string(b), "location") {
		t.Fatalf("nil Location must be omitted: %s", b)
	}
}

// ORACLE (FR-005): MaterialKind vocabulary is unchanged - exactly the six
// kinds that existed before LocationAnchor, in the same order.
func TestMaterialKindVocabularyUnchanged(t *testing.T) {
	want := []MaterialKind{"illustration", "diagram", "scheme", "graph", "video", "document"}
	if len(MaterialKinds) != len(want) {
		t.Fatalf("MaterialKinds = %v, want %v", MaterialKinds, want)
	}
	for i := range want {
		if MaterialKinds[i] != want[i] {
			t.Fatalf("MaterialKinds[%d] = %q, want %q", i, MaterialKinds[i], want[i])
		}
	}
}

func TestLocationAnchorComplete(t *testing.T) {
	cases := []struct {
		name string
		l    LocationAnchor
		want bool
	}{
		{"all three", LocationAnchor{"s", "l", "p"}, true},
		{"no section", LocationAnchor{"", "l", "p"}, false},
		{"no locator", LocationAnchor{"s", "", "p"}, false},
		{"no passage", LocationAnchor{"s", "l", ""}, false},
		{"zero value", LocationAnchor{}, false},
	}
	for _, tc := range cases {
		if got := tc.l.Complete(); got != tc.want {
			t.Errorf("%s: Complete() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// ORACLE: the validator contract table in contracts/location-anchor.md.
func TestValidDocumentLocationIsClean(t *testing.T) {
	rep := ValidateWith(docCatalog(), fullOpts())
	if rep.Verdict() != 0 {
		t.Fatalf("verdict = %d, want 0; %v", rep.Verdict(), rep.Findings)
	}
}

// T005 / CK028 (Guarantee 7, spec Edge Case 2).
func TestCK028DocumentWithoutCompleteLocation(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Material)
	}{
		{"nil location", func(m *Material) { m.Location = nil }},
		{"empty section id", func(m *Material) { m.Location.SectionID = "" }},
		{"empty locator", func(m *Material) { m.Location.Locator = "" }},
		{"empty passage anchor", func(m *Material) { m.Location.PassageAnchor = "" }},
		{"zero-value location", func(m *Material) { m.Location = &LocationAnchor{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := docCatalog()
			tc.mut(docMat(&c))
			rep := ValidateWith(c, fullOpts())
			if rep.Verdict() != 1 || !hasCode(rep, CodeDocumentNoLocation) {
				t.Fatalf("verdict %d, want 1 with %s; %v", rep.Verdict(), CodeDocumentNoLocation, rep.Findings)
			}
			for _, f := range rep.Findings {
				if f.Code == CodeDocumentNoLocation && f.Path != "areas[0].lessons[1].materials[0]" {
					t.Fatalf("path = %q", f.Path)
				}
			}
		})
	}
}

// T007 / CK029: any non-document kind carrying a Location.
func TestCK029LocationOnNonDocument(t *testing.T) {
	for _, kind := range []MaterialKind{KindIllustration, KindDiagram, KindScheme, KindGraph, KindVideo} {
		t.Run(string(kind), func(t *testing.T) {
			c := goodCatalog()
			m := &c.Areas[0].Lessons[0].Materials[0] // a diagram with alt
			m.Kind = kind
			m.Alt = "alt text"
			m.Location = goodLocation()
			if kind == KindVideo {
				m.Video = &VideoAnchor{ChapterID: "ch1", StartMillis: 0, EndMillis: 10}
			}
			rep := ValidateWith(c, fullOpts())
			if rep.Verdict() != 1 || !hasCode(rep, CodeLocationOnNonDocument) {
				t.Fatalf("verdict %d, want 1 with %s; %v", rep.Verdict(), CodeLocationOnNonDocument, rep.Findings)
			}
		})
	}
}

// T009 / CK030: both anchors, regardless of kind; message per Guarantee 4.
func TestCK030DualAnchor(t *testing.T) {
	for _, kind := range []MaterialKind{KindDocument, KindVideo, KindDiagram} {
		t.Run(string(kind), func(t *testing.T) {
			c := docCatalog()
			m := docMat(&c)
			m.Kind = kind
			m.Alt = "alt text"
			m.Video = &VideoAnchor{ChapterID: "ch1", StartMillis: 0, EndMillis: 10}
			rep := ValidateWith(c, fullOpts())
			if rep.Verdict() != 1 {
				t.Fatalf("verdict %d, want 1", rep.Verdict())
			}
			want := `material of kind "` + string(kind) + `" carries both a video anchor and a location anchor — a citation mechanism must be unambiguous`
			found := false
			for _, f := range rep.Findings {
				if f.Code == CodeDualAnchor {
					found = true
					if f.Message != want {
						t.Fatalf("message = %q\nwant      %q", f.Message, want)
					}
				}
			}
			if !found {
				t.Fatalf("no %s in %v", CodeDualAnchor, rep.Findings)
			}
		})
	}
}

// T011 / CK031.
func TestCK031UnknownSection(t *testing.T) {
	o := chapters("ch1")
	o.KnownSections = sections("some-other-section")
	rep := ValidateWith(docCatalog(), o)
	if rep.Verdict() != 1 || !hasCode(rep, CodeUnknownSection) {
		t.Fatalf("verdict %d, want 1 with %s; %v", rep.Verdict(), CodeUnknownSection, rep.Findings)
	}
	if hasCode(rep, CodeSectionsUnresolved) {
		t.Fatalf("a supplied registry must not also yield %s", CodeSectionsUnresolved)
	}
}

// T013 / CK901: no registry at all is UNDETERMINED, never a pass, never a finding.
func TestCK901NoSectionRegistryIsUndetermined(t *testing.T) {
	rep := ValidateWith(docCatalog(), chapters("ch1")) // KnownSections nil
	if rep.Verdict() != 2 {
		t.Fatalf("verdict %d, want 2; %v", rep.Verdict(), rep.Findings)
	}
	if len(rep.FindingRows()) != 0 {
		t.Fatalf("undetermined must not be a finding: %v", rep.FindingRows())
	}
	var n int
	for _, f := range rep.Undetermined() {
		if f.Code == CodeSectionsUnresolved {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("want exactly one %s row, got %d: %v", CodeSectionsUnresolved, n, rep.Findings)
	}
}

// An empty-but-declared registry is NOT nil: every section is then unknown.
func TestEmptyDeclaredSectionRegistryRejectsEverySection(t *testing.T) {
	o := chapters("ch1")
	o.KnownSections = map[ID]bool{}
	rep := ValidateWith(docCatalog(), o)
	if rep.Verdict() != 1 || !hasCode(rep, CodeUnknownSection) {
		t.Fatalf("verdict %d; %v", rep.Verdict(), rep.Findings)
	}
}

// A finding outranks an undetermined row, across materials (contract footer).
func TestCK030FindingOutranksCK901(t *testing.T) {
	c := docCatalog()
	c.Areas[0].Lessons[0].Materials[0].Location = goodLocation() // diagram + location -> CK029 finding
	rep := ValidateWith(c, chapters("ch1"))                      // no sections -> CK901 on the document
	if len(rep.Undetermined()) == 0 {
		t.Fatal("expected an undetermined row")
	}
	if rep.Verdict() != 1 {
		t.Fatalf("verdict %d, want 1", rep.Verdict())
	}
}

// Guarantee 5: no cross-kind requirement. A video material needs no Location
// and a document needs no Video.
func TestNoCrossKindRequirement(t *testing.T) {
	rep := ValidateWith(docCatalog(), fullOpts())
	for _, code := range []string{CodeDocumentNoLocation, CodeLocationOnNonDocument, CodeDualAnchor, CodeVideoOnNonVideo, CodeVideoNoRange} {
		if hasCode(rep, code) {
			t.Fatalf("clean catalog produced %s: %v", code, rep.Findings)
		}
	}
}

// T014: permanent CK013 regression. The CK013 row (code, severity, path and
// the exact message TEXT) is unchanged by the LocationAnchor work.
func TestCK013UnchangedAfterLocationAnchor(t *testing.T) {
	c := goodCatalog()
	c.Areas[0].Lessons[0].Materials[0].Video = &VideoAnchor{ChapterID: "ch1", EndMillis: 10}
	rep := ValidateWith(c, fullOpts())
	var rows []Finding
	for _, f := range rep.Findings {
		if f.Code == CodeVideoOnNonVideo {
			rows = append(rows, f)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("want exactly one CK013 row, got %v", rows)
	}
	want := Finding{
		Code: "CK013", Severity: SeverityFinding, Path: "areas[0].lessons[0].materials[0]",
		Message: `material of kind "diagram" carries a video anchor`,
	}
	if rows[0] != want {
		t.Fatalf("CK013 row changed:\n got %#v\nwant %#v", rows[0], want)
	}
	// And no location rule fires on a pure CK013 case.
	for _, code := range []string{CodeDualAnchor, CodeLocationOnNonDocument, CodeDocumentNoLocation} {
		if hasCode(rep, code) {
			t.Fatalf("CK013-only input produced %s", code)
		}
	}
}

// Document wire form: sections declared the same way chapters are.
func TestDocumentSectionsOptions(t *testing.T) {
	if o := (Document{}).Options(); o.KnownSections != nil || o.KnownChapters != nil {
		t.Fatalf("no evidence must yield nil registries: %#v", o)
	}
	if o := (Document{SectionsDeclared: true}).Options(); o.KnownSections == nil || len(o.KnownSections) != 0 {
		t.Fatalf("declared-empty must be non-nil empty: %#v", o.KnownSections)
	}
	o := (Document{KnownSections: []ID{"a", "b"}}).Options()
	if !o.KnownSections["a"] || !o.KnownSections["b"] || o.KnownChapters != nil {
		t.Fatalf("%#v", o)
	}
}

func TestDocumentDecodeLocation(t *testing.T) {
	d := Document{Catalog: docCatalog(), KnownChapters: []ID{"ch1"}, KnownSections: []ID{"sec-1"}}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDocument(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if rep := got.Validate(); rep.Verdict() != 0 {
		t.Fatalf("round trip verdict %d: %v", rep.Verdict(), rep.Findings)
	}
	// A misspelled key inside a location is rejected, not silently dropped.
	bad := strings.Replace(string(b), `"passageAnchor"`, `"passageAnchr"`, 1)
	if _, err := DecodeDocument(strings.NewReader(bad)); err == nil {
		t.Fatal("misspelled location key was accepted")
	}
}
