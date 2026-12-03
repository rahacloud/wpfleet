package sitelog_test

import (
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/sitelog"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// IsError keeps Apache's error levels and PHP's fatal errors, and nothing
// that only mentions them further on in the line.
func TestIsError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		line string
		want bool
	}{
		{
			"php fatal under mod_php",
			"[Wed Dec 02 10:00:00.123456 2026] [php:error] [pid 42] [client 10.0.0.1:5000] PHP Fatal error:  Uncaught Error",
			true,
		},
		{"core crit", "[Wed Dec 02 10:00:00.123456 2026] [core:crit] [pid 1] AH00000: something broke", true},
		{"mpm emerg", "[Wed Dec 02 10:00:00 2026] [mpm_prefork:emerg] [pid 1] AH00000: no listeners", true},
		{"php7 alert", "[Wed Dec 02 10:00:00 2026] [php7:alert] [pid 1] out of memory", true},
		{"php warning", "[Wed Dec 02 10:00:00 2026] [php:warn] [pid 42] PHP Warning:  Undefined variable", false},
		{"notice", "[Wed Dec 02 10:00:00 2026] [mpm_prefork:notice] [pid 1] AH00163: Apache configured", false},
		{"cli fatal", "PHP Fatal error:  Allowed memory size exhausted in /var/www/html/wp-includes/x.php", true},
		{"cli parse", "PHP Parse error:  syntax error, unexpected '}'", true},
		{"cli warning", "PHP Warning:  file_get_contents(): failed", false},
		{"access", `10.0.0.1 - - [02/Dec/2026:10:00:00 +0000] "GET / HTTP/1.1" 200 512 "-" "curl/8"`, false},
		{"access with level", `10.0.0.1 - - [02/Dec/2026:10:00:00 +0000] "GET /?q=[a:crit] HTTP/1.1" 404 1 "-" "x"`, false},
		{
			"access with php text",
			`10.0.0.1 - - [02/Dec/2026:10:00:00 +0000] "GET /?q=PHP%20Fatal%20error: HTTP/1.1" 404 1 "-" "PHP Fatal error: x"`,
			false,
		},
		{"level later in the line", "AH00558: apache2: [x:error] could not determine the server name", false},
		{"start-up", "WordPress not found in /var/www/html - copying now...", false},
		{"empty", "", false},
	} {
		testutil.Equal(t, tc.name, sitelog.IsError(tc.line), tc.want)
	}
}
