package access

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/database"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

const goodPassword = "maize teapot violin"

var ctx = context.Background()

// world is a server with its own database. Its clock moves only when a test moves it.
type world struct {
	t     *testing.T
	s     *Service
	urls  testdb.URLs // the directory
	owner *database.Clients
	admin *pgx.Conn // the first organisation's database
	clock time.Time
}

// person can sign in: the test plays the part of their authenticator app.
type person struct {
	w                   *world
	organisation, email string
	secret              []byte
	token               string // the current session
}

func newWorld(t *testing.T) *world {
	t.Helper()
	t.Parallel() // each world has its own databases
	urls := testdb.NewSystem(t)
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	w := &world{t: t, urls: urls, clock: time.Now()}
	var err error
	if w.s, err = New(testdb.OpenSystem(t, urls), key); err != nil {
		t.Fatal(err)
	}
	w.s.now = func() time.Time { return w.clock }
	if w.owner, err = database.OpenClientsAsOwner(ctx, urls.Owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.owner.Close)
	return w
}

// create makes an organisation with its database and returns the administrator's link.
func (w *world) create(code string) string {
	w.t.Helper()
	link, err := CreateTenant(ctx, w.urls.Owner, code, "Organisation "+code, "First Admin", "admin@"+code+".example")
	if err != nil {
		w.t.Fatal(err)
	}
	if w.admin == nil {
		w.admin = w.adminOf(code)
	}
	return link
}

// adminOf connects to an organisation's database as a superuser, who sees every row.
func (w *world) adminOf(code string) *pgx.Conn {
	w.t.Helper()
	conn, err := pgx.Connect(ctx, testdb.ClientOf(w.t, w.urls, code).Admin)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { _ = conn.Close(ctx) })
	return conn
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx, sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

// organisation creates a tenant and returns its signed-in administrator.
func (w *world) organisation(code string) *person {
	w.t.Helper()
	return w.setUp(w.create(code))
}

