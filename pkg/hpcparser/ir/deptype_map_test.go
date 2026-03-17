package ir

import "testing"

func TestIsValidDependencyType(t *testing.T) {
	valid := []DependencyType{
		DepAfterOK,
		DepAfterFail,
		DepAfterAny,
		DepAfterStart,
		DepAfterCorr,
		DepSingleton,
		DepBefore,
		DepBeforeOK,
		DepBeforeFail,
	}
	for _, dt := range valid {
		if !IsValidDependencyType(dt) {
			t.Errorf("IsValidDependencyType(%q) = false, want true", dt)
		}
	}

	invalid := []DependencyType{
		"",
		"bogus",
		"afterOK",
		"AFTEROK",
		"after_ok",
		"notok",
	}
	for _, dt := range invalid {
		if IsValidDependencyType(dt) {
			t.Errorf("IsValidDependencyType(%q) = true, want false", dt)
		}
	}
}

func TestSlurmDependencyType(t *testing.T) {
	cases := []struct {
		in   DependencyType
		want string
	}{
		{DepAfterOK, "afterok"},
		{DepAfterFail, "afterfail"},
		{DepAfterAny, "afterany"},
		{DepAfterStart, "after"},
		{DepAfterCorr, "aftercorr"},
		{DepSingleton, "singleton"},
		{DepBefore, "before"},
		{DepBeforeOK, "beforeok"},
		{DepBeforeFail, "beforefail"},
		{"unknown", ""},
		{"", ""},
	}
	for _, tc := range cases {
		got := SlurmDependencyType(tc.in)
		if got != tc.want {
			t.Errorf("SlurmDependencyType(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPBSDependencyType(t *testing.T) {
	cases := []struct {
		in   DependencyType
		want string
	}{
		{DepAfterOK, "afterok"},
		{DepAfterFail, "afterfail"},
		{DepAfterAny, "afterany"},
		{DepAfterStart, "after"},
		{DepAfterCorr, "aftercorr"},
		{DepSingleton, ""},       // PBS has no singleton
		{DepBefore, "before"},
		{DepBeforeOK, "beforeok"},
		{DepBeforeFail, "beforenotok"}, // PBS uses beforenotok instead of beforefail
		{"unknown", ""},
		{"", ""},
	}
	for _, tc := range cases {
		got := PBSDependencyType(tc.in)
		if got != tc.want {
			t.Errorf("PBSDependencyType(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSGESupportsDepType(t *testing.T) {
	cases := []struct {
		in   DependencyType
		want bool
	}{
		{DepAfterOK, true},
		{DepAfterFail, false},
		{DepAfterAny, false},
		{DepAfterStart, false},
		{DepAfterCorr, false},
		{DepSingleton, false},
		{DepBefore, false},
		{DepBeforeOK, false},
		{DepBeforeFail, false},
		{"unknown", false},
	}
	for _, tc := range cases {
		got := SGESupportsDepType(tc.in)
		if got != tc.want {
			t.Errorf("SGESupportsDepType(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestLSFDependencyCondition(t *testing.T) {
	cases := []struct {
		in   DependencyType
		want string
	}{
		{DepAfterOK, "done"},
		{DepAfterFail, "exit"},
		{DepAfterAny, "ended"},
		{DepAfterStart, "started"},
		{DepAfterCorr, ""},
		{DepSingleton, ""},
		{DepBefore, ""},
		{DepBeforeOK, ""},
		{DepBeforeFail, ""},
		{"unknown", ""},
	}
	for _, tc := range cases {
		got := LSFDependencyCondition(tc.in)
		if got != tc.want {
			t.Errorf("LSFDependencyCondition(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLoadLevelerDependencyType(t *testing.T) {
	cases := []struct {
		in   DependencyType
		want string
	}{
		{DepAfterOK, "0"},
		{DepAfterFail, ""},
		{DepAfterAny, ""},
		{DepAfterStart, ""},
		{DepAfterCorr, ""},
		{DepSingleton, ""},
		{DepBefore, ""},
		{DepBeforeOK, ""},
		{DepBeforeFail, ""},
		{"unknown", ""},
	}
	for _, tc := range cases {
		got := LoadLevelerDependencyType(tc.in)
		if got != tc.want {
			t.Errorf("LoadLevelerDependencyType(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
