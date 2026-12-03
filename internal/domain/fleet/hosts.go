package fleet

// Hosts returns every host a site's ingress serves, from its merged values,
// exactly as the chart's wordpress.hosts helper derives them: all of
// domains, else the one host <site><hostLabelSuffix>.<domainSuffix>.
func Hosts(v Values) ([]string, error) {
	if domains := v.StringSlice(ValueDomains); len(domains) > 0 {
		return domains, nil
	}

	host, err := Host(v)
	if err != nil {
		return nil, err
	}

	return []string{host}, nil
}
