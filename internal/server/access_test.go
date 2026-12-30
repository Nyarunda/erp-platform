package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

// browser keeps the session cookie between requests.
type browser struct {
	t       *testing.T
	server  http.Handler
	cookie  *http.Cookie
	headers map[string]string
	urls    testdb.URLs
	users   *access.Service
}

func (b *browser) send(method, address string, in, out any) int {
	b.t.Helper()
	text, err := json.Marshal(in)
	if err != nil {
		b.t.Fatal(err)
	}
	r := httptest.NewRequest(method, address, strings.NewReader(string(text)))
	r.Header.Set("Content-Type", "application/json")
	for name, value := range b.headers {
		r.Header.Set(name, value)
	}
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.server.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		b.cookie = c
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			b.t.Fatalf("%s %s: %d %s", method, address, w.Code, w.Body)
		}
	}
	return w.Code
}

// start returns a server and the set-up link of a new organisation's administrator.
func start(t *testing.T) (*browser, string) {
	t.Helper()
	b, link, _ := startSystem(t)
	return b, link
}

func startSystem(t *testing.T) (*browser, string, testdb.URLs) {
	t.Helper()
	urls := testdb.NewSystem(t)
	users, err := access.New(testdb.OpenSystem(t, urls), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, server: New(fakeDatabase{working}, users, fstest.MapFS{}), urls: urls, users: users}
	return b, b.organisation("alpha"), urls
}

// organisation creates one and returns the set-up link of its administrator.
func (b *browser) organisation(code string) string {
	b.t.Helper()
	link, err := access.CreateTenant(context.Background(), b.urls.Owner, code, "Organisation "+code, "Admin", "admin@"+code+".example")
	if err != nil {
		b.t.Fatal(err)
	}
	return link
}

// code plays the part of an authenticator app.
func code(t *testing.T, secret string) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, time.Now().Unix()/30)
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1_000_000)
}

func (b *browser) setUp(link string) {
	b.t.Helper()
	var setup access.Setup
	if status := b.send("POST", "/api/set-up", map[string]string{"token": link}, &setup); status != 200 {
		b.t.Fatalf("open the link: %d", status)
	}
	in := map[string]string{"token": link, "password": "maize teapot violin", "code": code(b.t, setup.Secret)}
	if status := b.send("POST", "/api/set-up/finish", in, nil); status != 204 {
		b.t.Fatalf("finish the set-up: %d", status)
	}
}

func TestWholeFlowOverHTTP(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	c := admin.cookie
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Name != "__Host-session" {
		t.Errorf("the session cookie is not protected: %v", c)
	}

	if status := admin.send("POST", "/api/companies", access.Company{Code: "ONE", Name: "One", Currency: "KES"}, nil); status != 204 {
		t.Errorf("add a company: %d", status)
	}
	var companies []access.Company
	admin.send("GET", "/api/companies", nil, &companies)
	if len(companies) != 1 {
		t.Fatalf("got companies %v", companies)
	}
	admin.send("POST", "/api/roles", access.Role{Name: "Staff"}, nil)
	var roles []access.Role
	admin.send("GET", "/api/roles", nil, &roles)
	staff := roles[len(roles)-1]
	var added setupLink
	status := admin.send("POST", "/api/users", access.User{Name: "Jane", Email: "jane@alpha.example",
		Roles: []access.Assignment{{RoleID: staff.ID, CompanyID: &companies[0].ID}}}, &added)
	if status != 200 {
		t.Fatalf("add a user: %d", status)
	}

	jane := &browser{t: t, server: admin.server}
	jane.setUp(added.Token)
	var me access.Me
	if status := jane.send("GET", "/api/me", nil, &me); status != 200 || me.Name != "Jane" || len(me.Permissions) != 0 || len(me.Companies) != 1 {
		t.Errorf("got %d %+v", status, me)
	}
	if status := jane.send("POST", "/api/sign-out", nil, nil); status != 204 || jane.cookie.MaxAge >= 0 {
		t.Errorf("sign out: %d, cookie %v", status, jane.cookie)
	}
}

