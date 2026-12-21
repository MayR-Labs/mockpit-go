package fake

// Kind describes a generator for editors: where it belongs, what to call
// it, the template that inserts it and a freshly made example
type Kind struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	Label   string `json:"label"`
	Snippet string `json:"snippet"`
	Example any    `json:"example"`
}

// KindGroups lists the catalog's groups in display order
var KindGroups = []string{"Person", "Address", "Internet", "Company & commerce", "Finance", "Text", "IDs & numbers", "Dates & times", "Colors & more"}

// shortcuts are kinds with their own template function: {{ name }}
var shortcuts = map[string]bool{
	"uuid": true, "name": true, "firstName": true, "lastName": true, "username": true, "email": true, "phone": true,
	"company": true, "city": true, "country": true, "street": true, "url": true, "ip": true, "word": true,
	"sentence": true, "paragraph": true, "bool": true,
}

var kinds = [][3]string{
	{"name", "Person", "Full name"}, {"firstName", "Person", "First name"}, {"middleName", "Person", "Middle name"},
	{"lastName", "Person", "Last name"}, {"prefix", "Person", "Name prefix"}, {"suffix", "Person", "Name suffix"},
	{"gender", "Person", "Gender"}, {"age", "Person", "Age (18–80)"}, {"username", "Person", "Username"},
	{"email", "Person", "Email"}, {"phone", "Person", "Phone number"}, {"password", "Person", "Strong password"},
	{"jobTitle", "Person", "Job title"}, {"hobby", "Person", "Hobby"}, {"bio", "Person", "Short bio"},
	{"avatar", "Person", "Avatar URL"}, {"ssn", "Person", "US SSN (test)"},

	{"address", "Address", "Full address"}, {"street", "Address", "Street address"}, {"streetName", "Address", "Street name"},
	{"city", "Address", "City"}, {"state", "Address", "State"}, {"stateAbbr", "Address", "State code"},
	{"zip", "Address", "Postal code"}, {"country", "Address", "Country"}, {"countryCode", "Address", "Country code"},
	{"latitude", "Address", "Latitude"}, {"longitude", "Address", "Longitude"}, {"timezone", "Address", "Time zone"},

	{"url", "Internet", "URL"}, {"domain", "Internet", "Domain name"}, {"ip", "Internet", "IPv4 address"},
	{"ipv6", "Internet", "IPv6 address"}, {"mac", "Internet", "MAC address"}, {"userAgent", "Internet", "Browser user agent"},
	{"slug", "Internet", "URL slug"}, {"imageUrl", "Internet", "Image URL"}, {"httpMethod", "Internet", "HTTP method"},
	{"httpStatus", "Internet", "HTTP status code"},

	{"company", "Company & commerce", "Company"}, {"companySuffix", "Company & commerce", "Company suffix"},
	{"catchPhrase", "Company & commerce", "Catch phrase"}, {"buzzword", "Company & commerce", "Buzzword"},
	{"product", "Company & commerce", "Product name"}, {"productCategory", "Company & commerce", "Product category"},
	{"price", "Company & commerce", "Price (1–1000)"}, {"sku", "Company & commerce", "SKU"},

	{"currency", "Finance", "Currency code"}, {"currencyName", "Finance", "Currency name"},
	{"creditCard", "Finance", "Card number (test)"}, {"creditCardType", "Finance", "Card brand"}, {"cvv", "Finance", "Card CVV"},
	{"cardExpiry", "Finance", "Card expiry"}, {"iban", "Finance", "IBAN"}, {"bitcoin", "Finance", "Bitcoin address"},

	{"word", "Text", "Word"}, {"sentence", "Text", "Sentence"}, {"paragraph", "Text", "Paragraph"},
	{"title", "Text", "Book-style title"}, {"quote", "Text", "Quote"}, {"question", "Text", "Question"},
	{"language", "Text", "Language"}, {"emoji", "Text", "Emoji"},

	{"uuid", "IDs & numbers", "UUID"}, {"ulid", "IDs & numbers", "ULID"}, {"hex", "IDs & numbers", "Hex string"},
	{"number", "IDs & numbers", "Whole number (1–1000)"}, {"float", "IDs & numbers", "Decimal (0–1000)"}, {"bool", "IDs & numbers", "True or false"},

	{"date", "Dates & times", "Date in the past year"}, {"datetime", "Dates & times", "Date and time (RFC 3339)"},
	{"pastDate", "Dates & times", "Past date"}, {"futureDate", "Dates & times", "Future date"}, {"time", "Dates & times", "Time of day"},
	{"timestamp", "Dates & times", "Unix timestamp"}, {"month", "Dates & times", "Month name"}, {"weekday", "Dates & times", "Weekday"},
	{"year", "Dates & times", "Year"},

	{"color", "Colors & more", "Color name"}, {"hexColor", "Colors & more", "Hex color"}, {"animal", "Colors & more", "Animal"},
}

// Catalog lists every generator, each with a new example value
func Catalog() []Kind {
	out := make([]Kind, 0, len(kinds))
	for _, k := range kinds {
		snippet := `{{ fake "` + k[0] + `" }}`
		if shortcuts[k[0]] {
			snippet = "{{ " + k[0] + " }}"
		}
		out = append(out, Kind{Name: k[0], Group: k[1], Label: k[2], Snippet: snippet, Example: Generators[k[0]]()})
	}
	return out
}