func (w *world) setUp(link string) *person {
	w.t.Helper()
	setup, err := w.s.StartSetup(ctx, link)
	if err != nil {
		w.t.Fatal(err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(setup.Secret)
	if err != nil {
		w.t.Fatal(err)
	}
	p := &person{w: w, organisation: setup.OrganisationCode, email: setup.Email, secret: secret}
	if p.token, err = w.s.FinishSetup(ctx, link, goodPassword, p.code()); err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (p *person) code() string { return codeAt(p.secret, p.w.clock.Unix()/codeSeconds) }

func (p *person) details() SignInDetails {
	return SignInDetails{p.organisation, p.email, goodPassword, p.code()}
}

// signIn waits for a new code first.
func (p *person) signIn() error {
	p.w.clock = p.w.clock.Add(codeSeconds * time.Second)
	token, err := p.w.s.SignIn(ctx, p.details())
	if err == nil {
		p.token = token
	}
	return err
}

func (p *person) do(need Need, work func(*Session) error) error {
	return p.w.s.InSession(ctx, p.token, need, work)
}

// must runs work that has to succeed.
func (p *person) must(work func(*Session) error) {
	p.w.t.Helper()
	if err := p.do(Need{ChangesSetup: true}, work); err != nil {
		p.w.t.Fatal(err)
	}
}

func (p *person) id() (id int32) {
	p.w.t.Helper()
	p.must(func(s *Session) error { id = s.user.UserID; return nil })
	return id
}

func (p *person) company(code string) (id int32) {
	p.w.t.Helper()
	p.must(func(s *Session) error {
		return s.AddCompany(Company{Code: code, Name: "Company " + code, Currency: "KES"})
	})
	p.must(func(s *Session) error {
		list, err := s.Companies()
		id = list[slices.IndexFunc(list, func(c Company) bool { return c.Code == code })].ID
		return err
	})
	return id
}

func (p *person) role(name string, permissions ...Permission) (id int32) {
	p.w.t.Helper()
	names := []string{}
	for _, one := range permissions {
		names = append(names, string(one))
	}
	if name != "Administrator" {
		p.must(func(s *Session) error { return s.AddRole(Role{Name: name, Permissions: names}) })
	}
	p.must(func(s *Session) error {
		list, err := s.Roles()
		id = list[slices.IndexFunc(list, func(r Role) bool { return r.Name == name })].ID
		return err
	})
	return id
}

// colleague adds a user with the roles, who then sets up and signs in.
func (p *person) colleague(name string, roles ...Assignment) *person {
	p.w.t.Helper()
	link := ""
	p.must(func(s *Session) (err error) {
		link, err = s.AddUser(User{Name: name, Email: name + "@" + p.organisation + ".example", Roles: roles})
		return err
	})
	return p.w.setUp(link)
}

// branches adds the dimension Branch with a region, two branches in it and one outside, straight
// into the database. The finance module, which manages them, is tested with the server.
func (p *person) branches() map[string]int32 {
	p.w.t.Helper()
	admin := p.w.adminOf(p.organisation)
	exec := func(sql string) {
		p.w.t.Helper()
		if _, err := admin.Exec(ctx, sql); err != nil {
			p.w.t.Fatal(err)
		}
	}
	exec(`WITH dimension AS (INSERT INTO dimensions (tenant_id, code, name)
			SELECT tenant_id, 'BRANCH', 'Branch' FROM tenants RETURNING *)
		INSERT INTO dimension_values (tenant_id, dimension_id, code, name, is_group)
			SELECT tenant_id, dimension_id, v, v, v = 'COAST' FROM dimension, unnest(ARRAY['COAST', 'MSA', 'MLD', 'NBO']) v`)
	exec(`UPDATE dimension_values v SET parent_id = r.value_id FROM dimension_values r
		WHERE r.dimension_id = v.dimension_id AND r.code = 'COAST' AND v.code IN ('MSA', 'MLD')`)
	rows, err := admin.Query(ctx, "SELECT code, value_id FROM dimension_values")
	if err != nil {
		p.w.t.Fatal(err)
	}
	ids := map[string]int32{}
	var code string
	var id int32
	if _, err := pgx.ForEachRow(rows, []any{&code, &id}, func() error { ids[code] = id; return nil }); err != nil {
		p.w.t.Fatal(err)
	}
	return ids
}

// fillApprovals puts a row in every table for approvals.
const fillApprovals = `;
	INSERT INTO approval_flows (tenant_id, kind, name, place, is_active, allow_own) SELECT tenant_id, 'x', 'X', 1, true, false FROM tenants;
	INSERT INTO approval_steps (tenant_id, flow_id, step_no, name, needed) SELECT tenant_id, flow_id, 1, 'X', 1 FROM approval_flows;
	INSERT INTO approval_step_approvers (tenant_id, flow_id, step_no, after_days) SELECT tenant_id, flow_id, 1, 0 FROM approval_flows;
	INSERT INTO user_managers SELECT tenant_id, min(user_id), max(user_id) FROM users GROUP BY tenant_id;
	INSERT INTO substitutes (tenant_id, user_id, substitute_id, starts_at, ends_at) SELECT tenant_id, user_id, manager_id, now(), now() + interval '1 day' FROM user_managers;
	INSERT INTO approval_requests (tenant_id, kind, company_id, document_id, title, amount, currency, places, picture, content_hash, note, flow_name, allow_own, sender_id, prepared_by)
	  SELECT tenant_id, 'x', company_id, '1', 'X', 1, 'KES', '[]', '{}', '', '', 'X', false, user_id, '{}' FROM companies JOIN user_managers USING (tenant_id);
	INSERT INTO approval_request_steps SELECT tenant_id, request_id, 1, 'X', 1 FROM approval_requests;
	INSERT INTO approval_request_approvers (tenant_id, request_id, step_no, user_id, after_days) SELECT tenant_id, request_id, 1, sender_id, 0 FROM approval_requests;
	INSERT INTO approval_answers (tenant_id, request_id, step_no, user_id, is_approval, comment) SELECT tenant_id, request_id, 1, sender_id, true, '' FROM approval_requests;
	INSERT INTO approval_passes (tenant_id, request_id, step_no, user_id, to_user_id, reason) SELECT tenant_id, request_id, 1, user_id, manager_id, 'x' FROM approval_requests JOIN user_managers USING (tenant_id);
	INSERT INTO notifications (tenant_id, user_id, subject, title, detail, link) SELECT tenant_id, user_id, 'x', 'X', '', '/x' FROM users`

// fillFinance puts a row in every finance table.
func (p *person) fillFinance(value int32) {
	p.w.t.Helper()
	_, err := p.w.adminOf(p.organisation).Exec(ctx, `
		INSERT INTO account_categories (tenant_id, code, name, kind) SELECT tenant_id, 'CASH', 'Cash', 'asset' FROM tenants;
		INSERT INTO accounts (tenant_id, company_id, code, name, is_group, category_id, kind, account_type)
		  SELECT tenant_id, company_id, '1000', 'Bank', false, category_id, kind, 'bank' FROM companies JOIN account_categories USING (tenant_id);
		INSERT INTO accounts (tenant_id, company_id, code, name, is_group, category_id, kind, account_type)
		  SELECT tenant_id, company_id, '1100', 'Debtors', false, category_id, kind, 'receivable' FROM companies JOIN account_categories USING (tenant_id);
		INSERT INTO posting_groups (tenant_id, company_id, sub_type, name, account_id, account_type)
		  SELECT tenant_id, company_id, 'customer', 'Shops', account_id, account_type FROM accounts WHERE code = '1100';
		INSERT INTO sub_accounts (tenant_id, company_id, sub_type, group_id, code, name) SELECT tenant_id, company_id, sub_type, group_id, 'C1', 'Shop' FROM posting_groups;
		INSERT INTO dimension_companies SELECT tenant_id, dimension_id, company_id FROM dimensions JOIN companies USING (tenant_id);
		INSERT INTO dimension_rules (tenant_id, company_id, dimension_id, rule) SELECT tenant_id, company_id, dimension_id, 'optional' FROM dimension_companies;
		INSERT INTO dimensions (tenant_id, code, name) SELECT DISTINCT tenant_id, 'OTHER', 'Other' FROM dimensions;
		INSERT INTO dimension_combinations (tenant_id, first_dimension_id, second_dimension_id)
		  SELECT tenant_id, min(dimension_id), max(dimension_id) FROM dimensions GROUP BY tenant_id;
		INSERT INTO balancing_dimensions (tenant_id, company_id, dimension_id, clearing_account_id)
		  SELECT tenant_id, company_id, dimension_id, account_id FROM dimensions d JOIN accounts a USING (tenant_id) WHERE d.code = 'BRANCH' AND a.code = '1000';
		INSERT INTO journal_limits SELECT tenant_id, company_id, 1000 FROM companies;
		INSERT INTO date_limits SELECT tenant_id, company_id, 'UTC' FROM companies;
		INSERT INTO journal_drafts (tenant_id, company_id, content, created_by, saved_by)
		  SELECT tenant_id, company_id, '{}', user_id, user_id FROM companies JOIN users USING (tenant_id);
		INSERT INTO journal_batches (tenant_id, company_id, name, created_by) SELECT tenant_id, company_id, 'Batch', min(user_id) FROM companies JOIN users USING (tenant_id) GROUP BY 1, 2;
		INSERT INTO journal_templates (tenant_id, company_id, name, content) SELECT tenant_id, company_id, 'Rent', '{}' FROM companies;
		INSERT INTO tax_codes (tenant_id, company_id, code, name, kind) SELECT tenant_id, company_id, 'EXEMPT', 'Exempt', 'exempt' FROM companies;
		INSERT INTO tax_rates SELECT tenant_id, company_id, tax_code_id, '2020-01-01', 0, 0 FROM tax_codes;
		INSERT INTO tax_settings SELECT tenant_id, company_id, 'line' FROM companies;
		INSERT INTO tax_groups (tenant_id, kind, code, name) SELECT tenant_id, 'item', 'FOOD', 'Food' FROM tenants;
		INSERT INTO item_categories (tenant_id, code, name, tax_group_id) SELECT tenant_id, 'BREAD', 'Bread', tax_group_id FROM tax_groups;
		INSERT INTO tax_rules (tenant_id, company_id, side, tax_code_id) SELECT tenant_id, company_id, 'sales', tax_code_id FROM tax_codes;
		INSERT INTO account_rules (tenant_id, company_id, role, account_id) SELECT tenant_id, company_id, 'income', account_id FROM accounts WHERE code = '1000';
		INSERT INTO reports (tenant_id, name, statement) SELECT tenant_id, 'Own', 'income' FROM tenants;
		INSERT INTO report_versions (tenant_id, report_id, version, layout) SELECT tenant_id, report_id, 1, '{}' FROM reports WHERE name = 'Own';
		INSERT INTO report_categories SELECT v.tenant_id, v.report_id, 1, c.category_id
		  FROM report_versions v JOIN account_categories c USING (tenant_id) WHERE v.status = 'draft'`+fillApprovals)
	if err != nil {
		p.w.t.Fatal(err)
	}
	tenantID, _, _ := readToken(p.token)
	err = p.w.s.db.InTenant(ctx, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT get_dimension_set($1)", []int32{value}); err != nil {
			return err
		}
		for _, sql := range []string{
			"SELECT add_fiscal_year(company_id, '2026-07-01', 12) FROM companies",
			"SELECT set_period_status(company_id, period_id, 'open', '') FROM periods WHERE starts = '2026-07-01'",
			`SELECT post_batch(company_id, NULL, 'key', '2026-07-01', 'normal', 'journal', NULL, '', 'Fill', jsonb_build_array(
				jsonb_build_object('account', account_id, 'amount', '1', 'values', jsonb_build_array(value_id), 'taxes', jsonb_build_array(
					jsonb_build_object('code', tax_code_id, 'direction', 'input', 'base', '1', 'amount', '0', 'notRecoverable', '0'))),
				jsonb_build_object('account', account_id, 'amount', '-1', 'values', jsonb_build_array(value_id))))
				FROM accounts a JOIN tax_codes USING (tenant_id, company_id), dimension_values WHERE a.code = '1000' AND value_id = ` + fmt.Sprint(value),
		} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return fmt.Errorf("%s: %w", sql, err)
			}
		}
		return nil
	})
	if err != nil {
		p.w.t.Fatal(err)
	}
}

