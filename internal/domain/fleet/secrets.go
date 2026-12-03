package fleet

// SecretPaths are the dot-separated paths of the values in a site file that
// are secrets of the running site: the database password and the eight
// WordPress salts of the chart. A rollback keeps them as the site file has
// them now, since the database was made with the current password and a
// changed salt logs every user out, and a diff of a site file never prints
// them.
func SecretPaths() []string {
	return []string{
		"database.password",
		"salts.authKey",
		"salts.secureAuthKey",
		"salts.loggedInKey",
		"salts.nonceKey",
		"salts.authSalt",
		"salts.secureAuthSalt",
		"salts.loggedInSalt",
		"salts.nonceSalt",
	}
}
