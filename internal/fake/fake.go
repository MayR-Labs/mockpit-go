// Package fake makes plausible test data: names, emails, ids, dates, text.
package fake

import (
	"crypto/rand"
	"fmt"
	mrand "math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/brianvoe/gofakeit/v7"
)

var (
	firstNames = []string{"Ada", "Alan", "Grace", "Linus", "Margaret", "Dennis", "Barbara", "Ken", "Radia", "Tim", "Frances", "John", "Katherine", "Guido", "Hedy", "Chidi", "Amara", "Kofi", "Ngozi", "Yuki", "Sofia", "Mateo", "Priya", "Omar", "Lena"}
	lastNames  = []string{"Lovelace", "Turing", "Hopper", "Torvalds", "Hamilton", "Ritchie", "Liskov", "Thompson", "Perlman", "Berners-Lee", "Allen", "McCarthy", "Johnson", "van Rossum", "Lamarr", "Okafor", "Mensah", "Adeyemi", "Tanaka", "Rossi", "Garcia", "Patel", "Haddad", "Schmidt"}
	companies  = []string{"Acme", "Globex", "Initech", "Umbrella", "Stark Industries", "Wayne Enterprises", "Hooli", "Pied Piper", "Vandelay Industries", "Soylent", "Wonka", "Cyberdyne"}
	cities     = []string{"Lagos", "London", "Nairobi", "Tokyo", "Berlin", "Toronto", "São Paulo", "Sydney", "Accra", "Paris", "New York", "Lisbon", "Seoul", "Cape Town"}
	countries  = []string{"Nigeria", "United Kingdom", "Kenya", "Japan", "Germany", "Canada", "Brazil", "Australia", "Ghana", "France", "United States", "Portugal", "South Korea", "South Africa"}
	streets    = []string{"Main St", "High St", "Park Ave", "Oak Lane", "Broad St", "Marina Rd", "Station Rd", "Church St", "Lake View", "Hill Crescent"}
	domains    = []string{"example.com", "example.org", "example.net", "mail.test", "acme.test"}
	lorem      = strings.Fields("lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor incididunt ut labore et dolore magna aliqua ut enim ad minim veniam quis nostrud exercitation ullamco laboris nisi aliquip ex ea commodo consequat duis aute irure in reprehenderit voluptate velit esse cillum fugiat nulla pariatur excepteur sint occaecat cupidatat non proident sunt culpa qui officia deserunt mollit anim id est laborum")
)

var (
	mu  sync.Mutex
	rng = mrand.New(mrand.NewPCG(uint64(time.Now().UnixNano()), 0x6d6f636b706974))
)

// Seed makes the output repeatable (tests)
func Seed(n uint64) {
	mu.Lock()
	rng = mrand.New(mrand.NewPCG(n, n))
	gf = gofakeit.New(n)
	mu.Unlock()
}

// IntN returns 0 <= n < max
func IntN(max int) int {
	if max <= 0 {
		return 0
	}
	mu.Lock()
	defer mu.Unlock()
	return rng.IntN(max)
}

// Float returns 0 <= f < 1
func Float() float64 {
	mu.Lock()
	defer mu.Unlock()
	return rng.Float64()
}

func pick(list []string) string { return list[IntN(len(list))] }

// UUID returns a random version 4 UUID
func UUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// FirstName returns a first name
func FirstName() string { return pick(firstNames) }

// LastName returns a last name
func LastName() string { return pick(lastNames) }

// Name returns a full name
func Name() string { return FirstName() + " " + LastName() }

// Username returns a lowercase handle
func Username() string {
	return strings.ToLower(FirstName()) + fmt.Sprint(IntN(900)+100)
}

// Email returns an address on a reserved domain
func Email() string {
	return strings.ToLower(FirstName()+"."+strings.ReplaceAll(LastName(), " ", "")) + "@" + pick(domains)
}

// Phone returns a phone number
func Phone() string { return fmt.Sprintf("+1-555-%03d-%04d", IntN(1000), IntN(10000)) }

// Company returns a company name
func Company() string { return pick(companies) }

// City returns a city
func City() string { return pick(cities) }

// Country returns a country
func Country() string { return pick(countries) }

// Street returns a street address
func Street() string { return fmt.Sprintf("%d %s", IntN(999)+1, pick(streets)) }

// URL returns a URL on a reserved domain
func URL() string { return "https://" + pick(domains) + "/" + Word() }

// IP returns an IPv4 address from the documentation ranges
func IP() string { return fmt.Sprintf("192.0.2.%d", IntN(254)+1) }

// Word returns a lorem ipsum word
func Word() string { return pick(lorem) }

// Words returns n lorem ipsum words
func Words(n int) string {
	if n < 1 {
		n = 1
	}
	w := make([]string, n)
	for i := range w {
		w[i] = Word()
	}
	return strings.Join(w, " ")
}

// Sentence returns a capitalised sentence
func Sentence() string {
	s := Words(IntN(8) + 5)
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// Paragraph returns a few sentences
func Paragraph() string {
	n := IntN(3) + 3
	s := make([]string, n)
	for i := range s {
		s[i] = Sentence()
	}
	return strings.Join(s, " ")
}

// Number returns min <= n <= max
func Number(min, max int) int {
	if max < min {
		min, max = max, min
	}
	return min + IntN(max-min+1)
}

// FloatBetween returns min <= f < max
func FloatBetween(min, max float64) float64 { return min + Float()*(max-min) }

// Bool returns true or false
func Bool() bool { return IntN(2) == 1 }

// Date returns a time within the last year
func Date() time.Time {
	return time.Now().Add(-time.Duration(IntN(365*24*60)) * time.Minute).UTC()
}

// Generators maps the names accepted by {{ fake "name" }}
var Generators = map[string]func() any{
	"uuid":      func() any { return UUID() },
	"name":      func() any { return Name() },
	"firstName": func() any { return FirstName() },
	"lastName":  func() any { return LastName() },
	"username":  func() any { return Username() },
	"email":     func() any { return Email() },
	"phone":     func() any { return Phone() },
	"company":   func() any { return Company() },
	"city":      func() any { return City() },
	"country":   func() any { return Country() },
	"street":    func() any { return Street() },
	"url":       func() any { return URL() },
	"ip":        func() any { return IP() },
	"word":      func() any { return Word() },
	"sentence":  func() any { return Sentence() },
	"paragraph": func() any { return Paragraph() },
	"number":    func() any { return Number(1, 1000) },
	"bool":      func() any { return Bool() },
	"date":      func() any { return Date().Format("2006-01-02") },
	"datetime":  func() any { return Date().Format(time.RFC3339) },
}
