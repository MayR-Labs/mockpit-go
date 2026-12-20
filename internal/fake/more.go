package fake

import (
	"fmt"
	"strings"
	"time"

	"github.com/brianvoe/gofakeit/v7"
)

// gf backs the wider set of generators; it shares Seed with the rest
var gf = gofakeit.New(0)

func g() *gofakeit.Faker {
	mu.Lock()
	defer mu.Unlock()
	return gf
}

func init() {
	more := map[string]func() any{
		// people
		"middleName": func() any { return g().MiddleName() },
		"prefix":     func() any { return g().NamePrefix() },
		"suffix":     func() any { return g().NameSuffix() },
		"gender":     func() any { return g().Gender() },
		"age":        func() any { return Number(18, 80) },
		"jobTitle":   func() any { return g().JobTitle() },
		"hobby":      func() any { return g().Hobby() },
		"bio":        func() any { return g().HipsterSentence() },
		"avatar":     func() any { return fmt.Sprintf("https://i.pravatar.cc/150?u=%s", UUID()) },
		"password":   func() any { return g().Password(true, true, true, true, false, 14) },
		"ssn":        func() any { return g().SSN() },
		// address
		"address":     func() any { return Street() + ", " + City() + ", " + Country() },
		"streetName":  func() any { return g().StreetName() },
		"state":       func() any { return g().State() },
		"stateAbbr":   func() any { return g().StateAbr() },
		"zip":         func() any { return g().Zip() },
		"countryCode": func() any { return g().CountryAbr() },
		"latitude":    func() any { return g().Latitude() },
		"longitude":   func() any { return g().Longitude() },
		"timezone":    func() any { return g().TimeZoneRegion() },
		// internet
		"domain":     func() any { return g().DomainName() },
		"ipv6":       func() any { return g().IPv6Address() },
		"mac":        func() any { return g().MacAddress() },
		"userAgent":  func() any { return g().UserAgent() },
		"slug":       func() any { return g().UrlSlug(3) },
		"httpMethod": func() any { return g().HTTPMethod() },
		"httpStatus": func() any { return g().HTTPStatusCode() },
		"imageUrl":   func() any { return fmt.Sprintf("https://picsum.photos/seed/%d/640/480", IntN(100000)) },
		"emoji":      func() any { return g().Emoji() },
		// company and commerce
		"companySuffix":   func() any { return g().CompanySuffix() },
		"catchPhrase":     func() any { return g().BS() },
		"buzzword":        func() any { return g().BuzzWord() },
		"product":         func() any { return g().ProductName() },
		"productCategory": func() any { return g().ProductCategory() },
		"price":           func() any { return g().Price(1, 1000) },
		"currency":        func() any { return g().CurrencyShort() },
		"currencyName":    func() any { return g().CurrencyLong() },
		"creditCard":      func() any { return g().CreditCardNumber(nil) },
		"creditCardType":  func() any { return g().CreditCardType() },
		"cvv":             func() any { return g().CreditCardCvv() },
		"cardExpiry":      func() any { return g().CreditCardExp() },
		"iban":            func() any { return iban() },
		"bitcoin":         func() any { return g().BitcoinAddress() },
		"sku":             func() any { return strings.ToUpper(fmt.Sprintf("%s-%05d", g().LetterN(3), IntN(100000))) },
		// text and misc
		"title":    func() any { return g().BookTitle() },
		"quote":    func() any { return g().Quote() },
		"question": func() any { return g().Question() },
		"color":    func() any { return g().Color() },
		"hexColor": func() any { return g().HexColor() },
		"language": func() any { return g().Language() },
		"animal":   func() any { return g().Animal() },
		"hex":      func() any { return g().HexUint(64) },
		"ulid":     func() any { return ulid() },
		"float":    func() any { return FloatBetween(0, 1000) },
		// dates
		"futureDate": func() any { return g().FutureDate().UTC().Format("2006-01-02") },
		"pastDate":   func() any { return Date().Format("2006-01-02") },
		"time":       func() any { return fmt.Sprintf("%02d:%02d:%02d", IntN(24), IntN(60), IntN(60)) },
		"timestamp":  func() any { return Date().Unix() },
		"month":      func() any { return time.Month(Number(1, 12)).String() },
		"weekday":    func() any { return time.Weekday(IntN(7)).String() },
		"year":       func() any { return Number(1990, time.Now().Year()) },
	}
	for k, v := range more {
		if _, taken := Generators[k]; !taken {
			Generators[k] = v
		}
	}
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func ulid() string {
	ms := uint64(time.Now().UnixMilli())
	b := make([]byte, 26)
	for i := 9; i >= 0; i-- {
		b[i] = crockford[ms&31]
		ms >>= 5
	}
	for i := 10; i < 26; i++ {
		b[i] = crockford[IntN(32)]
	}
	return string(b)
}

// iban returns a German-format IBAN with valid check digits
func iban() string {
	bban := fmt.Sprintf("%08d%010d", IntN(100000000), IntN(1000000000)*10+IntN(10))
	n := bban + "131400" // DE -> 13 14, then 00
	rem := 0
	for _, c := range n {
		rem = (rem*10 + int(c-'0')) % 97
	}
	return fmt.Sprintf("DE%02d%s", 98-rem, bban)
}
