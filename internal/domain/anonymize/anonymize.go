// Package anonymize writes the SQL that replaces personal data in a copy of a
// WordPress database: the users' emails, names and passwords, their sessions,
// what commenters left, and WooCommerce's customers and order addresses. It
// is pure: the caller reads the database's schema, and this package only
// touches the tables and columns that schema has, so a site without
// WooCommerce, or with an older WooCommerce, gets the statements that fit it.
//
// Plugin tables it does not know, such as form entries, mailing lists or
// logs, are not covered.
package anonymize

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Domain is the domain of every address the statements write. The .invalid
// top-level domain never resolves, so a local copy cannot mail a real person.
const Domain = "example.invalid"

// Tables and columns the rules name more than once.
const (
	tableUsermeta = "usermeta"
	colMetaKey    = "meta_key"
	colMetaValue  = "meta_value"
)

// AdminEmail replaces the site's admin_email and new_admin_email options.
const AdminEmail = "admin@" + Domain

// ErrInvalidPrefix is returned for a table prefix that is not letters,
// digits and underscores, which is all WordPress allows.
var ErrInvalidPrefix = errors.New("table prefix must be 1 to 64 letters, digits and underscores")

// ErrNoUsers is returned for a schema without the users table, which means
// the prefix or the database is not the site's.
var ErrNoUsers = errors.New("the database has no users table with this prefix")

// ErrInvalidHash is returned for a password hash that is empty or holds a
// character no password hash has.
var ErrInvalidHash = errors.New("password hash must be a non-empty crypt(3) string")

// prefixRule is WordPress's rule for $table_prefix.
var prefixRule = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// hashRule is the alphabet of crypt(3) hashes, bcrypt and phpass included.
var hashRule = regexp.MustCompile(`^[A-Za-z0-9./$]+$`)

// ValidatePrefix reports whether prefix can be a WordPress table prefix.
func ValidatePrefix(prefix string) error {
	if !prefixRule.MatchString(prefix) {
		return fmt.Errorf("%q: %w", prefix, ErrInvalidPrefix)
	}

	return nil
}

// Schema is a database's tables and the columns of each, as
// information_schema.COLUMNS lists them.
type Schema map[string][]string

// ParseSchema reads the tab-separated table and column pairs that
// `SELECT TABLE_NAME, COLUMN_NAME FROM information_schema.COLUMNS` prints in
// the mariadb client's batch mode, one pair a line.
func ParseSchema(tsv string) Schema {
	s := Schema{}

	for line := range strings.Lines(tsv) {
		table, column, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		if !ok || table == "" || column == "" {
			continue
		}

		s[table] = append(s[table], column)
	}

	return s
}

// has reports whether the table exists and has every column.
func (s Schema) has(table string, columns ...string) bool {
	have, ok := s[table]
	if !ok {
		return false
	}

	for _, c := range columns {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, c) }) {
			return false
		}
	}

	return true
}

// Options are what the statements need besides the schema.
type Options struct {
	// Prefix is the site's table prefix, database.tablePrefix.
	Prefix string
	// PasswordHash is the hash every user's password is set to, so that
	// one password, known only to the person who made the copy, opens
	// every account.
	PasswordHash string
}

// assignment sets a column to an SQL expression. Uses names the other
// columns the expression reads; the assignment is left out when the table
// lacks one.
type assignment struct {
	column string
	expr   string
	uses   []string
}

// rule is one statement on one table, without the prefix: an UPDATE of the
// assignments, or a DELETE when there are none. Where names the rows, and
// needs the columns it reads.
type rule struct {
	table  string
	set    []assignment
	where  string
	needs  []string
	delete bool
}

