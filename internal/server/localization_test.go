package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Rombond/push-relay/internal/config"
	"github.com/Rombond/push-relay/internal/localization"
)

func TestLocalizedAlertUsesItsAppCatalogAndValidatesPublicArguments(t *testing.T) {
	e := regEnv(t, config.Registration{DailyQuota: 20})
	catalog, err := localization.Parse([]byte(`{
	  "version": 2, "title": "Support Desk", "category": "inbox",
	  "messages": {"desk.push.new_ticket": {"de": "Ein neues Ticket.", "en": "A new ticket."}},
	  "androidKeys": {"desk.push.new_ticket": "push_new_ticket"},
	  "parameters": {"desk.push.new_ticket": [
	    {"name": "ticketNumber", "type": "integer", "min": 1, "max": 9999},
	    {"name": "queue", "type": "enum", "values": ["Support", "Sales"]}
	  ]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	e.s.Apps["tipsarr"].Localization = catalog
	digest := strings.Repeat("a", 64)
	e.s.Apps["tipsarr"].LocalizationSHA256 = digest
	registered, result := e.post(t, "/v1/register", "", regBody(inst1))
	if registered.StatusCode != http.StatusCreated {
		t.Fatalf("register: %d %v", registered.StatusCode, result)
	}
	key := result["key"].(string)
	alert := func() map[string]any {
		return map[string]any{
			"platform": "ios", "token": iosTok, "event": "desk.push.new_ticket", "id": "42",
			"catalogVersion": 2, "catalogSha256": digest,
			"parameters": map[string]any{"queue": "Support", "ticketNumber": 42},
		}
	}

	cases := map[string]map[string]any{
		"unknown event":              {"event": "another-app.push.message"},
		"other app":                  {"app": "other"},
		"unversioned request":        {"catalogVersion": nil},
		"wrong version":              {"catalogVersion": 1},
		"missing digest":             {"catalogSha256": ""},
		"same version, wrong digest": {"catalogSha256": strings.Repeat("b", 64)},
		"missing argument":           {"parameters": map[string]any{"ticketNumber": 42}},
		"extra argument":             {"parameters": map[string]any{"ticketNumber": 42, "queue": "Support", "subject": "x"}},
		"wrong number type":          {"parameters": map[string]any{"ticketNumber": "42", "queue": "Support"}},
		"out of range":               {"parameters": map[string]any{"ticketNumber": 10000, "queue": "Support"}},
		"unapproved text":            {"parameters": map[string]any{"ticketNumber": 42, "queue": "arbitrary text"}},
		"raw body":                   {"body": "Override"},
		"forced language":            {"lang": "fr"},
		"silent arguments":           {"background": true},
	}
	for name, replacements := range cases {
		t.Run(name, func(t *testing.T) {
			request := alert()
			for field, value := range replacements {
				request[field] = value
			}
			resp, _ := e.post(t, "/v1/push", key, request)
			want := http.StatusBadRequest
			if name == "other app" {
				want = http.StatusForbidden
			}
			if resp.StatusCode != want {
				t.Fatalf("unexpected status %d, want %d", resp.StatusCode, want)
			}
		})
	}
	if len(e.ios.got) != 0 {
		t.Fatal("invalid request reached the provider")
	}
	for _, platform := range []struct {
		name, token, bodyKey string
		sender               *fakeSender
	}{
		{"ios", iosTok, "desk.push.new_ticket", e.ios},
		{"android", andTok, "push_new_ticket", e.andr},
	} {
		request := alert()
		request["platform"], request["token"] = platform.name, platform.token
		resp, _ := e.post(t, "/v1/push", key, request)
		if resp.StatusCode != http.StatusOK || len(platform.sender.got) != 1 {
			t.Fatalf("%s: status %d, sends %d", platform.name, resp.StatusCode, len(platform.sender.got))
		}
		m := platform.sender.got[0]
		if m.BodyKey != platform.bodyKey || m.Body != "" || m.Title != "Support Desk" ||
			m.Category != "inbox" || !slices.Equal(m.BodyArgs, []string{"42", "Support"}) {
			t.Fatalf("%s: unexpected localized message %+v", platform.name, m)
		}
	}

	if resp, _ := e.post(t, "/v1/push", key, good()); resp.StatusCode != http.StatusOK ||
		len(e.ios.got) != 2 || e.ios.got[1].Title != "Demande approuvée" {
		t.Fatal("legacy template did not keep its original behavior")
	}
}

func TestPinnedCatalogRollover(t *testing.T) {
	e := regEnv(t, config.Registration{DailyQuota: 20})
	oldCatalog, err := localization.Parse([]byte(`{"version":1,"title":"Old label","messages":{"desk.push.new_ticket":{"en":"New ticket"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	newCatalog, err := localization.Parse([]byte(`{"version":2,"title":"New label","messages":{"desk.push.new_ticket":{"en":"New ticket"},"desk.push.additional":{"en":"Additional"}},"androidKeys":{"desk.push.new_ticket":"push_new_ticket","desk.push.additional":"push_additional"}}`))
	if err != nil {
		t.Fatal(err)
	}
	oldDigest, newDigest := strings.Repeat("a", 64), strings.Repeat("b", 64)
	app := e.s.Apps["tipsarr"]
	app.Localization, app.LocalizationSHA256 = newCatalog, newDigest
	app.CompatibleCatalogs = map[string]*localization.Catalog{oldDigest: oldCatalog}
	registered, result := e.post(t, "/v1/register", "", regBody(inst1))
	if registered.StatusCode != http.StatusCreated {
		t.Fatalf("register: %d", registered.StatusCode)
	}
	key := result["key"].(string)
	for _, c := range []struct {
		platform, token, digest, event string
		version, status                int
	}{
		{"ios", iosTok, oldDigest, "desk.push.new_ticket", 1, http.StatusOK},
		{"android", andTok, newDigest, "desk.push.new_ticket", 2, http.StatusOK},
		{"ios", iosTok, oldDigest, "desk.push.additional", 1, http.StatusBadRequest},
		{"ios", iosTok, oldDigest, "desk.push.new_ticket", 2, http.StatusBadRequest},
		{"ios", iosTok, strings.Repeat("c", 64), "desk.push.new_ticket", 1, http.StatusBadRequest},
	} {
		resp, _ := e.post(t, "/v1/push", key, map[string]any{"platform": c.platform, "token": c.token, "event": c.event, "id": "42", "catalogVersion": c.version, "catalogSha256": c.digest})
		if resp.StatusCode != c.status {
			t.Fatalf("%+v: status %d", c, resp.StatusCode)
		}
	}
	if len(e.ios.got) != 1 || e.ios.got[0].Title != "Old label" || len(e.andr.got) != 1 || e.andr.got[0].Title != "New label" || e.andr.got[0].BodyKey != "push_new_ticket" {
		t.Fatal("catalog selection must be exact and isolated")
	}
}
