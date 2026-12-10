<?php
// Writes the site's database to stdout as SQL that the mariadb client loads.
// Run with
//   php -d display_errors=stderr db-dump.php
// by `wpfleet clone`, in the site's WordPress container, which has PHP and
// mysqli but no mysqldump. It reads the database settings the official
// image's wp-config.php reads (WORDPRESS_DB_HOST, _NAME, _USER, _PASSWORD)
// and does not load WordPress, so no plugin can write into the stream.
//
// - One transaction with a consistent snapshot, as mysqldump
//   --single-transaction takes it, so InnoDB tables are dumped as of one
//   moment without locking the site.
// - Every base table of the database: its CREATE TABLE and its rows as
//   INSERT statements of up to about 1 MiB. Views, triggers and routines are
//   left out with a warning; WordPress uses none.
// - Strings go through mysqli's escaping in utf8mb4; binary columns go as
//   hex literals, so no byte is changed on the way. Times are written in
//   UTC, which the dump sets for the session that loads it.

declare(strict_types=1);

mysqli_report(MYSQLI_REPORT_ERROR | MYSQLI_REPORT_STRICT);

const BATCH_BYTES = 1048576;

function env_or_fail(string $name): string
{
    $value = getenv($name);
    if ($value === false || $value === '') {
        fwrite(STDERR, "db-dump: $name is not set\n");
        exit(1);
    }
    return $value;
}

// WORDPRESS_DB_HOST is host, host:port or host:/socket, as wp-config takes it.
$host = env_or_fail('WORDPRESS_DB_HOST');
$port = 3306;
$socket = null;
if (preg_match('/^(.*):(\d+)$/', $host, $m) === 1) {
    [$host, $port] = [$m[1], (int) $m[2]];
} elseif (preg_match('/^(.*):(\/.*)$/', $host, $m) === 1) {
    [$host, $socket] = [$m[1], $m[2]];
}

$db = new mysqli(
    $host,
    env_or_fail('WORDPRESS_DB_USER'),
    (string) getenv('WORDPRESS_DB_PASSWORD'),
    env_or_fail('WORDPRESS_DB_NAME'),
    $port,
    $socket
);
$db->set_charset('utf8mb4');
$db->query("SET SESSION time_zone = '+00:00'");
$db->query('SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ');
$db->query('START TRANSACTION WITH CONSISTENT SNAPSHOT');

$out = fopen('php://stdout', 'wb');

function emit($out, string $sql): void
{
    if (fwrite($out, $sql) !== strlen($sql)) {
        fwrite(STDERR, "db-dump: writing the dump failed\n");
        exit(1);
    }
}

function ident(string $name): string
{
    return '`' . str_replace('`', '``', $name) . '`';
}

// The field types whose binary values go as hex literals; a binary numeric
// field (charset 63 too) is a number and goes as one. mysqlnd reads a BIT
// value as its number in decimal, which goes as a bare number.
$hexTypes = [
    MYSQLI_TYPE_TINY_BLOB, MYSQLI_TYPE_MEDIUM_BLOB, MYSQLI_TYPE_LONG_BLOB, MYSQLI_TYPE_BLOB,
    MYSQLI_TYPE_VAR_STRING, MYSQLI_TYPE_STRING, MYSQLI_TYPE_GEOMETRY,
];

emit($out, "/* A dump of the site's database, made by wpfleet clone. */\n");
emit($out, "SET NAMES utf8mb4;\nSET time_zone = '+00:00';\nSET FOREIGN_KEY_CHECKS = 0;\n");
emit($out, "SET UNIQUE_CHECKS = 0;\nSET SQL_MODE = 'NO_AUTO_VALUE_ON_ZERO';\n\n");

$tables = [];
$res = $db->query('SHOW FULL TABLES');
while ($row = $res->fetch_row()) {
    if ($row[1] === 'BASE TABLE') {
        $tables[] = $row[0];
    } else {
        fwrite(STDERR, "db-dump: left out {$row[1]} {$row[0]}\n");
    }
}
$res->free();

foreach ($tables as $table) {
    $create = $db->query('SHOW CREATE TABLE ' . ident($table))->fetch_row()[1];
    emit($out, 'DROP TABLE IF EXISTS ' . ident($table) . ";\n$create;\n");

    $res = $db->query('SELECT * FROM ' . ident($table), MYSQLI_USE_RESULT);
    $hex = [];
    $bit = [];
    foreach ($res->fetch_fields() as $i => $field) {
        $hex[$i] = $field->charsetnr === 63 && in_array($field->type, $hexTypes, true);
        $bit[$i] = $field->type === MYSQLI_TYPE_BIT;
    }

    $insert = 'INSERT INTO ' . ident($table) . ' VALUES ';
    $batch = '';
    while ($row = $res->fetch_row()) {
        $values = [];
        foreach ($row as $i => $value) {
            if ($value === null) {
                $values[] = 'NULL';
            } elseif ($bit[$i] && ctype_digit((string) $value)) {
                $values[] = (string) $value;
            } elseif ($hex[$i]) {
                $values[] = $value === '' ? "''" : '0x' . bin2hex($value);
            } else {
                $values[] = "'" . $db->real_escape_string((string) $value) . "'";
            }
        }
        $batch .= ($batch === '' ? $insert : ',') . '(' . implode(',', $values) . ')';
        if (strlen($batch) >= BATCH_BYTES) {
            emit($out, "$batch;\n");
            $batch = '';
        }
    }
    if ($batch !== '') {
        emit($out, "$batch;\n");
    }
    $res->free();
    emit($out, "\n");
}

$db->query('COMMIT');
emit($out, "SET FOREIGN_KEY_CHECKS = 1;\nSET UNIQUE_CHECKS = 1;\n");
fclose($out);