func wantRefusal(t *testing.T, err error, reason Reason, text string) {
	t.Helper()
	refusal, ok := errors.AsType[*Refusal](err)
	if !ok || refusal.Reason != reason || !strings.Contains(refusal.Message, text) {
		t.Helper()
		t.Errorf("got %v, want reason %d with %q", err, reason, text)
	}
}

func TestCodesFollowTheStandard(t *testing.T) {
	// RFC 6238, appendix B, shortened to six digits.
	for seconds, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := codeAt([]byte("12345678901234567890"), seconds/codeSeconds); got != want {
			t.Errorf("at %d: got %s, want %s", seconds, got, want)
		}
	}
}

func TestSignIn(t *testing.T) {
	w := newWorld(t)
	p := w.organisation("alpha")
	if err := p.signIn(); err != nil {
		t.Fatal(err)
	}
	p.must(func(s *Session) error {
		me, err := s.Me()
		if me.Organisation != "Organisation alpha" || me.Email != "admin@alpha.example" || len(me.Permissions) != len(permissions) {
			t.Errorf("got %+v", me)
		}
		return err
	})
}

func TestWrongDetailsGiveOneAnswer(t *testing.T) {
	w := newWorld(t)
	p := w.organisation("alpha")
	w.organisation("beta")
	w.clock = w.clock.Add(time.Minute)
	for name, change := range map[string]func(*SignInDetails){
		"organisation":                func(d *SignInDetails) { d.Organisation = "nobody" },
		"another client's":            func(d *SignInDetails) { d.Organisation = "beta" },
		"email":                       func(d *SignInDetails) { d.Email = "nobody@alpha.example" },
		"password":                    func(d *SignInDetails) { d.Password = "another long password" },
		"code":                        func(d *SignInDetails) { d.Code = "" },
		"code of ten minutes earlier": func(d *SignInDetails) { d.Code = codeAt(p.secret, w.clock.Unix()/codeSeconds-20) },
	} {
		details := p.details()
		change(&details)
		if token, err := w.s.SignIn(ctx, details); !errors.Is(err, errWrongDetails) || token != "" {
			t.Errorf("wrong %s: got %v", name, err)
		}
	}
}