// protected is every address that needs a session. TestEveryAddressIsListed keeps it complete.
var protected = map[string]bool{ // true: any signed-in user may use it
	"GET /api/me": true, "GET /api/companies": true,
	"POST /api/companies": false, "PUT /api/companies/1": false,
	"GET /api/roles": false, "POST /api/roles": false, "PUT /api/roles/1": false, "DELETE /api/roles/1": false,
	"GET /api/users": false, "POST /api/users": false, "PUT /api/users/1": false, "POST /api/users/1/reset": false,
	"GET /api/activity": false,

	"GET /api/categories": false, "POST /api/categories": false, "PUT /api/categories/1": false, "DELETE /api/categories/1": false,
	"GET /api/companies/1/accounts": false, "POST /api/companies/1/accounts": false,
	"PUT /api/companies/1/accounts/1": false, "DELETE /api/companies/1/accounts/1": false,
	"GET /api/dimensions": false, "POST /api/dimensions": false, "PUT /api/dimensions/1": false, "DELETE /api/dimensions/1": false,
	"POST /api/dimension-values": false, "PUT /api/dimension-values/1": false, "DELETE /api/dimension-values/1": false,
	"GET /api/dimension-combinations": false, "POST /api/dimension-combinations": false, "DELETE /api/dimension-combinations/1": false,
	"GET /api/companies/1/years": false, "POST /api/companies/1/years": false, "DELETE /api/companies/1/years/1": false,
	"PUT /api/companies/1/periods/1": false, "POST /api/companies/1/periods/1/reopen": false,

	"GET /api/companies/1/posting-rules": false, "PUT /api/companies/1/posting-rules": false, "POST /api/companies/1/dimension-rules": false,
	"PUT /api/companies/1/dimension-rules/1": false, "DELETE /api/companies/1/dimension-rules/1": false,
	"GET /api/companies/1/journals": false, "GET /api/companies/1/journals/1": false,
	"POST /api/companies/1/journals": false, "POST /api/companies/1/journals/1/reverse": false,
	"GET /api/companies/1/journal-drafts": false, "POST /api/companies/1/journal-drafts": false,
	"PUT /api/companies/1/journal-drafts/1": false, "DELETE /api/companies/1/journal-drafts/1": false,
	"POST /api/companies/1/journal-drafts/1/post": false, "POST /api/companies/1/journal-drafts/1/send": false,
	"GET /api/companies/1/journal-approval": false,
	"GET /api/companies/1/journal-batches":  false, "POST /api/companies/1/journal-batches": false,
	"PUT /api/companies/1/journal-batches/1": false, "DELETE /api/companies/1/journal-batches/1": false,
	"GET /api/companies/1/journal-reference": false,
	"GET /api/companies/1/journal-templates": false, "POST /api/companies/1/journal-templates": false,
	"PUT /api/companies/1/journal-templates/1": false, "DELETE /api/companies/1/journal-templates/1": false,

	"GET /api/companies/1/sub-accounts": false, "GET /api/companies/1/sub-balances": false, "POST /api/companies/1/sub-accounts": false,
	"PUT /api/companies/1/sub-accounts/1": false, "DELETE /api/companies/1/sub-accounts/1": false,
	"POST /api/companies/1/posting-groups": false, "PUT /api/companies/1/posting-groups/1": false, "DELETE /api/companies/1/posting-groups/1": false,

	"GET /api/item-setup": false, "POST /api/tax-groups": false, "PUT /api/tax-groups/1": false, "DELETE /api/tax-groups/1": false,
	"POST /api/item-categories": false, "PUT /api/item-categories/1": false, "DELETE /api/item-categories/1": false,
	"GET /api/companies/1/tax": false, "PUT /api/companies/1/tax": false,
	"POST /api/companies/1/tax-codes": false, "PUT /api/companies/1/tax-codes/1": false, "DELETE /api/companies/1/tax-codes/1": false,
	"POST /api/companies/1/tax-rules": false, "PUT /api/companies/1/tax-rules/1": false, "DELETE /api/companies/1/tax-rules/1": false,
	"GET /api/companies/1/account-rules": false, "POST /api/companies/1/account-rules": false,
	"PUT /api/companies/1/account-rules/1": false, "DELETE /api/companies/1/account-rules/1": false, "POST /api/companies/1/try-rules": false,

	"GET /api/companies/1/trial-balance": false, "GET /api/companies/1/ledger": false,

	"GET /api/reports": false, "POST /api/reports": false, "GET /api/reports/1": false, "PUT /api/reports/1": false,
	"POST /api/reports/1/use": false, "POST /api/reports/1/retire": false, "DELETE /api/reports/1/draft": false,
	"GET /api/companies/1/statement": false,

	"GET /api/approval-setup": false, "POST /api/approval-flows": false, "PUT /api/approval-flows/1": false, "DELETE /api/approval-flows/1": false,
	"PUT /api/approval-order": false, "PUT /api/approval-managers": false, "POST /api/approvals/1/approvers": false,
}

// personal is every address that any signed-in user may call, but that finds nothing for a user
// without requests. The approval tests check who may use them.
var personal = []string{
	"GET /api/approvals", "GET /api/approvals/1", "POST /api/approvals/1/approve", "POST /api/approvals/1/reject", "POST /api/approvals/1/pass", "POST /api/approvals/1/withdraw",
	"GET /api/substitutes", "POST /api/substitutes", "DELETE /api/substitutes/1", "GET /api/colleagues",
	"GET /api/notifications", "GET /api/notifications/unread", "POST /api/notifications/read",
}

// open is every address that works without a session.
var open = []string{"POST /api/sign-in", "POST /api/sign-out", "POST /api/set-up", "POST /api/set-up/finish"}

