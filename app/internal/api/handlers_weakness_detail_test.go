package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"postmortem/internal/auth"
	"postmortem/internal/model"
	"postmortem/internal/store"
)

func TestParseConceptDetailFilters(t *testing.T) {
	window, result, phase, err := parseConceptDetailFilters("", "", "")
	if err != nil || window != "90d" || result != "all" || phase != "all" {
		t.Fatalf("defaults = (%q,%q,%q,%v), want (90d,all,all,nil)", window, result, phase, err)
	}
	window, result, phase, err = parseConceptDetailFilters("30d", "loss", "endgame")
	if err != nil || window != "30d" || result != "loss" || phase != "endgame" {
		t.Fatalf("valid filters were not preserved: (%q,%q,%q,%v)", window, result, phase, err)
	}
	for _, invalid := range [][3]string{{"7d", "all", "all"}, {"90d", "resigned", "all"}, {"90d", "all", "late"}} {
		if _, _, _, err := parseConceptDetailFilters(invalid[0], invalid[1], invalid[2]); err == nil {
			t.Errorf("parseConceptDetailFilters%v returned no error", invalid)
		}
	}
}

func TestConceptPaginationBoundaries(t *testing.T) {
	if limit, offset := conceptPagination("", ""); limit != 12 || offset != 0 {
		t.Fatalf("default pagination = (%d,%d), want (12,0)", limit, offset)
	}
	if limit, offset := conceptPagination("100", "24"); limit != 100 || offset != 24 {
		t.Fatalf("valid pagination = (%d,%d), want (100,24)", limit, offset)
	}
	if limit, offset := conceptPagination("101", "-10"); limit != 12 || offset != 0 {
		t.Fatalf("out-of-range pagination = (%d,%d), want (12,0)", limit, offset)
	}
	if limit, offset := conceptPagination("12", "999"); limit != 12 || offset != 999 {
		t.Fatalf("offset past the result set was clamped: (%d,%d)", limit, offset)
	}
}

func TestUnknownConceptSlugReturns404(t *testing.T) {
	ctx := chi.NewRouteContext()
	ctx.URLParams.Add("concept", "not-a-concept")
	req := httptest.NewRequest(http.MethodGet, "/api/weaknesses/not-a-concept", nil)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, ctx))
	req = req.WithContext(auth.WithUser(req.Context(), &model.User{ID: "u1"}))
	response := httptest.NewRecorder()
	(&Handler{}).weaknessConceptDetail(response, req)
	if response.Code != http.StatusNotFound {
		t.Fatalf("unknown concept status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestConceptDetailMembershipUsesOnlyPrimaryTag(t *testing.T) {
	fork, _ := weaknessConceptBySlug("fork")
	items := []store.WeaknessProfileMoment{
		{PrimaryTag: "fork", Tags: []string{"fork", "missed mate"}},
		{PrimaryTag: "missed mate", Tags: []string{"missed mate", "fork"}},
	}
	got := filterPrimaryConceptMoments(items, fork)
	if len(got) != 1 || got[0].PrimaryTag != "fork" {
		t.Fatalf("primary-tag membership returned %#v, want only the fork primary moment", got)
	}
}
