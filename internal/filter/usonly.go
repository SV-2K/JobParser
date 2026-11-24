package filter

import (
	"regexp"
	"strings"
)

// USOnly reports whether a job location names only places in the United
// States: it names the US or a US state, and no other country or region.
// "Remote, United States" and "Boston, Massachusetts, USA" are US-only;
// "Canada, United States", "EMEA, USA" and "team across US and Europe" are not.
// A location that names no US place ("Anywhere", "Remote") is not US-only.
func USOnly(location string) bool {
	if !hasUSPlace(location) {
		return false
	}
	// State names come out first so "New Mexico" and "New Jersey" do not
	// read as Mexico and Jersey, and the state Georgia not as the country.
	rest := usStripRe.ReplaceAllString(location, " ")
	return !nonUSPlaceRe.MatchString(rest)
}

func hasUSPlace(location string) bool {
	if usNameRe.MatchString(location) || usCodeRe.MatchString(location) || usStateRe.MatchString(location) {
		return true
	}
	// "Sunnyvale, us": some ATS write the country code in lower case as its
	// own field. Elsewhere a lower-case "us" is the English word.
	for _, part := range strings.FieldsFunc(location, func(r rune) bool { return r == ',' || r == ';' }) {
		if strings.EqualFold(strings.TrimSpace(part), "us") {
			return true
		}
	}
	return false
}

var (
	usNameRe = buildMatcher([]string{"United States", "USA", "U.S.A.", "U.S.", "U.S"})
	// "US" in capitals only: in lower case it is the English word.
	usCodeRe = regexp.MustCompile(`(?:^|[^\p{L}\p{N}])US(?:$|[^\p{L}\p{N}])`)
	// Georgia alone does not make a location US ("Tbilisi, Georgia" is the
	// country), but next to another US place it is stripped as the state.
	usStateRe = buildMatcher(usStates())
	usStripRe = buildMatcher(append(usStates(), "Georgia"))
)

var nonUSPlaceRe = buildMatcher(append(nonUSRegions(), nonUSCountries()...))

// usStates lists the US states (without Georgia) and the District of Columbia.
func usStates() []string {
	return []string{
		"Alabama", "Alaska", "Arizona", "Arkansas", "California", "Colorado", "Connecticut",
		"Delaware", "Florida", "Hawaii", "Idaho", "Illinois", "Indiana", "Iowa", "Kansas",
		"Kentucky", "Louisiana", "Maine", "Maryland", "Massachusetts", "Michigan", "Minnesota",
		"Mississippi", "Missouri", "Montana", "Nebraska", "Nevada", "New Hampshire", "New Jersey",
		"New Mexico", "New York", "North Carolina", "North Dakota", "Ohio", "Oklahoma", "Oregon",
		"Pennsylvania", "Rhode Island", "South Carolina", "South Dakota", "Tennessee", "Texas",
		"Utah", "Vermont", "Virginia", "Washington", "West Virginia", "Wisconsin", "Wyoming",
		"District of Columbia",
	}
}

// nonUSRegions names regions that reach beyond the US. "Anywhere" is not one:
// "Anywhere in the US" is US-only.
func nonUSRegions() []string {
	return []string{
		"Europe", "European Union", "EU", "EEA", "EMEA", "CET", "LATAM", "Latin America",
		"South America", "Central America", "North America", "Americas", "Caribbean",
		"APAC", "Asia", "Asia Pacific", "Africa", "Middle East", "MENA", "Oceania",
		"Worldwide", "World", "Global", "Globally", "International",
		"UK", "Britain", "Great Britain", "England", "Scotland", "Wales", "Northern Ireland",
	}
}

// nonUSCountries lists the countries other than the US, with common short and
// local names. Georgia is left out (see usStripRe).
func nonUSCountries() []string {
	return []string{
		"Afghanistan", "Albania", "Algeria", "Andorra", "Angola", "Antigua and Barbuda", "Argentina",
		"Armenia", "Australia", "Austria", "Azerbaijan", "Bahamas", "Bahrain", "Bangladesh", "Barbados",
		"Belarus", "Belgium", "Belize", "Benin", "Bhutan", "Bolivia", "Bosnia and Herzegovina", "Bosnia",
		"Botswana", "Brazil", "Brunei", "Bulgaria", "Burkina Faso", "Burundi", "Cabo Verde", "Cape Verde",
		"Cambodia", "Cameroon", "Canada", "Central African Republic", "Chad", "Chile", "China", "Colombia",
		"Comoros", "Congo", "Costa Rica", "Côte d'Ivoire", "Ivory Coast", "Croatia", "Cuba", "Cyprus",
		"Czechia", "Czech Republic", "Denmark", "Djibouti", "Dominica", "Dominican Republic", "Ecuador",
		"Egypt", "El Salvador", "Equatorial Guinea", "Eritrea", "Estonia", "Eswatini", "Ethiopia", "Fiji",
		"Finland", "France", "Gabon", "Gambia", "Germany", "Ghana", "Greece", "Grenada", "Guatemala",
		"Guinea", "Guinea-Bissau", "Guyana", "Haiti", "Honduras", "Hong Kong", "Hungary", "Iceland",
		"India", "Indonesia", "Iran", "Iraq", "Ireland", "Israel", "Italy", "Jamaica", "Japan", "Jordan",
		"Kazakhstan", "Kenya", "Kiribati", "Korea", "South Korea", "Kosovo", "Kuwait", "Kyrgyzstan", "Laos",
		"Latvia", "Lebanon", "Lesotho", "Liberia", "Libya", "Liechtenstein", "Lithuania", "Luxembourg",
		"Macau", "Macao", "Madagascar", "Malawi", "Malaysia", "Maldives", "Mali", "Malta", "Marshall Islands",
		"Mauritania", "Mauritius", "Mexico", "Micronesia", "Moldova", "Monaco", "Mongolia", "Montenegro",
		"Morocco", "Mozambique", "Myanmar", "Namibia", "Nauru", "Nepal", "Netherlands", "Holland",
		"New Zealand", "Nicaragua", "Niger", "Nigeria", "North Macedonia", "Macedonia", "Norway", "Oman",
		"Pakistan", "Palau", "Palestine", "Panama", "Papua New Guinea", "Paraguay", "Peru", "Philippines",
		"Poland", "Portugal", "Qatar", "Romania", "Russia", "Russian Federation", "Rwanda",
		"Saint Kitts and Nevis", "Saint Lucia", "Saint Vincent and the Grenadines", "Samoa", "San Marino",
		"Saudi Arabia", "Senegal", "Serbia", "Seychelles", "Sierra Leone", "Singapore", "Slovakia",
		"Slovenia", "Solomon Islands", "Somalia", "South Africa", "South Sudan", "Spain", "Sri Lanka",
		"Sudan", "Suriname", "Sweden", "Switzerland", "Syria", "Taiwan", "Tajikistan", "Tanzania",
		"Thailand", "Timor-Leste", "Togo", "Tonga", "Trinidad and Tobago", "Tunisia", "Turkey", "Türkiye",
		"Turkmenistan", "Tuvalu", "Uganda", "Ukraine", "United Arab Emirates", "UAE", "United Kingdom",
		"Uruguay", "Uzbekistan", "Vanuatu", "Vatican", "Venezuela", "Vietnam", "Viet Nam", "Yemen",
		"Zambia", "Zimbabwe",
	}
}