func TestCodeWorksOnce(t *testing.T) {
	w := newWorld(t)
	p := w.organisation("alpha")
	if err := p.signIn(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.SignIn(ctx, p.details()); !errors.Is(err, errWrongDetails) {
		t.Errorf("the same code again: got %v", err)
	}
}

func TestWrongTriesPauseSignIn(t *testing.T) {
	w := newWorld(t)
	p := w.organisation("alpha")
	bad := p.details()
	bad.Password = "another long password"

	// All at once, because counting afterwards would let every one of them through.
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() { _, _ = w.s.SignIn(ctx, bad) })
	}
	group.Wait()
	var counted int
	if err := w.admin.QueryRow(ctx, "SELECT failed_attempts FROM users").Scan(&counted); err != nil || counted != maxAttempts {
		t.Errorf("%d tries were checked, want %d; error %v", counted, maxAttempts, err)
	}
	if err := p.signIn(); !errors.Is(err, errWrongDetails) {
		t.Errorf("right details during the pause: got %v", err)
	}
	w.exec("UPDATE users SET last_attempt_at = last_attempt_at - interval '16 minutes'")
	if err := p.signIn(); err != nil {
		t.Errorf("after the pause: %v", err)
	}
}

func TestSessionsEnd(t *testing.T) {
	w := newWorld(t)
	p := w.organisation("alpha")
	works := func() bool {
		err := p.do(Need{}, func(*Session) error { return nil })
		if err != nil && !errors.Is(err, errSignedOut) {
			t.Fatal(err)
		}
		return err == nil
	}
	again := func() {
		if err := p.signIn(); err != nil || !works() {
			t.Fatalf("a new session does not work: %v", err)
		}
	}

	w.exec("UPDATE sessions SET last_used_at = now() - interval '29 minutes'")
	if !works() {
		t.Error("ended after 29 minutes")
	}
	w.exec("UPDATE sessions SET last_used_at = last_used_at - interval '29 minutes'")
	if !works() {
		t.Error("use did not extend the session")
	}
	w.exec("UPDATE sessions SET last_used_at = now() - interval '31 minutes'")
	if works() {
		t.Error("still works after 31 minutes without use")
	}
	again()
	w.exec("UPDATE sessions SET created_at = now() - interval '12 hours'")
	if works() {
		t.Error("still works after 12 hours")
	}
	again()
	if err := w.s.SignOut(ctx, p.token); err != nil || works() {
		t.Errorf("still works after signing out; error %v", err)
	}
}