// Statements returns the SQL statements that replace the personal data the
// package covers, for the tables and columns of schema with the prefix of
// opts. Every statement ends without a semicolon.
func Statements(schema Schema, opts Options) ([]string, error) {
	err := ValidatePrefix(opts.Prefix)
	if err != nil {
		return nil, err
	}

	if opts.PasswordHash == "" || !hashRule.MatchString(opts.PasswordHash) {
		return nil, ErrInvalidHash
	}

	if !schema.has(opts.Prefix + "users") {
		return nil, fmt.Errorf("%w: %susers", ErrNoUsers, opts.Prefix)
	}

	var out []string

	for _, r := range rules(opts.PasswordHash) {
		if stmt, ok := r.statement(schema, opts.Prefix); ok {
			out = append(out, stmt)
		}
	}

	return out, nil
}

// SQL is Statements as one script for the mariadb client, in a transaction.
func SQL(schema Schema, opts Options) (string, error) {
	stmts, err := Statements(schema, opts)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	b.WriteString("START TRANSACTION;\n")

	for _, s := range stmts {
		b.WriteString(s)
		b.WriteString(";\n")
	}

	b.WriteString("COMMIT;\n")

	return b.String(), nil
}

// statement renders the rule for the prefix, and false when the schema
// lacks the table, a column the rule reads, or every column it sets.
func (r rule) statement(schema Schema, prefix string) (string, bool) {
	table := prefix + r.table
	if !schema.has(table, r.needs...) {
		return "", false
	}

	where := ""
	if r.where != "" {
		where = " WHERE " + r.where
	}

	if r.delete {
		return "DELETE FROM " + ident(table) + where, true
	}

	sets := make([]string, 0, len(r.set))

	for _, a := range r.set {
		if schema.has(table, append([]string{a.column}, a.uses...)...) {
			sets = append(sets, ident(a.column)+" = "+a.expr)
		}
	}

	if len(sets) == 0 {
		return "", false
	}

	return "UPDATE " + ident(table) + " SET " + strings.Join(sets, ", ") + where, true
}

// ident quotes an identifier. The names here are the package's own and a
// validated prefix, so a backtick never occurs in them.
func ident(name string) string {
	return "`" + name + "`"
}

