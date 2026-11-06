package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func findCompany(t *testing.T, s *Store, ats, slug string) (Company, bool) {
	t.Helper()
	cs, err := s.ListCompanies(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.ATS == ats && c.Slug == slug {
			return c, true
		}
	}
	return Company{}, false
}

func TestCompanies(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if err := s.SyncConfigCompanies(ctx, map[string][]string{"greenhouse": {"gitlab"}}, t0); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCompany(t, s, "greenhouse", "gitlab"); !ok || c.Origin != "config" || !c.AddedAt.Equal(t0) {
		t.Fatalf("gitlab = %+v %v", c, ok)
	}
	if added, err := s.AddDiscovered(ctx, "greenhouse", "gitlab", t0); err != nil || added {
		t.Errorf("existing: added=%v err=%v", added, err)
	}
	if added, err := s.AddDiscovered(ctx, "lever", "finch", t0); err != nil || !added {
		t.Errorf("new: added=%v err=%v", added, err)
	}
	if c, _ := findCompany(t, s, "lever", "finch"); c.Origin != "discovered" {
		t.Errorf("finch origin = %q", c.Origin)
	}
	if err := s.IgnoreCompany(ctx, "ashby", "x"); err != nil {
		t.Fatal(err)
	}
	if c, ok := findCompany(t, s, "ashby", "x"); !ok || !c.Ignored || c.Origin != "discovered" || c.AddedAt.IsZero() {
		t.Errorf("ignored row = %+v %v", c, ok)
	}
	if added, err := s.AddDiscovered(ctx, "ashby", "x", t0); err != nil || added {
		t.Errorf("ignored: added=%v err=%v", added, err)
	}

	// Ignored flag and added_at survive a config sync.
	if err := s.IgnoreCompany(ctx, "greenhouse", "gitlab"); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncConfigCompanies(ctx, map[string][]string{"greenhouse": {"gitlab"}}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if c, _ := findCompany(t, s, "greenhouse", "gitlab"); !c.Ignored || !c.AddedAt.Equal(t0) {
		t.Errorf("sync reset ignored/added_at: %+v", c)
	}
	// A discovered row named in the config becomes config.
	if err := s.SyncConfigCompanies(ctx, map[string][]string{"lever": {"finch"}}, t0); err != nil {
		t.Fatal(err)
	}
	if c, _ := findCompany(t, s, "lever", "finch"); c.Origin != "config" {
		t.Errorf("finch origin = %q", c.Origin)
	}
	if _, ok := findCompany(t, s, "greenhouse", "gitlab"); ok {
		t.Error("gitlab should be deleted")
	}
	if _, ok := findCompany(t, s, "ashby", "x"); !ok {
		t.Error("discovered rows must survive sync")
	}
	if err := s.SyncConfigCompanies(ctx, map[string][]string{}, t0); err != nil {
		t.Fatal(err)
	}
	if _, ok := findCompany(t, s, "lever", "finch"); ok {
		t.Error("finch should be deleted by empty sync")
	}

	if _, err := s.AddDiscovered(ctx, "lever", "finch", t0); err != nil {
		t.Fatal(err)
	}
	t1 := t0.Add(time.Hour)
	if err := s.RecordCompanyPoll(ctx, "lever", "finch", t1, false, errors.New("boom")); err != nil {
		t.Fatal(err)
	}
	c, _ := findCompany(t, s, "lever", "finch")
	if c.LastError != "boom" || !c.LastErrorAt.Equal(t1) || !c.LastPolledAt.Equal(t1) || !c.LastRelevantAt.IsZero() {
		t.Errorf("after error = %+v", c)
	}
	t2 := t1.Add(time.Hour)
	if err := s.RecordCompanyPoll(ctx, "lever", "finch", t2, true, nil); err != nil {
		t.Fatal(err)
	}
	c, _ = findCompany(t, s, "lever", "finch")
	if c.LastError != "" || !c.LastRelevantAt.Equal(t2) || !c.LastPolledAt.Equal(t2) {
		t.Errorf("after success = %+v", c)
	}

	if err := s.RemoveCompany(ctx, "lever", "finch"); err != nil {
		t.Fatal(err)
	}
	if _, ok := findCompany(t, s, "lever", "finch"); ok {
		t.Error("finch not removed")
	}
}

func TestListCompaniesOrder(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if err := s.SyncConfigCompanies(ctx, map[string][]string{"lever": {"b", "a"}, "ashby": {"z"}}, t0); err != nil {
		t.Fatal(err)
	}
	cs, err := s.ListCompanies(ctx)
	if err != nil || len(cs) != 3 {
		t.Fatalf("cs = %+v %v", cs, err)
	}
	if cs[0].ATS != "ashby" || cs[1].Slug != "a" || cs[2].Slug != "b" {
		t.Errorf("order = %+v", cs)
	}
}

func TestSourceRuns(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	t1, t2 := t0, t0.Add(time.Hour)
	if err := s.RecordSourceRun(ctx, "remoteok", t1, 42, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordSourceRun(ctx, "arbeitnow", t1, 1, nil); err != nil {
		t.Fatal(err)
	}
	runs, err := s.SourceRuns(ctx)
	if err != nil || len(runs) != 2 || runs[0].Source != "arbeitnow" {
		t.Fatalf("runs = %+v %v", runs, err)
	}
	r := runs[1]
	if r.LastCount != 42 || !r.LastOKAt.Equal(t1) || !r.LastRunAt.Equal(t1) || !r.LastErrorAt.IsZero() {
		t.Errorf("ok run = %+v", r)
	}
	if err := s.RecordSourceRun(ctx, "remoteok", t2, 0, errors.New("503")); err != nil {
		t.Fatal(err)
	}
	runs, _ = s.SourceRuns(ctx)
	r = runs[1]
	if r.LastError != "503" || !r.LastErrorAt.Equal(t2) || !r.LastOKAt.Equal(t1) || !r.LastRunAt.Equal(t2) || r.LastCount != 0 {
		t.Errorf("error run = %+v", r)
	}
}