func TestSetupLink(t *testing.T) {
	w := newWorld(t)
	link := w.create("alpha")
	first, err := w.s.StartSetup(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := w.s.StartSetup(ctx, link); err != nil || second != first {
		t.Errorf("opening the link again changed the secret; error %v", err)
	}
	secret, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(first.Secret)
	code := codeAt(secret, w.clock.Unix()/codeSeconds)

	for _, password := range []string{"short", "aaaaaaaaaaaaaaa", "Password12345!", "admin@alpha.example", "administrator1"} {
		_, err := w.s.FinishSetup(ctx, link, password, code)
		wantRefusal(t, err, Invalid, "password")
	}
	_, err = w.s.FinishSetup(ctx, link, goodPassword, "")
	wantRefusal(t, err, Invalid, "6-digit code")

	w.exec("UPDATE users SET setup_expires_at = now() - interval '1 second'")
	_, err = w.s.FinishSetup(ctx, link, goodPassword, code)
	wantRefusal(t, err, NotFound, "link")
	w.exec("UPDATE users SET setup_expires_at = now() + interval '1 hour'")

	if _, err = w.s.FinishSetup(ctx, link, goodPassword, code); err != nil {
		t.Fatal(err)
	}
	_, err = w.s.StartSetup(ctx, link)
	wantRefusal(t, err, NotFound, "link")
}

func TestStoredSecretsAreProtected(t *testing.T) {
	w := newWorld(t)
	p := w.organisation("alpha")
	var stored string
	err := w.admin.QueryRow(ctx, "SELECT string_agg(u::text || s::text, '') FROM users u, sessions s").Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	_, session, _ := strings.Cut(p.token, ".")
	for _, secret := range []string{goodPassword, session, string(p.secret)} {
		if strings.Contains(stored, secret) {
			t.Error("a secret can be read in the database")
		}
	}
	// A secret copied from one user to another cannot be used.
	other := p.colleague("jane")
	w.exec("UPDATE users SET totp_secret = (SELECT totp_secret FROM users WHERE email = $1)", p.email)
	if err := other.signIn(); err == nil {
		t.Error("signed in with a copied authenticator secret")
	}
}

func TestResetEndsTheOldSignIn(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	jane := admin.colleague("jane")
	link, id := "", jane.id()
	admin.must(func(s *Session) (err error) { link, err = s.ResetSignIn(id); return err })
	if err := jane.do(Need{}, func(*Session) error { return nil }); !errors.Is(err, errSignedOut) {
		t.Errorf("the old session: got %v", err)
	}
	if err := jane.signIn(); !errors.Is(err, errWrongDetails) {
		t.Errorf("the old password: got %v", err)
	}
	w.setUp(link)

	// The command on the server does the same for a lost administrator.
	link, err := ResetFromServer(ctx, w.owner, "alpha", admin.email)
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.signIn(); !errors.Is(err, errWrongDetails) {
		t.Errorf("the administrator's old password: got %v", err)
	}
	w.setUp(link)
}

func TestSwitchedOffUserIsStopped(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	jane := admin.colleague("jane")
	id := jane.id()
	admin.must(func(s *Session) error { return s.ChangeUser(id, User{Name: "Jane"}) })
	if err := jane.do(Need{}, func(*Session) error { return nil }); !errors.Is(err, errSignedOut) {
		t.Errorf("the session: got %v", err)
	}
	if err := jane.signIn(); !errors.Is(err, errWrongDetails) {
		t.Errorf("signing in: got %v", err)
	}
	admin.must(func(s *Session) error { return s.ChangeUser(id, User{Name: "Jane", Active: true}) })
	if err := jane.signIn(); err != nil {
		t.Errorf("after switching on: %v", err)
	}
}

func TestRolesLimitUsers(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	first, second := admin.company("ONE"), admin.company("TWO")
	viewer := admin.role("Viewer")
	jane := admin.colleague("jane", Assignment{viewer, &first, nil})

	for p := range permissions {
		err := jane.do(Need{Permission: p}, func(*Session) error { t.Errorf("%s: the work ran", p); return nil })
		wantRefusal(t, err, Forbidden, "permission")
	}
	jane.must(func(s *Session) error {
		list, err := s.Companies()
		if len(list) != 1 || list[0].ID != first {
			t.Errorf("sees companies %v, want only the first", list)
		}
		if s.CanSee(second) {
			t.Error("can see the second company")
		}
		_, errRoles := s.Roles()
		wantRefusal(t, errRoles, Forbidden, "permission")
		return err
	})

	// A changed role works at once, in the same session.
	auditor := admin.role("Second auditor", SeeActivity)
	id := jane.id()
	admin.must(func(s *Session) error {
		return s.ChangeUser(id, User{Name: "Jane", Active: true, Roles: []Assignment{{auditor, nil, nil}}})
	})
	if err := jane.do(Need{Permission: SeeActivity}, func(*Session) error { return nil }); err != nil {
		t.Error(err)
	}
}

func TestOrganisationRoleNeedsAllCompanies(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	company := admin.company("ONE")
	for _, role := range []int32{admin.role("Administrator"), admin.role("Reader", SeeActivity)} {
		err := admin.do(Need{ChangesSetup: true}, func(s *Session) error {
			_, err := s.AddUser(User{Name: "Jane", Email: "jane@alpha.example", Roles: []Assignment{{role, &company, nil}}})
			return err
		})
		wantRefusal(t, err, Invalid, "All companies")
	}
	viewer := admin.role("Viewer")
	admin.colleague("jane", Assignment{viewer, &company, nil})
	err := admin.do(Need{ChangesSetup: true}, func(s *Session) error {
		return s.ChangeRole(viewer, Role{Name: "Viewer", Permissions: []string{string(SeeActivity)}})
	})
	wantRefusal(t, err, Invalid, "one company only")
}

func TestRoleLimitedToABranch(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	branch := admin.branches()
	one, two := admin.company("ONE"), admin.company("TWO")
	reader := admin.role("Reader", SeeAccounts)
	coast, nairobi := branch["COAST"], branch["NBO"]
	jane := admin.colleague("jane", Assignment{reader, &one, &coast})

	jane.must(func(s *Session) error {
		for name, at := range map[string]Place{"the region": {one, coast}, "a branch in it": {one, branch["MSA"]}} {
			if !s.Can(SeeAccounts, at) {
				t.Errorf("cannot see %s", name)
			}
		}
		for name, at := range map[string]Place{"another branch": {one, nairobi}, "the whole company": {one, 0},
			"another company": {two, coast}, "all companies": {0, coast}, "everything": everywhere} {
			if s.Can(SeeAccounts, at) {
				t.Errorf("can see %s", name)
			}
		}
		if !s.CanPartly(SeeAccounts, one) || !s.CanPartly(SeeAccounts, 0) || s.CanPartly(SeeAccounts, two) || s.CanPartly(ManageAccounts, one) {
			t.Error("CanPartly is wrong")
		}
		me, err := s.Me()
		if len(me.Permissions) != 0 || len(me.Companies) != 1 || !slices.Equal(me.Companies[0].Permissions, []Permission{SeeAccounts}) {
			t.Errorf("got %+v", me)
		}
		return err
	})
	// A feature that does not think of limits refuses the user.
	err := jane.do(Need{Permission: SeeAccounts, CompanyID: one}, func(*Session) error { t.Error("the work ran"); return nil })
	wantRefusal(t, err, Forbidden, "permission")
	if err := jane.do(Need{Permission: SeeAccounts, CompanyID: one, Partly: true}, func(*Session) error { return nil }); err != nil {
		t.Error(err)
	}

	// Two limits add up, and a role without a limit opens everything.
	msa, id := branch["MSA"], jane.id()
	for _, c := range []struct {
		roles   []Assignment
		values  int
		limited bool
	}{
		{[]Assignment{{reader, nil, &msa}, {reader, nil, &nairobi}}, 2, true},
		{[]Assignment{{reader, nil, &msa}, {reader, &one, nil}}, 0, false},
		{nil, 0, true},
	} {
		admin.must(func(s *Session) error { return s.ChangeUser(id, User{Name: "Jane", Active: true, Roles: c.roles}) })
		jane.must(func(s *Session) error {
			var dimension int32
			if err := s.tx.QueryRow(ctx, "SELECT dimension_id FROM dimensions").Scan(&dimension); err != nil {
				return err
			}
			if values, limited := s.Values(SeeAccounts, dimension); len(values) != c.values || limited != c.limited {
				t.Errorf("%v: got %v, %v", c.roles, values, limited)
			}
			return nil
		})
	}
}

func TestRolesThatCannotBeLimited(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	nairobi := admin.branches()["NBO"]
	give := func(role, value int32) error {
		return admin.do(Need{ChangesSetup: true}, func(s *Session) error {
			_, err := s.AddUser(User{Name: "Jane", Email: "jane@alpha.example", Roles: []Assignment{{role, nil, &value}}})
			return err
		})
	}
	for _, role := range []int32{admin.role("Administrator"), admin.role("Accountant", ManageAccounts), admin.role("Auditor 2", SeeActivity)} {
		wantRefusal(t, give(role, nairobi), Invalid, "cannot be limited")
	}
	reader := admin.role("Reader", SeeAccounts)
	wantRefusal(t, give(reader, 999), Invalid, "does not exist")
	if err := give(reader, nairobi); err != nil {
		t.Fatal(err)
	}
	err := admin.do(Need{ChangesSetup: true}, func(s *Session) error {
		return s.ChangeRole(reader, Role{Name: "Reader", Permissions: []string{string(ManageAccounts)}})
	})
	wantRefusal(t, err, Invalid, "one branch or other value only")
}

func TestLimitsCannotBeWidened(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	branch := admin.branches()
	one, two := admin.company("ONE"), admin.company("TWO")
	coast, msa, nairobi := branch["COAST"], branch["MSA"], branch["NBO"]
	helper, reader, accountant := admin.role("Helper", ManageUsers), admin.role("Reader", SeeAccounts), admin.role("Accountant", ManageAccounts)
	jane := admin.colleague("jane", Assignment{helper, nil, nil}, Assignment{reader, &one, &coast})
	omar := admin.colleague("omar", Assignment{reader, &one, nil}).id()

	for name, given := range map[string]Assignment{
		"another branch": {reader, &one, &nairobi}, "no limit": {reader, &one, nil}, "another company": {reader, &two, &msa},
		"all companies": {reader, nil, &msa}, "a larger role": {accountant, &one, nil},
	} {
		err := jane.do(Need{ChangesSetup: true}, func(s *Session) error {
			_, err := s.AddUser(User{Name: "X", Email: "x@alpha.example", Roles: []Assignment{given}})
			return err
		})
		if refusal, ok := errors.AsType[*Refusal](err); !ok || refusal.Reason != Forbidden {
			t.Errorf("%s: got %v, want it refused", name, err)
		}
	}
	err := jane.do(Need{ChangesSetup: true}, func(s *Session) error { return s.ChangeUser(omar, User{Name: "Omar"}) })
	wantRefusal(t, err, Forbidden, "more access than you")
	jane.colleague("lee", Assignment{reader, &one, &msa})
}

func TestNobodyGivesMoreThanTheyHave(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	administrator := admin.role("Administrator")
	helper := admin.role("Helper", ManageUsers, ManageRoles)
	reader := admin.role("Reader", SeeActivity)
	jane := admin.colleague("jane", Assignment{helper, nil, nil})
	adminID, janeID := admin.id(), jane.id()

	for name, work := range map[string]func(*Session) error{
		"give Administrator": func(s *Session) error {
			_, err := s.AddUser(User{Name: "X", Email: "x@alpha.example", Roles: []Assignment{{administrator, nil, nil}}})
			return err
		},
		"give a larger role": func(s *Session) error {
			_, err := s.AddUser(User{Name: "X", Email: "x@alpha.example", Roles: []Assignment{{reader, nil, nil}}})
			return err
		},
		"change themselves":           func(s *Session) error { return s.ChangeUser(janeID, User{Name: "Jane", Active: true}) },
		"reset themselves":            func(s *Session) error { _, err := s.ResetSignIn(janeID); return err },
		"switch off an administrator": func(s *Session) error { return s.ChangeUser(adminID, User{Name: "Admin"}) },
		"reset an administrator":      func(s *Session) error { _, err := s.ResetSignIn(adminID); return err },
		"add a permission": func(s *Session) error {
			return s.ChangeRole(helper, Role{Name: "Helper", Permissions: []string{string(ManageUsers), string(ManageCompanies)}})
		},
		"make a larger role": func(s *Session) error {
			return s.AddRole(Role{Name: "Big", Permissions: []string{string(SeeActivity)}})
		},
		"weaken a larger role": func(s *Session) error { return s.ChangeRole(reader, Role{Name: "Reader"}) },
		"remove a larger role": func(s *Session) error { return s.DeleteRole(reader) },
		"change Administrator": func(s *Session) error { return s.ChangeRole(administrator, Role{Name: "Weak"}) },
	} {
		err := jane.do(Need{ChangesSetup: true}, work)
		if refusal, ok := errors.AsType[*Refusal](err); !ok || refusal.Reason != Forbidden {
			t.Errorf("%s: got %v, want it refused", name, err)
		}
	}
	err := admin.do(Need{ChangesSetup: true}, func(s *Session) error { return s.ChangeRole(administrator, Role{Name: "Weak"}) })
	wantRefusal(t, err, Forbidden, "cannot be changed")
}

func TestAnAdministratorAlwaysRemains(t *testing.T) {
	w := newWorld(t)
	first := w.organisation("alpha")
	second := first.colleague("jane", Assignment{first.role("Administrator"), nil, nil})
	firstID, secondID := first.id(), second.id()

	// The second starts while the first is still working.
	started := make(chan struct{})
	var group sync.WaitGroup
	results := make([]error, 2)
	need := Need{Permission: ManageUsers, ChangesSetup: true}
	group.Go(func() {
		results[0] = first.do(need, func(s *Session) error {
			err := s.ChangeUser(secondID, User{Name: "Jane"})
			close(started)
			time.Sleep(300 * time.Millisecond)
			return err
		})
	})
	group.Go(func() {
		<-started
		results[1] = second.do(need, func(s *Session) error { return s.ChangeUser(firstID, User{Name: "Admin"}) })
	})
	group.Wait()
	if results[0] != nil || !errors.Is(results[1], errSignedOut) {
		t.Errorf("the first must succeed and end the second's session, got %v", results)
	}
	var active int
	if err := w.admin.QueryRow(ctx, "SELECT count(*) FROM users WHERE is_active").Scan(&active); err != nil || active != 1 {
		t.Errorf("%d administrators remain, error %v", active, err)
	}
}

func TestInvalidInputIsExplained(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	admin.company("ONE")
	used := admin.role("Used")
	admin.colleague("jane", Assignment{used, nil, nil})
	for text, work := range map[string]func(*Session) error{
		"Another company has this code": func(s *Session) error { return s.AddCompany(Company{Code: "one", Name: "X", Currency: "KES"}) },
		"company code":                  func(s *Session) error { return s.AddCompany(Company{Code: "a b", Name: "X", Currency: "KES"}) },
		"currency":                      func(s *Session) error { return s.AddCompany(Company{Code: "TWO", Name: "X", Currency: "XQZ"}) },
		"Another role has this name":    func(s *Session) error { return s.AddRole(Role{Name: "used"}) },
		"permission does not exist": func(s *Session) error {
			return s.AddRole(Role{Name: "X", Permissions: []string{"everything"}})
		},
		"still have this role":        func(s *Session) error { return s.DeleteRole(used) },
		"Another user has this email": func(s *Session) error { _, err := s.AddUser(User{Name: "X", Email: "JANE@alpha.example"}); return err },
		"full email":                  func(s *Session) error { _, err := s.AddUser(User{Name: "X", Email: "Jane <j@x.example>"}); return err },
		"Enter a name":                func(s *Session) error { _, err := s.AddUser(User{Name: " ", Email: "x@alpha.example"}); return err },
		"given twice": func(s *Session) error {
			_, err := s.AddUser(User{Name: "X", Email: "x@alpha.example", Roles: []Assignment{{used, nil, nil}, {used, nil, nil}}})
			return err
		},
	} {
		wantRefusal(t, admin.do(Need{ChangesSetup: true}, work), Invalid, text)
	}
}

func TestActivityIsRecordedAndFixed(t *testing.T) {
	w := newWorld(t)
	admin := w.organisation("alpha")
	admin.company("ONE")
	admin.colleague("jane", Assignment{admin.role("Viewer"), nil, nil})
	bad := admin.details()
	bad.Password = "another long password"
	_, _ = w.s.SignIn(ctx, bad)

	var actions []string
	admin.must(func(s *Session) error {
		list, err := s.Activity(nil)
		for _, a := range list {
			actions = append(actions, a.Action)
		}
		older, errOlder := s.Activity(&list[0].ID)
		if len(older) != len(list)-1 {
			t.Errorf("got %d older records, want %d", len(older), len(list)-1)
		}
		return errors.Join(err, errOlder)
	})
	slices.Reverse(actions)
	want := []string{"organisation.added", "user.set_up", "sign_in", "company.added", "role.added", "user.added", "user.set_up", "sign_in", "sign_in.failed"}
	if !slices.Equal(actions, want) {
		t.Errorf("got  %v\nwant %v", actions, want)
	}
	for _, sql := range []string{"UPDATE activity SET detail = ''", "DELETE FROM activity"} {
		err := w.s.db.InTenant(ctx, 1, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql); return err })
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: got %v", sql, err)
		}
	}
}