func TestEveryAddressIsListed(t *testing.T) {
	var source []byte
	for _, name := range []string{"access.go", "finance.go", "journals.go", "ledger.go", "reports.go", "subaccounts.go", "policies.go", "approvals.go"} {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		source = append(source, text...)
	}
	found := regexp.MustCompile(`mux\.HandleFunc\("([^"]+)"`).FindAllSubmatch(source, -1)
	for _, match := range found {
		address := strings.NewReplacer("{id}", "1", "{company}", "1", "{batch}", "1").Replace(string(match[1]))
		if _, ok := protected[address]; !ok && !slices.Contains(open, address) && !slices.Contains(personal, address) {
			t.Errorf("%s is not in the list, so nothing tests who may use it", address)
		}
	}
	if all := len(protected) + len(personal) + len(open); len(found) != all {
		t.Errorf("the server has %d addresses, the lists have %d", len(found), all)
	}
}

func TestEveryAddressChecksAccess(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	var added setupLink
	admin.send("POST", "/api/users", access.User{Name: "Jane", Email: "jane@alpha.example"}, &added)
	jane := &browser{t: t, server: admin.server}
	jane.setUp(added.Token)
	stranger := &browser{t: t, server: admin.server}
	forged := &browser{t: t, server: admin.server, cookie: &http.Cookie{Name: sessionCookie, Value: "1.FORGED"}}

	for address, anyone := range protected {
		method, path, _ := strings.Cut(address, " ")
		for name, b := range map[string]*browser{"stranger": stranger, "forged session": forged} {
			if status := b.send(method, path, struct{}{}, nil); status != 401 {
				t.Errorf("%s as %s: got %d, want 401", address, name, status)
			}
		}
		want := 403
		if anyone {
			want = 200
		}
		if status := jane.send(method, path, struct{}{}, nil); status != want {
			t.Errorf("%s without a role: got %d, want %d", address, status, want)
		}
	}
}

func TestPersonalAddressesNeedASession(t *testing.T) {
	b, _ := start(t)
	for _, address := range personal {
		method, path, _ := strings.Cut(address, " ")
		if status := b.send(method, path, struct{}{}, nil); status != 401 {
			t.Errorf("%s: got %d, want 401", address, status)
		}
	}
}

func TestOtherWebsitesAreRefused(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	admin.headers = map[string]string{"Sec-Fetch-Site": "cross-site"}
	if status := admin.send("POST", "/api/roles", access.Role{Name: "X"}, nil); status != 403 {
		t.Errorf("got %d, want 403", status)
	}
	admin.headers = map[string]string{"Content-Type": "text/plain"}
	if status := admin.send("POST", "/api/roles", access.Role{Name: "X"}, nil); status != 422 {
		t.Errorf("a form instead of JSON: got %d, want 422", status)
	}
}

func TestAddressLimit(t *testing.T) {
	b, _ := start(t)
	in := map[string]string{"token": "1.WRONG"}
	for range maxWrong {
		if status := b.send("POST", "/api/set-up", in, nil); status != 404 {
			t.Fatalf("got %d, want 404", status)
		}
	}
	if status := b.send("POST", "/api/set-up", in, nil); status != 429 {
		t.Errorf("got %d, want 429", status)
	}
}

func TestAddressLimitCounts(t *testing.T) {
	now := time.Now()
	l := newLimit(maxWrong, wrongPeriod)
	l.now = func() time.Time { return now }
	for range 3 * maxWrong { // right details never use up the limit
		if !l.start("a") {
			t.Fatal("stopped after right details")
		}
		l.succeeded("a")
	}
	for range maxWrong {
		l.start("a")
	}
	if l.start("a") {
		t.Error("not stopped after the limit")
	}
	if !l.start("b") {
		t.Error("another address was stopped")
	}
	now = now.Add(wrongPeriod + time.Second)
	if !l.start("a") {
		t.Error("still stopped in the next period")
	}
}

func TestClientBehindIsTold(t *testing.T) {
	b, link, urls := startSystem(t)
	conn, err := pgx.Connect(context.Background(), testdb.ClientOf(t, urls, "alpha").Admin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(context.Background(), "DELETE FROM goose_db_version WHERE version_id > 1"); err != nil {
		t.Fatal(err)
	}
	var answer struct{ Error string }
	in := access.SignInDetails{Organisation: "alpha", Email: "admin@alpha.example", Password: "x", Code: "1"}
	if status := b.send("POST", "/api/sign-in", in, &answer); status != 503 || !strings.Contains(answer.Error, "being updated") {
		t.Errorf("signing in: got %d %q", status, answer.Error)
	}
	if status := b.send("POST", "/api/set-up", map[string]string{"token": link}, &answer); status != 503 {
		t.Errorf("opening the link: got %d %q", status, answer.Error)
	}
}
