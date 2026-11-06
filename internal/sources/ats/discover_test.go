package ats

import (
	"reflect"
	"testing"
)

func TestDiscover(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Ref
	}{
		{"greenhouse boards", "https://boards.greenhouse.io/brightcart/jobs/42", []Ref{{"greenhouse", "brightcart"}}},
		{"greenhouse job-boards", "https://job-boards.greenhouse.io/Acme/jobs/1", []Ref{{"greenhouse", "acme"}}},
		{"greenhouse eu", "https://job-boards.eu.greenhouse.io/kestrel/jobs/7", []Ref{{"greenhouse", "kestrel"}}},
		{"greenhouse embed", "https://boards.greenhouse.io/embed/job_app?for=parcelio&token=1", []Ref{{"greenhouse", "parcelio"}}},
		{"greenhouse embed without for", "https://boards.greenhouse.io/embed/job_app?token=1", nil},
		{"lever", "https://jobs.lever.co/ledgerline/abc", []Ref{{"lever", "ledgerline"}}},
		{"lever eu", "https://jobs.eu.lever.co/finch/abc", []Ref{{"lever", "eu/finch"}}},
		{"ashby", "https://jobs.ashbyhq.com/northwind/1f2e", []Ref{{"ashby", "northwind"}}},
		{"workable", "https://apply.workable.com/stadtwerk/j/ABC123/", []Ref{{"workable", "stadtwerk"}}},
		{"workable reserved", "https://apply.workable.com/j/ABC123", nil},
		{"smartrecruiters keeps case", "https://jobs.smartrecruiters.com/BoschGroup/7440", []Ref{{"smartrecruiters", "BoschGroup"}}},
		{"recruitee", "https://bunq.recruitee.com/o/backend", []Ref{{"recruitee", "bunq"}}},
		{"recruitee reserved", "https://app.recruitee.com/x", nil},
		{"personio de", "https://acme.jobs.personio.de/job/1", []Ref{{"personio", "acme"}}},
		{"personio com", "https://acme.jobs.personio.com/job/1", []Ref{{"personio", "acme"}}},
		{"breezy", "https://acme.breezy.hr/p/1", []Ref{{"breezy", "acme"}}},
		{"breezy reserved", "https://app.breezy.hr/x", nil},
		{"workday locale", "https://nvidia.wd5.myworkdayjobs.com/en-US/NVIDIAExternalCareerSite/job/x",
			[]Ref{{"workday", "nvidia.wd5.myworkdayjobs.com/NVIDIAExternalCareerSite"}}},
		{"workday no locale", "https://acme.wd1.myworkdayjobs.com/Careers/job/x",
			[]Ref{{"workday", "acme.wd1.myworkdayjobs.com/Careers"}}},
		{"workday wday rejected", "https://acme.wd1.myworkdayjobs.com/wday/cxs/acme/Careers", nil},
		{"embedded in sentence", "Apply (https://jobs.lever.co/ledgerline/abc), or see https://boards.greenhouse.io/brightcart.",
			[]Ref{{"lever", "ledgerline"}, {"greenhouse", "brightcart"}}},
		{"dedup", "https://boards.greenhouse.io/brightcart/jobs/1\nhttps://boards.greenhouse.io/BrightCart/jobs/2",
			[]Ref{{"greenhouse", "brightcart"}}},
		{"order of first appearance", "https://acme.breezy.hr/p/1 https://jobs.ashbyhq.com/x/1 https://acme.breezy.hr/p/2",
			[]Ref{{"breezy", "acme"}, {"ashby", "x"}}},
		{"no match", "just some text https://example.com/jobs", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Discover(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Discover(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}