// TestTenantsAreSeparate fills every table for two tenants and tries to cross in every way.
func TestTenantsAreSeparate(t *testing.T) {
	w := newWorld(t)
	alpha, beta := w.organisation("alpha"), w.organisation("beta")
	ids, values := map[*person][3]int32{}, map[*person]int32{}
	for i, p := range []*person{alpha, beta} {
		if i == 1 { // the second gets other numbers, so that a number shows whose it is
			for _, code := range []string{"A", "B", "C"} {
				p.company(code)
				p.role("Extra " + code)
				p.colleague("extra" + strings.ToLower(code))
			}
			_, err := w.adminOf("beta").Exec(ctx, `WITH d AS (INSERT INTO dimensions (tenant_id, code, name)
				SELECT tenant_id, 'EXTRA', 'Extra' FROM tenants RETURNING *)
				INSERT INTO dimension_values (tenant_id, dimension_id, code, name, is_group)
				SELECT tenant_id, dimension_id, 'E' || n, 'Extra', false FROM d, generate_series(1, 5) n`)
			if err != nil {
				t.Fatal(err)
			}
		}
		company := p.company("ONE")
		role := p.role("Reader", SeeActivity)
		jane := p.colleague("jane", Assignment{role, nil, nil})
		ids[p] = [3]int32{company, role, jane.id()}
		values[p] = p.branches()["NBO"]
		p.fillFinance(values[p])
	}
	alphaID, _, _ := readToken(alpha.token)
	betaID, _, _ := readToken(beta.token)
	if alphaID == betaID {
		t.Fatal("two clients have the same number")
	}

	// Each database holds rows of its own client only, even for someone who sees everything.
	for code, id := range map[string]int32{"alpha": alphaID, "beta": betaID} {
		admin := w.adminOf(code)
		rows, _ := admin.Query(ctx, `SELECT relname::text FROM pg_class WHERE relnamespace = 'public'::regnamespace
			AND relkind IN ('r', 'p') AND relname <> 'goose_db_version'`)
		tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(tables) < 15 {
			t.Fatalf("tables %v, error %v", tables, err)
		}
		for _, table := range tables {
			var own, others int
			err := admin.QueryRow(ctx, "SELECT count(*) FILTER (WHERE tenant_id = $1), count(*) FILTER (WHERE tenant_id <> $1) FROM "+table, id).Scan(&own, &others)
			if err != nil || own == 0 || others != 0 {
				t.Errorf("%s, %s: %d own rows, %d of another client, error %v", code, table, own, others, err)
			}
			// The second safeguard: in the wrong database, a tenant finds nothing.
			wrong := testdb.Open(t, testdb.ClientOf(t, w.urls, code), "1")
			err = wrong.InTenant(ctx, alphaID+betaID-id, func(tx pgx.Tx) error {
				var seen int
				err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&seen)
				if seen != 0 {
					t.Errorf("%s: another tenant sees %d rows of %s", table, seen, code)
				}
				return err
			})
			if table == "document_numbers" { // the program may not even read it
				if err == nil || !strings.Contains(err.Error(), "permission denied") {
					t.Errorf("%s: got %v, want it refused", table, err)
				}
			} else if err != nil {
				t.Errorf("%s: %v", table, err)
			}
			wrong.Close()
		}
	}
	err := w.s.db.InTenant(ctx, alphaID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO companies (tenant_id, code, name, currency) VALUES ($1, 'X', 'X', 'KES')", betaID)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Errorf("adding a row for another client: got %v", err)
	}

	// The program: numbers that belong to the other client do not exist here.
	company, role, user := ids[beta][0], ids[beta][1], ids[beta][2]
	for _, work := range []func(*Session) error{
		func(s *Session) error {
			return s.ChangeCompany(company, Company{Code: "X", Name: "X", Currency: "KES"})
		},
		func(s *Session) error { return s.ChangeRole(role, Role{Name: "X"}) },
		func(s *Session) error { return s.ChangeUser(user, User{Name: "X"}) },
		func(s *Session) error { _, err := s.ResetSignIn(user); return err },
	} {
		wantRefusal(t, alpha.do(Need{ChangesSetup: true}, work), NotFound, "does not exist")
	}
	value := values[beta]
	for _, given := range []Assignment{{role, nil, nil}, {ids[alpha][1], &company, nil}, {ids[alpha][1], nil, &value}} {
		err := alpha.do(Need{ChangesSetup: true}, func(s *Session) error {
			_, err := s.AddUser(User{Name: "X", Email: "x@alpha.example", Roles: []Assignment{given}})
			return err
		})
		wantRefusal(t, err, Invalid, "does not exist")
	}

	// A session or link with another client's number in front finds nothing.
	_, secret, _ := strings.Cut(alpha.token, ".")
	link := ""
	jane := ids[alpha][2]
	alpha.must(func(s *Session) (err error) { link, err = s.ResetSignIn(jane); return err })
	_, linkSecret, _ := strings.Cut(link, ".")
	for _, number := range []int32{betaID, 999} {
		forged := &person{w: w, token: fmt.Sprintf("%d.%s", number, secret)}
		if err := forged.do(Need{}, func(*Session) error { return nil }); !errors.Is(err, errSignedOut) {
			t.Errorf("a session moved to client %d: got %v", number, err)
		}
		if err := w.s.SignOut(ctx, forged.token); err != nil {
			t.Errorf("signing out of client %d: %v", number, err)
		}
		if _, err := w.s.StartSetup(ctx, fmt.Sprintf("%d.%s", number, linkSecret)); !errors.Is(err, errSetupLink) {
			t.Errorf("a link moved to client %d: got %v", number, err)
		}
	}
	alpha.id() // the real session still works
}

