package umbra

import (
	"encoding/json"
	"testing"
)

func TestParseMode(t *testing.T) {
	cases := []struct {
		in      string
		want    Mode
		wantErr bool
	}{
		{"personal", ModePersonal, false},
		{" PERSONAL ", ModePersonal, false},
		{"work", ModeWork, false},
		{"Work", ModeWork, false},
		{"", "", true},
		{"admin", "", true},
	}
	for _, tc := range cases {
		got, err := ParseMode(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ParseMode(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("ParseMode(%q)=%q want=%q", tc.in, got, tc.want)
		}
	}
}

func TestParseThemeVariant(t *testing.T) {
	cases := []struct {
		in      string
		want    ThemeVariant
		wantErr bool
	}{
		{"", ThemeUmbra, false},
		{"umbra", ThemeUmbra, false},
		{"void", ThemeVoid, false},
		{"LUX", ThemeLux, false},
		{"tron", "", true},
	}
	for _, tc := range cases {
		got, err := ParseThemeVariant(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ParseThemeVariant(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("ParseThemeVariant(%q)=%q want=%q", tc.in, got, tc.want)
		}
	}
}

func TestPlanCountsAndJSONRoundTrip(t *testing.T) {
	p := Plan{
		Environment: Environment{
			OS:     OSLinux,
			Arch:   "amd64",
			Target: TargetWSL,
			Distro: DistroUbuntu,
			IsWSL:  true,
			Tools:  map[string]bool{"git": true},
		},
		Selection: Selection{
			Mode:  ModeWork,
			Theme: ThemeVoid,
		},
		Actions: []Action{
			{ID: "a1", Kind: ActionInstallTool, NoOp: false},
			{ID: "a2", Kind: ActionInstallPackage, NoOp: true},
			{ID: "a3", Kind: ActionSkip, NoOp: true},
		},
	}
	if !p.Environment.Supported() {
		t.Fatal("expected WSL environment to be supported")
	}
	if p.PendingCount() != 1 {
		t.Fatalf("PendingCount()=%d want 1", p.PendingCount())
	}
	if p.NoOpCount() != 2 {
		t.Fatalf("NoOpCount()=%d want 2", p.NoOpCount())
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded Plan
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Selection.Mode != ModeWork || decoded.Selection.Theme != ThemeVoid {
		t.Fatalf("round-trip mismatch: %+v", decoded.Selection)
	}
}

func TestDoctorReportOK(t *testing.T) {
	okRep := DoctorReport{
		Checks: []CheckResult{
			{Name: "platform", Status: CheckPass},
			{Name: "mise", Status: CheckWarn},
		},
	}
	if !okRep.OK() {
		t.Fatal("expected pass+warn report to be OK")
	}
	failRep := DoctorReport{
		Checks: []CheckResult{
			{Name: "platform", Status: CheckPass},
			{Name: "git", Status: CheckFail},
		},
	}
	if failRep.OK() {
		t.Fatal("expected report with CheckFail not to be OK")
	}
}