// literal quotes a string for MariaDB.
func literal(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// empty sets a column to the empty string.
func empty(column string) assignment {
	return assignment{column: column, expr: "''", uses: nil}
}

// address replaces a column that holds an email address, when it holds
// one, with <local><key>@example.invalid; an empty or NULL one stays as it
// is, so that "no email" keeps its meaning.
func address(column, local, key string) assignment {
	c := ident(column)

	return assignment{
		column: column,
		expr:   fmt.Sprintf("IF(COALESCE(%s, '') = '', %s, CONCAT('%s', %s, '@%s'))", c, c, local, ident(key), Domain),
		uses:   []string{key},
	}
}

// numbered sets a column to text followed by the row's key.
func numbered(column, text, key string) assignment {
	return assignment{column: column, expr: fmt.Sprintf("CONCAT('%s', %s)", text, ident(key)), uses: []string{key}}
}

// metaKeys is a WHERE clause on meta_key: the names, and the LIKE patterns.
func metaKeys(names []string, patterns ...string) string {
	quoted := make([]string, 0, len(names))
	for _, n := range names {
		quoted = append(quoted, literal(n))
	}

	parts := make([]string, 0, 1+len(patterns))

	parts = append(parts, "`meta_key` IN ("+strings.Join(quoted, ", ")+")")
	for _, p := range patterns {
		parts = append(parts, "`meta_key` LIKE "+literal(p))
	}

	return strings.Join(parts, " OR ")
}

// orderMeta are the meta keys of an order that hold its customer's address
// and connection, in post meta (orders stored as posts) and in
// wc_orders_meta (High-Performance Order Storage).
func orderMeta() string {
	return metaKeys([]string{"_customer_ip_address", "_customer_user_agent"}, `\_billing\_%`, `\_shipping\_%`)
}

// rules are every statement the package knows, in the order they run.
func rules(hash string) []rule {
	meta := []string{colMetaKey, colMetaValue}

	return []rule{
		// Users keep their login, so people recognise their accounts,
		// unless the login is an email address.
		{table: "users", set: []assignment{
			address("user_email", "user", "ID"),
			empty("user_url"),
			{column: "user_pass", expr: literal(hash), uses: nil},
			empty("user_activation_key"),
			numbered("display_name", "User ", "ID"),
			numbered("user_nicename", "user-", "ID"),
		}, where: "", needs: []string{"ID"}, delete: false},
		{table: "users", set: []assignment{numbered("user_login", "user", "ID")},
			where: "`user_login` LIKE '%@%'", needs: []string{"ID", "user_login"}, delete: false},
		{table: tableUsermeta, set: nil, delete: true, needs: meta,
			where: metaKeys([]string{"session_tokens", "community-events-location", "_application_passwords"})},
		{table: tableUsermeta, set: []assignment{{column: colMetaValue, expr: "''", uses: nil}}, needs: meta, delete: false,
			where: metaKeys([]string{"first_name", "last_name", "description"}, `billing\_%`, `shipping\_%`)},
		{table: tableUsermeta, set: []assignment{numbered(colMetaValue, "user", "user_id")}, needs: meta, delete: false,
			where: metaKeys([]string{"nickname"})},
		{table: "comments", set: []assignment{
			numbered("comment_author", "Commenter ", "comment_ID"),
			address("comment_author_email", "commenter", "comment_ID"),
			empty("comment_author_url"),
			empty("comment_author_IP"),
			empty("comment_agent"),
		}, where: "", needs: nil, delete: false},
		{table: "options", set: []assignment{{column: "option_value", expr: literal(AdminEmail), uses: nil}},
			where:  "`option_name` IN ('admin_email', 'new_admin_email')",
			needs:  []string{"option_name"},
			delete: false},
		// WordPress keeps the address it mailed about its last automatic
		// update here, serialized, so it is dropped rather than rewritten;
		// WordPress writes it again after the next update.
		{table: "options", set: nil, where: "`option_name` = 'auto_core_update_notified'",
			needs: []string{"option_name"}, delete: true},
		{table: "postmeta", set: []assignment{{column: colMetaValue, expr: "''", uses: nil}},
			where: orderMeta(), needs: meta, delete: false},
		{table: "wc_orders_meta", set: []assignment{{column: colMetaValue, expr: "''", uses: nil}},
			where: orderMeta(), needs: meta, delete: false},
		{table: "wc_orders", set: []assignment{
			address("billing_email", "order", "id"),
			empty("ip_address"),
			empty("user_agent"),
			empty("customer_note"),
		}, where: "", needs: nil, delete: false},
		{table: "wc_order_addresses", set: []assignment{
			empty("first_name"), empty("last_name"), empty("company"),
			empty("address_1"), empty("address_2"), empty("city"), empty("state"), empty("postcode"),
			empty("phone"),
			address("email", "order", "order_id"),
		}, where: "", needs: nil, delete: false},
		{table: "wc_customer_lookup", set: []assignment{
			numbered("username", "customer", "customer_id"),
			empty("first_name"), empty("last_name"),
			address("email", "customer", "customer_id"),
			empty("city"), empty("state"), empty("postcode"),
		}, where: "", needs: nil, delete: false},
		{table: "wc_download_log", set: []assignment{empty("user_ip_address")}, where: "", needs: nil, delete: false},
		{table: "woocommerce_downloadable_product_permissions",
			set: []assignment{address("user_email", "order", "order_id")}, where: "", needs: nil, delete: false},
		// Carts in progress hold what a visitor typed at the checkout, and
		// API keys open the live shop: neither belongs in a copy.
		{table: "woocommerce_sessions", set: nil, where: "", needs: nil, delete: true},
		{table: "woocommerce_api_keys", set: nil, where: "", needs: nil, delete: true},
	}
}