func TestCreateTenant(t *testing.T) {
	w := newWorld(t)
	if _, err := CreateTenant(ctx, w.urls.App, "alpha", "Alpha", "Admin", "admin@alpha.example"); err == nil {
		t.Error("the server's role created an organisation")
	}
	w.organisation("alpha")
	if _, err := CreateTenant(ctx, w.urls.Owner, "alpha", "Alpha", "Admin", "admin@alpha.example"); !errors.Is(err, database.ErrCodeTaken) {
		t.Errorf("the same code twice: got %v", err)
	}
	var tenants int
	if err := w.admin.QueryRow(ctx, "SELECT count(*) FROM tenants").Scan(&tenants); err != nil || tenants != 1 {
		t.Errorf("%d tenants, error %v", tenants, err)
	}
	if _, err := w.admin.Exec(ctx, "INSERT INTO tenants (tenant_id, code, name) VALUES (99, 'second', 'Second')"); err == nil {
		t.Error("one database accepted two organisations")
	}
}

func TestAutomaticRequestsDoNotKeepASessionAlive(t *testing.T) {
	w := newWorld(t)
	p := w.organisation("alpha")
	for name, need := range map[string]Need{"automatic": {Automatic: true}, "by the user": {}} {
		if err := p.signIn(); err != nil {
			t.Fatal(err)
		}
		db := w.adminOf("alpha")
		if _, err := db.Exec(ctx, "UPDATE sessions SET last_used_at = now() - interval '29 minutes'"); err != nil {
			t.Fatal(err)
		}
		if err := p.do(need, func(*Session) error { return nil }); err != nil {
			t.Fatal(err)
		}
		var kept bool
		if err := db.QueryRow(ctx, "SELECT bool_or(last_used_at > now() - interval '1 minute') FROM sessions").Scan(&kept); err != nil {
			t.Fatal(err)
		}
		if kept == need.Automatic {
			t.Errorf("a request %s: kept alive is %t", name, kept)
		}
		w.clock = w.clock.Add(time.Minute) // a code works once
	}
}
