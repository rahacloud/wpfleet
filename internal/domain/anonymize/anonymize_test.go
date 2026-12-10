package anonymize_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/anonymize"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// wp is WordPress's default table prefix.
const wp = "wp_"

// hash is a bcrypt hash of a test password.
const hash = "$2a$10$abcdefghijklmnopqrstuuJ0Zz9Yx8Wv7Ut6Sr5Qp4On3Ml2Kk1Ji"

// core is the schema of WordPress itself with the prefix wp_.
func core() anonymize.Schema {
	return anonymize.ParseSchema(strings.Join([]string{
		"wp_users\tID", "wp_users\tuser_login", "wp_users\tuser_pass", "wp_users\tuser_nicename",
		"wp_users\tuser_email", "wp_users\tuser_url", "wp_users\tuser_activation_key", "wp_users\tdisplay_name",
		"wp_usermeta\tumeta_id", "wp_usermeta\tuser_id", "wp_usermeta\tmeta_key", "wp_usermeta\tmeta_value",
		"wp_comments\tcomment_ID", "wp_comments\tcomment_author", "wp_comments\tcomment_author_email",
		"wp_comments\tcomment_author_url", "wp_comments\tcomment_author_IP", "wp_comments\tcomment_agent",
		"wp_options\toption_name", "wp_options\toption_value",
		"wp_postmeta\tmeta_key", "wp_postmeta\tmeta_value",
	}, "\n") + "\n")
}

func TestStatementsCore(t *testing.T) {
	t.Parallel()

	stmts, err := anonymize.Statements(core(), anonymize.Options{Prefix: wp, PasswordHash: hash})
	testutil.NoError(t, err)

	testutil.DeepEqual(t, "statements", stmts, []string{
		"UPDATE `wp_users` SET `user_email` = IF(COALESCE(`user_email`, '') = '', `user_email`, " +
			"CONCAT('user', `ID`, '@example.invalid')), `user_url` = '', `user_pass` = '" + hash + "', " +
			"`user_activation_key` = '', `display_name` = CONCAT('User ', `ID`), " +
			"`user_nicename` = CONCAT('user-', `ID`)",
		"UPDATE `wp_users` SET `user_login` = CONCAT('user', `ID`) WHERE `user_login` LIKE '%@%'",
		"DELETE FROM `wp_usermeta` WHERE `meta_key` IN ('session_tokens', 'community-events-location', " +
			"'_application_passwords')",
		"UPDATE `wp_usermeta` SET `meta_value` = '' WHERE `meta_key` IN ('first_name', 'last_name', 'description') " +
			`OR ` + "`meta_key`" + ` LIKE 'billing\\_%' OR ` + "`meta_key`" + ` LIKE 'shipping\\_%'`,
		"UPDATE `wp_usermeta` SET `meta_value` = CONCAT('user', `user_id`) WHERE `meta_key` IN ('nickname')",
		"UPDATE `wp_comments` SET `comment_author` = CONCAT('Commenter ', `comment_ID`), " +
			"`comment_author_email` = IF(COALESCE(`comment_author_email`, '') = '', `comment_author_email`, " +
			"CONCAT('commenter', `comment_ID`, '@example.invalid')), `comment_author_url` = '', " +
			"`comment_author_IP` = '', `comment_agent` = ''",
		"UPDATE `wp_options` SET `option_value` = 'admin@example.invalid' " +
			"WHERE `option_name` IN ('admin_email', 'new_admin_email')",
		"DELETE FROM `wp_options` WHERE `option_name` = 'auto_core_update_notified'",
		"UPDATE `wp_postmeta` SET `meta_value` = '' WHERE `meta_key` IN ('_customer_ip_address', " +
			`'_customer_user_agent') OR ` + "`meta_key`" + ` LIKE '\\_billing\\_%' OR ` + "`meta_key`" +
			` LIKE '\\_shipping\\_%'`,
	})
}

// WooCommerce's tables get their statements when they exist, and a column
// an older WooCommerce lacks is left out of its statement.
func TestStatementsWooCommerce(t *testing.T) {
	t.Parallel()

	schema := core()
	maps.Copy(schema, anonymize.Schema{
		"shop_wc_orders":                                    {"id", "billing_email", "ip_address", "customer_note"},
		"shop_wc_order_addresses":                           {"order_id", "first_name", "email", "phone"},
		"shop_wc_customer_lookup":                           {"customer_id", "username", "email", "postcode"},
		"shop_woocommerce_sessions":                         {"session_id"},
		"shop_woocommerce_api_keys":                         {"key_id"},
		"shop_wc_orders_meta":                               {"meta_key", "meta_value"},
		"shop_wc_download_log":                              {"user_ip_address"},
		"shop_woocommerce_downloadable_product_permissions": {"order_id", "user_email"},
	})

	for table, columns := range core() {
		schema["shop_"+strings.TrimPrefix(table, wp)] = columns
	}

	script, err := anonymize.SQL(schema, anonymize.Options{Prefix: "shop_", PasswordHash: hash})
	testutil.NoError(t, err)

	testutil.Contains(t, "script", script,
		"START TRANSACTION;\n",
		"UPDATE `shop_wc_orders` SET `billing_email` = IF(COALESCE(`billing_email`, '') = '', `billing_email`, "+
			"CONCAT('order', `id`, '@example.invalid')), `ip_address` = '', `customer_note` = '';\n",
		"UPDATE `shop_wc_order_addresses` SET `first_name` = '', `phone` = '', `email` = ",
		"UPDATE `shop_wc_customer_lookup` SET `username` = CONCAT('customer', `customer_id`), `email` = ",
		"DELETE FROM `shop_woocommerce_sessions`;\n",
		"DELETE FROM `shop_woocommerce_api_keys`;\n",
		"UPDATE `shop_wc_orders_meta` SET `meta_value` = ''",
		"UPDATE `shop_wc_download_log` SET `user_ip_address` = '';\n",
		"UPDATE `shop_woocommerce_downloadable_product_permissions` SET `user_email` = ",
		"COMMIT;\n")
	testutil.NotContains(t, "no user agent column", script, "`user_agent`")
	testutil.NotContains(t, "no other prefix", script, "`wp_")
}

func TestStatementsRefuses(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		schema anonymize.Schema
		opts   anonymize.Options
		want   error
	}{
		"prefix with a quote": {core(), anonymize.Options{Prefix: "wp'_", PasswordHash: hash}, anonymize.ErrInvalidPrefix},
		"empty prefix":        {core(), anonymize.Options{Prefix: "", PasswordHash: hash}, anonymize.ErrInvalidPrefix},
		"no hash":             {core(), anonymize.Options{Prefix: wp, PasswordHash: ""}, anonymize.ErrInvalidHash},
		"hash with a quote":   {core(), anonymize.Options{Prefix: wp, PasswordHash: "$2a'"}, anonymize.ErrInvalidHash},
		"other prefix":        {core(), anonymize.Options{Prefix: "blog_", PasswordHash: hash}, anonymize.ErrNoUsers},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := anonymize.Statements(c.schema, c.opts)
			testutil.ErrorIs(t, err, c.want)
		})
	}
}

func TestParseSchema(t *testing.T) {
	t.Parallel()

	s := anonymize.ParseSchema("wp_users\tID\r\nwp_users\tuser_email\n\nbroken line\nwp_options\toption_name")
	testutil.DeepEqual(t, "schema", s, anonymize.Schema{
		"wp_users":   {"ID", "user_email"},
		"wp_options": {"option_name"},
	})
}
